package rust

import (
	"github.com/odvcencio/gotreesitter"

	"github.com/wixregiga/arclint/internal/domain/conformance"
)

type blockBindKind uint8

const (
	blockBindNone blockBindKind = iota
	blockBindLocalType
	blockBindTypeParam
	blockBindUse
)

type localValKind uint8

const (
	localValNone localValKind = iota
	localValVar
	localValFn
	localValUse
)

type callSpan struct {
	start uint32
	end   uint32
}

func nodeSpan(n *gotreesitter.Node) callSpan {
	return callSpan{start: n.StartByte(), end: n.EndByte()}
}

func localDeclUndetermined(name string) conformance.Reference {
	return undeterminedRef(name + " is declared locally in block")
}

type varScope struct {
	parent      *varScope
	vars        map[string]valType
	localConsts map[string]bool
	localFns    map[string]bool
	localTypes  map[string]bool
	typeParams  map[string][]boundTarget
	uses        map[string][]rawImport
	anonUses    []rawImport
	wildcards   []rawImport
}

func newVarScope(parent *varScope) *varScope {
	return &varScope{parent: parent, vars: map[string]valType{}}
}

func (s *varScope) set(name string, vt valType) {
	if name == "" || name == "_" {
		return
	}
	s.vars[name] = vt
}

func (s *varScope) setLocalConst(name string) {
	if name == "" || name == "_" {
		return
	}
	if s.localConsts == nil {
		s.localConsts = map[string]bool{}
	}
	s.localConsts[name] = true
}

func (s *varScope) setLocalFn(name string) {
	if name == "" || name == "_" {
		return
	}
	if s.localFns == nil {
		s.localFns = map[string]bool{}
	}
	s.localFns[name] = true
}

func (s *varScope) setLocalType(name string) {
	if name == "" || name == "_" {
		return
	}
	if s.localTypes == nil {
		s.localTypes = map[string]bool{}
	}
	s.localTypes[name] = true
}

func (s *varScope) getSelf() (valType, bool) {
	for cur := s; cur != nil; cur = cur.parent {
		if vt, ok := cur.vars[kwSelf]; ok {
			return vt, true
		}
	}
	return valType{}, false
}

func (s *varScope) lookupLocalValue(name string) (valType, localValKind) {
	for cur := s; cur != nil; cur = cur.parent {
		if vt, ok := cur.vars[name]; ok {
			return vt, localValVar
		}
		if cur.localFns[name] {
			return valType{}, localValFn
		}
		if _, ok := cur.uses[name]; ok {
			return valType{}, localValUse
		}
	}
	return valType{}, localValNone
}

func (s *varScope) lookupTypeBindingWithScope(name string) ([]rawImport, blockBindKind, *varScope) {
	for cur := s; cur != nil; cur = cur.parent {
		if cur.localTypes[name] {
			return nil, blockBindLocalType, cur
		}
		if _, ok := cur.typeParams[name]; ok {
			return nil, blockBindTypeParam, cur
		}
		if uses, ok := cur.uses[name]; ok {
			return uses, blockBindUse, cur
		}
	}
	return nil, blockBindNone, nil
}

func (s *varScope) lookupTypeBinding(name string) blockBindKind {
	_, bk, _ := s.lookupTypeBindingWithScope(name)
	return bk
}

func (s *varScope) lookupUseWithScope(name string) ([]rawImport, *varScope, bool) {
	for cur := s; cur != nil; cur = cur.parent {
		if uses, ok := cur.uses[name]; ok {
			return uses, cur, true
		}
	}
	return nil, nil, false
}

func (idx *resIndex) buildEnclosingBlockScope(fc *fileResolveCtx, fnNode *gotreesitter.Node) *varScope {
	if fc == nil || fnNode == nil || fc.pf.lang == nil {
		return nil
	}
	lang := fc.pf.lang
	var blocks []*gotreesitter.Node
	for p := fnNode.Parent(); p != nil; p = p.Parent() {
		kind := p.Type(lang)
		if kind == nodeSourceFile || kind == nodeDeclarationList || kind == nodeModItem {
			break
		}
		if kind == nodeBlock {
			blocks = append(blocks, p)
		}
	}
	var scope *varScope
	for i := len(blocks) - 1; i >= 0; i-- {
		scope = newVarScope(scope)
		items := collectAnnotatedNodes(blocks[i], lang, fc.pf.src)
		idx.seedBlockItems(fc, items, scope)
	}
	return scope
}

func (idx *resIndex) buildFunctionScope(fc *fileResolveCtx, meta callNodeMeta, enclosing *varScope, selfSym *resolvedSymbol, bounds map[string][]boundTarget) *varScope {
	scope := newVarScope(enclosing)
	if len(bounds) > 0 {
		scope.typeParams = bounds
	}
	var selfNode *gotreesitter.Node
	if meta.implBlockIdx >= 0 && meta.implBlockIdx < len(fc.df.impls) {
		selfNode = fc.df.impls[meta.implBlockIdx].selfNode
	}
	if selfSym != nil {
		sCopy := *selfSym
		selfVT := valType{
			ref: declaredRef(sCopy.file, "", sCopy.name), sym: &sCopy,
			typeNode: selfNode, nodeFile: fc.file, nodeMod: meta.modPath, nodeSelf: &sCopy,
			nodeBounds: bounds,
			refDelta:   selfRefDelta(meta.fnNode, fc.pf.lang, fc.pf.src),
		}
		scope.set(kwSelf, selfVT)
	}
	paramsNode := meta.fnNode.ChildByFieldName(fieldParameters, fc.pf.lang)
	if paramsNode == nil {
		return scope
	}
	bctx := patternBindCtx{fc: fc, modPath: meta.modPath, selfSym: selfSym, bounds: bounds, scope: scope}
	for i := 0; i < paramsNode.NamedChildCount(); i++ {
		p := paramsNode.NamedChild(i)
		if p.Type(fc.pf.lang) != nodeParameter {
			continue
		}
		pat := p.ChildByFieldName(nodePattern, fc.pf.lang)
		tn := p.ChildByFieldName(nodeType, fc.pf.lang)
		if pat == nil || tn == nil {
			continue
		}
		ref, sym := idx.resolveTypeNodeInScope(fc, meta.modPath, tn, selfSym, bounds, scope)
		idx.bindPatternType(bctx, pat, valType{
			ref: ref, sym: sym, typeNode: tn, nodeFile: fc.file, nodeMod: meta.modPath,
			nodeSelf: selfSym, nodeScope: scope, nodeBounds: bounds,
		}, scope)
	}
	return scope
}

func selfRefDelta(fnNode *gotreesitter.Node, lang *gotreesitter.Language, src []byte) int8 {
	switch methodSelfKind(fnNode, nil, lang, src) {
	case selfRecvByRef, selfRecvByMutRef:
		return 1
	case selfRecvByValue, selfRecvNone, selfRecvArbitrary:
		return 0
	default:
		return 0
	}
}

type patternBindCtx struct {
	fc      *fileResolveCtx
	modPath string
	selfSym *resolvedSymbol
	bounds  map[string][]boundTarget
	scope   *varScope
}

func (idx *resIndex) bindPatternType(bctx patternBindCtx, pat *gotreesitter.Node, vt valType, scope *varScope) {
	if pat == nil || bctx.fc == nil {
		return
	}
	lang := bctx.fc.pf.lang
	switch pat.Type(lang) {
	case nodeIdentifier:
		name := pat.Text(bctx.fc.pf.src)
		if idx.isNonBindingPatternIdent(bctx, name) {
			return
		}
		scope.set(name, vt)
	case nodeShorthandPat:
		scope.set(pat.Text(bctx.fc.pf.src), vt)
	case nodeMutPattern, nodeRefPattern, nodeReferencePat:
		idx.bindNamedPatternChildren(bctx, pat, nil, vt, scope)
	case nodeTupleStructPattern:
		innerVT := unwrapTupleStructPayload(idx, bctx.fc, pat, vt)
		idx.bindNamedPatternChildren(bctx, pat, pat.ChildByFieldName(nodeType, lang), innerVT, scope)
	case nodeCapturedPat:
		if nm := pat.ChildByFieldName(nodeName, lang); nm != nil {
			idx.bindPatternType(bctx, nm, vt, scope)
		}
		if sub := pat.ChildByFieldName(nodePattern, lang); sub != nil {
			idx.bindPatternType(bctx, sub, vt, scope)
		}
	case nodeTuplePattern, nodeSlicePattern, nodeOrPattern:
		innerVT := destructuredUnknown(vt, "destructured pattern binding type unknown")
		idx.bindNamedPatternChildren(bctx, pat, nil, innerVT, scope)
	case nodeStructPattern:
		innerVT := destructuredUnknown(vt, "destructured struct pattern binding type unknown")
		idx.bindNamedPatternChildren(bctx, pat, pat.ChildByFieldName(nodeType, lang), innerVT, scope)
	case nodeFieldPattern:
		if sub := pat.ChildByFieldName(nodePattern, lang); sub != nil {
			idx.bindPatternType(bctx, sub, vt, scope)
			return
		}
		if alias := pat.ChildByFieldName(fieldAlias, lang); alias != nil {
			idx.bindPatternType(bctx, alias, vt, scope)
			return
		}
		idx.bindNamedPatternChildren(bctx, pat, nil, vt, scope)
	}
}

func (idx *resIndex) isNonBindingPatternIdent(bctx patternBindCtx, name string) bool {
	if rustPreludeVariants[name] {
		return true
	}
	for cur := bctx.scope; cur != nil; cur = cur.parent {
		if cur.localConsts[name] {
			return true
		}
		if cur.localFns[name] {
			return false
		}
		if _, isUse := cur.uses[name]; isUse {
			break
		}
	}
	ref, sym := idx.lookupValueSegsInScope(bctx.fc, bctx.modPath, []string{name}, bctx.selfSym, bctx.bounds, bctx.scope)
	return ref.Resolution == conformance.ResolutionDeclared && sym != nil &&
		(sym.kind == declKindConst || sym.kind == declKindVar || sym.kind == declKindStruct)
}

func (idx *resIndex) bindNamedPatternChildren(bctx patternBindCtx, pat, skip *gotreesitter.Node, vt valType, scope *varScope) {
	for i := 0; i < pat.NamedChildCount(); i++ {
		c := pat.NamedChild(i)
		if c == skip {
			continue
		}
		idx.bindPatternType(bctx, c, vt, scope)
	}
}

func destructuredUnknown(vt valType, reason string) valType {
	if vt.ref.Resolution == conformance.ResolutionUndetermined && vt.ref.Reason != "" {
		return vt
	}
	return valType{ref: undeterminedRef(reason)}
}

func (idx *resIndex) bindClosureParams(fc *fileResolveCtx, modPath string, params *gotreesitter.Node, child *varScope, selfSym *resolvedSymbol, bounds map[string][]boundTarget) {
	if params == nil {
		return
	}
	lang := fc.pf.lang
	bctx := patternBindCtx{fc: fc, modPath: modPath, selfSym: selfSym, bounds: bounds, scope: child}
	untyped := valType{ref: undeterminedRef("closure parameter has no declared type")}
	for i := 0; i < params.NamedChildCount(); i++ {
		p := params.NamedChild(i)
		if p.Type(lang) == nodeParameter {
			pat := p.ChildByFieldName(nodePattern, lang)
			if tn := p.ChildByFieldName(nodeType, lang); tn != nil {
				ref, sym := idx.resolveTypeNodeInScope(fc, modPath, tn, selfSym, bounds, child)
				idx.bindPatternType(bctx, pat, valType{ref: ref, sym: sym, typeNode: tn, nodeFile: fc.file, nodeMod: modPath, nodeSelf: selfSym, nodeScope: child, nodeBounds: bounds}, child)
				continue
			}
			idx.bindPatternType(bctx, pat, untyped, child)
			continue
		}
		idx.bindPatternType(bctx, p, untyped, child)
	}
}

func unwrapTupleStructPayload(idx *resIndex, fc *fileResolveCtx, pat *gotreesitter.Node, vt valType) valType {
	unknown := valType{ref: undeterminedRef("tuple struct pattern payload type unknown")}
	if vt.typeNode == nil {
		return unknown
	}
	ctor := baseTypeIdent(pat.ChildByFieldName(nodeType, fc.pf.lang), fc.pf.lang, fc.pf.src)
	resFC, resMod, resScope, resBounds, inner := idx.unwrapRefAndAlias(fc, vt)
	if resFC == nil || inner == nil || inner.Type(resFC.pf.lang) != nodeGenericType {
		return unknown
	}
	baseName, isStd := idx.isProvenStdGenericInScope(resFC, resMod, inner.ChildByFieldName(nodeType, resFC.pf.lang), resScope)
	if !isStd {
		return unknown
	}
	argIdx := tupleStructPayloadArgIndex(baseName, ctor)
	if argIdx < 0 {
		return unknown
	}
	arg := typeArgAt(inner, resFC.pf.lang, argIdx)
	if arg == nil {
		return unknown
	}
	ref, sym := idx.resolveTypeNodeInScope(resFC, resMod, arg, vt.nodeSelf, resBounds, resScope)
	return valType{
		ref: ref, sym: sym, typeNode: arg, nodeFile: resFC.file, nodeMod: resMod,
		nodeSelf: vt.nodeSelf, nodeScope: resScope, nodeBounds: resBounds,
	}
}

func tupleStructPayloadArgIndex(baseName, ctor string) int {
	switch {
	case (baseName == typeOptionName && ctor == ctorSome) || (baseName == typeResultName && ctor == ctorOk):
		return 0
	case baseName == typeResultName && ctor == ctorErr:
		return 1
	default:
		return -1
	}
}

func (idx *resIndex) seedBlockItems(fc *fileResolveCtx, items []annotatedItem, child *varScope) {
	lang := fc.pf.lang
	var ex *extractor
	for _, it := range items {
		if it.cfgTest || it.node == nil {
			continue
		}
		n := it.node
		switch n.Type(lang) {
		case nodeUseDecl:
			if ex == nil {
				ex = &extractor{lang: lang, src: fc.pf.src}
			}
			seedBlockUse(ex, n, child)
		case nodeTypeItem, nodeEnumItem, nodeTraitItem, nodeUnionItem, nodeModItem:
			if nm := n.ChildByFieldName(nodeName, lang); nm != nil {
				child.setLocalType(nm.Text(fc.pf.src))
			}
		case nodeStructItem:
			nm := n.ChildByFieldName(nodeName, lang)
			if nm == nil {
				continue
			}
			name := nm.Text(fc.pf.src)
			child.setLocalType(name)
			if isValueStructNode(n, lang) {
				child.set(name, valType{ref: localDeclUndetermined(name)})
				child.setLocalConst(name)
			}
		case nodeExternCrateDecl:
			bind := ""
			if al := n.ChildByFieldName(fieldAlias, lang); al != nil {
				bind = al.Text(fc.pf.src)
			} else if nm := n.ChildByFieldName(nodeName, lang); nm != nil {
				bind = nm.Text(fc.pf.src)
			}
			if bind != "" && bind != "_" {
				child.setLocalType(bind)
			}
		case nodeFunctionItem:
			if nm := n.ChildByFieldName(nodeName, lang); nm != nil {
				child.setLocalFn(nm.Text(fc.pf.src))
			}
		case nodeConstItem, nodeStaticItem:
			nm := n.ChildByFieldName(nodeName, lang)
			if nm == nil {
				continue
			}
			name := nm.Text(fc.pf.src)
			child.set(name, valType{ref: localDeclUndetermined(name)})
			if n.Type(lang) == nodeConstItem {
				child.setLocalConst(name)
			}
		}
	}
}

func seedBlockUse(ex *extractor, n *gotreesitter.Node, child *varScope) {
	for _, u := range ex.extractUseDecl(n, nil, true) {
		if u.wildcard {
			child.wildcards = append(child.wildcards, u)
			continue
		}
		if u.alias == "_" {
			child.anonUses = append(child.anonUses, u)
			continue
		}
		bind := useBindName(u)
		if bind == "" {
			continue
		}
		if child.uses == nil {
			child.uses = map[string][]rawImport{}
		}
		child.uses[bind] = append(child.uses[bind], u)
	}
}
