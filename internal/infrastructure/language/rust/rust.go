// Package rust produces normalized Language Facts for Rust:
// tree-sitter-rust AST import, declaration, call, and inline #[test]
// extraction (omitting #[cfg(test)] scopes from production facts), a
// built-in stdlib root table, Cargo.toml workspace/crate classification,
// and static cross-file type and call resolution.
package rust

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"github.com/wixregiga/arclint/internal/domain/conformance"
	"github.com/wixregiga/arclint/internal/domain/rule"
	"github.com/wixregiga/arclint/internal/infrastructure/language/fanout"
)

// Producer implements the observation FactProducer seam for Rust.
type Producer struct{}

// NewProducer returns the Rust fact producer.
func NewProducer() Producer { return Producer{} }

// Language identifies the facts this producer supplies.
func (Producer) Language() rule.Language { return rule.LanguageRust }

// Facts analyzes every .rs file among the observed files, producing the
// requested fact classes: imports always, declarations/calls/declared_tests
// when requested, and static field/call resolution when asked.
func (Producer) Facts(root string, files []conformance.ObservedFile, requested []rule.Fact) (map[string]conformance.LanguageFacts, error) {
	wantDecls, wantCalls, wantResolved, wantFields := requestedFlags(requested)
	needAST := wantDecls || wantCalls
	needRes := wantResolved || wantFields

	var parsedSync sync.Map
	var declsSync sync.Map
	analyzed := fanout.Analyze(files, analyzable, func() fanout.Analyzer {
		ps := newParsers()
		return func(rel string) conformance.LanguageFacts {
			facts := conformance.LanguageFacts{Language: rule.LanguageRust, ImportsAvailable: true}
			src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
			if err != nil {
				facts.ParseFailure = fmt.Sprintf("read: %v", err)
				return facts
			}
			pf := extractFile(ps, src, needAST || needRes)
			if pf.parseError != "" {
				facts.ParseFailure = pf.parseError
				return facts
			}
			parsedSync.Store(rel, pf)
			if needAST {
				df := extractFileDeclFacts(pf, wantDecls, wantCalls)
				declsSync.Store(rel, &df)
			}
			return facts
		}
	})

	parsed := make(map[string]parsedFile, len(analyzed))
	parsedSync.Range(func(k, v any) bool {
		parsed[k.(string)] = v.(parsedFile)
		return true
	})

	decls := make(map[string]*fileDeclFacts, len(analyzed))
	declsSync.Range(func(k, v any) bool {
		decls[k.(string)] = v.(*fileDeclFacts)
		return true
	})

	res := newResolver(root, files, parsed)
	out := make(map[string]conformance.LanguageFacts, len(analyzed))
	for rel, facts := range analyzed {
		facts.Package = res.crateIdentFor(rel)
		if facts.ParseFailure != "" {
			out[rel] = facts
			continue
		}
		facts.Imports = classifyAll(res, rel, parsed[rel])
		if df := decls[rel]; df != nil {
			if wantDecls {
				facts.DeclarationsAvailable = true
				facts.Declarations = df.decls
				facts.DeclaredTests = df.tests
			}
			if wantCalls {
				facts.CallsAvailable = true
				facts.Calls = df.calls
			}
		}
		out[rel] = facts
	}
	if needRes {
		resolveFacts(res, parsed, decls, out, wantFields, wantResolved)
	}
	return out, nil
}

func requestedFlags(requested []rule.Fact) (wantDecls, wantCalls, wantResolved, wantFields bool) {
	for _, f := range requested {
		switch f {
		case rule.FactDeclarations:
			wantDecls = true
		case rule.FactCalls:
			wantCalls = true
		case rule.FactResolvedCalls:
			wantResolved = true
			wantCalls = true
		case rule.FactFieldTypes:
			wantFields = true
			wantDecls = true
		case rule.FactFileTree, rule.FactImports:
		}
	}
	return wantDecls, wantCalls, wantResolved, wantFields
}

func analyzable(rel string) bool { return rule.LanguageOf(rel) == rule.LanguageRust }

type importDedupKey struct {
	line       int
	class      conformance.ImportClass
	path       string
	targetDir  string
	targetFile string
}

func classifyAll(res *resolver, rel string, pf parsedFile) []conformance.Import {
	allRaw := make([]rawImport, 0, len(pf.uses)+len(pf.externs)+len(pf.mods)+len(pf.qualified))
	allRaw = append(allRaw, pf.uses...)
	allRaw = append(allRaw, pf.externs...)
	allRaw = append(allRaw, pf.mods...)
	allRaw = append(allRaw, pf.qualified...)
	sort.SliceStable(allRaw, func(i, j int) bool {
		if allRaw[i].line != allRaw[j].line {
			return allRaw[i].line < allRaw[j].line
		}
		return allRaw[i].kind < allRaw[j].kind
	})

	seen := make(map[importDedupKey]bool, len(allRaw))
	var out []conformance.Import
	for _, raw := range allRaw {
		imp, ok := res.classify(rel, raw)
		if !ok {
			continue
		}
		k := importDedupKey{
			line:       imp.Line,
			class:      imp.Class,
			path:       imp.Path,
			targetDir:  imp.TargetDir,
			targetFile: imp.TargetFile,
		}
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, imp)
	}
	return out
}
