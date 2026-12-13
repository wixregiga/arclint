// Package python produces normalized Language Facts for Python:
// lexer-grade import extraction with documented false-negative
// classes, an embedded stdlib table (sys.stdlib_module_names of the
// pinned CPython), and manifest-based (pyproject.toml) external
// classification. The extraction and resolution mechanics are the
// proven legacy analyzer's; the producer claims exactly the files the
// target vocabulary assigns Python (.py).
package python

//go:generate go run ../../../../tools/genpystdlib -out stdlib_gen.go -pkg python

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sync"

	"github.com/wixregiga/arclint/internal/domain/conformance"
	"github.com/wixregiga/arclint/internal/domain/rule"
	"github.com/wixregiga/arclint/internal/infrastructure/language/fanout"
)

// Producer implements the observation FactProducer seam for Python.
type Producer struct{}

// NewProducer returns the Python fact producer.
func NewProducer() Producer { return Producer{} }

// Language identifies the facts this producer supplies.
func (Producer) Language() rule.Language { return rule.LanguagePython }

// Facts analyzes every .py file among the observed files, producing
// the requested fact classes: imports always, declarations (pinned
// tree-sitter grammar, deterministic) only when asked for. Files are
// analyzed in parallel: the resolver is read-only once built and every
// parse owns a fresh tree-sitter parser.
func (Producer) Facts(root string, files []conformance.ObservedFile, requested []rule.Fact) (map[string]conformance.LanguageFacts, error) {
	wantDeclarations := false
	wantCalls := false
	wantResolved, wantFields := false, false
	for _, f := range requested {
		if f == rule.FactResolvedCalls {
			wantResolved, wantCalls = true, true
		}
		if f == rule.FactFieldTypes {
			wantFields, wantDeclarations = true, true
		}
		if f == rule.FactDeclarations {
			wantDeclarations = true
		}
		if f == rule.FactCalls {
			wantCalls = true
		}
	}
	res := newResolver(root, files)
	// The modules a class base is followed into, shared by every worker.
	modules := &sync.Map{}
	if wantResolved || wantFields {
		return resolvedFacts(root, files, res, modules, wantDeclarations, wantCalls, wantResolved, wantFields), nil
	}
	return fanout.Analyze(files, analyzable, func() fanout.Analyzer {
		ps := newParsers()
		return func(rel string) conformance.LanguageFacts {
			return analyzeFile(ps, res, modules, root, rel, wantDeclarations, wantCalls)
		}
	}), nil
}

// analyzable selects the files this producer owns: exactly what the
// target vocabulary assigns Python.
func analyzable(rel string) bool { return rule.LanguageOf(rel) == rule.LanguagePython }

func analyzeFile(ps *parsers, res *resolver, modules *sync.Map, root, rel string, wantDeclarations, wantCalls bool) conformance.LanguageFacts {
	facts := conformance.NewLanguageFacts(rule.LanguagePython).WithImports(nil)
	src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return facts.WithParseFailure(fmt.Sprintf("read: %v", err))
	}
	dir := path.Dir(rel)
	var imports []conformance.Import
	for _, ri := range extract(string(src)) {
		imp := conformance.Import{Path: ri.module, Line: ri.line}
		imp.Class, imp.TargetDir, imp.TargetFile = res.classify(dir, ri.module)
		imports = append(imports, imp)
	}
	facts = facts.WithImports(imports)
	if !wantDeclarations && !wantCalls {
		return facts
	}
	// A strict-parse failure yields honest fact absence without
	// poisoning the scanner import view.
	df := extractDeclarations(ps, src)
	if df.ParseError != "" {
		return facts
	}
	markAbstractClasses(df, origins{res: res, root: root, ps: ps, modules: modules}, dir)
	if wantDeclarations {
		facts = facts.WithDeclarations(df.Decls)
	}
	if wantCalls {
		facts = facts.WithCalls(df.Calls)
	}
	return facts
}
