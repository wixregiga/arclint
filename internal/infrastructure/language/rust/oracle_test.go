//go:build rustoracle

package rust

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/odvcencio/gotreesitter"

	"github.com/wixregiga/arclint/internal/domain/conformance"
	"github.com/wixregiga/arclint/internal/domain/rule"
)

const (
	oracleMethodDefinition     = "textDocument/definition"
	oracleMethodTypeDefinition = "textDocument/typeDefinition"
)

type oracleQuery struct {
	File            string
	Line, Character int
	Method          string
	Expected        conformance.Reference
	Kind            string
}

type oracleExport struct {
	Root       string
	References int
	Queries    []oracleQuery
}

type holdsSite struct {
	file   string
	src    []byte
	offset uint32
}

func resolveOracleRoot(t testing.TB, rawRoot string) string {
	t.Helper()
	if filepath.IsAbs(rawRoot) {
		return filepath.Clean(rawRoot)
	}
	if _, err := os.Stat(rawRoot); err == nil {
		abs, err := filepath.Abs(rawRoot)
		if err != nil {
			t.Fatal(err)
		}
		return abs
	}
	dir, err := os.Getwd()
	if err == nil {
		for {
			if _, statErr := os.Stat(filepath.Join(dir, "go.mod")); statErr == nil {
				candidate := filepath.Join(dir, rawRoot)
				if _, candErr := os.Stat(candidate); candErr == nil {
					return filepath.Clean(candidate)
				}
				break
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	abs, err := filepath.Abs(rawRoot)
	if err != nil {
		t.Fatal(err)
	}
	return abs
}

// TestExportRustOracle exports every produced Rust reference, including
// undetermined ones, as LSP queries for rust-analyzer verification.
func TestExportRustOracle(t *testing.T) {
	rawRoot := os.Getenv("ARCLINT_RUST_ORACLE_ROOT")
	output := os.Getenv("ARCLINT_RUST_ORACLE_OUTPUT")
	if rawRoot == "" || output == "" {
		t.Skip("set oracle root and output")
	}
	root := resolveOracleRoot(t, rawRoot)
	files := oracleFiles(t, root)
	facts, err := Producer{}.Facts(root, files, []rule.Fact{rule.FactResolvedCalls, rule.FactFieldTypes})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conformance.NewObservations(files, facts); err != nil {
		t.Fatal(err)
	}

	references := countOracleReferences(facts)
	idx := buildOracleIndex(t, root, files, facts)
	queries := make([]oracleQuery, 0, references)
	add := func(rel string, src []byte, offset uint32, method, kind string, ref conformance.Reference) {
		line, char := offsetToLineChar(src, offset)
		queries = append(queries, oracleQuery{
			File:      rel,
			Line:      line,
			Character: char,
			Method:    method,
			Expected:  ref,
			Kind:      kind,
		})
	}

	for _, file := range files {
		f, ok := facts[file.Path]
		if !ok || f.ParseFailure != "" {
			continue
		}
		fc := idx.files[file.Path]
		if fc == nil {
			continue
		}
		df := fc.df
		if len(df.calls) != len(f.Calls) || len(df.decls) != len(f.Declarations) {
			t.Fatalf("%s AST metadata mismatch: calls (%d vs %d), decls (%d vs %d)",
				file.Path, len(df.calls), len(f.Calls), len(df.decls), len(f.Declarations))
		}
		lang := fc.pf.lang
		src := fc.pf.src
		for i, c := range f.Calls {
			cm := df.callMetas[i]
			if cm.node == nil {
				t.Fatalf("%s call %d missing syntax node", file.Path, i)
			}
			add(file.Path, src, callTargetOffset(cm.node, lang), oracleMethodDefinition, "call", c.Target)
			if !c.Receiver.IsZero() {
				add(file.Path, src, callReceiverOffset(cm.node, lang), oracleMethodTypeDefinition, "receiver", c.Receiver)
			}
		}
		for i, d := range f.Declarations {
			if len(d.Holds) == 0 {
				continue
			}
			dm := df.declMetas[i]
			if dm.typeNode == nil {
				site := uint32(0)
				if dm.node != nil {
					site = dm.node.StartByte()
				}
				for _, ref := range d.Holds {
					add(file.Path, src, site, oracleMethodDefinition, "holds", ref)
				}
				continue
			}
			bounds := fieldBoundsForOracle(idx, fc, dm.modPath, d.Owner)
			sites := collectHoldsSites(idx, fc, dm.modPath, dm.typeNode, d.Owner, bounds)
			if len(sites) != len(d.Holds) {
				t.Fatalf("%s %s.%s holds site count %d != ref count %d", file.Path, d.Owner, d.Name, len(sites), len(d.Holds))
			}
			for j, ref := range d.Holds {
				add(sites[j].file, sites[j].src, sites[j].offset, oracleMethodDefinition, "holds", ref)
			}
		}
	}

	if len(queries) != references {
		t.Fatalf("exported %d queries for %d produced references", len(queries), references)
	}
	payload := oracleExport{
		Root:       root,
		References: references,
		Queries:    queries,
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(output, append(data, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
}

func countOracleReferences(facts map[string]conformance.LanguageFacts) int {
	total := 0
	for _, f := range facts {
		for _, c := range f.Calls {
			total++
			if !c.Receiver.IsZero() {
				total++
			}
		}
		for _, d := range f.Declarations {
			total += len(d.Holds)
		}
	}
	return total
}

func buildOracleIndex(t testing.TB, root string, files []conformance.ObservedFile, facts map[string]conformance.LanguageFacts) *resIndex {
	t.Helper()
	ps := newParsers()
	parsed := make(map[string]parsedFile, len(files))
	decls := make(map[string]*fileDeclFacts, len(files))
	for _, file := range files {
		if !analyzable(file.Path) {
			continue
		}
		if f, ok := facts[file.Path]; ok && f.ParseFailure != "" {
			continue
		}
		src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file.Path)))
		if err != nil {
			t.Fatal(err)
		}
		pf := extractFile(ps, src, true)
		if pf.parseError != "" {
			t.Fatalf("%s parse error: %s", file.Path, pf.parseError)
		}
		df := extractFileDeclFacts(pf, true, true)
		parsed[file.Path] = pf
		decls[file.Path] = &df
	}
	res := newResolver(root, files, parsed)
	return buildResIndex(res, parsed, decls)
}

func offsetToLineChar(src []byte, offset uint32) (int, int) {
	if int(offset) > len(src) {
		offset = uint32(len(src))
	}
	prefix := string(src[:offset])
	line := strings.Count(prefix, "\n")
	col := prefix[strings.LastIndex(prefix, "\n")+1:]
	return line, len(utf16.Encode([]rune(col)))
}

func callTargetNode(callNode *gotreesitter.Node, lang *gotreesitter.Language) *gotreesitter.Node {
	fn := unwrapCallFunction(callNode.ChildByFieldName("function", lang), lang)
	if fn == nil {
		return callNode
	}
	switch fn.Type(lang) {
	case nodeIdentifier:
		return fn
	case nodeFieldExpression:
		if field := fn.ChildByFieldName("field", lang); field != nil {
			return field
		}
	case nodeScopedIdentifier:
		if nm := fn.ChildByFieldName(nodeName, lang); nm != nil {
			return nm
		}
	}
	return fn
}

func callTargetOffset(callNode *gotreesitter.Node, lang *gotreesitter.Language) uint32 {
	return callTargetNode(callNode, lang).StartByte()
}

func callReceiverOffset(callNode *gotreesitter.Node, lang *gotreesitter.Language) uint32 {
	fn := unwrapCallFunction(callNode.ChildByFieldName("function", lang), lang)
	if fn == nil {
		return callNode.StartByte()
	}
	recv := fn.ChildByFieldName("value", lang)
	if recv == nil {
		return fn.StartByte()
	}
	site := receiverSiteNode(recv, lang)
	if site == nil {
		return recv.StartByte()
	}
	return site.StartByte()
}

func receiverSiteNode(n *gotreesitter.Node, lang *gotreesitter.Language) *gotreesitter.Node {
	for n != nil {
		switch n.Type(lang) {
		case "parenthesized_expression":
			if n.NamedChildCount() == 1 {
				n = n.NamedChild(0)
				continue
			}
		case "reference_expression":
			if val := n.ChildByFieldName("value", lang); val != nil {
				n = val
				continue
			}
		case "unary_expression":
			if n.NamedChildCount() > 0 {
				n = n.NamedChild(n.NamedChildCount() - 1)
				continue
			}
		case "try_expression", "await_expression":
			if n.NamedChildCount() > 0 {
				n = n.NamedChild(0)
				continue
			}
		case nodeFieldExpression:
			if field := n.ChildByFieldName("field", lang); field != nil {
				return field
			}
		case nodeCallExpression:
			return callTargetNode(n, lang)
		}
		return n
	}
	return nil
}

func fieldBoundsForOracle(idx *resIndex, fc *fileResolveCtx, modPath, owner string) map[string][]conformance.Reference {
	ownerItem, ownerFound := fc.itemsByScope[modPath][owner]
	if !ownerFound {
		ownerItem, ownerFound = idx.symbolsByFile[typeKey{file: fc.file, name: owner}]
	}
	if !ownerFound {
		return nil
	}
	it := fc.df.items[ownerItem.itemIdx]
	return collectBounds(fc, it.modPath, it.typeParams, it.whereNode, idx)
}

func collectHoldsSites(idx *resIndex, fc *fileResolveCtx, modPath string, tn *gotreesitter.Node, selfOwner string, bounds map[string][]conformance.Reference) []holdsSite {
	var out []holdsSite
	seen := map[typeKey]bool{}
	walkHoldsSites(idx, fc, modPath, tn, selfOwner, bounds, seen, &out)
	return out
}

func walkHoldsSites(idx *resIndex, fc *fileResolveCtx, modPath string, tn *gotreesitter.Node, selfOwner string, bounds map[string][]conformance.Reference, seen map[typeKey]bool, out *[]holdsSite) {
	if tn == nil {
		return
	}
	lang := fc.pf.lang
	switch tn.Type(lang) {
	case nodeRefType, nodePtrType, nodeParenType:
		inner := tn.ChildByFieldName(nodeType, lang)
		if inner == nil && tn.NamedChildCount() > 0 {
			inner = tn.NamedChild(tn.NamedChildCount() - 1)
		}
		walkHoldsSites(idx, fc, modPath, inner, selfOwner, bounds, seen, out)
	case nodeDynType, nodeAbsType:
		tr := tn.ChildByFieldName(nodeTrait, lang)
		if tr == nil && tn.NamedChildCount() > 0 {
			tr = tn.NamedChild(0)
		}
		walkHoldsSites(idx, fc, modPath, tr, selfOwner, bounds, seen, out)
	case nodeBoundedType:
		for i := 0; i < tn.NamedChildCount(); i++ {
			c := tn.NamedChild(i)
			if c.Type(lang) == nodeLifetime {
				continue
			}
			walkHoldsSites(idx, fc, modPath, c, selfOwner, bounds, seen, out)
		}
	case nodeFuncType, nodeUnitType:
		return
	case nodeArrayType:
		walkHoldsSites(idx, fc, modPath, tn.ChildByFieldName("element", lang), selfOwner, bounds, seen, out)
	case nodeTupleType:
		for i := 0; i < tn.NamedChildCount(); i++ {
			walkHoldsSites(idx, fc, modPath, tn.NamedChild(i), selfOwner, bounds, seen, out)
		}
	case nodeGenericType:
		base := tn.ChildByFieldName(nodeType, lang)
		if fnLikeTrait(baseTypeIdent(base, lang, fc.pf.src)) {
			return
		}
		baseName, isStd := idx.isProvenStdGeneric(fc, modPath, base)
		if !isStd || (!transparentWrappers[baseName] && baseName != typeResultName) {
			offset := tn.StartByte()
			if base != nil {
				offset = typeLeafOffset(base, lang)
			}
			*out = append(*out, holdsSite{file: fc.file, src: fc.pf.src, offset: offset})
		}
		if args := tn.ChildByFieldName(nodeTypeArgs, lang); args != nil {
			for i := 0; i < args.NamedChildCount(); i++ {
				arg := args.NamedChild(i)
				if arg.Type(lang) == nodeLifetime || arg.Type(lang) == nodeTypeBinding {
					continue
				}
				walkHoldsSites(idx, fc, modPath, arg, selfOwner, bounds, seen, out)
			}
		}
	default:
		*out = append(*out, holdsSite{file: fc.file, src: fc.pf.src, offset: typeLeafOffset(tn, lang)})
		_, sym := idx.resolveNamedTypeNode(fc, modPath, tn, selfOwner, bounds)
		if aliasNode, targetFC, aliasMod := idx.typeAliasTarget(sym, seen); aliasNode != nil {
			walkHoldsSites(idx, targetFC, aliasMod, aliasNode, "", nil, seen, out)
		}
	}
}

func typeLeafOffset(tn *gotreesitter.Node, lang *gotreesitter.Language) uint32 {
	for tn != nil {
		switch tn.Type(lang) {
		case nodeScopedTypeIdentifier, nodeScopedIdentifier:
			if nm := tn.ChildByFieldName(nodeName, lang); nm != nil {
				return nm.StartByte()
			}
			return tn.StartByte()
		case nodeGenericType:
			tn = tn.ChildByFieldName(nodeType, lang)
		default:
			return tn.StartByte()
		}
	}
	return 0
}

func oracleFiles(t testing.TB, root string) []conformance.ObservedFile {
	t.Helper()
	var files []conformance.ObservedFile
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "target", "node_modules", ".claude":
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		slashRel := filepath.ToSlash(rel)
		if strings.HasSuffix(slashRel, ".rs") || filepath.Base(slashRel) == "Cargo.toml" {
			info, err := d.Info()
			if err != nil {
				return err
			}
			files = append(files, conformance.ObservedFile{Path: slashRel, Size: info.Size()})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files
}

// BenchmarkRustRepository measures imports, syntax, and resolution phases on a
// Rust repository specified by ARCLINT_RUST_ORACLE_ROOT.
func BenchmarkRustRepository(b *testing.B) {
	rawRoot := os.Getenv("ARCLINT_RUST_ORACLE_ROOT")
	if rawRoot == "" {
		b.Skip("set ARCLINT_RUST_ORACLE_ROOT")
	}
	root := resolveOracleRoot(b, rawRoot)
	files := oracleFiles(b, root)
	for _, tc := range []struct {
		name  string
		facts []rule.Fact
	}{
		{name: "imports", facts: nil},
		{name: "syntax", facts: []rule.Fact{rule.FactDeclarations, rule.FactCalls}},
		{name: "resolution", facts: []rule.Fact{rule.FactResolvedCalls, rule.FactFieldTypes}},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := NewProducer().Facts(root, files, tc.facts); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
