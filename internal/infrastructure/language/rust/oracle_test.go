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

type oracleDecl struct {
	File      string
	Owner     string
	Name      string
	Kind      string
	Line      int
	Character int
	EndLine   int
}

type oracleExport struct {
	Root         string
	References   int
	Declarations []oracleDecl
	Queries      []oracleQuery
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
	var decls []oracleDecl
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
				add(file.Path, src, callReceiverOffset(cm.node, lang, src), oracleMethodTypeDefinition, "receiver", c.Receiver)
			}
		}
		for i, d := range f.Declarations {
			dm := df.declMetas[i]
			decls = append(decls, buildOracleDecl(file.Path, src, lang, d, dm))
			selfSym, bounds := declBoundsForOracle(idx, fc, d, dm)
			if !d.Type.IsZero() {
				site, kind, method := declTypeQuerySite(idx, fc, src, d, dm, selfSym, bounds)
				add(site.file, site.src, site.offset, method, kind, d.Type)
			}
			if len(d.Holds) == 0 {
				continue
			}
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
			sites := collectHoldsSites(idx, fc, dm.modPath, dm.typeNode, dm.cratePrefixed, selfSym, bounds)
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
		Root:         root,
		References:   references,
		Declarations: decls,
		Queries:      queries,
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(output, append(data, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
}

func buildOracleDecl(filePath string, src []byte, lang *gotreesitter.Language, d conformance.Declaration, dm declNodeMeta) oracleDecl {
	line := d.StartLine - 1
	char := 0
	endLine := d.EndLine - 1
	if dm.node != nil {
		off := dm.node.StartByte()
		if nm := dm.node.ChildByFieldName(nodeName, lang); nm != nil {
			off = nm.StartByte()
		}
		line, char = offsetToLineChar(src, off)
		endLine = int(dm.node.EndPoint().Row)
	}
	if line < 0 {
		line = 0
	}
	if endLine < line {
		endLine = line
	}
	return oracleDecl{
		File:      filePath,
		Owner:     d.Owner,
		Name:      d.Name,
		Kind:      d.Kind,
		Line:      line,
		Character: char,
		EndLine:   endLine,
	}
}

func declTypeQuerySite(idx *resIndex, fc *fileResolveCtx, src []byte, d conformance.Declaration, dm declNodeMeta, selfSym *resolvedSymbol, bounds map[string][]boundTarget) (holdsSite, string, string) {
	var site holdsSite
	method := oracleMethodDefinition
	switch d.Kind {
	case declKindField:
		if dm.typeNode != nil {
			if dm.cratePrefixed {
				idx.resolveCratePrefixedType(fc, dm.modPath, dm.typeNode, selfSym, bounds, nil, false, map[typeKey]bool{}, &site)
			} else {
				idx.resolveOwnType(fc, dm.modPath, dm.typeNode, selfSym, bounds, nil, false, map[typeKey]bool{}, &site)
			}
			if site.src == nil {
				site = holdsSite{file: fc.file, src: src, offset: typeLeafOffset(dm.typeNode, fc.pf.lang)}
			}
			if isSelfSite(site) {
				method = oracleMethodTypeDefinition
			}
			return site, "field_type", method
		}
	case declKindFunc, declKindMethod:
		if dm.returnNode != nil {
			idx.resolveOwnType(fc, dm.modPath, dm.returnNode, selfSym, bounds, nil, true, map[typeKey]bool{}, &site)
			if site.src == nil {
				site = holdsSite{file: fc.file, src: src, offset: typeLeafOffset(dm.returnNode, fc.pf.lang)}
			}
			if isSelfSite(site) {
				method = oracleMethodTypeDefinition
			}
			return site, "return_type", method
		}
	}
	off := uint32(0)
	if dm.node != nil {
		off = dm.node.StartByte()
	}
	return holdsSite{file: fc.file, src: src, offset: off}, "type", method
}

func isSelfSite(site holdsSite) bool {
	if site.src == nil || int(site.offset) >= len(site.src) {
		return false
	}
	rest := site.src[site.offset:]
	if len(rest) < len(kwSelfType) || string(rest[:len(kwSelfType)]) != kwSelfType {
		return false
	}
	if len(rest) == len(kwSelfType) {
		return true
	}
	b := rest[len(kwSelfType)]
	return !((b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_')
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
			if !d.Type.IsZero() {
				total++
			}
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
	fn := unwrapCallFunction(callNode.ChildByFieldName(fieldFunction, lang), lang)
	if fn == nil {
		return callNode
	}
	switch fn.Type(lang) {
	case nodeIdentifier:
		return fn
	case nodeFieldExpression:
		if field := fn.ChildByFieldName(fieldField, lang); field != nil {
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

func callReceiverOffset(callNode *gotreesitter.Node, lang *gotreesitter.Language, src []byte) uint32 {
	fn := unwrapCallFunction(callNode.ChildByFieldName(fieldFunction, lang), lang)
	if fn == nil {
		return callNode.StartByte()
	}
	recv := fn.ChildByFieldName(fieldValue, lang)
	if recv == nil {
		return fn.StartByte()
	}
	site := receiverSiteNode(recv, lang, src)
	if site == nil {
		return recv.StartByte()
	}
	return site.StartByte()
}

func receiverSiteNode(n *gotreesitter.Node, lang *gotreesitter.Language, src []byte) *gotreesitter.Node {
	for n != nil {
		switch n.Type(lang) {
		case nodeParenExpr:
			if n.NamedChildCount() == 1 {
				n = n.NamedChild(0)
				continue
			}
		case nodeRefExpr:
			if val := n.ChildByFieldName(fieldValue, lang); val != nil {
				n = val
				continue
			}
		case nodeUnaryExpr:
			if n.ChildCount() > 0 && n.Child(0).Text(src) == "*" && n.NamedChildCount() > 0 {
				n = n.NamedChild(n.NamedChildCount() - 1)
				continue
			}
		case nodeTryExpr, nodeAwaitExpr, nodeIndexExpr:
			if n.NamedChildCount() > 0 {
				n = n.NamedChild(0)
				continue
			}
		case nodeFieldExpression:
			if field := n.ChildByFieldName(fieldField, lang); field != nil {
				return field
			}
		case nodeCallExpression:
			return callTargetNode(n, lang)
		}
		return n
	}
	return nil
}

func declBoundsForOracle(idx *resIndex, fc *fileResolveCtx, d conformance.Declaration, dm declNodeMeta) (*resolvedSymbol, map[string][]boundTarget) {
	switch d.Kind {
	case declKindField:
		if d.Owner == "" {
			return nil, nil
		}
		ownerItem, ownerFound := fc.typeItemsByScope[dm.modPath][d.Owner]
		if !ownerFound {
			return nil, nil
		}
		it := fc.df.items[ownerItem.itemIdx]
		sCopy := ownerItem
		return &sCopy, collectBounds(fc, it.modPath, it.typeParams, it.whereNode, idx)
	case declKindFunc, declKindMethod:
		return idx.callableSelfSymbol(fc, dm), idx.callableBounds(fc, dm)
	default:
		return nil, nil
	}
}

func collectHoldsSites(idx *resIndex, fc *fileResolveCtx, modPath string, tn *gotreesitter.Node, cratePrefixed bool, selfSym *resolvedSymbol, bounds map[string][]boundTarget) []holdsSite {
	var out []holdsSite
	idx.collectHoldsMaybeCrate(fc, modPath, tn, cratePrefixed, selfSym, bounds, &out)
	return out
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
