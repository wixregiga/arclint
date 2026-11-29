package rust

import (
	"fmt"
	"strings"
	"sync"

	"github.com/odvcencio/gotreesitter"
	"github.com/odvcencio/gotreesitter/grammars"
)

type rawImportKind int

const (
	rawUse rawImportKind = iota
	rawExternCrate
	rawMod
	rawQualified
)

const (
	kwCrate = "crate"
	kwSelf  = "self"
	kwSuper = "super"
	kwTest  = "test"

	nodeInnerAttributeItem   = "inner_attribute_item"
	nodeScopedIdentifier     = "scoped_identifier"
	nodeScopedTypeIdentifier = "scoped_type_identifier"
	nodeTokenTree            = "token_tree"
	nodeIdentifier           = "identifier"
	nodeTypeIdentifier       = "type_identifier"
	nodeAttribute            = "attribute"
	nodeBlock                = "block"
	nodeClosureExpr          = "closure_expression"
	nodeMutPattern           = "mut_pattern"
	nodeTupleStructPattern   = "tuple_struct_pattern"
	nodeStructPattern        = "struct_pattern"
	nodeUseDecl              = "use_declaration"
)

type rawImport struct {
	kind              rawImportKind
	path              string
	segments          []string
	line              int
	exported          bool
	blockLocal        bool
	alias             string
	wildcard          bool
	attrPath          string
	leadingColonColon bool
	inlineModPrefix   []string
}

type parsedFile struct {
	mods       []rawImport
	uses       []rawImport
	externs    []rawImport
	qualified  []rawImport
	parseError string
	testOnly   bool
	src        []byte
	lang       *gotreesitter.Language
	root       *gotreesitter.Node
}

// parsers caches one tree-sitter Rust parser per worker goroutine.
// Parsers are not goroutine-safe, so fanout workers each own one.
type parsers struct {
	rust *gotreesitter.Parser
}

func newParsers() *parsers { return &parsers{} }

func (ps *parsers) forRust() (*gotreesitter.Parser, error) {
	if ps.rust != nil {
		return ps.rust, nil
	}
	lang, err := rustLanguage()
	if err != nil {
		return nil, err
	}
	ps.rust = gotreesitter.NewParser(lang)
	return ps.rust, nil
}

var (
	rustLangOnce sync.Once
	rustLang     *gotreesitter.Language
	rustLangErr  error
)

func rustLanguage() (*gotreesitter.Language, error) {
	rustLangOnce.Do(func() {
		entry := grammars.DetectLanguageByName("rust")
		if entry == nil {
			rustLangErr = fmt.Errorf("grammar \"rust\" is not embedded in this build")
			return
		}
		rustLang = entry.Language()
		if rustLang == nil {
			rustLangErr = fmt.Errorf("grammar \"rust\" failed to load")
		}
	})
	return rustLang, rustLangErr
}

// extractFile parses one Rust source file strictly and extracts raw
// module, use, extern-crate, and inline qualified-path occurrences,
// omitting #[cfg(test)] items and inner #![cfg(test)] scopes.
func extractFile(ps *parsers, src []byte, keepAST bool) parsedFile {
	parser, err := ps.forRust()
	if err != nil {
		return parsedFile{parseError: err.Error()}
	}
	tree, err := parser.ParseStrict(src)
	if err != nil {
		return parsedFile{parseError: fmt.Sprintf("parse: %v", err)}
	}
	lang := parser.Language()
	root := tree.RootNode()
	if root.HasError() {
		return parsedFile{parseError: syntaxErrorMessage(root)}
	}
	ex := &extractor{lang: lang, src: src}
	if hasInnerCfgTest(root, lang, src) {
		out := parsedFile{testOnly: true}
		if keepAST {
			out.src, out.lang, out.root = src, lang, root
		}
		return out
	}
	ex.walkContainer(root, newLexicalScope(nil), nil, false)
	if keepAST {
		ex.out.src, ex.out.lang, ex.out.root = src, lang, root
	}
	return ex.out
}

func syntaxErrorMessage(root *gotreesitter.Node) string {
	var find func(n *gotreesitter.Node) *gotreesitter.Node
	find = func(n *gotreesitter.Node) *gotreesitter.Node {
		if n.IsError() || n.IsMissing() {
			return n
		}
		for i := 0; i < n.ChildCount(); i++ {
			if bad := find(n.Child(i)); bad != nil {
				return bad
			}
		}
		return nil
	}
	if bad := find(root); bad != nil {
		return fmt.Sprintf("syntax error at line %d", int(bad.StartPoint().Row)+1)
	}
	return "syntax error"
}

type lexicalScope struct {
	parent *lexicalScope
	names  map[string]bool
}

func newLexicalScope(parent *lexicalScope) *lexicalScope {
	return &lexicalScope{parent: parent, names: map[string]bool{}}
}

func (s *lexicalScope) add(name string) {
	if name == "" || name == "_" || name == kwCrate || name == kwSuper || name == kwSelf || name == "Self" {
		return
	}
	s.names[name] = true
}

func (s *lexicalScope) has(name string) bool {
	for cur := s; cur != nil; cur = cur.parent {
		if cur.names[name] {
			return true
		}
	}
	return false
}

type extractor struct {
	lang *gotreesitter.Language
	src  []byte
	out  parsedFile
}

// walkContainer visits a source_file, declaration_list, or block.
// Outer attribute_item siblings attach to the following item so
// #[cfg(test)] excludes the whole item and #[path = "..."] annotates mod.
func (e *extractor) walkContainer(container *gotreesitter.Node, scope *lexicalScope, inlineMod []string, inBlock bool) {
	items := e.collectAnnotatedItems(container)
	// Seed item-level declarations first because Rust items are visible
	// throughout their enclosing module or block regardless of order.
	for _, it := range items {
		if it.cfgTest {
			continue
		}
		e.seedItemScope(it.node, scope)
	}
	for _, it := range items {
		if it.cfgTest {
			continue
		}
		for _, attr := range it.attrs {
			e.extractAttrNode(attr, scope, inlineMod)
		}
		e.visitNode(it.node, scope, inlineMod, it.modPathAttr, inBlock)
	}
}

type annotatedItem struct {
	node        *gotreesitter.Node
	attrs       []*gotreesitter.Node
	cfgTest     bool
	modPathAttr string
}

func (e *extractor) collectAnnotatedItems(container *gotreesitter.Node) []annotatedItem {
	var items []annotatedItem
	var pending []*gotreesitter.Node
	for i := 0; i < container.NamedChildCount(); i++ {
		child := container.NamedChild(i)
		kind := child.Type(e.lang)
		if kind == "line_comment" || kind == "block_comment" {
			continue
		}
		if kind == "attribute_item" {
			pending = append(pending, child)
			continue
		}
		if kind == nodeInnerAttributeItem {
			items = append(items, annotatedItem{node: child})
			pending = nil
			continue
		}
		item := annotatedItem{node: child, attrs: pending}
		for _, attr := range pending {
			if e.isCfgTestAttribute(attr) {
				item.cfgTest = true
			}
			if p := e.modPathAttribute(attr); p != "" {
				item.modPathAttr = p
			}
		}
		if kind == nodeFunctionItem && hasTestAttr(pending, e.lang, e.src) {
			item.cfgTest = true
		}
		pending = nil
		items = append(items, item)
	}
	return items
}

func (e *extractor) seedItemScope(n *gotreesitter.Node, scope *lexicalScope) {
	switch n.Type(e.lang) {
	case "mod_item", "struct_item", "enum_item", "trait_item",
		"type_item", "union_item", "function_item", "const_item", "static_item":
		if nm := n.ChildByFieldName("name", e.lang); nm != nil {
			scope.add(nm.Text(e.src))
		}
	case nodeUseDecl:
		for _, leaf := range e.extractUseDecl(n, nil, false) {
			if leaf.wildcard {
				continue
			}
			if leaf.alias != "" {
				scope.add(leaf.alias)
				continue
			}
			if len(leaf.segments) > 1 {
				scope.add(leaf.segments[len(leaf.segments)-1])
			} else if len(leaf.segments) == 1 && leaf.segments[0] != "" {
				// `use other::foo;` always binds `foo` as a local item,
				// whereas `use foo::bar;` binds `bar`, leaving `foo` unshadowed.
				if leaf.leadingColonColon {
					scope.add(leaf.segments[0])
				}
			}
		}
	}
}

func (e *extractor) visitNode(n *gotreesitter.Node, scope *lexicalScope, inlineMod []string, modPathAttr string, inBlock bool) {
	if n == nil {
		return
	}
	switch n.Type(e.lang) {
	case nodeInnerAttributeItem:
		e.extractAttrNode(n, scope, inlineMod)
		return
	case "attribute_item":
		e.extractAttrNode(n, scope, inlineMod)
		return
	case nodeUseDecl:
		e.out.uses = append(e.out.uses, e.extractUseDecl(n, inlineMod, inBlock)...)
		return
	case "extern_crate_declaration":
		e.extractExternCrate(n)
		return
	case "mod_item":
		e.visitModItem(n, inlineMod, modPathAttr, inBlock)
		return
	case nodeBlock:
		e.walkContainer(n, newLexicalScope(scope), inlineMod, true)
		return
	case "function_item":
		e.visitFunctionItem(n, scope, inlineMod, inBlock)
		return
	case "struct_item", "enum_item", "trait_item", "type_item", "union_item", "impl_item":
		childScope := newLexicalScope(scope)
		e.seedTypeParams(n.ChildByFieldName("type_parameters", e.lang), childScope)
		e.visitChildren(n, childScope, inlineMod, inBlock)
		return
	case "declaration_list":
		e.walkContainer(n, scope, inlineMod, inBlock)
		return
	case "let_declaration":
		// Evaluate initializer before introducing the binding.
		if val := n.ChildByFieldName("value", e.lang); val != nil {
			e.visitNode(val, scope, inlineMod, "", inBlock)
		}
		if typ := n.ChildByFieldName("type", e.lang); typ != nil {
			e.visitNode(typ, scope, inlineMod, "", inBlock)
		}
		if alt := n.ChildByFieldName("alternative", e.lang); alt != nil {
			e.visitNode(alt, scope, inlineMod, "", inBlock)
		}
		e.seedPatternBindings(n.ChildByFieldName("pattern", e.lang), scope)
		return
	case "for_expression":
		if val := n.ChildByFieldName("value", e.lang); val != nil {
			e.visitNode(val, scope, inlineMod, "", inBlock)
		}
		bodyScope := newLexicalScope(scope)
		e.seedPatternBindings(n.ChildByFieldName("pattern", e.lang), bodyScope)
		e.visitNode(n.ChildByFieldName("body", e.lang), bodyScope, inlineMod, "", inBlock)
		return
	case nodeClosureExpr:
		bodyScope := newLexicalScope(scope)
		e.seedParamsBindings(n.ChildByFieldName("parameters", e.lang), bodyScope)
		e.visitNode(n.ChildByFieldName("return_type", e.lang), bodyScope, inlineMod, "", inBlock)
		e.visitNode(n.ChildByFieldName("body", e.lang), bodyScope, inlineMod, "", inBlock)
		return
	case "match_arm":
		armScope := newLexicalScope(scope)
		if pat := n.ChildByFieldName("pattern", e.lang); pat != nil {
			e.visitNode(pat, scope, inlineMod, "", inBlock)
			e.seedPatternBindings(pat, armScope)
		}
		if val := n.ChildByFieldName("value", e.lang); val != nil {
			e.visitNode(val, armScope, inlineMod, "", inBlock)
		}
		return
	case nodeScopedIdentifier, nodeScopedTypeIdentifier:
		e.extractScopedPath(n, scope, inlineMod)
		return
	case "macro_invocation":
		if mac := n.ChildByFieldName("macro", e.lang); mac != nil {
			e.visitNode(mac, scope, inlineMod, "", inBlock)
		}
		if tt := n.ChildByFieldName("arguments", e.lang); tt != nil {
			e.scanTokenTree(tt, scope, inlineMod)
		} else {
			for i := 0; i < n.NamedChildCount(); i++ {
				c := n.NamedChild(i)
				if c.Type(e.lang) == nodeTokenTree {
					e.scanTokenTree(c, scope, inlineMod)
				}
			}
		}
		return
	}
	e.visitChildren(n, scope, inlineMod, inBlock)
}

func (e *extractor) visitChildren(n *gotreesitter.Node, scope *lexicalScope, inlineMod []string, inBlock bool) {
	for i := 0; i < n.NamedChildCount(); i++ {
		e.visitNode(n.NamedChild(i), scope, inlineMod, "", inBlock)
	}
}

func (e *extractor) visitModItem(n *gotreesitter.Node, inlineMod []string, modPathAttr string, inBlock bool) {
	nm := n.ChildByFieldName("name", e.lang)
	if nm == nil {
		return
	}
	modName := nm.Text(e.src)
	body := n.ChildByFieldName("body", e.lang)
	if body == nil {
		e.out.mods = append(e.out.mods, rawImport{
			kind:            rawMod,
			path:            modName,
			segments:        []string{modName},
			line:            int(n.StartPoint().Row) + 1,
			attrPath:        modPathAttr,
			inlineModPrefix: append([]string(nil), inlineMod...),
		})
		return
	}
	if hasInnerCfgTest(body, e.lang, e.src) {
		return
	}
	nextInline := append(append([]string(nil), inlineMod...), modName)
	// Inline modules establish an isolated module scope in Rust.
	e.walkContainer(body, newLexicalScope(nil), nextInline, inBlock)
}

func (e *extractor) visitFunctionItem(n *gotreesitter.Node, scope *lexicalScope, inlineMod []string, inBlock bool) {
	fnScope := newLexicalScope(scope)
	e.seedTypeParams(n.ChildByFieldName("type_parameters", e.lang), fnScope)
	params := n.ChildByFieldName("parameters", e.lang)
	e.seedParamsBindings(params, fnScope)
	for i := 0; i < n.NamedChildCount(); i++ {
		c := n.NamedChild(i)
		switch c.Type(e.lang) {
		case nodeIdentifier, "visibility_modifier", "function_modifiers":
			continue
		default:
			e.visitNode(c, fnScope, inlineMod, "", inBlock)
		}
	}
}

func (e *extractor) seedTypeParams(n *gotreesitter.Node, scope *lexicalScope) {
	if n == nil {
		return
	}
	for i := 0; i < n.NamedChildCount(); i++ {
		c := n.NamedChild(i)
		switch c.Type(e.lang) {
		case nodeTypeIdentifier:
			scope.add(c.Text(e.src))
		case "type_parameter", "const_parameter":
			if nm := c.ChildByFieldName("name", e.lang); nm != nil {
				scope.add(nm.Text(e.src))
			} else if c.NamedChildCount() > 0 && c.NamedChild(0).Type(e.lang) == nodeTypeIdentifier {
				scope.add(c.NamedChild(0).Text(e.src))
			}
		}
	}
}

func (e *extractor) seedParamsBindings(params *gotreesitter.Node, scope *lexicalScope) {
	if params == nil {
		return
	}
	for i := 0; i < params.NamedChildCount(); i++ {
		p := params.NamedChild(i)
		if pat := p.ChildByFieldName("pattern", e.lang); pat != nil {
			e.seedPatternBindings(pat, scope)
			continue
		}
		if p.Type(e.lang) == "parameter" && p.NamedChildCount() > 0 {
			e.seedPatternBindings(p.NamedChild(0), scope)
		}
	}
}

func (e *extractor) seedPatternBindings(n *gotreesitter.Node, scope *lexicalScope) {
	if n == nil {
		return
	}
	switch n.Type(e.lang) {
	case nodeIdentifier:
		scope.add(n.Text(e.src))
	case nodeMutPattern, "ref_pattern", "reference_pattern", "tuple_pattern",
		"slice_pattern", "or_pattern", "captured_pattern", nodeTupleStructPattern, nodeStructPattern:
		for i := 0; i < n.NamedChildCount(); i++ {
			c := n.NamedChild(i)
			if n.Type(e.lang) == nodeStructPattern && c == n.ChildByFieldName("type", e.lang) {
				continue
			}
			if n.Type(e.lang) == nodeTupleStructPattern && c == n.ChildByFieldName("type", e.lang) {
				continue
			}
			e.seedPatternBindings(c, scope)
		}
	case "field_pattern":
		if alias := n.ChildByFieldName("alias", e.lang); alias != nil {
			e.seedPatternBindings(alias, scope)
		} else if nm := n.ChildByFieldName("name", e.lang); nm != nil {
			scope.add(nm.Text(e.src))
		} else {
			for i := 0; i < n.NamedChildCount(); i++ {
				e.seedPatternBindings(n.NamedChild(i), scope)
			}
		}
	}
}

func (e *extractor) extractExternCrate(n *gotreesitter.Node) {
	nm := n.ChildByFieldName("name", e.lang)
	if nm == nil {
		return
	}
	name := nm.Text(e.src)
	alias := ""
	if al := n.ChildByFieldName("alias", e.lang); al != nil {
		alias = al.Text(e.src)
	}
	e.out.externs = append(e.out.externs, rawImport{
		kind:     rawExternCrate,
		path:     name,
		segments: []string{name},
		alias:    alias,
		line:     int(n.StartPoint().Row) + 1,
	})
}

func (e *extractor) extractUseDecl(n *gotreesitter.Node, inlineMod []string, blockLocal bool) []rawImport {
	exported := false
	for i := 0; i < n.NamedChildCount(); i++ {
		if n.NamedChild(i).Type(e.lang) == "visibility_modifier" {
			exported = true
			break
		}
	}
	arg := n.ChildByFieldName("argument", e.lang)
	if arg == nil {
		return nil
	}
	var out []rawImport
	e.flattenUseTree(arg, nil, false, exported, int(n.StartPoint().Row)+1, &out)
	for i := range out {
		out[i].blockLocal = blockLocal
		if len(inlineMod) > 0 {
			out[i].inlineModPrefix = append([]string(nil), inlineMod...)
		}
	}
	return out
}

func (e *extractor) flattenUseTree(n *gotreesitter.Node, prefix []string, leading bool, exported bool, fallbackLine int, out *[]rawImport) {
	if n == nil {
		return
	}
	line := int(n.StartPoint().Row) + 1
	if line <= 0 {
		line = fallbackLine
	}
	switch n.Type(e.lang) {
	case nodeIdentifier, kwCrate, kwSuper, kwSelf:
		seg := n.Text(e.src)
		var segs []string
		if seg == kwSelf && len(prefix) > 0 {
			segs = append([]string(nil), prefix...)
		} else {
			segs = append(append([]string(nil), prefix...), seg)
		}
		*out = append(*out, rawImport{
			kind:              rawUse,
			path:              strings.Join(segs, "::"),
			segments:          segs,
			line:              line,
			exported:          exported,
			leadingColonColon: leading,
		})
	case nodeScopedIdentifier:
		segs, subLeading, _ := e.flattenScopedNode(n)
		all := append(append([]string(nil), prefix...), segs...)
		*out = append(*out, rawImport{
			kind:              rawUse,
			path:              strings.Join(all, "::"),
			segments:          all,
			line:              line,
			exported:          exported,
			leadingColonColon: leading || (len(prefix) == 0 && subLeading),
		})
	case "use_as_clause":
		pathNode := n.ChildByFieldName("path", e.lang)
		aliasNode := n.ChildByFieldName("alias", e.lang)
		var sub []rawImport
		e.flattenUseTree(pathNode, prefix, leading, exported, line, &sub)
		alias := ""
		if aliasNode != nil {
			alias = aliasNode.Text(e.src)
		}
		for i := range sub {
			sub[i].alias = alias
		}
		*out = append(*out, sub...)
	case "use_wildcard":
		var base *gotreesitter.Node
		if n.NamedChildCount() > 0 {
			base = n.NamedChild(0)
		}
		if base == nil {
			if len(prefix) > 0 {
				*out = append(*out, rawImport{
					kind:              rawUse,
					path:              strings.Join(prefix, "::"),
					segments:          append([]string(nil), prefix...),
					line:              line,
					exported:          exported,
					wildcard:          true,
					leadingColonColon: leading,
				})
			}
			return
		}
		var sub []rawImport
		e.flattenUseTree(base, prefix, leading, exported, line, &sub)
		for i := range sub {
			sub[i].wildcard = true
		}
		*out = append(*out, sub...)
	case "scoped_use_list":
		pathNode := n.ChildByFieldName("path", e.lang)
		listNode := n.ChildByFieldName("list", e.lang)
		nextPrefix := append([]string(nil), prefix...)
		nextLeading := leading
		if pathNode != nil {
			segs, subLeading, _ := e.flattenScopedNode(pathNode)
			nextPrefix = append(nextPrefix, segs...)
			if len(prefix) == 0 && subLeading {
				nextLeading = true
			}
		} else if len(prefix) == 0 {
			nextLeading = true
		}
		e.flattenUseTree(listNode, nextPrefix, nextLeading, exported, line, out)
	case "use_list":
		for i := 0; i < n.NamedChildCount(); i++ {
			e.flattenUseTree(n.NamedChild(i), prefix, leading, exported, line, out)
		}
	}
}

func (e *extractor) extractScopedPath(n *gotreesitter.Node, scope *lexicalScope, inlineMod []string) {
	segs, leading, extras := e.flattenScopedNode(n)
	for _, extra := range extras {
		e.visitNode(extra, scope, inlineMod, "", false)
	}
	if len(segs) >= 2 || (leading && len(segs) >= 1) {
		e.recordQualifiedCandidate(segs, leading, int(n.StartPoint().Row)+1, scope, inlineMod)
	}
}

// flattenScopedNode collects the identifier chain of a scoped_identifier,
// scoped_type_identifier, or generic_type path prefix, returning any nested
// type_arguments or bracketed types so callers still visit them.
func (e *extractor) flattenScopedNode(n *gotreesitter.Node) (segs []string, leading bool, extras []*gotreesitter.Node) {
	if n == nil {
		return nil, false, nil
	}
	switch n.Type(e.lang) {
	case nodeIdentifier, nodeTypeIdentifier, kwCrate, kwSuper, kwSelf:
		return []string{n.Text(e.src)}, false, nil
	case "generic_type":
		base := n.ChildByFieldName("type", e.lang)
		if args := n.ChildByFieldName("type_arguments", e.lang); args != nil {
			extras = append(extras, args)
		}
		if base == nil {
			return nil, false, extras
		}
		bSegs, bLeading, bExtras := e.flattenScopedNode(base)
		return bSegs, bLeading, append(bExtras, extras...)
	case nodeScopedIdentifier, nodeScopedTypeIdentifier:
		pathNode := n.ChildByFieldName("path", e.lang)
		nameNode := n.ChildByFieldName("name", e.lang)
		if pathNode == nil {
			leading = true
		} else {
			switch pathNode.Type(e.lang) {
			case "bracketed_type":
				extras = append(extras, pathNode)
			default:
				pSegs, pLeading, pExtras := e.flattenScopedNode(pathNode)
				segs = append(segs, pSegs...)
				leading = pLeading
				extras = append(extras, pExtras...)
			}
		}
		if nameNode != nil {
			segs = append(segs, nameNode.Text(e.src))
		}
		return segs, leading, extras
	default:
		return nil, false, []*gotreesitter.Node{n}
	}
}

func (e *extractor) recordQualifiedCandidate(segs []string, leading bool, line int, scope *lexicalScope, inlineMod []string) {
	if len(segs) == 0 {
		return
	}
	root := segs[0]
	if !leading && root != kwCrate && root != kwSuper && root != kwSelf && scope.has(root) {
		return
	}
	e.out.qualified = append(e.out.qualified, rawImport{
		kind:              rawQualified,
		path:              strings.Join(segs, "::"),
		segments:          segs,
		inlineModPrefix:   append([]string(nil), inlineMod...),
		line:              line,
		leadingColonColon: leading,
	})
}

func (e *extractor) extractAttrNode(attrItem *gotreesitter.Node, scope *lexicalScope, inlineMod []string) {
	for i := 0; i < attrItem.NamedChildCount(); i++ {
		attr := attrItem.NamedChild(i)
		if attr.Type(e.lang) != nodeAttribute {
			continue
		}
		if attr.NamedChildCount() == 0 {
			continue
		}
		head := attr.NamedChild(0)
		headName := head.Text(e.src)
		if head.Type(e.lang) == nodeScopedIdentifier || head.Type(e.lang) == nodeScopedTypeIdentifier {
			e.extractScopedPath(head, scope, inlineMod)
		}
		// Skip non-dependency compiler directives such as cfg/allow/doc.
		switch headName {
		case "cfg", "allow", "warn", "deny", "forbid", "expect", "doc":
			continue
		}
		if args := attr.ChildByFieldName("arguments", e.lang); args != nil {
			e.scanTokenTree(args, scope, inlineMod)
		}
	}
}

// scanTokenTree extracts :: paths inside attribute or macro token trees
// (e.g. #[derive(serde::Serialize)] or serde_json::json!(crate::foo::Bar)).
func (e *extractor) scanTokenTree(tt *gotreesitter.Node, scope *lexicalScope, inlineMod []string) {
	if tt == nil {
		return
	}
	count := tt.ChildCount()
	i := 0
	for i < count {
		c := tt.Child(i)
		ct := c.Type(e.lang)
		if ct == nodeTokenTree {
			e.scanTokenTree(c, scope, inlineMod)
			i++
			continue
		}
		if ct == nodeScopedIdentifier || ct == nodeScopedTypeIdentifier {
			e.extractScopedPath(c, scope, inlineMod)
			i++
			continue
		}
		leading := ct == "::"
		if !leading && !isPathToken(ct) {
			i++
			continue
		}
		startLine := int(c.StartPoint().Row) + 1
		var segs []string
		j := i
		if leading {
			j++
		}
		for j < count {
			tok := tt.Child(j)
			if !isPathToken(tok.Type(e.lang)) {
				break
			}
			segs = append(segs, tok.Text(e.src))
			j++
			if j < count && tt.Child(j).Type(e.lang) == "::" {
				j++
				continue
			}
			break
		}
		if len(segs) >= 2 || (leading && len(segs) >= 1) {
			e.recordQualifiedCandidate(segs, leading, startLine, scope, inlineMod)
		}
		if j > i {
			i = j
		} else {
			i++
		}
	}
}

func isPathToken(nodeType string) bool {
	switch nodeType {
	case nodeIdentifier, nodeTypeIdentifier, kwCrate, kwSuper, kwSelf:
		return true
	}
	return false
}

func hasInnerCfgTest(container *gotreesitter.Node, lang *gotreesitter.Language, src []byte) bool {
	for i := 0; i < container.NamedChildCount(); i++ {
		child := container.NamedChild(i)
		if child.Type(lang) == nodeInnerAttributeItem && isCfgTestItem(child, lang, src) {
			return true
		}
	}
	return false
}

func (e *extractor) isCfgTestAttribute(attrItem *gotreesitter.Node) bool {
	return isCfgTestItem(attrItem, e.lang, e.src)
}

func isCfgTestItem(attrItem *gotreesitter.Node, lang *gotreesitter.Language, src []byte) bool {
	for i := 0; i < attrItem.NamedChildCount(); i++ {
		attr := attrItem.NamedChild(i)
		if attr.Type(lang) != nodeAttribute || attr.NamedChildCount() == 0 {
			continue
		}
		head := attr.NamedChild(0)
		if head.Type(lang) != nodeIdentifier || head.Text(src) != "cfg" {
			continue
		}
		args := attr.ChildByFieldName("arguments", lang)
		if args == nil {
			return false
		}
		if evalCfgTokenTreeIsTest(args, lang, src) {
			return true
		}
	}
	return false
}

// evalCfgTokenTreeIsTest evaluates a #[cfg(...)] predicate for whether
// the item compiles exclusively under test configuration.
func evalCfgTokenTreeIsTest(tt *gotreesitter.Node, lang *gotreesitter.Language, src []byte) bool {
	// Collect top-level comma-separated clauses inside (...).
	type clause struct {
		nodes []*gotreesitter.Node
	}
	var clauses []clause
	var cur []*gotreesitter.Node
	for i := 0; i < tt.ChildCount(); i++ {
		c := tt.Child(i)
		t := c.Type(lang)
		if t == "(" || t == ")" {
			continue
		}
		if t == "," {
			if len(cur) > 0 {
				clauses = append(clauses, clause{nodes: cur})
				cur = nil
			}
			continue
		}
		cur = append(cur, c)
	}
	if len(cur) > 0 {
		clauses = append(clauses, clause{nodes: cur})
	}
	if len(clauses) != 1 {
		return false
	}
	return evalCfgClauseIsTest(clauses[0].nodes, lang, src)
}

func evalCfgClauseIsTest(nodes []*gotreesitter.Node, lang *gotreesitter.Language, src []byte) bool {
	if len(nodes) == 1 && nodes[0].Type(lang) == nodeIdentifier {
		return nodes[0].Text(src) == kwTest
	}
	if len(nodes) == 2 && nodes[0].Type(lang) == nodeIdentifier && nodes[1].Type(lang) == nodeTokenTree {
		op := nodes[0].Text(src)
		subClauses := splitTokenTreeClauses(nodes[1], lang)
		switch op {
		case "not":
			return false
		case "all":
			for _, sub := range subClauses {
				if evalCfgClauseIsTest(sub, lang, src) {
					return true
				}
			}
			return false
		case "any":
			if len(subClauses) == 0 {
				return false
			}
			for _, sub := range subClauses {
				if !evalCfgClauseIsTest(sub, lang, src) {
					return false
				}
			}
			return true
		}
	}
	return false
}

func splitTokenTreeClauses(tt *gotreesitter.Node, lang *gotreesitter.Language) [][]*gotreesitter.Node {
	var out [][]*gotreesitter.Node
	var cur []*gotreesitter.Node
	for i := 0; i < tt.ChildCount(); i++ {
		c := tt.Child(i)
		t := c.Type(lang)
		if t == "(" || t == ")" {
			continue
		}
		if t == "," {
			if len(cur) > 0 {
				out = append(out, cur)
				cur = nil
			}
			continue
		}
		cur = append(cur, c)
	}
	if len(cur) > 0 {
		out = append(out, cur)
	}
	return out
}

func (e *extractor) modPathAttribute(attrItem *gotreesitter.Node) string {
	for i := 0; i < attrItem.NamedChildCount(); i++ {
		attr := attrItem.NamedChild(i)
		if attr.Type(e.lang) != nodeAttribute || attr.NamedChildCount() < 2 {
			continue
		}
		if attr.NamedChild(0).Type(e.lang) == nodeIdentifier && attr.NamedChild(0).Text(e.src) == "path" {
			val := attr.NamedChild(1)
			if val.Type(e.lang) == "string_literal" {
				for j := 0; j < val.NamedChildCount(); j++ {
					sc := val.NamedChild(j)
					if sc.Type(e.lang) == "string_content" {
						return sc.Text(e.src)
					}
				}
			}
		}
	}
	return ""
}
