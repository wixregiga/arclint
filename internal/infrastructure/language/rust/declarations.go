package rust

import (
	"strconv"
	"strings"

	"github.com/odvcencio/gotreesitter"

	"github.com/wixregiga/arclint/internal/domain/conformance"
)

const (
	declKindStruct    = "struct"
	declKindEnum      = "enum"
	declKindInterface = "interface"
	declKindType      = "type"
	declKindFunc      = "func"
	declKindMethod    = "method"
	declKindField     = "field"
	declKindConst     = "const"
	declKindVar       = "var"

	nodeStructItem         = "struct_item"
	nodeEnumItem           = "enum_item"
	nodeEnumVariant        = "enum_variant"
	nodeTraitItem          = "trait_item"
	nodeTypeItem           = "type_item"
	nodeConstItem          = "const_item"
	nodeStaticItem         = "static_item"
	nodeFunctionItem       = "function_item"
	nodeFunctionSigItem    = "function_signature_item"
	nodeImplItem           = "impl_item"
	nodeModItem            = "mod_item"
	nodeVisibilityModifier = "visibility_modifier"
	nodeFunctionModifiers  = "function_modifiers"
	nodeTypeParameters     = "type_parameters"
	nodeWhereClause        = "where_clause"
	nodeCallExpression     = "call_expression"
	nodeGenericFunction    = "generic_function"
	nodeFieldExpression    = "field_expression"
	nodeDeclarationList    = "declaration_list"
	nodeOrderedFieldList   = "ordered_field_declaration_list"
	nodeFieldDeclList      = "field_declaration_list"
	nodeFieldDeclaration   = "field_declaration"
	nodeReturnType         = "return_type"
	nodeSelfParameter      = "self_parameter"
	nodeParameter          = "parameter"
	nodeVariadicParameter  = "variadic_parameter"
	nodeType               = "type"
	nodeTrait              = "trait"
	nodeBody               = "body"
	nodePattern            = "pattern"
	nodeName               = "name"
)

type declNodeMeta struct {
	declIndex     int
	modPath       string
	node          *gotreesitter.Node
	typeNode      *gotreesitter.Node
	cratePrefixed bool
	typeParams    *gotreesitter.Node
	whereNode     *gotreesitter.Node
	boundsNode    *gotreesitter.Node
	returnNode    *gotreesitter.Node
	isAsync       bool
	implOwnerIdx  int // index into impls when method belongs to an impl block; -1 otherwise
	traitOwnerIdx int // index into items when method belongs to a trait block; -1 otherwise
}

type callNodeMeta struct {
	callIndex    int
	node         *gotreesitter.Node
	fnNode       *gotreesitter.Node // enclosing function_item node (for local variable types)
	fnMetaIdx    int                // index into declMetas for enclosing func/method; -1 if unavailable
	modPath      string
	implBlockIdx int // index into impls when inside an impl method; -1 otherwise
}

type implMeta struct {
	modPath    string
	ownerName  string
	selfNode   *gotreesitter.Node
	traitNode  *gotreesitter.Node
	typeParams *gotreesitter.Node
	whereNode  *gotreesitter.Node
	methodIdxs []int // indices into fileDeclFacts.decls
}

type itemMeta struct {
	kind       string
	name       string
	modPath    string
	declIndex  int
	node       *gotreesitter.Node
	typeParams *gotreesitter.Node
	whereNode  *gotreesitter.Node
	boundsNode *gotreesitter.Node
	targetNode *gotreesitter.Node // rhs for type_item
	fieldIdxs  []int              // field decl indices for struct_item
	methodIdxs []int              // signature/default method decl indices for trait_item
}

type fileDeclFacts struct {
	decls     []conformance.Declaration
	calls     []conformance.Call
	tests     []conformance.DeclaredTest
	declMetas []declNodeMeta
	callMetas []callNodeMeta
	impls     []implMeta
	items     []itemMeta
}

func extractFileDeclFacts(pf parsedFile, wantDecls, wantCalls bool) fileDeclFacts {
	var out fileDeclFacts
	if pf.root == nil || pf.lang == nil {
		return out
	}
	w := &declWalker{
		lang:      pf.lang,
		src:       pf.src,
		wantCalls: wantCalls,
		out:       &out,
	}
	// Always collect #[test] declarations across the full AST (including #[cfg(test)]).
	if wantDecls {
		w.walkTests(pf.root, "")
	}
	// Production declarations and calls omit #[cfg(test)] scopes.
	if !pf.testOnly {
		w.walkContainer(pf.root, "")
	}
	return out
}

type declWalker struct {
	lang      *gotreesitter.Language
	src       []byte
	wantCalls bool
	out       *fileDeclFacts
}

// walkTests walks every container including #[cfg(test)] items and #![cfg(test)]
// modules so verified_by checks can verify #[test] declarations inside them.
func (w *declWalker) walkTests(container *gotreesitter.Node, modPath string) {
	items := collectAnnotatedNodes(container, w.lang, w.src)
	for _, it := range items {
		if it.node == nil || hasCfgExcludedAttrInTest(it.attrs, w.lang, w.src) {
			continue
		}
		switch it.node.Type(w.lang) {
		case nodeModItem:
			body := it.node.ChildByFieldName(nodeBody, w.lang)
			if body == nil || hasInnerCfgExcludedInTest(body, w.lang, w.src) {
				continue
			}
			nm := it.node.ChildByFieldName(nodeName, w.lang)
			if nm == nil {
				continue
			}
			w.walkTests(body, joinModPath(modPath, stripRawIdent(nm.Text(w.src))))
		case nodeFunctionItem:
			if !hasTestAttrInTestMode(it.attrs, w.lang, w.src) {
				continue
			}
			nm := it.node.ChildByFieldName(nodeName, w.lang)
			if nm == nil {
				continue
			}
			w.out.tests = append(w.out.tests, conformance.DeclaredTest{
				Name:      stripRawIdent(nm.Text(w.src)),
				Module:    modPath,
				StartLine: int(it.node.StartPoint().Row) + 1,
				Generic:   it.node.ChildByFieldName(nodeTypeParameters, w.lang) != nil,
			})
		}
	}
}

func hasCfgExcludedAttrInTest(attrs []*gotreesitter.Node, lang *gotreesitter.Language, src []byte) bool {
	for _, attr := range attrs {
		if isCfgExcludedInTest(attr, lang, src) {
			return true
		}
	}
	return false
}

func joinModPath(prefix, name string) string {
	if prefix == "" {
		return name
	}
	if name == "" {
		return prefix
	}
	return prefix + "::" + name
}

func collectAnnotatedNodes(container *gotreesitter.Node, lang *gotreesitter.Language, src []byte) []annotatedItem {
	ex := &extractor{lang: lang, src: src}
	return ex.collectAnnotatedItems(container)
}

func hasTestAttr(attrs []*gotreesitter.Node, lang *gotreesitter.Language, src []byte) bool {
	return hasTestAttrMode(attrs, lang, src, false)
}

func hasTestAttrInTestMode(attrs []*gotreesitter.Node, lang *gotreesitter.Language, src []byte) bool {
	return hasTestAttrMode(attrs, lang, src, true)
}

func hasTestAttrMode(attrs []*gotreesitter.Node, lang *gotreesitter.Language, src []byte, includeCfgAttr bool) bool {
	for _, attrItem := range attrs {
		if isTestAttrItem(attrItem, lang, src, includeCfgAttr) {
			return true
		}
	}
	return false
}

func isTestAttrItem(attrItem *gotreesitter.Node, lang *gotreesitter.Language, src []byte, includeCfgAttr bool) bool {
	for i := 0; i < attrItem.NamedChildCount(); i++ {
		attr := attrItem.NamedChild(i)
		if attr.Type(lang) != nodeAttribute || attr.NamedChildCount() == 0 {
			continue
		}
		head := attr.NamedChild(0)
		switch head.Type(lang) {
		case nodeIdentifier:
			name := stripRawIdent(head.Text(src))
			if isTestAttrName(name) {
				return true
			}
			if includeCfgAttr && name == kwCfgAttr {
				if args := attr.ChildByFieldName("arguments", lang); args != nil && cfgAttrHasTest(args, lang, src) {
					return true
				}
			}
		case nodeScopedIdentifier:
			if nm := head.ChildByFieldName(nodeName, lang); nm != nil && isTestAttrName(stripRawIdent(nm.Text(src))) {
				return true
			}
		}
	}
	return false
}

func cfgAttrHasTest(args *gotreesitter.Node, lang *gotreesitter.Language, src []byte) bool {
	clauses := splitTokenTreeClauses(args, lang)
	if len(clauses) < 2 || evalCfgPred(clauses[0], lang, src, true) != cfgTrue {
		return false
	}
	for _, cl := range clauses[1:] {
		if testAttrClauseMatches(cl, lang, src) {
			return true
		}
	}
	return false
}

func testAttrClauseMatches(cl []*gotreesitter.Node, lang *gotreesitter.Language, src []byte) bool {
	if len(cl) == 0 {
		return false
	}
	if len(cl) >= 2 && cl[0].Type(lang) == nodeIdentifier && cl[0].Text(src) == kwCfgAttr && cl[len(cl)-1].Type(lang) == nodeTokenTree {
		return cfgAttrHasTest(cl[len(cl)-1], lang, src)
	}
	if len(cl) > 1 && cl[len(cl)-1].Type(lang) == nodeTokenTree {
		cl = cl[:len(cl)-1]
	}
	if len(cl) == 1 {
		n := cl[0]
		switch n.Type(lang) {
		case nodeIdentifier:
			return isTestAttrName(stripRawIdent(n.Text(src)))
		case nodeScopedIdentifier:
			if nm := n.ChildByFieldName(nodeName, lang); nm != nil {
				return isTestAttrName(stripRawIdent(nm.Text(src)))
			}
		}
		return false
	}
	last := cl[len(cl)-1]
	return last.Type(lang) == nodeIdentifier && isTestAttrName(stripRawIdent(last.Text(src)))
}

func isTestAttrName(name string) bool {
	return name == kwTest || name == "rstest"
}

func (w *declWalker) walkContainer(container *gotreesitter.Node, modPath string) {
	items := collectAnnotatedNodes(container, w.lang, w.src)
	for _, it := range items {
		if it.cfgTest || it.node == nil {
			continue
		}
		w.visitTopItem(it.node, modPath)
	}
}

func (w *declWalker) visitTopItem(n *gotreesitter.Node, modPath string) {
	switch n.Type(w.lang) {
	case nodeModItem:
		body := n.ChildByFieldName(nodeBody, w.lang)
		if body == nil || hasInnerCfgTest(body, w.lang, w.src) {
			return
		}
		if nm := n.ChildByFieldName(nodeName, w.lang); nm != nil {
			w.walkContainer(body, joinModPath(modPath, stripRawIdent(nm.Text(w.src))))
		}
	case nodeStructItem:
		w.visitStructItem(n, modPath)
	case nodeEnumItem:
		w.visitEnumItem(n, modPath)
	case nodeTraitItem:
		w.visitTraitItem(n, modPath)
	case nodeTypeItem:
		w.visitTypeItem(n, modPath)
	case nodeConstItem:
		w.visitConstOrStatic(n, declKindConst, modPath)
	case nodeStaticItem:
		w.visitConstOrStatic(n, declKindVar, modPath)
	case nodeFunctionItem:
		w.visitFunctionItem(n, modPath, "", false, -1, -1)
	case nodeImplItem:
		w.visitImplItem(n, modPath)
	}
}

func (w *declWalker) addDecl(decl conformance.Declaration, meta declNodeMeta) int {
	idx := len(w.out.decls)
	w.out.decls = append(w.out.decls, decl)
	meta.declIndex = idx
	w.out.declMetas = append(w.out.declMetas, meta)
	return idx
}

func (w *declWalker) visitStructItem(n *gotreesitter.Node, modPath string) {
	nm := n.ChildByFieldName(nodeName, w.lang)
	if nm == nil {
		return
	}
	name := nm.Text(w.src)
	typeParams := n.ChildByFieldName(nodeTypeParameters, w.lang)
	whereNode := findChildOfType(n, nodeWhereClause, w.lang)
	declIdx := w.addDecl(conformance.Declaration{
		Kind:      declKindStruct,
		Name:      name,
		Exported:  hasVisibilityModifier(n, w.lang),
		Generic:   typeParams != nil,
		StartLine: int(n.StartPoint().Row) + 1,
		EndLine:   int(n.EndPoint().Row) + 1,
	}, declNodeMeta{
		modPath:       modPath,
		node:          n,
		typeParams:    typeParams,
		whereNode:     whereNode,
		implOwnerIdx:  -1,
		traitOwnerIdx: -1,
	})
	item := itemMeta{
		kind:       declKindStruct,
		name:       name,
		modPath:    modPath,
		declIndex:  declIdx,
		node:       n,
		typeParams: typeParams,
		whereNode:  whereNode,
	}
	if body := n.ChildByFieldName(nodeBody, w.lang); body != nil {
		item.fieldIdxs = w.extractStructFields(body, name, modPath)
	}
	w.out.items = append(w.out.items, item)
}

func (w *declWalker) extractStructFields(body *gotreesitter.Node, owner, modPath string) []int {
	return w.extractFieldList(body, owner, "", modPath, false)
}

func (w *declWalker) extractEnumVariantFields(enumBody *gotreesitter.Node, owner, modPath string, exported bool) []int {
	var idxs []int
	for _, it := range collectAnnotatedNodes(enumBody, w.lang, w.src) {
		if it.cfgTest || it.node == nil || it.node.Type(w.lang) != nodeEnumVariant {
			continue
		}
		vNameNode := it.node.ChildByFieldName(nodeName, w.lang)
		vBody := it.node.ChildByFieldName(nodeBody, w.lang)
		if vNameNode == nil || vBody == nil {
			continue
		}
		idxs = append(idxs, w.extractFieldList(vBody, owner, vNameNode.Text(w.src)+".", modPath, exported)...)
	}
	return idxs
}

func (w *declWalker) extractFieldList(body *gotreesitter.Node, owner, namePrefix, modPath string, inheritExported bool) []int {
	var idxs []int
	switch body.Type(w.lang) {
	case nodeFieldDeclList:
		items := collectAnnotatedNodes(body, w.lang, w.src)
		for _, it := range items {
			if it.cfgTest || it.node == nil || it.node.Type(w.lang) != nodeFieldDeclaration {
				continue
			}
			f := it.node
			nm := f.ChildByFieldName(nodeName, w.lang)
			if nm == nil {
				continue
			}
			typeNode := f.ChildByFieldName(nodeType, w.lang)
			idx := w.addDecl(conformance.Declaration{
				Kind:      declKindField,
				Name:      namePrefix + nm.Text(w.src),
				Owner:     owner,
				Exported:  inheritExported || hasVisibilityModifier(f, w.lang),
				StartLine: int(f.StartPoint().Row) + 1,
				EndLine:   int(f.EndPoint().Row) + 1,
			}, declNodeMeta{
				modPath:       modPath,
				node:          f,
				typeNode:      typeNode,
				implOwnerIdx:  -1,
				traitOwnerIdx: -1,
			})
			idxs = append(idxs, idx)
		}
	case nodeOrderedFieldList:
		tupleIdx := 0
		for _, f := range collectOrderedFields(body, w.lang, w.src) {
			if f.cfgTest || f.typeNode == nil {
				continue
			}
			idx := w.addDecl(conformance.Declaration{
				Kind:      declKindField,
				Name:      namePrefix + strconv.Itoa(tupleIdx),
				Owner:     owner,
				Exported:  inheritExported || f.visNode != nil,
				StartLine: int(f.typeNode.StartPoint().Row) + 1,
				EndLine:   int(f.typeNode.EndPoint().Row) + 1,
			}, declNodeMeta{
				modPath:       modPath,
				node:          f.typeNode,
				typeNode:      f.typeNode,
				cratePrefixed: f.cratePrefixed,
				implOwnerIdx:  -1,
				traitOwnerIdx: -1,
			})
			idxs = append(idxs, idx)
			tupleIdx++
		}
	}
	return idxs
}

func (w *declWalker) visitEnumItem(n *gotreesitter.Node, modPath string) {
	nm := n.ChildByFieldName(nodeName, w.lang)
	if nm == nil {
		return
	}
	name := nm.Text(w.src)
	exported := hasVisibilityModifier(n, w.lang)
	typeParams := n.ChildByFieldName(nodeTypeParameters, w.lang)
	whereNode := findChildOfType(n, nodeWhereClause, w.lang)
	declIdx := w.addDecl(conformance.Declaration{
		Kind:      declKindEnum,
		Name:      name,
		Exported:  exported,
		Generic:   typeParams != nil,
		StartLine: int(n.StartPoint().Row) + 1,
		EndLine:   int(n.EndPoint().Row) + 1,
	}, declNodeMeta{
		modPath:       modPath,
		node:          n,
		typeParams:    typeParams,
		whereNode:     whereNode,
		implOwnerIdx:  -1,
		traitOwnerIdx: -1,
	})
	item := itemMeta{
		kind:       declKindEnum,
		name:       name,
		modPath:    modPath,
		declIndex:  declIdx,
		node:       n,
		typeParams: typeParams,
		whereNode:  whereNode,
	}
	if body := n.ChildByFieldName(nodeBody, w.lang); body != nil {
		item.fieldIdxs = w.extractEnumVariantFields(body, name, modPath, exported)
	}
	w.out.items = append(w.out.items, item)
}

func (w *declWalker) visitTraitItem(n *gotreesitter.Node, modPath string) {
	nm := n.ChildByFieldName(nodeName, w.lang)
	if nm == nil {
		return
	}
	name := nm.Text(w.src)
	exported := hasVisibilityModifier(n, w.lang)
	typeParams := n.ChildByFieldName(nodeTypeParameters, w.lang)
	whereNode := findChildOfType(n, nodeWhereClause, w.lang)
	boundsNode := n.ChildByFieldName("bounds", w.lang)
	declIdx := w.addDecl(conformance.Declaration{
		Kind:      declKindInterface,
		Name:      name,
		Exported:  exported,
		Generic:   typeParams != nil,
		StartLine: int(n.StartPoint().Row) + 1,
		EndLine:   int(n.EndPoint().Row) + 1,
	}, declNodeMeta{
		modPath:       modPath,
		node:          n,
		typeParams:    typeParams,
		whereNode:     whereNode,
		boundsNode:    boundsNode,
		implOwnerIdx:  -1,
		traitOwnerIdx: -1,
	})
	itemIdx := len(w.out.items)
	item := itemMeta{
		kind:       declKindInterface,
		name:       name,
		modPath:    modPath,
		declIndex:  declIdx,
		node:       n,
		typeParams: typeParams,
		whereNode:  whereNode,
		boundsNode: boundsNode,
	}
	if body := n.ChildByFieldName(nodeBody, w.lang); body != nil {
		for _, it := range collectAnnotatedNodes(body, w.lang, w.src) {
			if it.cfgTest || it.node == nil {
				continue
			}
			switch it.node.Type(w.lang) {
			case nodeFunctionSigItem, nodeFunctionItem:
				mIdx := w.visitFunctionItem(it.node, modPath, name, exported, -1, itemIdx)
				if mIdx >= 0 {
					item.methodIdxs = append(item.methodIdxs, mIdx)
				}
			}
		}
	}
	w.out.items = append(w.out.items, item)
}

func (w *declWalker) visitTypeItem(n *gotreesitter.Node, modPath string) {
	nm := n.ChildByFieldName(nodeName, w.lang)
	if nm == nil {
		return
	}
	name := nm.Text(w.src)
	typeParams := n.ChildByFieldName(nodeTypeParameters, w.lang)
	whereNode := findChildOfType(n, nodeWhereClause, w.lang)
	targetNode := n.ChildByFieldName(nodeType, w.lang)
	declIdx := w.addDecl(conformance.Declaration{
		Kind:      declKindType,
		Name:      name,
		Exported:  hasVisibilityModifier(n, w.lang),
		Generic:   typeParams != nil,
		StartLine: int(n.StartPoint().Row) + 1,
		EndLine:   int(n.EndPoint().Row) + 1,
	}, declNodeMeta{
		modPath:       modPath,
		node:          n,
		typeNode:      targetNode,
		typeParams:    typeParams,
		whereNode:     whereNode,
		implOwnerIdx:  -1,
		traitOwnerIdx: -1,
	})
	w.out.items = append(w.out.items, itemMeta{
		kind:       declKindType,
		name:       name,
		modPath:    modPath,
		declIndex:  declIdx,
		node:       n,
		typeParams: typeParams,
		whereNode:  whereNode,
		targetNode: targetNode,
	})
}

func (w *declWalker) visitConstOrStatic(n *gotreesitter.Node, kind, modPath string) {
	nm := n.ChildByFieldName(nodeName, w.lang)
	if nm == nil {
		return
	}
	name := nm.Text(w.src)
	declIdx := w.addDecl(conformance.Declaration{
		Kind:      kind,
		Name:      name,
		Exported:  hasVisibilityModifier(n, w.lang),
		StartLine: int(n.StartPoint().Row) + 1,
		EndLine:   int(n.EndPoint().Row) + 1,
	}, declNodeMeta{
		modPath:       modPath,
		node:          n,
		typeNode:      n.ChildByFieldName(nodeType, w.lang),
		implOwnerIdx:  -1,
		traitOwnerIdx: -1,
	})
	w.out.items = append(w.out.items, itemMeta{
		kind:      kind,
		name:      name,
		modPath:   modPath,
		declIndex: declIdx,
		node:      n,
	})
	if w.wantCalls {
		if val := n.ChildByFieldName("value", w.lang); val != nil {
			w.walkCalls(val, n, declIdx, name, "", modPath, -1)
		}
	}
}

func (w *declWalker) visitImplItem(n *gotreesitter.Node, modPath string) {
	selfNode := n.ChildByFieldName(nodeType, w.lang)
	ownerName := baseTypeIdent(selfNode, w.lang, w.src)
	if ownerName == "" {
		return
	}
	traitNode := n.ChildByFieldName(nodeTrait, w.lang)
	isTraitImpl := traitNode != nil
	typeParams := n.ChildByFieldName(nodeTypeParameters, w.lang)
	whereNode := findChildOfType(n, nodeWhereClause, w.lang)
	implIdx := len(w.out.impls)
	w.out.impls = append(w.out.impls, implMeta{
		modPath:    modPath,
		ownerName:  ownerName,
		selfNode:   selfNode,
		traitNode:  traitNode,
		typeParams: typeParams,
		whereNode:  whereNode,
	})
	body := n.ChildByFieldName(nodeBody, w.lang)
	if body == nil {
		return
	}
	for _, it := range collectAnnotatedNodes(body, w.lang, w.src) {
		if it.cfgTest || it.node == nil || it.node.Type(w.lang) != nodeFunctionItem {
			continue
		}
		mIdx := w.visitFunctionItem(it.node, modPath, ownerName, isTraitImpl, implIdx, -1)
		if mIdx >= 0 {
			w.out.impls[implIdx].methodIdxs = append(w.out.impls[implIdx].methodIdxs, mIdx)
		}
	}
}

func (w *declWalker) visitFunctionItem(n *gotreesitter.Node, modPath, owner string, forceExported bool, implIdx, traitIdx int) int {
	nm := n.ChildByFieldName(nodeName, w.lang)
	if nm == nil {
		return -1
	}
	name := nm.Text(w.src)
	kind := declKindFunc
	if owner != "" {
		kind = declKindMethod
	}
	exported := forceExported || hasVisibilityModifier(n, w.lang)
	typeParams := n.ChildByFieldName(nodeTypeParameters, w.lang)
	whereNode := findChildOfType(n, nodeWhereClause, w.lang)
	returnNode := n.ChildByFieldName(nodeReturnType, w.lang)
	params := w.extractParams(n.ChildByFieldName("parameters", w.lang))
	var results []string
	if returnNode != nil {
		if rt := normalizeTypeText(returnNode.Text(w.src)); rt != "" && rt != "()" {
			results = []string{rt}
		}
	}
	declIdx := w.addDecl(conformance.Declaration{
		Kind:      kind,
		Name:      name,
		Owner:     owner,
		Exported:  exported,
		Generic:   typeParams != nil,
		StartLine: int(n.StartPoint().Row) + 1,
		EndLine:   int(n.EndPoint().Row) + 1,
		Params:    params,
		Results:   results,
	}, declNodeMeta{
		modPath:       modPath,
		node:          n,
		typeParams:    typeParams,
		whereNode:     whereNode,
		returnNode:    returnNode,
		isAsync:       isAsyncFunction(n, w.lang, w.src),
		implOwnerIdx:  implIdx,
		traitOwnerIdx: traitIdx,
	})
	if owner == "" {
		w.out.items = append(w.out.items, itemMeta{
			kind:       declKindFunc,
			name:       name,
			modPath:    modPath,
			declIndex:  declIdx,
			node:       n,
			typeParams: typeParams,
			whereNode:  whereNode,
		})
	}
	if w.wantCalls {
		if body := n.ChildByFieldName(nodeBody, w.lang); body != nil {
			w.walkCalls(body, n, declIdx, name, owner, modPath, implIdx)
		}
	}
	return declIdx
}

func isAsyncFunction(n *gotreesitter.Node, lang *gotreesitter.Language, src []byte) bool {
	fm := findChildOfType(n, nodeFunctionModifiers, lang)
	if fm == nil {
		return false
	}
	for i := 0; i < fm.ChildCount(); i++ {
		c := fm.Child(i)
		if c != nil && (c.Type(lang) == "async" || c.Text(src) == "async") {
			return true
		}
	}
	return false
}

func (w *declWalker) extractParams(paramsNode *gotreesitter.Node) []conformance.DeclarationParam {
	if paramsNode == nil {
		return nil
	}
	out := make([]conformance.DeclarationParam, 0, paramsNode.NamedChildCount())
	for i := 0; i < paramsNode.NamedChildCount(); i++ {
		c := paramsNode.NamedChild(i)
		switch c.Type(w.lang) {
		case nodeSelfParameter:
			continue
		case nodeVariadicParameter:
			out = append(out, conformance.DeclarationParam{Type: "...", Variadic: true})
		case nodeParameter:
			p := conformance.DeclarationParam{}
			if pat := c.ChildByFieldName(nodePattern, w.lang); pat != nil {
				p.Name = paramPatternName(pat, w.lang, w.src)
			}
			if tn := c.ChildByFieldName(nodeType, w.lang); tn != nil {
				p.Type = normalizeTypeText(tn.Text(w.src))
			}
			out = append(out, p)
		}
	}
	return out
}

func paramPatternName(pat *gotreesitter.Node, lang *gotreesitter.Language, src []byte) string {
	switch pat.Type(lang) {
	case nodeIdentifier:
		return pat.Text(src)
	case nodeMutPattern:
		for i := 0; i < pat.NamedChildCount(); i++ {
			c := pat.NamedChild(i)
			if c.Type(lang) == nodeIdentifier {
				return c.Text(src)
			}
		}
	case "wildcard_pattern", "_":
		return ""
	}
	txt := normalizeTypeText(pat.Text(src))
	if txt == "_" {
		return ""
	}
	return txt
}

func (w *declWalker) walkCalls(n *gotreesitter.Node, fnNode *gotreesitter.Node, fnMetaIdx int, enclosing, owner, modPath string, implIdx int) {
	if n == nil {
		return
	}
	switch n.Type(w.lang) {
	case nodeModItem, nodeStructItem, nodeEnumItem, nodeTraitItem, nodeUnionItem:
		return
	case nodeImplItem:
		body := n.ChildByFieldName(nodeBody, w.lang)
		if body == nil {
			return
		}
		localOwner := baseTypeIdent(n.ChildByFieldName(nodeType, w.lang), w.lang, w.src)
		for _, it := range collectAnnotatedNodes(body, w.lang, w.src) {
			if it.cfgTest || it.node == nil || it.node.Type(w.lang) != nodeFunctionItem {
				continue
			}
			mNm := it.node.ChildByFieldName(nodeName, w.lang)
			mBody := it.node.ChildByFieldName(nodeBody, w.lang)
			if mNm == nil || mBody == nil {
				continue
			}
			w.walkCalls(mBody, it.node, -1, mNm.Text(w.src), localOwner, modPath, -1)
		}
		return
	case nodeFunctionItem:
		// Nested fn inside a function body establishes its own enclosing function.
		if nm := n.ChildByFieldName(nodeName, w.lang); nm != nil {
			if body := n.ChildByFieldName(nodeBody, w.lang); body != nil {
				w.walkCalls(body, n, -1, nm.Text(w.src), "", modPath, -1)
			}
		}
		return
	case nodeDeclarationList, nodeBlock:
		items := collectAnnotatedNodes(n, w.lang, w.src)
		for _, it := range items {
			if it.cfgTest || it.node == nil {
				continue
			}
			w.walkCalls(it.node, fnNode, fnMetaIdx, enclosing, owner, modPath, implIdx)
		}
		return
	case nodeCallExpression:
		if callee := w.callCallee(n); callee != "" {
			idx := len(w.out.calls)
			w.out.calls = append(w.out.calls, conformance.Call{
				Callee:         callee,
				Line:           int(n.StartPoint().Row) + 1,
				Enclosing:      enclosing,
				EnclosingOwner: owner,
			})
			w.out.callMetas = append(w.out.callMetas, callNodeMeta{
				callIndex:    idx,
				node:         n,
				fnNode:       fnNode,
				fnMetaIdx:    fnMetaIdx,
				modPath:      modPath,
				implBlockIdx: implIdx,
			})
		}
	}
	for i := 0; i < n.NamedChildCount(); i++ {
		w.walkCalls(n.NamedChild(i), fnNode, fnMetaIdx, enclosing, owner, modPath, implIdx)
	}
}

func (w *declWalker) callCallee(callNode *gotreesitter.Node) string {
	fn := unwrapCallFunction(callNode.ChildByFieldName("function", w.lang), w.lang)
	if fn == nil {
		return ""
	}
	switch fn.Type(w.lang) {
	case nodeIdentifier:
		return fn.Text(w.src)
	case nodeFieldExpression:
		if field := fn.ChildByFieldName("field", w.lang); field != nil {
			return field.Text(w.src)
		}
	case nodeScopedIdentifier:
		if nm := fn.ChildByFieldName(nodeName, w.lang); nm != nil {
			return nm.Text(w.src)
		}
	}
	return normalizeTypeText(fn.Text(w.src))
}

func unwrapCallFunction(n *gotreesitter.Node, lang *gotreesitter.Language) *gotreesitter.Node {
	for n != nil {
		switch n.Type(lang) {
		case nodeGenericFunction:
			n = n.ChildByFieldName("function", lang)
		case "parenthesized_expression":
			if n.NamedChildCount() == 1 {
				n = n.NamedChild(0)
			} else {
				return n
			}
		default:
			return n
		}
	}
	return nil
}

func hasVisibilityModifier(n *gotreesitter.Node, lang *gotreesitter.Language) bool {
	for i := 0; i < n.NamedChildCount(); i++ {
		if n.NamedChild(i).Type(lang) == nodeVisibilityModifier {
			return true
		}
	}
	return false
}

func findChildOfType(n *gotreesitter.Node, kind string, lang *gotreesitter.Language) *gotreesitter.Node {
	for i := 0; i < n.NamedChildCount(); i++ {
		c := n.NamedChild(i)
		if c.Type(lang) == kind {
			return c
		}
	}
	return nil
}

func baseTypeIdent(n *gotreesitter.Node, lang *gotreesitter.Language, src []byte) string {
	for n != nil {
		switch n.Type(lang) {
		case nodeTypeIdentifier, nodeIdentifier:
			return n.Text(src)
		case "generic_type":
			n = n.ChildByFieldName(nodeType, lang)
		case nodeScopedTypeIdentifier, nodeScopedIdentifier:
			n = n.ChildByFieldName(nodeName, lang)
		case "reference_type", "pointer_type", "parenthesized_type":
			n = n.ChildByFieldName(nodeType, lang)
		default:
			return ""
		}
	}
	return ""
}

func normalizeTypeText(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
