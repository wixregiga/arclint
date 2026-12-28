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
	kwCrate       = "crate"
	kwDollarCrate = "$crate"
	kwSelf        = "self"
	kwSuper       = "super"
	kwTest        = "test"
	kwCfg         = "cfg"
	kwCfgAttr     = "cfg_attr"
	kwPath        = "path"
	kwAsync       = "async"
	kwUse         = "use"
	kwExtern      = "extern"
	kwMod         = "mod"
	kwAs          = "as"
	kwUnion       = "union"
	kwFn          = "fn"
	kwLet         = "let"
	kwStatic      = "static"
	kwPub         = "pub"
	kwUnsafe      = "unsafe"
	kwDefault     = "default"
	kwImpl        = "impl"
	kwMacroRules  = "macro_rules!"
	kwIf          = "if"
	kwElse        = "else"
	kwWhile       = "while"
	kwFor         = "for"
	kwLoop        = "loop"
	kwMatch       = "match"
	kwDyn         = "dyn"
	tokAndAnd     = "&&"

	tokColonColon = "::"
	tokDollar     = "$"
	tokLT         = "<"
	tokGT         = ">"
	tokLShift     = "<<"
	tokRShift     = ">>"
	tokHash       = "#"
	tokBang       = "!"
	tokSemi       = ";"
	tokComma      = ","
	tokStar       = "*"

	nodeInnerAttributeItem   = "inner_attribute_item"
	nodeAttributeItem        = "attribute_item"
	nodeLineComment          = "line_comment"
	nodeBlockComment         = "block_comment"
	nodeScopedIdentifier     = "scoped_identifier"
	nodeScopedTypeIdentifier = "scoped_type_identifier"
	nodeTokenTree            = "token_tree"
	nodeTokenRepetition      = "token_repetition"
	nodeMetavariable         = "metavariable"
	nodeMacroDefinition      = "macro_definition"
	nodeMacroRule            = "macro_rule"
	nodeIdentifier           = "identifier"
	nodeTypeIdentifier       = "type_identifier"
	nodeAttribute            = "attribute"
	nodeBlock                = "block"
	nodeClosureExpr          = "closure_expression"
	nodeMutPattern           = "mut_pattern"
	nodeTupleStructPattern   = "tuple_struct_pattern"
	nodeStructPattern        = "struct_pattern"
	nodeUseDecl              = "use_declaration"
	nodeEnumVariantList      = "enum_variant_list"
	nodeUnionItem            = "union_item"
	nodeExternCrateDecl      = "extern_crate_declaration"
	nodeTypeParam            = "type_parameter"
	nodeConstrainedTypeParam = "constrained_type_parameter"
	nodeOptionalTypeParam    = "optional_type_parameter"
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
	hasAttrPath       bool
	extraAttrPaths    []string
	leadingColonColon bool
	inlineModPrefix   []string
	fromUseAlias      bool
	span              callSpan
	wcScopes          []wildcardScopeRef
}

type wildcardScopeRef struct {
	segments          []string
	leadingColonColon bool
	inlineModPrefix   []string
}

type parsedFile struct {
	mods          []rawImport
	cfgTestMods   []rawImport
	uses          []rawImport
	externs       []rawImport
	qualified     []rawImport
	declaredNames map[string]map[string]bool
	parseError    string
	testOnly      bool
	src           []byte
	lang          *gotreesitter.Language
	root          *gotreesitter.Node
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
	ex.walkContainer(root, newLexicalScope(nil, false), nil, false)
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

type lexicalBindKind uint8

const (
	lexBindNone lexicalBindKind = iota
	lexBindShadow
	lexBindUse
	lexBindModDecl
)

type scopeUseBinding struct {
	segments          []string
	leadingColonColon bool
	span              callSpan
	fromExternCrate   bool
	declScope         *lexicalScope
}

type wildcardUseBinding struct {
	segments          []string
	leadingColonColon bool
	span              callSpan
	declScope         *lexicalScope
	inlineModPrefix   []string
}

// lexicalScope tracks type/module namespace bindings separately from `use`
// aliases and external module declarations. Shadowing items (inline `mod`,
// `struct`, `enum`, `trait`, `type`, `union`, type parameters) suppress
// qualified paths matching their root, while `use`/`extern crate` bindings
// expand their target prefix before classification.
type lexicalScope struct {
	parent      *lexicalScope
	inBlock     bool
	names       map[string]bool
	modDecls    map[string]bool
	uses        map[string]scopeUseBinding
	stdlibGlobs []string
	wcUses      []wildcardUseBinding
}

func newLexicalScope(parent *lexicalScope, inBlock bool) *lexicalScope {
	return &lexicalScope{parent: parent, inBlock: inBlock, names: map[string]bool{}}
}

func stripRawIdent(name string) string {
	return strings.TrimPrefix(name, "r#")
}

func isReservedPathRoot(name string) bool {
	name = stripRawIdent(name)
	return name == "" || name == "_" || name == kwCrate || name == kwSuper || name == kwSelf || name == kwSelfType
}

func (s *lexicalScope) add(name string) {
	name = stripRawIdent(name)
	if isReservedPathRoot(name) {
		return
	}
	s.names[name] = true
}

func (s *lexicalScope) addModDecl(name string) {
	name = stripRawIdent(name)
	if isReservedPathRoot(name) {
		return
	}
	if s.modDecls == nil {
		s.modDecls = map[string]bool{}
	}
	s.modDecls[name] = true
}

func (s *lexicalScope) addUse(name string, b scopeUseBinding) {
	name = stripRawIdent(name)
	if isReservedPathRoot(name) {
		return
	}
	if s.uses == nil {
		s.uses = map[string]scopeUseBinding{}
	}
	s.uses[name] = b
}

func (s *lexicalScope) addStdlibGlob(root string) {
	for _, g := range s.stdlibGlobs {
		if g == root {
			return
		}
	}
	s.stdlibGlobs = append(s.stdlibGlobs, root)
}

func (s *lexicalScope) addWildcardUse(b wildcardUseBinding) {
	s.wcUses = append(s.wcUses, b)
}

func (s *lexicalScope) lookupStdlibGlob(seg string) string {
	seg = stripRawIdent(seg)
	for cur := s; cur != nil; cur = cur.parent {
		if cur.names[seg] || cur.modDecls[seg] {
			return ""
		}
		if _, ok := cur.uses[seg]; ok {
			return ""
		}
		for i := len(cur.stdlibGlobs) - 1; i >= 0; i-- {
			if isKnownStdlibTopModule(cur.stdlibGlobs[i], seg) {
				return cur.stdlibGlobs[i]
			}
		}
	}
	return ""
}

func (s *lexicalScope) moduleScope() *lexicalScope {
	for cur := s; cur != nil; cur = cur.parent {
		if !cur.inBlock {
			return cur
		}
	}
	return nil
}

func (s *lexicalScope) lookup(name string, seen map[callSpan]bool) (scopeUseBinding, lexicalBindKind) {
	name = stripRawIdent(name)
	for cur := s; cur != nil; cur = cur.parent {
		if cur.names[name] {
			return scopeUseBinding{}, lexBindShadow
		}
		if cur.modDecls[name] {
			return scopeUseBinding{}, lexBindModDecl
		}
		if u, ok := cur.uses[name]; ok && !seen[u.span] {
			return u, lexBindUse
		}
	}
	return scopeUseBinding{}, lexBindNone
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
			if !inBlock && !scope.inBlock && it.node != nil && it.node.Type(e.lang) == nodeModItem && it.node.ChildByFieldName("body", e.lang) == nil {
				if nm := it.node.ChildByFieldName("name", e.lang); nm != nil {
					e.out.cfgTestMods = append(e.out.cfgTestMods, rawImport{
						kind:            rawMod,
						path:            stripRawIdent(nm.Text(e.src)),
						line:            int(it.node.StartPoint().Row) + 1,
						attrPath:        it.modPathAttr,
						hasAttrPath:     it.modHasPathAttr,
						extraAttrPaths:  append([]string(nil), it.extraAttrPaths...),
						inlineModPrefix: append([]string(nil), inlineMod...),
					})
				}
			}
			continue
		}
		if !inBlock && !scope.inBlock {
			e.recordDeclaredName(it.node, inlineMod)
		}
		e.seedItemScope(it.node, scope, inlineMod)
	}
	for _, it := range items {
		if it.cfgTest {
			continue
		}
		for _, attr := range it.attrs {
			e.extractAttrNode(attr, scope, inlineMod)
		}
		e.visitNode(it.node, scope, inlineMod, it, inBlock)
	}
}

func (e *extractor) recordDeclaredName(n *gotreesitter.Node, inlineMod []string) {
	if n == nil {
		return
	}
	switch n.Type(e.lang) {
	case nodeModItem, nodeStructItem, nodeEnumItem, nodeTraitItem,
		nodeTypeItem, nodeUnionItem, nodeFunctionItem, nodeConstItem, nodeStaticItem:
		nm := n.ChildByFieldName("name", e.lang)
		if nm == nil {
			return
		}
		name := stripRawIdent(nm.Text(e.src))
		if name == "" {
			return
		}
		if e.out.declaredNames == nil {
			e.out.declaredNames = map[string]map[string]bool{}
		}
		key := strings.Join(inlineMod, "::")
		if e.out.declaredNames[key] == nil {
			e.out.declaredNames[key] = map[string]bool{}
		}
		e.out.declaredNames[key][name] = true
	}
}

type annotatedItem struct {
	node           *gotreesitter.Node
	attrs          []*gotreesitter.Node
	cfgTest        bool
	modPathAttr    string
	modHasPathAttr bool
	extraAttrPaths []string
}

type orderedField struct {
	attrs         []*gotreesitter.Node
	visNode       *gotreesitter.Node
	typeNode      *gotreesitter.Node
	cfgTest       bool
	cratePrefixed bool
}

func collectOrderedFields(body *gotreesitter.Node, lang *gotreesitter.Language, src []byte) []orderedField {
	if body == nil || lang == nil {
		return nil
	}
	var fields []orderedField
	var pendingAttrs []*gotreesitter.Node
	var pendingVis *gotreesitter.Node
	pendingCfgTest := false
	for i := 0; i < body.ChildCount(); i++ {
		c := body.Child(i)
		if !c.IsNamed() {
			continue
		}
		kind := c.Type(lang)
		if kind == nodeLineComment || kind == nodeBlockComment {
			continue
		}
		if kind == nodeAttributeItem {
			pendingAttrs = append(pendingAttrs, c)
			if isCfgTestItem(c, lang, src) {
				pendingCfgTest = true
			}
			continue
		}
		if kind == nodeVisibilityModifier {
			pendingVis = c
			continue
		}
		if body.FieldNameForChild(i, lang) == nodeType {
			cratePrefixed := pendingVis != nil &&
				strings.TrimSpace(pendingVis.Text(src)) == kwCrate &&
				strings.HasPrefix(strings.TrimSpace(c.Text(src)), "::")
			visNode := pendingVis
			if cratePrefixed {
				visNode = nil
			}
			fields = append(fields, orderedField{
				attrs:         pendingAttrs,
				visNode:       visNode,
				typeNode:      c,
				cfgTest:       pendingCfgTest,
				cratePrefixed: cratePrefixed,
			})
			pendingAttrs = nil
			pendingVis = nil
			pendingCfgTest = false
		}
	}
	return fields
}

func (e *extractor) collectAnnotatedItems(container *gotreesitter.Node) []annotatedItem {
	var items []annotatedItem
	var pending []*gotreesitter.Node
	for i := 0; i < container.NamedChildCount(); i++ {
		child := container.NamedChild(i)
		kind := child.Type(e.lang)
		if kind == nodeLineComment || kind == nodeBlockComment {
			continue
		}
		if kind == nodeAttributeItem {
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
			p, has, condPaths := e.modPathAttribute(attr)
			if has {
				item.modHasPathAttr = true
				item.modPathAttr = p
			}
			if len(condPaths) > 0 {
				item.extraAttrPaths = append(item.extraAttrPaths, condPaths...)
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

func (e *extractor) seedItemScope(n *gotreesitter.Node, scope *lexicalScope, inlineMod []string) {
	switch n.Type(e.lang) {
	case nodeModItem:
		nm := n.ChildByFieldName("name", e.lang)
		if nm == nil {
			return
		}
		if n.ChildByFieldName("body", e.lang) == nil {
			scope.addModDecl(nm.Text(e.src))
			return
		}
		scope.add(nm.Text(e.src))
	case nodeStructItem, nodeEnumItem, nodeTraitItem, nodeTypeItem, nodeUnionItem:
		if nm := n.ChildByFieldName("name", e.lang); nm != nil {
			scope.add(nm.Text(e.src))
		}
	case nodeExternCrateDecl:
		nm := n.ChildByFieldName("name", e.lang)
		al := n.ChildByFieldName("alias", e.lang)
		if nm != nil && al != nil {
			target := stripRawIdent(nm.Text(e.src))
			leading := true
			if target == kwSelf {
				target = kwCrate
				leading = false
			}
			scope.addUse(al.Text(e.src), scopeUseBinding{
				segments:          []string{target},
				leadingColonColon: leading,
				span:              nodeSpan(n),
				fromExternCrate:   true,
				declScope:         scope,
			})
		}
	case nodeUseDecl:
		for _, leaf := range e.extractUseDecl(n, inlineMod, scope.inBlock) {
			if leaf.alias == "_" {
				continue
			}
			if leaf.wildcard {
				if len(leaf.segments) == 1 && isStdlibRoot(stripRawIdent(leaf.segments[0])) {
					scope.addStdlibGlob(stripRawIdent(leaf.segments[0]))
				}
				if len(leaf.segments) > 0 {
					scope.addWildcardUse(wildcardUseBinding{
						segments:          leaf.segments,
						leadingColonColon: leaf.leadingColonColon,
						span:              leaf.span,
						declScope:         scope,
						inlineModPrefix:   append([]string(nil), inlineMod...),
					})
				}
				continue
			}
			bind := leafUseBindName(leaf)
			if bind != "" {
				scope.addUse(bind, scopeUseBinding{
					segments:          leaf.segments,
					leadingColonColon: leaf.leadingColonColon,
					span:              leaf.span,
					declScope:         scope,
				})
			}
		}
	}
}

func leafUseBindName(leaf rawImport) string {
	if leaf.alias != "" {
		return stripRawIdent(leaf.alias)
	}
	if len(leaf.segments) > 1 {
		return stripRawIdent(leaf.segments[len(leaf.segments)-1])
	}
	if len(leaf.segments) == 1 && leaf.leadingColonColon {
		return stripRawIdent(leaf.segments[0])
	}
	return ""
}

func (e *extractor) visitNode(n *gotreesitter.Node, scope *lexicalScope, inlineMod []string, item annotatedItem, inBlock bool) {
	if n == nil {
		return
	}
	switch n.Type(e.lang) {
	case nodeInnerAttributeItem:
		e.extractAttrNode(n, scope, inlineMod)
		return
	case nodeAttributeItem:
		e.extractAttrNode(n, scope, inlineMod)
		return
	case nodeUseDecl:
		uses := e.extractUseDecl(n, inlineMod, inBlock)
		for i := range uses {
			res := expandLexicalPath(uses[i].segments, uses[i].leadingColonColon, scope, uses[i].span, false)
			if !res.shadowed && res.expanded && len(res.segments) > 0 {
				uses[i].segments = res.segments
				uses[i].leadingColonColon = res.leadingColonColon
				uses[i].path = strings.Join(res.segments, "::")
			}
		}
		e.out.uses = append(e.out.uses, uses...)
		return
	case nodeExternCrateDecl:
		e.extractExternCrate(n, inlineMod, inBlock)
		return
	case nodeModItem:
		e.visitModItem(n, inlineMod, item, inBlock)
		return
	case nodeBlock:
		e.walkContainer(n, newLexicalScope(scope, true), inlineMod, true)
		return
	case nodeFunctionItem:
		e.visitFunctionItem(n, scope, inlineMod, inBlock)
		return
	case nodeStructItem, nodeEnumItem, nodeTraitItem, nodeTypeItem, nodeUnionItem, nodeImplItem:
		childScope := newLexicalScope(scope, true)
		e.seedTypeParams(n.ChildByFieldName("type_parameters", e.lang), childScope)
		e.visitChildren(n, childScope, inlineMod, inBlock)
		return
	case nodeDeclarationList, nodeFieldDeclList, nodeEnumVariantList:
		e.walkContainer(n, scope, inlineMod, inBlock)
		return
	case nodeOrderedFieldList:
		for _, f := range collectOrderedFields(n, e.lang, e.src) {
			if f.cfgTest {
				continue
			}
			for _, attr := range f.attrs {
				e.extractAttrNode(attr, scope, inlineMod)
			}
			if f.visNode != nil {
				e.visitNode(f.visNode, scope, inlineMod, annotatedItem{}, inBlock)
			}
			if f.typeNode != nil {
				if f.cratePrefixed {
					e.extractCratePrefixedType(f.typeNode, scope, inlineMod)
				} else {
					e.visitNode(f.typeNode, scope, inlineMod, annotatedItem{}, inBlock)
				}
			}
		}
		return
	case nodeScopedIdentifier, nodeScopedTypeIdentifier:
		e.extractScopedPath(n, scope, inlineMod)
		return
	case "macro_invocation":
		if mac := n.ChildByFieldName("macro", e.lang); mac != nil {
			e.visitNode(mac, scope, inlineMod, annotatedItem{}, inBlock)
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
	case nodeMacroDefinition:
		for i := 0; i < n.NamedChildCount(); i++ {
			c := n.NamedChild(i)
			if c.Type(e.lang) != nodeMacroRule {
				continue
			}
			if rhs := c.ChildByFieldName("right", e.lang); rhs != nil {
				e.scanTokenTree(rhs, scope, inlineMod)
			}
		}
		return
	}
	e.visitChildren(n, scope, inlineMod, inBlock)
}

func (e *extractor) visitChildren(n *gotreesitter.Node, scope *lexicalScope, inlineMod []string, inBlock bool) {
	for i := 0; i < n.NamedChildCount(); i++ {
		e.visitNode(n.NamedChild(i), scope, inlineMod, annotatedItem{}, inBlock)
	}
}

func (e *extractor) visitModItem(n *gotreesitter.Node, inlineMod []string, item annotatedItem, inBlock bool) {
	nm := n.ChildByFieldName("name", e.lang)
	if nm == nil {
		return
	}
	modName := stripRawIdent(nm.Text(e.src))
	body := n.ChildByFieldName("body", e.lang)
	if body == nil {
		e.out.mods = append(e.out.mods, rawImport{
			kind:            rawMod,
			path:            modName,
			segments:        []string{modName},
			line:            int(n.StartPoint().Row) + 1,
			attrPath:        item.modPathAttr,
			hasAttrPath:     item.modHasPathAttr,
			extraAttrPaths:  append([]string(nil), item.extraAttrPaths...),
			inlineModPrefix: append([]string(nil), inlineMod...),
		})
		return
	}
	if hasInnerCfgTest(body, e.lang, e.src) {
		return
	}
	nextInline := append(append([]string(nil), inlineMod...), modName)
	nextKey := strings.Join(nextInline, "::")
	if e.out.declaredNames == nil {
		e.out.declaredNames = map[string]map[string]bool{}
	}
	if e.out.declaredNames[nextKey] == nil {
		e.out.declaredNames[nextKey] = map[string]bool{}
	}
	// Inline modules establish an isolated module scope in Rust.
	e.walkContainer(body, newLexicalScope(nil, false), nextInline, inBlock)
}

func (e *extractor) visitFunctionItem(n *gotreesitter.Node, scope *lexicalScope, inlineMod []string, inBlock bool) {
	fnScope := newLexicalScope(scope, true)
	e.seedTypeParams(n.ChildByFieldName("type_parameters", e.lang), fnScope)
	for i := 0; i < n.NamedChildCount(); i++ {
		c := n.NamedChild(i)
		switch c.Type(e.lang) {
		case nodeIdentifier, nodeVisibilityModifier, "function_modifiers":
			continue
		default:
			e.visitNode(c, fnScope, inlineMod, annotatedItem{}, inBlock)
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
		case nodeTypeParam, nodeConstrainedTypeParam, nodeOptionalTypeParam:
			nm := c.ChildByFieldName("name", e.lang)
			if nm == nil {
				nm = c.ChildByFieldName("left", e.lang)
			}
			if nm == nil && c.NamedChildCount() > 0 && c.NamedChild(0).Type(e.lang) == nodeTypeIdentifier {
				nm = c.NamedChild(0)
			}
			if nm != nil {
				scope.add(nm.Text(e.src))
			}
		}
	}
}

func (e *extractor) extractExternCrate(n *gotreesitter.Node, inlineMod []string, blockLocal bool) {
	nm := n.ChildByFieldName("name", e.lang)
	if nm == nil {
		return
	}
	name := stripRawIdent(nm.Text(e.src))
	alias := ""
	if al := n.ChildByFieldName("alias", e.lang); al != nil {
		alias = stripRawIdent(al.Text(e.src))
	}
	e.out.externs = append(e.out.externs, rawImport{
		kind:            rawExternCrate,
		path:            name,
		segments:        []string{name},
		alias:           alias,
		line:            int(n.StartPoint().Row) + 1,
		inlineModPrefix: append([]string(nil), inlineMod...),
		blockLocal:      blockLocal,
	})
}

func (e *extractor) extractUseDecl(n *gotreesitter.Node, inlineMod []string, blockLocal bool) []rawImport {
	exported := false
	for i := 0; i < n.NamedChildCount(); i++ {
		if n.NamedChild(i).Type(e.lang) == nodeVisibilityModifier {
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
	span := nodeSpan(n)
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
			span:              span,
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
			span:              span,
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
			sub[i].span = span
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
					span:              span,
				})
			}
			return
		}
		var sub []rawImport
		e.flattenUseTree(base, prefix, leading, exported, line, &sub)
		for i := range sub {
			sub[i].wildcard = true
			sub[i].span = span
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
		e.visitNode(extra, scope, inlineMod, annotatedItem{}, false)
	}
	if len(segs) >= 2 || (leading && len(segs) >= 1) {
		e.recordQualifiedCandidate(segs, leading, int(n.StartPoint().Row)+1, scope, inlineMod)
	}
}

func (e *extractor) extractCratePrefixedType(n *gotreesitter.Node, scope *lexicalScope, inlineMod []string) {
	segs, _, extras := e.flattenScopedNode(n)
	for _, extra := range extras {
		e.visitNode(extra, scope, inlineMod, annotatedItem{}, false)
	}
	if len(segs) >= 1 {
		full := append([]string{kwCrate}, segs...)
		e.recordQualifiedCandidate(full, false, int(n.StartPoint().Row)+1, scope, inlineMod)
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

type expandedPath struct {
	segments          []string
	leadingColonColon bool
	expanded          bool
	fromUse           bool
	shadowed          bool
}

func expandSelfPathStep(outSegs []string, scope *lexicalScope, seen map[callSpan]bool) ([]string, bool, bool, *lexicalScope, bool) {
	if len(outSegs) < 2 {
		return outSegs, false, false, nil, false
	}
	seg := stripRawIdent(outSegs[1])
	modScope := scope.moduleScope()
	if modScope == nil || modScope.names[seg] || modScope.modDecls[seg] {
		return outSegs, false, false, nil, false
	}
	u, ok := modScope.uses[seg]
	if !ok || seen[u.span] {
		return outSegs, false, false, nil, false
	}
	seen[u.span] = true
	next := append(append([]string(nil), u.segments...), outSegs[2:]...)
	return next, u.leadingColonColon, u.fromExternCrate, u.declScope, true
}

func expandLexicalPath(segs []string, leading bool, scope *lexicalScope, skipSpan callSpan, expandModDecl bool) expandedPath {
	res := expandedPath{
		segments:          append([]string(nil), segs...),
		leadingColonColon: leading,
	}
	seen := map[callSpan]bool{}
	if skipSpan.end > skipSpan.start {
		seen[skipSpan] = true
	}
	curScope := scope
	for step := 0; step < 64 && len(res.segments) > 0 && !res.leadingColonColon && curScope != nil; step++ {
		root := stripRawIdent(res.segments[0])
		if root == kwCrate || root == kwSuper {
			break
		}
		if root == kwSelf {
			next, nextLeading, fromExtern, nextScope, ok := expandSelfPathStep(res.segments, curScope, seen)
			if !ok {
				break
			}
			res.segments = next
			res.leadingColonColon = nextLeading
			res.expanded = true
			if !fromExtern {
				res.fromUse = true
			}
			if nextScope != nil {
				curScope = nextScope
			}
			continue
		}
		u, bk := curScope.lookup(root, seen)
		switch bk {
		case lexBindShadow:
			return expandedPath{shadowed: true}
		case lexBindModDecl:
			if expandModDecl {
				res.segments = append([]string{kwSelf}, res.segments...)
				res.expanded = true
				res.fromUse = true
			}
			return res
		case lexBindUse:
			seen[u.span] = true
			next := append(append([]string(nil), u.segments...), res.segments[1:]...)
			if len(next) == len(res.segments) && stripRawIdent(next[0]) == root && u.leadingColonColon == res.leadingColonColon {
				return res
			}
			res.segments = next
			res.leadingColonColon = u.leadingColonColon
			res.expanded = true
			if !u.fromExternCrate {
				res.fromUse = true
			}
			if u.declScope != nil {
				curScope = u.declScope
			}
		case lexBindNone:
			if len(res.segments) >= 2 {
				if globRoot := curScope.lookupStdlibGlob(root); globRoot != "" {
					res.segments = append([]string{globRoot}, res.segments...)
					res.expanded = true
					res.fromUse = true
					return res
				}
			}
			return res
		}
	}
	return res
}

func collectWildcardScopes(scope *lexicalScope, firstSeg string) (wc []wildcardScopeRef, stdlibRoot string) {
	firstSeg = stripRawIdent(firstSeg)
	for cur := scope; cur != nil; cur = cur.parent {
		for i := len(cur.wcUses) - 1; i >= 0; i-- {
			wb := cur.wcUses[i]
			exp := expandLexicalPath(wb.segments, wb.leadingColonColon, wb.declScope, wb.span, false)
			if exp.shadowed || len(exp.segments) == 0 {
				continue
			}
			if len(exp.segments) == 1 && !exp.leadingColonColon && isStdlibRoot(stripRawIdent(exp.segments[0])) {
				if stdlibRoot == "" && isKnownStdlibTopModule(stripRawIdent(exp.segments[0]), firstSeg) {
					stdlibRoot = stripRawIdent(exp.segments[0])
				}
				continue
			}
			wc = append(wc, wildcardScopeRef{
				segments:          exp.segments,
				leadingColonColon: exp.leadingColonColon,
				inlineModPrefix:   wb.inlineModPrefix,
			})
		}
	}
	return wc, stdlibRoot
}

var knownStdlibTopModules = map[string]bool{
	"alloc": true, "any": true, "arch": true, "array": true, "ascii": true,
	methodBorrow: true, "boxed": true, "cell": true, "char": true, "clone": true,
	"cmp": true, "collections": true, "convert": true, "default": true, "env": true,
	"error": true, "f32": true, "f64": true, "ffi": true, "fmt": true,
	"fs": true, "future": true, "hash": true, "hint": true, "i8": true,
	"i16": true, "i32": true, "i64": true, "i128": true, "io": true,
	"isize": true, "iter": true, "marker": true, "mem": true, "net": true,
	"num": true, "ops": true, "option": true, "os": true, "panic": true,
	"path": true, "pin": true, "prelude": true, "primitive": true, "process": true,
	"ptr": true, "rc": true, "result": true, "slice": true, "str": true,
	"string": true, "sync": true, "task": true, "thread": true, "time": true,
	"u8": true, "u16": true, "u32": true, "u64": true, "u128": true,
	"usize": true, "vec": true,
}

func isKnownStdlibTopModule(root, mod string) bool {
	if !isStdlibRoot(root) {
		return false
	}
	return knownStdlibTopModules[stripRawIdent(mod)]
}

func (e *extractor) recordQualifiedCandidate(segs []string, leading bool, line int, scope *lexicalScope, inlineMod []string) {
	e.recordQualifiedCandidateWithSkip(segs, leading, line, scope, inlineMod, callSpan{})
}

func (e *extractor) recordQualifiedCandidateWithSkip(segs []string, leading bool, line int, scope *lexicalScope, inlineMod []string, skipSpan callSpan) {
	res := expandLexicalPath(segs, leading, scope, skipSpan, true)
	if res.shadowed || len(res.segments) == 0 {
		return
	}
	var wcScopes []wildcardScopeRef
	if !res.expanded && !res.leadingColonColon && len(res.segments) >= 2 {
		wc, stdlibRoot := collectWildcardScopes(scope, res.segments[0])
		if stdlibRoot != "" {
			res.segments = append([]string{stdlibRoot}, res.segments...)
			res.expanded = true
			res.fromUse = true
		} else {
			wcScopes = wc
		}
	}
	e.out.qualified = append(e.out.qualified, rawImport{
		kind:              rawQualified,
		path:              strings.Join(res.segments, "::"),
		segments:          res.segments,
		inlineModPrefix:   append([]string(nil), inlineMod...),
		line:              line,
		leadingColonColon: res.leadingColonColon,
		fromUseAlias:      res.fromUse,
		wcScopes:          wcScopes,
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
		case kwCfg, "allow", "warn", "deny", "forbid", "expect", "doc":
			continue
		}
		if args := attr.ChildByFieldName("arguments", e.lang); args != nil {
			e.scanTokenTree(args, scope, inlineMod)
		}
	}
}

type ttToken struct {
	node          *gotreesitter.Node
	kind          string
	text          string
	line          int
	isMetaVar     bool
	secondOfShift bool
}

// scanTokenTree extracts :: paths inside attribute or macro token trees
// (e.g. #[derive(serde::Serialize)] or serde_json::json!(crate::foo::Bar)).
func (e *extractor) scanTokenTree(tt *gotreesitter.Node, scope *lexicalScope, inlineMod []string) {
	e.scanTokenTreeInScope(tt, scope, inlineMod, false)
}

func (e *extractor) scanTokenTreeInScope(tt *gotreesitter.Node, scope *lexicalScope, inlineMod []string, seedInPlace bool) {
	if tt == nil {
		return
	}
	tokens := e.stripCfgTestTokenTreeItems(e.flattenTokenTree(tt))
	if len(tokens) == 0 {
		return
	}
	localScope := e.seedTokenTreeScope(tokens, scope, inlineMod, seedInPlace)
	e.scanTokenSlice(tokens, localScope, inlineMod, callSpan{})
}

func isBracketTokenTree(tok ttToken, lang *gotreesitter.Language) bool {
	return tok.kind == nodeTokenTree && tok.node != nil && tok.node.ChildCount() >= 2 && tok.node.Child(0).Type(lang) == "["
}

func bracketAttrChildren(bracket *gotreesitter.Node, lang *gotreesitter.Language) []*gotreesitter.Node {
	count := bracket.ChildCount()
	if count < 2 {
		return nil
	}
	out := make([]*gotreesitter.Node, 0, count-2)
	for i := 1; i < count-1; i++ {
		c := bracket.Child(i)
		ct := c.Type(lang)
		if ct == nodeLineComment || ct == nodeBlockComment {
			continue
		}
		out = append(out, c)
	}
	return out
}

func isTokenTreeCfgTestAttr(bracket *gotreesitter.Node, lang *gotreesitter.Language, src []byte) bool {
	inner := bracketAttrChildren(bracket, lang)
	if len(inner) != 2 || inner[0].Type(lang) != nodeIdentifier || inner[1].Type(lang) != nodeTokenTree {
		return false
	}
	switch inner[0].Text(src) {
	case kwCfg:
		clauses := splitTokenTreeClauses(inner[1], lang)
		return len(clauses) == 1 && evalCfgPred(clauses[0], lang, src, false) == cfgFalse
	case kwCfgAttr:
		return evalCfgAttrExcluded(inner[1], lang, src, false)
	}
	return false
}

func isTokenTreeTestAttr(bracket *gotreesitter.Node, lang *gotreesitter.Language, src []byte) bool {
	inner := bracketAttrChildren(bracket, lang)
	if len(inner) > 1 && inner[len(inner)-1].Type(lang) == nodeTokenTree {
		inner = inner[:len(inner)-1]
	}
	if len(inner) == 0 {
		return false
	}
	idx := 0
	if inner[0].Type(lang) == tokColonColon {
		idx++
	}
	expectIdent := true
	var last *gotreesitter.Node
	for ; idx < len(inner); idx++ {
		ct := inner[idx].Type(lang)
		if expectIdent {
			if ct != nodeIdentifier {
				return false
			}
			last = inner[idx]
			expectIdent = false
			continue
		}
		if ct != tokColonColon {
			return false
		}
		expectIdent = true
	}
	return last != nil && !expectIdent && isTestAttrName(stripRawIdent(last.Text(src)))
}

func (e *extractor) stripCfgTestTokenTreeItems(tokens []ttToken) []ttToken {
	for i := 0; i+2 < len(tokens); i++ {
		if tokens[i].kind == tokHash && tokens[i+1].kind == tokBang && isBracketTokenTree(tokens[i+2], e.lang) {
			if isTokenTreeCfgTestAttr(tokens[i+2].node, e.lang, e.src) {
				return nil
			}
		}
	}
	var out []ttToken
	for i := 0; i < len(tokens); {
		if tokens[i].kind != tokHash || i+1 >= len(tokens) || !isBracketTokenTree(tokens[i+1], e.lang) {
			if out != nil {
				out = append(out, tokens[i])
			}
			i++
			continue
		}
		attrEnd, cfgTest, testAttr := e.collectTokenTreeAttrs(tokens, i)
		if cfgTest || (testAttr && tokenTreeItemIsFn(tokens, attrEnd, e.lang)) {
			if out == nil {
				out = make([]ttToken, i, len(tokens))
				copy(out, tokens[:i])
			}
			i = skipTokenTreeAnnotatedItem(tokens, attrEnd, e.lang)
			continue
		}
		if out != nil {
			out = append(out, tokens[i:attrEnd]...)
		}
		i = attrEnd
	}
	if out != nil {
		return out
	}
	return tokens
}

func (e *extractor) collectTokenTreeAttrs(tokens []ttToken, start int) (attrEnd int, cfgTest, testAttr bool) {
	attrEnd = start
	for attrEnd+1 < len(tokens) && tokens[attrEnd].kind == tokHash && isBracketTokenTree(tokens[attrEnd+1], e.lang) {
		bracket := tokens[attrEnd+1].node
		if isTokenTreeCfgTestAttr(bracket, e.lang, e.src) {
			cfgTest = true
		}
		if isTokenTreeTestAttr(bracket, e.lang, e.src) {
			testAttr = true
		}
		attrEnd += 2
	}
	return attrEnd, cfgTest, testAttr
}

func isModifierOrItemStart(tok ttToken) bool {
	switch tok.kind {
	case kwPub, kwFn, declKindStruct, declKindEnum, nodeTrait, kwImpl, kwMod,
		kwUse, kwExtern, declKindConst, kwStatic, nodeType, kwUnion, kwAsync, kwUnsafe:
		return true
	case nodeIdentifier:
		return tok.text == kwExtern || tok.text == kwUnion || tok.text == kwDefault
	}
	return false
}

func isConstModifierNext(tok ttToken) bool {
	switch tok.kind {
	case kwFn, kwUnsafe, kwAsync, kwExtern:
		return true
	case nodeIdentifier:
		return tok.text == kwExtern
	}
	return false
}

func isFnModifierNext(tok ttToken) bool {
	switch tok.kind {
	case kwFn, nodeTrait, kwImpl, kwUnsafe, kwAsync, kwExtern, declKindConst:
		return true
	case nodeIdentifier:
		return tok.text == kwExtern || tok.text == kwDefault
	}
	return false
}

func isStringLiteralKind(kind string) bool {
	return kind == "string_literal" || kind == "raw_string_literal"
}

func isNamedFnDecl(tokens []ttToken, headIdx int) bool {
	return headIdx+1 < len(tokens) && tokens[headIdx].kind == kwFn &&
		(tokens[headIdx+1].kind == nodeIdentifier || tokens[headIdx+1].isMetaVar)
}

func skipItemPrefixModifiers(tokens []ttToken, start int, lang *gotreesitter.Language) int {
	k := start
	for k < len(tokens) {
		tok := tokens[k]
		if tok.kind == kwPub {
			k++
			if k < len(tokens) && tokens[k].kind == nodeTokenTree &&
				tokens[k].node != nil && tokens[k].node.ChildCount() >= 2 && tokens[k].node.Child(0).Type(lang) == "(" {
				k++
			}
			continue
		}
		if tok.isMetaVar && k+1 < len(tokens) && isModifierOrItemStart(tokens[k+1]) {
			k++
			continue
		}
		if tok.kind == declKindConst {
			if k+1 < len(tokens) && isConstModifierNext(tokens[k+1]) {
				k++
				continue
			}
			break
		}
		if tok.kind == kwAsync || tok.kind == kwUnsafe || (tok.kind == nodeIdentifier && tok.text == kwDefault) {
			if k+1 < len(tokens) && isFnModifierNext(tokens[k+1]) {
				k++
				continue
			}
			break
		}
		if tok.kind == kwExtern || (tok.kind == nodeIdentifier && tok.text == kwExtern) {
			if k+1 < len(tokens) && tokens[k+1].kind == kwCrate {
				return k
			}
			next := k + 1
			if next < len(tokens) && isStringLiteralKind(tokens[next].kind) {
				next++
			}
			if next < len(tokens) && (isBraceTokenTree(tokens[next], lang) || isFnModifierNext(tokens[next])) {
				k = next
				continue
			}
			break
		}
		break
	}
	return k
}

func tokenTreeItemIsFn(tokens []ttToken, start int, lang *gotreesitter.Language) bool {
	return isNamedFnDecl(tokens, skipItemPrefixModifiers(tokens, start, lang))
}

func isSemiTerminatedTokenTreeItem(tokens []ttToken, headIdx int, lang *gotreesitter.Language) bool {
	tok := tokens[headIdx]
	if tok.kind == declKindConst {
		return headIdx+1 >= len(tokens) || !isBraceTokenTree(tokens[headIdx+1], lang)
	}
	return tok.kind == kwUse || tok.kind == kwExtern || (tok.kind == nodeIdentifier && tok.text == kwExtern) ||
		tok.kind == nodeType || tok.kind == kwStatic || tok.kind == kwLet
}

func isBraceOrSemiTokenTreeItem(tokens []ttToken, headIdx int) bool {
	tok := tokens[headIdx]
	if tok.kind == kwFn {
		return isNamedFnDecl(tokens, headIdx)
	}
	return tok.kind == kwMod || tok.kind == declKindStruct || tok.kind == declKindEnum ||
		tok.kind == nodeTrait || tok.kind == kwImpl || tok.kind == kwUnion || tok.kind == kwMacroRules ||
		(tok.kind == nodeIdentifier && tok.text == kwUnion)
}

func isBlockExprTokenTreeItem(tokens []ttToken, headIdx int, lang *gotreesitter.Language) bool {
	tok := tokens[headIdx]
	switch tok.kind {
	case kwIf, kwWhile, kwFor, kwLoop, kwMatch:
		return true
	case kwUnsafe, kwAsync, declKindConst:
		return headIdx+1 < len(tokens) && isBraceTokenTree(tokens[headIdx+1], lang)
	}
	return false
}

func skipBlockExprTokenTreeItem(tokens []ttToken, headIdx int, lang *gotreesitter.Language) int {
	k := headIdx + 1
	for k < len(tokens) && !isBraceTokenTree(tokens[k], lang) {
		k++
	}
	if k >= len(tokens) {
		return len(tokens)
	}
	k++
	if tokens[headIdx].kind != kwIf {
		return k
	}
	for k < len(tokens) && tokens[k].kind == kwElse {
		k++
		if k < len(tokens) && tokens[k].kind == kwIf {
			k++
			for k < len(tokens) && !isBraceTokenTree(tokens[k], lang) {
				k++
			}
			if k < len(tokens) {
				k++
			}
			continue
		}
		if k < len(tokens) && isBraceTokenTree(tokens[k], lang) {
			k++
		}
	}
	return k
}

func skipBracedMacroInvocation(tokens []ttToken, start int, lang *gotreesitter.Language) (int, bool) {
	leading := start < len(tokens) && tokens[start].kind == tokColonColon
	if !leading && (start >= len(tokens) || !isTokenTreePathToken(tokens[start])) {
		return 0, false
	}
	segs, _, endedWithColonColon, nextIdx := collectTokenTreePath(tokens, start, leading)
	if len(segs) == 0 || endedWithColonColon {
		return 0, false
	}
	if nextIdx+1 < len(tokens) && tokens[nextIdx].kind == tokBang && isBraceTokenTree(tokens[nextIdx+1], lang) {
		return nextIdx + 2, true
	}
	return 0, false
}

func skipTokenTreeAnnotatedItem(tokens []ttToken, start int, lang *gotreesitter.Language) int {
	if start >= len(tokens) {
		return start
	}
	if isBraceTokenTree(tokens[start], lang) {
		return start + 1
	}
	headIdx := skipItemPrefixModifiers(tokens, start, lang)
	if headIdx < len(tokens) && isSemiTerminatedTokenTreeItem(tokens, headIdx, lang) {
		semi := findTokenSemi(tokens, headIdx)
		if semi < len(tokens) {
			return semi + 1
		}
		return len(tokens)
	}
	if headIdx < len(tokens) && isBlockExprTokenTreeItem(tokens, headIdx, lang) {
		return skipBlockExprTokenTreeItem(tokens, headIdx, lang)
	}
	if headIdx < len(tokens) && isBraceOrSemiTokenTreeItem(tokens, headIdx) {
		return skipUntilBraceOrSemi(tokens, headIdx, lang)
	}
	if next, ok := skipBracedMacroInvocation(tokens, start, lang); ok {
		return next
	}
	return skipUntilDelimiter(tokens, start)
}

func skipUntilBraceOrSemi(tokens []ttToken, start int, lang *gotreesitter.Language) int {
	angleDepth := 0
	for k := start; k < len(tokens); k++ {
		kind := tokens[k].kind
		if kind == tokLT {
			angleDepth++
			continue
		}
		if kind == tokGT && angleDepth > 0 {
			angleDepth--
			continue
		}
		if kind == tokSemi || (angleDepth == 0 && isBraceTokenTree(tokens[k], lang)) {
			return k + 1
		}
	}
	return len(tokens)
}

func skipUntilDelimiter(tokens []ttToken, start int) int {
	angleDepth := 0
	for k := start; k < len(tokens); k++ {
		kind := tokens[k].kind
		if kind == tokLT {
			angleDepth++
			continue
		}
		if kind == tokGT && angleDepth > 0 {
			angleDepth--
			continue
		}
		if angleDepth == 0 && kind == tokComma {
			return k
		}
		if kind == tokSemi {
			return k + 1
		}
	}
	return len(tokens)
}

func tokenTreeUseSpan(tokens []ttToken, start, end int) callSpan {
	if start < 0 || start >= len(tokens) {
		return callSpan{}
	}
	last := end - 1
	if last < start {
		last = start
	}
	if last >= len(tokens) {
		last = len(tokens) - 1
	}
	if tokens[start].node == nil || tokens[last].node == nil {
		return callSpan{}
	}
	return callSpan{start: tokens[start].node.StartByte(), end: tokens[last].node.EndByte()}
}

func findTokenSemi(tokens []ttToken, start int) int {
	for k := start; k < len(tokens); k++ {
		if tokens[k].kind == tokSemi {
			return k
		}
	}
	return len(tokens)
}

func ensureTokenTreeChildScope(parent, child *lexicalScope) *lexicalScope {
	if child != nil {
		return child
	}
	return newLexicalScope(parent, true)
}

func isBraceTokenTree(tok ttToken, lang *gotreesitter.Language) bool {
	return tok.kind == nodeTokenTree && tok.node != nil && tok.node.ChildCount() >= 2 && tok.node.Child(0).Type(lang) == "{"
}

func (e *extractor) seedTokenTreeScope(tokens []ttToken, parent *lexicalScope, inlineMod []string, seedInPlace bool) *lexicalScope {
	var child *lexicalScope
	if seedInPlace {
		child = parent
	}
	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]
		switch tok.kind {
		case declKindStruct, declKindEnum, nodeTrait, nodeType, kwUnion:
			if i+1 < len(tokens) && !tokens[i+1].isMetaVar &&
				(tokens[i+1].kind == nodeIdentifier || tokens[i+1].kind == nodeTypeIdentifier) {
				child = ensureTokenTreeChildScope(parent, child)
				child.add(tokens[i+1].text)
			}
		case kwMod:
			if i+1 < len(tokens) && !tokens[i+1].isMetaVar && tokens[i+1].kind == nodeIdentifier {
				child = ensureTokenTreeChildScope(parent, child)
				if i+2 < len(tokens) && isBraceTokenTree(tokens[i+2], e.lang) {
					child.add(tokens[i+1].text)
				} else {
					child.addModDecl(tokens[i+1].text)
				}
			}
		case kwExtern:
			i = e.seedTokenTreeExternAt(tokens, i, parent, &child)
		case kwUse:
			semi := findTokenSemi(tokens, i+1)
			child = ensureTokenTreeChildScope(parent, child)
			e.seedTokenTreeUseTree(tokens[i+1:semi], nil, false, tokenTreeUseSpan(tokens, i, semi), child, inlineMod)
			i = semi
		case nodeIdentifier:
			if tok.text == kwExtern {
				i = e.seedTokenTreeExternAt(tokens, i, parent, &child)
				continue
			}
			if tok.text == kwUnion && i+2 < len(tokens) && !tokens[i+1].isMetaVar &&
				(tokens[i+1].kind == nodeIdentifier || tokens[i+1].kind == nodeTypeIdentifier) &&
				(isBraceTokenTree(tokens[i+2], e.lang) || tokens[i+2].kind == tokLT || tokens[i+2].kind == "where") {
				child = ensureTokenTreeChildScope(parent, child)
				child.add(tokens[i+1].text)
			}
		}
	}
	if child != nil {
		return child
	}
	return parent
}

func (e *extractor) seedTokenTreeExternAt(tokens []ttToken, i int, parent *lexicalScope, child **lexicalScope) int {
	if i+1 >= len(tokens) || tokens[i+1].kind != kwCrate {
		return i
	}
	semi := findTokenSemi(tokens, i+2)
	*child = ensureTokenTreeChildScope(parent, *child)
	seedTokenTreeExternCrate(tokens[i+2:semi], tokenTreeUseSpan(tokens, i, semi), *child)
	return semi
}

func seedTokenTreeExternCrate(tokens []ttToken, span callSpan, scope *lexicalScope) {
	if len(tokens) < 3 || tokens[1].kind != kwAs {
		return
	}
	nameTok := tokens[0]
	aliasTok := tokens[2]
	if nameTok.isMetaVar || aliasTok.isMetaVar || aliasTok.kind != nodeIdentifier || aliasTok.text == "_" {
		return
	}
	target := stripRawIdent(nameTok.text)
	leading := true
	if target == kwSelf {
		target = kwCrate
		leading = false
	}
	scope.addUse(aliasTok.text, scopeUseBinding{
		segments:          []string{target},
		leadingColonColon: leading,
		span:              span,
		fromExternCrate:   true,
		declScope:         scope,
	})
}

func splitTopLevelTokenComma(tokens []ttToken) [][]ttToken {
	var parts [][]ttToken
	start := 0
	for i, tok := range tokens {
		if tok.kind == tokComma {
			if i > start {
				parts = append(parts, tokens[start:i])
			}
			start = i + 1
		}
	}
	if start < len(tokens) {
		parts = append(parts, tokens[start:])
	}
	return parts
}

func (e *extractor) seedTokenTreeUseTree(tokens []ttToken, prefix []string, leading bool, span callSpan, scope *lexicalScope, inlineMod []string) {
	for _, branch := range splitTopLevelTokenComma(tokens) {
		e.seedTokenTreeUseBranch(branch, prefix, leading, span, scope, inlineMod)
	}
}

func (e *extractor) seedTokenTreeUseBranch(tokens []ttToken, prefix []string, leading bool, span callSpan, scope *lexicalScope, inlineMod []string) {
	if len(tokens) == 0 {
		return
	}
	idx := 0
	branchLeading := leading
	if len(prefix) == 0 && tokens[idx].kind == tokColonColon {
		branchLeading = true
		idx++
	}
	segs, firstMetaVar, endedWithColonColon, nextIdx := collectTokenTreePath(tokens, idx, false)
	metaRoot := false
	if firstMetaVar && len(segs) > 0 {
		if segs[0] == kwDollarCrate && len(prefix) == 0 {
			segs[0] = kwCrate
			branchLeading = false
		} else {
			metaRoot = true
		}
	}
	if endedWithColonColon && nextIdx < len(tokens) && tokens[nextIdx].kind == nodeTokenTree {
		inner := e.flattenTokenTree(tokens[nextIdx].node)
		if len(inner) >= 2 && inner[0].kind == "{" && inner[len(inner)-1].kind == "}" {
			inner = inner[1 : len(inner)-1]
		}
		if !metaRoot {
			nextPrefix := append(append([]string(nil), prefix...), segs...)
			e.seedTokenTreeUseTree(inner, nextPrefix, branchLeading, span, scope, inlineMod)
		}
		return
	}
	if len(segs) == 0 && nextIdx < len(tokens) && tokens[nextIdx].kind == nodeTokenTree {
		inner := e.flattenTokenTree(tokens[nextIdx].node)
		if len(inner) >= 2 && inner[0].kind == "{" && inner[len(inner)-1].kind == "}" {
			inner = inner[1 : len(inner)-1]
		}
		e.seedTokenTreeUseTree(inner, prefix, branchLeading, span, scope, inlineMod)
		return
	}
	if nextIdx < len(tokens) && tokens[nextIdx].kind == tokStar {
		if !metaRoot {
			seedTokenTreeWildcard(prefix, segs, branchLeading, span, scope, inlineMod)
		}
		return
	}
	if len(segs) == 0 {
		return
	}
	full := resolveUseBranchSegments(prefix, segs)
	if nextIdx+1 < len(tokens) && tokens[nextIdx].kind == kwAs {
		aliasTok := tokens[nextIdx+1]
		if aliasTok.isMetaVar || aliasTok.kind != nodeIdentifier || aliasTok.text == "_" {
			return
		}
		if metaRoot {
			scope.add(aliasTok.text)
			return
		}
		scope.addUse(aliasTok.text, scopeUseBinding{
			segments:          full,
			leadingColonColon: branchLeading,
			span:              span,
			declScope:         scope,
		})
		return
	}
	if metaRoot {
		return
	}
	if len(full) > 1 || (branchLeading && len(full) == 1) {
		scope.addUse(full[len(full)-1], scopeUseBinding{
			segments:          full,
			leadingColonColon: branchLeading,
			span:              span,
			declScope:         scope,
		})
	}
}

func seedTokenTreeWildcard(prefix, segs []string, branchLeading bool, span callSpan, scope *lexicalScope, inlineMod []string) {
	wcSegs := append(append([]string(nil), prefix...), segs...)
	if len(wcSegs) == 1 && !branchLeading && isStdlibRoot(stripRawIdent(wcSegs[0])) {
		scope.addStdlibGlob(stripRawIdent(wcSegs[0]))
	}
	if len(wcSegs) > 0 {
		scope.addWildcardUse(wildcardUseBinding{
			segments:          wcSegs,
			leadingColonColon: branchLeading,
			span:              span,
			declScope:         scope,
			inlineModPrefix:   append([]string(nil), inlineMod...),
		})
	}
}

func resolveUseBranchSegments(prefix, segs []string) []string {
	if len(prefix) > 0 && len(segs) == 1 && segs[0] == kwSelf {
		return append([]string(nil), prefix...)
	}
	return append(append([]string(nil), prefix...), segs...)
}

func (e *extractor) flattenTokenTree(tt *gotreesitter.Node) []ttToken {
	count := tt.ChildCount()
	out := make([]ttToken, 0, count)
	for i := 0; i < count; i++ {
		c := tt.Child(i)
		ct := c.Type(e.lang)
		if ct == nodeLineComment || ct == nodeBlockComment {
			continue
		}
		line := int(c.StartPoint().Row) + 1
		switch ct {
		case tokLShift:
			out = append(out,
				ttToken{node: c, kind: tokLT, text: tokLT, line: line},
				ttToken{node: c, kind: tokLT, text: tokLT, line: line, secondOfShift: true},
			)
		case tokRShift:
			out = append(out,
				ttToken{node: c, kind: tokGT, text: tokGT, line: line},
				ttToken{node: c, kind: tokGT, text: tokGT, line: line},
			)
		case nodeMetavariable:
			out = append(out, ttToken{node: c, kind: nodeMetavariable, text: c.Text(e.src), line: line, isMetaVar: true})
		case tokDollar:
			nextIdx := i + 1
			for nextIdx < count {
				nt := tt.Child(nextIdx).Type(e.lang)
				if nt != nodeLineComment && nt != nodeBlockComment {
					break
				}
				nextIdx++
			}
			if nextIdx < count && isPathToken(tt.Child(nextIdx).Type(e.lang)) {
				next := tt.Child(nextIdx)
				out = append(out, ttToken{
					node:      next,
					kind:      nodeMetavariable,
					text:      tokDollar + next.Text(e.src),
					line:      line,
					isMetaVar: true,
				})
				i = nextIdx
				continue
			}
			out = append(out, ttToken{node: c, kind: ct, text: c.Text(e.src), line: line})
		default:
			out = append(out, ttToken{node: c, kind: ct, text: c.Text(e.src), line: line})
		}
	}
	return out
}

func (e *extractor) recordTokenTreeUseTree(tokens []ttToken, prefix []string, leading bool, line int, scope *lexicalScope, inlineMod []string, skipSpan callSpan) {
	for _, branch := range splitTopLevelTokenComma(tokens) {
		e.recordTokenTreeUseBranch(branch, prefix, leading, line, scope, inlineMod, skipSpan)
	}
}

func (e *extractor) recordTokenTreeUseBranch(tokens []ttToken, prefix []string, leading bool, line int, scope *lexicalScope, inlineMod []string, skipSpan callSpan) {
	if len(tokens) == 0 {
		return
	}
	idx := 0
	branchLeading := leading
	if len(prefix) == 0 && tokens[idx].kind == tokColonColon {
		branchLeading = true
		idx++
	}
	segs, firstMetaVar, endedWithColonColon, nextIdx := collectTokenTreePath(tokens, idx, false)
	metaRoot := false
	if firstMetaVar && len(segs) > 0 {
		if segs[0] == kwDollarCrate && len(prefix) == 0 {
			segs[0] = kwCrate
			branchLeading = false
		} else {
			metaRoot = true
		}
	}
	if endedWithColonColon && nextIdx < len(tokens) && tokens[nextIdx].kind == nodeTokenTree {
		inner := e.flattenTokenTree(tokens[nextIdx].node)
		if len(inner) >= 2 && inner[0].kind == "{" && inner[len(inner)-1].kind == "}" {
			inner = inner[1 : len(inner)-1]
		}
		if !metaRoot {
			nextPrefix := append(append([]string(nil), prefix...), segs...)
			e.recordTokenTreeUseTree(inner, nextPrefix, branchLeading, tokens[nextIdx].line, scope, inlineMod, skipSpan)
		}
		return
	}
	if len(segs) == 0 && nextIdx < len(tokens) && tokens[nextIdx].kind == nodeTokenTree {
		inner := e.flattenTokenTree(tokens[nextIdx].node)
		if len(inner) >= 2 && inner[0].kind == "{" && inner[len(inner)-1].kind == "}" {
			inner = inner[1 : len(inner)-1]
		}
		e.recordTokenTreeUseTree(inner, prefix, branchLeading, tokens[nextIdx].line, scope, inlineMod, skipSpan)
		return
	}
	if metaRoot || len(segs) == 0 {
		return
	}
	if nextIdx < len(tokens) && tokens[nextIdx].kind == tokStar {
		wcSegs := append(append([]string(nil), prefix...), segs...)
		if len(wcSegs) >= 2 || (branchLeading && len(wcSegs) >= 1) {
			e.recordQualifiedCandidateWithSkip(wcSegs, branchLeading, line, scope, inlineMod, skipSpan)
		}
		return
	}
	full := resolveUseBranchSegments(prefix, segs)
	if len(full) >= 2 || (branchLeading && len(full) >= 1) {
		e.recordQualifiedCandidateWithSkip(full, branchLeading, line, scope, inlineMod, skipSpan)
	}
}

func (e *extractor) scanTokenSlice(tokens []ttToken, scope *lexicalScope, inlineMod []string, skipSpan callSpan) {
	for i := 0; i < len(tokens); {
		tok := tokens[i]
		if tok.kind == kwUse {
			semi := findTokenSemi(tokens, i+1)
			e.recordTokenTreeUseTree(tokens[i+1:semi], nil, false, tok.line, scope, inlineMod, tokenTreeUseSpan(tokens, i, semi))
			if semi < len(tokens) {
				i = semi + 1
			} else {
				i = len(tokens)
			}
			continue
		}
		if tok.kind == kwMod && i+2 < len(tokens) && (tokens[i+1].kind == nodeIdentifier || tokens[i+1].isMetaVar) &&
			isBraceTokenTree(tokens[i+2], e.lang) {
			nextInline := append(append([]string(nil), inlineMod...), stripRawIdent(tokens[i+1].text))
			e.scanTokenTreeInScope(tokens[i+2].node, newLexicalScope(nil, false), nextInline, true)
			i += 3
			continue
		}
		if tok.kind == nodeTokenTree || tok.kind == nodeTokenRepetition {
			e.scanTokenTree(tok.node, scope, inlineMod)
			i++
			continue
		}
		if tok.kind == nodeScopedIdentifier || tok.kind == nodeScopedTypeIdentifier {
			e.extractScopedPath(tok.node, scope, inlineMod)
			i++
			continue
		}
		if tok.kind == tokLT && isUFCSStart(tokens, i) {
			if next, ok := e.tryScanAnglePath(tokens, i, scope, inlineMod, skipSpan); ok {
				i = next
				continue
			}
			i++
			continue
		}
		leading := tok.kind == tokColonColon
		if !leading && !isTokenTreePathToken(tok) {
			i++
			continue
		}
		segs, firstMetaVar, endedWithColonColon, nextIdx := collectTokenTreePath(tokens, i, leading)
		e.recordTokenTreePath(segs, leading, firstMetaVar, tok.line, scope, inlineMod, skipSpan)
		if endedWithColonColon && len(segs) > 0 && nextIdx < len(tokens) && tokens[nextIdx].kind == tokLT {
			if next, ok := e.tryScanAnglePath(tokens, nextIdx, scope, inlineMod, skipSpan); ok {
				i = next
				continue
			}
		}
		if nextIdx > i {
			i = nextIdx
		} else {
			i++
		}
	}
}

func collectTokenTreePath(tokens []ttToken, start int, leading bool) (segs []string, firstMetaVar bool, endedWithColonColon bool, nextIdx int) {
	j := start
	if leading {
		j++
	}
	for j < len(tokens) {
		tok := tokens[j]
		if !isTokenTreePathToken(tok) {
			break
		}
		if len(segs) == 0 && tok.isMetaVar {
			firstMetaVar = true
		}
		segs = append(segs, tok.text)
		j++
		if j < len(tokens) && tokens[j].kind == tokColonColon {
			endedWithColonColon = true
			j++
			continue
		}
		endedWithColonColon = false
		break
	}
	return segs, firstMetaVar, endedWithColonColon, j
}

func (e *extractor) recordTokenTreePath(segs []string, leading, firstMetaVar bool, line int, scope *lexicalScope, inlineMod []string, skipSpan callSpan) {
	if len(segs) == 0 {
		return
	}
	if firstMetaVar {
		if segs[0] != kwDollarCrate {
			return
		}
		segs[0] = kwCrate
		leading = false
	}
	if len(segs) >= 2 || (leading && len(segs) >= 1) {
		e.recordQualifiedCandidateWithSkip(segs, leading, line, scope, inlineMod, skipSpan)
	}
}

func (e *extractor) tryScanAnglePath(tokens []ttToken, start int, scope *lexicalScope, inlineMod []string, skipSpan callSpan) (int, bool) {
	end, ok := findAngleGroupEnd(tokens, start)
	if !ok || end+1 >= len(tokens) || tokens[end+1].kind != tokColonColon {
		return 0, false
	}
	e.scanTokenSlice(tokens[start+1:end], scope, inlineMod, skipSpan)
	return e.consumePathContinuation(tokens, end+1, scope, inlineMod, skipSpan), true
}

func (e *extractor) consumePathContinuation(tokens []ttToken, start int, scope *lexicalScope, inlineMod []string, skipSpan callSpan) int {
	k := start
	for k < len(tokens) && tokens[k].kind == tokColonColon {
		k++
		if k >= len(tokens) {
			break
		}
		if tokens[k].kind == tokLT {
			end, ok := findAngleGroupEnd(tokens, k)
			if !ok {
				return k
			}
			e.scanTokenSlice(tokens[k+1:end], scope, inlineMod, skipSpan)
			k = end + 1
			continue
		}
		if isTokenTreePathToken(tokens[k]) {
			k++
			continue
		}
		break
	}
	return k
}

func isAngleTypePrefix(kind string) bool {
	switch kind {
	case tokLT, tokComma, "=", "->", "+", kwAs, "&", tokAndAnd, ":", kwDyn, kwImpl, "(", "[":
		return true
	}
	return false
}

func findAngleGroupEnd(tokens []ttToken, start int) (int, bool) {
	depth := 1
	for k := start + 1; k < len(tokens); k++ {
		kind := tokens[k].kind
		if kind == tokLT {
			depth++
			continue
		}
		if kind == tokGT {
			depth--
			if depth == 0 {
				return k, true
			}
			continue
		}
		if kind == tokAndAnd {
			if !isAngleTypePrefix(tokens[k-1].kind) {
				return 0, false
			}
			continue
		}
		if isDisallowedInsideAngleGroup(kind) {
			return 0, false
		}
	}
	return 0, false
}

func isUFCSStart(tokens []ttToken, idx int) bool {
	if idx == 0 {
		return true
	}
	if tokens[idx].secondOfShift {
		return false
	}
	prev := tokens[idx-1]
	if prev.kind == nodeTokenTree {
		return (idx >= 2 && tokens[idx-2].kind == tokHash) || (idx >= 3 && tokens[idx-3].kind == tokHash && tokens[idx-2].kind == tokBang)
	}
	switch prev.kind {
	case "(", "[", "{",
		tokComma, tokSemi, ":", "=>", "->", "=",
		"+", "-", tokStar, "/", "%", "&", "|", "^", tokBang,
		tokAndAnd, "||", "==", "!=", tokLT, "<=", tokGT, ">=",
		"+=", "-=", "*=", "/=", "%=", "&=", "|=", "^=", "<<=", ">>=",
		"..", "..=", "@",
		kwAs, "return", "break", "yield", kwIf, kwElse, kwWhile, kwFor, "in",
		kwMatch, kwLet, declKindConst, kwStatic, "mut", "ref", "move", kwAsync,
		"await", kwUnsafe, "box", kwDyn, kwImpl, "where", nodeType, kwPub:
		return true
	}
	return false
}

func isDisallowedInsideAngleGroup(kind string) bool {
	switch kind {
	case tokSemi, "||", "==", "!=", "<=", ">=", "=>",
		"+=", "-=", "*=", "/=", "%=", "&=", "|=", "^=", "<<=", ">>=",
		kwLet, kwIf, kwElse, kwMatch, kwWhile, kwLoop, "return", "break", "continue",
		declKindStruct, declKindEnum, nodeTrait, kwMod, kwUse:
		return true
	}
	return false
}

func isTokenTreePathToken(tok ttToken) bool {
	return tok.isMetaVar || isPathToken(tok.kind)
}

func isPathToken(nodeType string) bool {
	switch nodeType {
	case nodeIdentifier, nodeTypeIdentifier, nodePrimType, kwCrate, kwSuper, kwSelf:
		return true
	}
	return false
}

type cfgTruth uint8

const (
	cfgUnknown cfgTruth = iota
	cfgTrue
	cfgFalse
)

func hasInnerCfgTest(container *gotreesitter.Node, lang *gotreesitter.Language, src []byte) bool {
	return hasInnerCfgExcluded(container, lang, src, false)
}

func hasInnerCfgExcludedInTest(container *gotreesitter.Node, lang *gotreesitter.Language, src []byte) bool {
	return hasInnerCfgExcluded(container, lang, src, true)
}

func hasInnerCfgExcluded(container *gotreesitter.Node, lang *gotreesitter.Language, src []byte, testMode bool) bool {
	for i := 0; i < container.NamedChildCount(); i++ {
		child := container.NamedChild(i)
		if child.Type(lang) == nodeInnerAttributeItem && isCfgExcluded(child, lang, src, testMode) {
			return true
		}
	}
	return false
}

func (e *extractor) isCfgTestAttribute(attrItem *gotreesitter.Node) bool {
	return isCfgTestItem(attrItem, e.lang, e.src)
}

func isCfgTestItem(attrItem *gotreesitter.Node, lang *gotreesitter.Language, src []byte) bool {
	return isCfgExcluded(attrItem, lang, src, false)
}

func isCfgExcludedInTest(attrItem *gotreesitter.Node, lang *gotreesitter.Language, src []byte) bool {
	return isCfgExcluded(attrItem, lang, src, true)
}

func isCfgExcluded(attrItem *gotreesitter.Node, lang *gotreesitter.Language, src []byte, testMode bool) bool {
	for i := 0; i < attrItem.NamedChildCount(); i++ {
		attr := attrItem.NamedChild(i)
		if attr.Type(lang) != nodeAttribute || attr.NamedChildCount() == 0 {
			continue
		}
		head := attr.NamedChild(0)
		if head.Type(lang) != nodeIdentifier {
			continue
		}
		args := attr.ChildByFieldName("arguments", lang)
		if args == nil {
			continue
		}
		switch head.Text(src) {
		case kwCfg:
			clauses := splitTokenTreeClauses(args, lang)
			if len(clauses) == 1 && evalCfgPred(clauses[0], lang, src, testMode) == cfgFalse {
				return true
			}
		case kwCfgAttr:
			if evalCfgAttrExcluded(args, lang, src, testMode) {
				return true
			}
		}
	}
	return false
}

func evalCfgAttrExcluded(args *gotreesitter.Node, lang *gotreesitter.Language, src []byte, testMode bool) bool {
	clauses := splitTokenTreeClauses(args, lang)
	if len(clauses) < 2 || evalCfgPred(clauses[0], lang, src, testMode) != cfgTrue {
		return false
	}
	for _, cl := range clauses[1:] {
		if len(cl) != 2 || cl[0].Type(lang) != nodeIdentifier || cl[1].Type(lang) != nodeTokenTree {
			continue
		}
		switch cl[0].Text(src) {
		case kwCfg:
			sub := splitTokenTreeClauses(cl[1], lang)
			if len(sub) == 1 && evalCfgPred(sub[0], lang, src, testMode) == cfgFalse {
				return true
			}
		case kwCfgAttr:
			if evalCfgAttrExcluded(cl[1], lang, src, testMode) {
				return true
			}
		}
	}
	return false
}

// evalCfgPred evaluates a #[cfg(...)] predicate under production (testMode=false)
// or test (testMode=true) compilation using 3-valued logic so unknown target/feature
// predicates remain uncertain without guessing.
func evalCfgPred(nodes []*gotreesitter.Node, lang *gotreesitter.Language, src []byte, testMode bool) cfgTruth {
	if len(nodes) == 1 && nodes[0].Type(lang) == nodeIdentifier {
		if stripRawIdent(nodes[0].Text(src)) == kwTest {
			if testMode {
				return cfgTrue
			}
			return cfgFalse
		}
		return cfgUnknown
	}
	if len(nodes) != 2 || nodes[0].Type(lang) != nodeIdentifier || nodes[1].Type(lang) != nodeTokenTree {
		return cfgUnknown
	}
	subClauses := splitTokenTreeClauses(nodes[1], lang)
	switch nodes[0].Text(src) {
	case "not":
		if len(subClauses) != 1 {
			return cfgUnknown
		}
		switch evalCfgPred(subClauses[0], lang, src, testMode) {
		case cfgTrue:
			return cfgFalse
		case cfgFalse:
			return cfgTrue
		default:
			return cfgUnknown
		}
	case "all":
		return evalCfgAll(subClauses, lang, src, testMode)
	case "any":
		return evalCfgAny(subClauses, lang, src, testMode)
	}
	return cfgUnknown
}

func evalCfgAll(subClauses [][]*gotreesitter.Node, lang *gotreesitter.Language, src []byte, testMode bool) cfgTruth {
	allTrue := true
	for _, sub := range subClauses {
		v := evalCfgPred(sub, lang, src, testMode)
		if v == cfgFalse {
			return cfgFalse
		}
		if v != cfgTrue {
			allTrue = false
		}
	}
	if allTrue {
		return cfgTrue
	}
	return cfgUnknown
}

func evalCfgAny(subClauses [][]*gotreesitter.Node, lang *gotreesitter.Language, src []byte, testMode bool) cfgTruth {
	allFalse := true
	for _, sub := range subClauses {
		v := evalCfgPred(sub, lang, src, testMode)
		if v == cfgTrue {
			return cfgTrue
		}
		if v != cfgFalse {
			allFalse = false
		}
	}
	if allFalse {
		return cfgFalse
	}
	return cfgUnknown
}

func splitTokenTreeClauses(tt *gotreesitter.Node, lang *gotreesitter.Language) [][]*gotreesitter.Node {
	var out [][]*gotreesitter.Node
	var cur []*gotreesitter.Node
	for i := 0; i < tt.ChildCount(); i++ {
		c := tt.Child(i)
		t := c.Type(lang)
		if t == "(" || t == ")" || t == nodeLineComment || t == nodeBlockComment {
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

func cfgAnd(a, b cfgTruth) cfgTruth {
	if a == cfgFalse || b == cfgFalse {
		return cfgFalse
	}
	if a == cfgTrue && b == cfgTrue {
		return cfgTrue
	}
	return cfgUnknown
}

func (e *extractor) modPathAttribute(attrItem *gotreesitter.Node) (path string, hasUncond bool, condPaths []string) {
	for i := 0; i < attrItem.NamedChildCount(); i++ {
		attr := attrItem.NamedChild(i)
		if attr.Type(e.lang) != nodeAttribute || attr.NamedChildCount() < 1 {
			continue
		}
		head := attr.NamedChild(0)
		if head.Type(e.lang) != nodeIdentifier {
			continue
		}
		switch head.Text(e.src) {
		case kwPath:
			if attr.NamedChildCount() < 2 {
				continue
			}
			hasUncond = true
			if p, ok := unquoteRustStringLiteral(attr.NamedChild(1), e.lang, e.src); ok {
				path = p
			} else {
				path = ""
			}
		case kwCfgAttr:
			args := attr.ChildByFieldName("arguments", e.lang)
			if args == nil {
				continue
			}
			p, u, cp := e.cfgAttrModPaths(args, cfgTrue)
			if u {
				hasUncond = true
				path = p
			}
			condPaths = append(condPaths, cp...)
		}
	}
	return path, hasUncond, condPaths
}

func (e *extractor) cfgAttrModPaths(args *gotreesitter.Node, outerPred cfgTruth) (path string, hasUncond bool, condPaths []string) {
	clauses := splitTokenTreeClauses(args, e.lang)
	if len(clauses) < 2 {
		return "", false, nil
	}
	pred := cfgAnd(outerPred, evalCfgPred(clauses[0], e.lang, e.src, false))
	if pred == cfgFalse {
		return "", false, nil
	}
	for _, cl := range clauses[1:] {
		if p, ok, matched := e.parseCfgPathClause(cl); matched {
			path, hasUncond, condPaths = recordCfgPathResult(pred, p, ok, path, hasUncond, condPaths)
			continue
		}
		if len(cl) == 2 && cl[0].Type(e.lang) == nodeIdentifier && cl[0].Text(e.src) == kwCfgAttr && cl[1].Type(e.lang) == nodeTokenTree {
			p, u, cp := e.cfgAttrModPaths(cl[1], pred)
			if u {
				hasUncond = true
				path = p
			}
			condPaths = append(condPaths, cp...)
		}
	}
	return path, hasUncond, condPaths
}

func (e *extractor) parseCfgPathClause(cl []*gotreesitter.Node) (string, bool, bool) {
	if len(cl) < 2 || cl[0].Type(e.lang) != nodeIdentifier || cl[0].Text(e.src) != kwPath || cl[1].Text(e.src) != "=" {
		return "", false, false
	}
	if len(cl) != 3 {
		return "", false, true
	}
	parsed, ok := unquoteRustStringLiteral(cl[2], e.lang, e.src)
	return parsed, ok, true
}

func recordCfgPathResult(pred cfgTruth, parsed string, ok bool, curPath string, hasUncond bool, condPaths []string) (string, bool, []string) {
	if pred == cfgTrue {
		if ok {
			return parsed, true, condPaths
		}
		return "", true, condPaths
	}
	if ok {
		condPaths = append(condPaths, parsed)
	}
	return curPath, hasUncond, condPaths
}

func unquoteRustStringLiteral(val *gotreesitter.Node, lang *gotreesitter.Language, src []byte) (string, bool) {
	if val == nil {
		return "", false
	}
	raw := val.Text(src)
	switch val.Type(lang) {
	case "raw_string_literal":
		return unquoteRawRustString(raw)
	case "string_literal":
		return unquoteRegularRustString(raw)
	default:
		return "", false
	}
}

func unquoteRawRustString(raw string) (string, bool) {
	if len(raw) < 3 || raw[0] != 'r' {
		return "", false
	}
	hashes := 0
	for 1+hashes < len(raw) && raw[1+hashes] == '#' {
		hashes++
	}
	openQuote := 1 + hashes
	closeQuote := len(raw) - 1 - hashes
	if openQuote >= closeQuote || raw[openQuote] != '"' || raw[closeQuote] != '"' {
		return "", false
	}
	for i := closeQuote + 1; i < len(raw); i++ {
		if raw[i] != '#' {
			return "", false
		}
	}
	return raw[openQuote+1 : closeQuote], true
}

func unquoteRegularRustString(raw string) (string, bool) {
	if len(raw) < 2 || raw[0] != '"' || raw[len(raw)-1] != '"' {
		return "", false
	}
	inner := raw[1 : len(raw)-1]
	if !strings.ContainsRune(inner, '\\') {
		return inner, true
	}
	var b strings.Builder
	for i := 0; i < len(inner); {
		if inner[i] != '\\' {
			b.WriteByte(inner[i])
			i++
			continue
		}
		i++
		if i >= len(inner) {
			return "", false
		}
		switch inner[i] {
		case '\\', '"', '\'':
			b.WriteByte(inner[i])
			i++
		case 'n':
			b.WriteByte('\n')
			i++
		case 'r':
			b.WriteByte('\r')
			i++
		case 't':
			b.WriteByte('\t')
			i++
		case '0':
			b.WriteByte(0)
			i++
		case '\n', '\r':
			for i < len(inner) && (inner[i] == ' ' || inner[i] == '\t' || inner[i] == '\n' || inner[i] == '\r') {
				i++
			}
		case 'x':
			v, next, ok := parseHexN(inner, i+1, 2)
			if !ok || v > 0x7f {
				return "", false
			}
			b.WriteByte(byte(v))
			i = next
		case 'u':
			if i+1 >= len(inner) || inner[i+1] != '{' {
				return "", false
			}
			endRel := strings.IndexByte(inner[i+2:], '}')
			if endRel <= 0 || endRel > 6 {
				return "", false
			}
			v, next, ok := parseHexN(inner, i+2, endRel)
			if !ok || next != i+2+endRel || v > 0x10ffff || (v >= 0xd800 && v <= 0xdfff) {
				return "", false
			}
			b.WriteRune(rune(v))
			i = next + 1
		default:
			return "", false
		}
	}
	return b.String(), true
}

func parseHexN(s string, start, count int) (uint32, int, bool) {
	if start+count > len(s) || count == 0 {
		return 0, 0, false
	}
	var v uint32
	for j := 0; j < count; j++ {
		c := s[start+j]
		var d uint32
		switch {
		case c >= '0' && c <= '9':
			d = uint32(c - '0')
		case c >= 'a' && c <= 'f':
			d = uint32(c-'a') + 10
		case c >= 'A' && c <= 'F':
			d = uint32(c-'A') + 10
		default:
			return 0, 0, false
		}
		v = v*16 + d
	}
	return v, start + count, true
}
