package rust

import (
	"fmt"
	"strings"

	"github.com/odvcencio/gotreesitter"

	"github.com/wixregiga/arclint/internal/domain/conformance"
)

type callResultPair struct {
	target   conformance.Reference
	receiver conformance.Reference
}

func (idx *resIndex) resolveFileCalls(fc *fileResolveCtx) {
	if len(fc.df.callMetas) == 0 {
		return
	}
	byFn := map[*gotreesitter.Node][]callNodeMeta{}
	for _, cm := range fc.df.callMetas {
		byFn[cm.fnNode] = append(byFn[cm.fnNode], cm)
	}
	resolved := make(map[callSpan]callResultPair, len(fc.df.callMetas))
	for fnNode, metas := range byFn {
		if fnNode == nil || len(metas) == 0 {
			continue
		}
		meta0 := metas[0]
		var bounds map[string][]boundTarget
		var selfSym *resolvedSymbol
		var enclosing *varScope
		if meta0.fnMetaIdx >= 0 && meta0.fnMetaIdx < len(fc.df.declMetas) {
			dm := fc.df.declMetas[meta0.fnMetaIdx]
			bounds = idx.callableBounds(fc, dm)
			selfSym = idx.callableSelfSymbol(fc, dm)
		} else {
			enclosing = idx.buildEnclosingBlockScope(fc, fnNode)
			lang := fc.pf.lang
			bounds = collectBoundsInScope(fc, meta0.modPath, fnNode.ChildByFieldName(nodeTypeParameters, lang), findChildOfType(fnNode, nodeWhereClause, lang), enclosing, idx)
		}
		scope := idx.buildFunctionScope(fc, meta0, enclosing, selfSym, bounds)
		body := fnNode.ChildByFieldName(nodeBody, fc.pf.lang)
		if body == nil && (fnNode.Type(fc.pf.lang) == nodeConstItem || fnNode.Type(fc.pf.lang) == nodeStaticItem) {
			body = fnNode.ChildByFieldName(fieldValue, fc.pf.lang)
		}
		if body != nil {
			idx.walkBodyResolve(fc, meta0.modPath, body, scope, selfSym, bounds, resolved)
		}
	}
	for i, cm := range fc.df.callMetas {
		if cm.node == nil {
			fc.df.calls[i].Target = undeterminedRef("call syntax node unavailable")
			continue
		}
		if resPair, ok := resolved[nodeSpan(cm.node)]; ok && !resPair.target.IsZero() {
			fc.df.calls[i].Target = resPair.target
			fc.df.calls[i].Receiver = resPair.receiver
		} else {
			fc.df.calls[i].Target = undeterminedRef("call target could not be statically resolved")
		}
	}
}

func (idx *resIndex) walkBodyResolve(fc *fileResolveCtx, modPath string, n *gotreesitter.Node, scope *varScope, selfSym *resolvedSymbol, bounds map[string][]boundTarget, resolved map[callSpan]callResultPair) valType {
	if n == nil {
		return valType{ref: undeterminedRef("empty expression")}
	}
	lang := fc.pf.lang
	switch n.Type(lang) {
	case nodeModItem, nodeStructItem, nodeEnumItem, nodeTraitItem, nodeUnionItem, nodeImplItem, nodeFunctionItem:
		return valType{}
	case nodeBlock:
		child := newVarScope(scope)
		items := collectAnnotatedNodes(n, lang, fc.pf.src)
		idx.seedBlockItems(fc, items, child)
		var last valType
		for _, it := range items {
			if it.cfgTest || it.node == nil {
				continue
			}
			last = idx.walkBodyResolve(fc, modPath, it.node, child, selfSym, bounds, resolved)
		}
		return last
	case nodeLetDecl:
		return idx.resolveLetDecl(fc, modPath, n, scope, selfSym, bounds, resolved)
	case nodeClosureExpr:
		child := newVarScope(scope)
		idx.bindClosureParams(fc, modPath, n.ChildByFieldName(fieldParameters, lang), child, selfSym, bounds)
		idx.walkBodyResolve(fc, modPath, n.ChildByFieldName(nodeBody, lang), child, selfSym, bounds, resolved)
		return valType{ref: undeterminedRef("closure expression has anonymous type")}
	case nodeIfExpr, nodeWhileExpr:
		return idx.resolveConditionalExpr(fc, modPath, n, scope, selfSym, bounds, resolved)
	case nodeForExpr:
		return idx.resolveForExpr(fc, modPath, n, scope, selfSym, bounds, resolved)
	case nodeIndexExpr:
		return idx.resolveIndexExpr(fc, modPath, n, scope, selfSym, bounds, resolved)
	case nodeRangeExpr:
		for i := 0; i < n.NamedChildCount(); i++ {
			idx.walkBodyResolve(fc, modPath, n.NamedChild(i), scope, selfSym, bounds, resolved)
		}
		return valType{ref: undeterminedRef("range expression type is not statically tracked"), isRange: true}
	case nodeLetCondition:
		val := n.ChildByFieldName(fieldValue, lang)
		valVT := idx.walkBodyResolve(fc, modPath, val, scope, selfSym, bounds, resolved)
		bctx := patternBindCtx{fc: fc, modPath: modPath, selfSym: selfSym, bounds: bounds, scope: scope}
		idx.bindPatternType(bctx, n.ChildByFieldName(nodePattern, lang), valVT, scope)
		return valVT
	case nodeMatchExpr:
		return idx.resolveMatchExpr(fc, modPath, n, scope, selfSym, bounds, resolved)
	case nodeMatchArm:
		return idx.resolveMatchArm(fc, modPath, n, valType{ref: undeterminedRef("match pattern binding type unknown")}, scope, selfSym, bounds, resolved)
	case nodeTryExpr:
		if n.NamedChildCount() > 0 {
			inner := idx.walkBodyResolve(fc, modPath, n.NamedChild(0), scope, selfSym, bounds, resolved)
			return unwrapResultOrOption(idx, fc, inner)
		}
	case nodeAsyncBlock:
		var last valType
		for i := 0; i < n.NamedChildCount(); i++ {
			last = idx.walkBodyResolve(fc, modPath, n.NamedChild(i), scope, selfSym, bounds, resolved)
		}
		return wrapFutureValType("async block returns a future", last)
	case nodeAwaitExpr:
		if n.NamedChildCount() > 0 {
			inner := idx.walkBodyResolve(fc, modPath, n.NamedChild(0), scope, selfSym, bounds, resolved)
			if inner.futureOutput != nil {
				return *inner.futureOutput
			}
		}
		return valType{ref: undeterminedRef("awaited future output type is unobserved")}
	case nodeRefExpr:
		return idx.refExprValType(fc, modPath, n, scope, selfSym, bounds, resolved)
	case nodeUnaryExpr:
		return idx.unaryExprValType(fc, modPath, n, scope, selfSym, bounds, resolved)
	case nodeParenExpr:
		if n.NamedChildCount() == 1 {
			return idx.walkBodyResolve(fc, modPath, n.NamedChild(0), scope, selfSym, bounds, resolved)
		}
	case nodeIdentifier, kwSelf:
		return idx.resolveIdentValType(fc, modPath, n.Text(fc.pf.src), scope, selfSym, bounds)
	case nodeFieldExpression:
		recvVT := idx.walkBodyResolve(fc, modPath, n.ChildByFieldName(fieldValue, lang), scope, selfSym, bounds, resolved)
		fieldNode := n.ChildByFieldName(fieldField, lang)
		if fieldNode == nil {
			return valType{ref: undeterminedRef("missing field name")}
		}
		return idx.resolveFieldAccess(fc, recvVT, fieldNode.Text(fc.pf.src))
	case nodeStructExpr:
		return idx.resolveStructExpr(fc, modPath, n, scope, selfSym, bounds, resolved)
	case nodeCallExpression:
		return idx.resolveCallExpr(fc, modPath, n, scope, selfSym, bounds, resolved)
	}
	for i := 0; i < n.NamedChildCount(); i++ {
		idx.walkBodyResolve(fc, modPath, n.NamedChild(i), scope, selfSym, bounds, resolved)
	}
	return valType{ref: undeterminedRef("expression type not statically tracked")}
}

func (idx *resIndex) resolveLetDecl(fc *fileResolveCtx, modPath string, n *gotreesitter.Node, scope *varScope, selfSym *resolvedSymbol, bounds map[string][]boundTarget, resolved map[callSpan]callResultPair) valType {
	lang := fc.pf.lang
	var valVT valType
	if val := n.ChildByFieldName(fieldValue, lang); val != nil {
		valVT = idx.walkBodyResolve(fc, modPath, val, scope, selfSym, bounds, resolved)
	}
	if tn := n.ChildByFieldName(nodeType, lang); tn != nil {
		ref, sym := idx.resolveTypeNodeInScope(fc, modPath, tn, selfSym, bounds, scope)
		valVT = valType{ref: ref, sym: sym, typeNode: tn, nodeFile: fc.file, nodeMod: modPath, nodeSelf: selfSym, nodeScope: scope, nodeBounds: bounds}
	}
	if alt := n.ChildByFieldName(fieldAlternative, lang); alt != nil {
		idx.walkBodyResolve(fc, modPath, alt, scope, selfSym, bounds, resolved)
	}
	if valVT.ref.IsZero() {
		valVT = valType{ref: undeterminedRef("let binding type could not be determined")}
	}
	bctx := patternBindCtx{fc: fc, modPath: modPath, selfSym: selfSym, bounds: bounds, scope: scope}
	idx.bindPatternType(bctx, n.ChildByFieldName(nodePattern, lang), valVT, scope)
	return valType{}
}

func (idx *resIndex) resolveForExpr(fc *fileResolveCtx, modPath string, n *gotreesitter.Node, scope *varScope, selfSym *resolvedSymbol, bounds map[string][]boundTarget, resolved map[callSpan]callResultPair) valType {
	lang := fc.pf.lang
	child := newVarScope(scope)
	var iterVT valType
	if val := n.ChildByFieldName(fieldValue, lang); val != nil {
		iterVT = idx.walkBodyResolve(fc, modPath, val, scope, selfSym, bounds, resolved)
	}
	elemVT := idx.loopElementValType(fc, iterVT, selfSym, bounds)
	if pat := n.ChildByFieldName(nodePattern, lang); pat != nil {
		bctx := patternBindCtx{fc: fc, modPath: modPath, selfSym: selfSym, bounds: bounds, scope: child}
		idx.bindPatternType(bctx, pat, elemVT, child)
	}
	if body := n.ChildByFieldName(nodeBody, lang); body != nil {
		idx.walkBodyResolve(fc, modPath, body, child, selfSym, bounds, resolved)
	}
	return valType{}
}

var stdRangeTypes = map[string]bool{
	"Range":            true,
	"RangeFrom":        true,
	"RangeTo":          true,
	"RangeFull":        true,
	"RangeInclusive":   true,
	"RangeToInclusive": true,
}

func (idx *resIndex) resolveIndexExpr(fc *fileResolveCtx, modPath string, n *gotreesitter.Node, scope *varScope, selfSym *resolvedSymbol, bounds map[string][]boundTarget, resolved map[callSpan]callResultPair) valType {
	var recvVT valType
	if n.NamedChildCount() > 0 {
		recvVT = idx.walkBodyResolve(fc, modPath, n.NamedChild(0), scope, selfSym, bounds, resolved)
	}
	var idxNode *gotreesitter.Node
	var idxVT valType
	for i := 1; i < n.NamedChildCount(); i++ {
		argNode := n.NamedChild(i)
		argVT := idx.walkBodyResolve(fc, modPath, argNode, scope, selfSym, bounds, resolved)
		if i == 1 {
			idxNode = argNode
			idxVT = argVT
		}
	}
	if idx.isRangeIndex(fc, recvVT, idxNode, idxVT) {
		// Preserve collection typeNode so downstream element indexing (`slice[0]`) and
		// slice iteration (`for x in &vec[i..]`) still recover the element type, while
		// leaving direct slice method calls (e.g. `slice.len()`) undetermined.
		return valType{
			ref:        undeterminedRef("range index yields a slice"),
			typeNode:   recvVT.typeNode,
			nodeFile:   recvVT.nodeFile,
			nodeMod:    recvVT.nodeMod,
			nodeSelf:   recvVT.nodeSelf,
			nodeScope:  recvVT.nodeScope,
			nodeBounds: recvVT.nodeBounds,
		}
	}
	if elemVT, ok := idx.elementValType(fc, recvVT, selfSym, bounds, false); ok {
		return elemVT
	}
	return valType{ref: undeterminedRef("indexed element type unknown")}
}

func (idx *resIndex) isSliceableCollection(fc *fileResolveCtx, recvVT valType) bool {
	resFC, resMod, resScope, _, tn := idx.unwrapRefAndAlias(fc, recvVT)
	if resFC == nil || tn == nil {
		return false
	}
	lang := resFC.pf.lang
	switch tn.Type(lang) {
	case nodeArrayType:
		return true
	case nodeGenericType:
		baseName, isStd := idx.isProvenStdGenericInScope(resFC, resMod, tn.ChildByFieldName(nodeType, lang), resScope)
		return isStd && (baseName == typeVecName || baseName == "Slice")
	default:
		return false
	}
}

func (idx *resIndex) isRangeIndex(fc *fileResolveCtx, recvVT valType, idxNode *gotreesitter.Node, idxVT valType) bool {
	if !idx.isSliceableCollection(fc, recvVT) {
		return false
	}
	if idxVT.isRange {
		return true
	}
	if idxNode != nil && fc != nil && fc.pf.lang != nil {
		lang := fc.pf.lang
		cur := idxNode
		for step := 0; step < 8 && cur != nil; step++ {
			switch cur.Type(lang) {
			case nodeParenExpr:
				if cur.NamedChildCount() == 1 {
					cur = cur.NamedChild(0)
					continue
				}
			case nodeRefExpr:
				if val := cur.ChildByFieldName(fieldValue, lang); val != nil {
					cur = val
					continue
				}
			case nodeRangeExpr, nodeTupleExpr:
				return true
			}
			break
		}
	}
	if idxVT.ref.Resolution == conformance.ResolutionExternal && isStdPackage(idxVT.ref.Package) && stdRangeTypes[idxVT.ref.Name] {
		return true
	}
	idxFC, _, _, _, idxTN := idx.unwrapRefAndAlias(fc, idxVT)
	return idxFC != nil && idxTN != nil && idxTN.Type(idxFC.pf.lang) == nodeTupleType
}

func (idx *resIndex) resolveIdentValType(fc *fileResolveCtx, modPath, name string, scope *varScope, selfSym *resolvedSymbol, bounds map[string][]boundTarget) valType {
	switch vt, kind := scope.lookupLocalValue(name); kind {
	case localValVar:
		return vt
	case localValFn:
		return valType{ref: localDeclUndetermined(name)}
	case localValUse, localValNone:
		ref, sym := idx.lookupValueSegsInScope(fc, modPath, []string{name}, selfSym, bounds, scope)
		return idx.valueExprValType(fc, modPath, ref, sym)
	default:
		return valType{ref: undeterminedRef("identifier type unresolved")}
	}
}

func (idx *resIndex) resolveStructExpr(fc *fileResolveCtx, modPath string, n *gotreesitter.Node, scope *varScope, selfSym *resolvedSymbol, bounds map[string][]boundTarget, resolved map[callSpan]callResultPair) valType {
	lang := fc.pf.lang
	nm := n.ChildByFieldName(nodeName, lang)
	for i := 0; i < n.NamedChildCount(); i++ {
		c := n.NamedChild(i)
		if c != nm {
			idx.walkBodyResolve(fc, modPath, c, scope, selfSym, bounds, resolved)
		}
	}
	if nm == nil {
		return valType{}
	}
	ref, sym := idx.resolveNamedTypeNodeInScope(fc, modPath, nm, selfSym, bounds, scope)
	return valType{ref: ref, sym: sym, typeNode: nm, nodeFile: fc.file, nodeMod: modPath, nodeSelf: selfSym, nodeScope: scope, nodeBounds: bounds}
}

func (idx *resIndex) refExprValType(fc *fileResolveCtx, modPath string, n *gotreesitter.Node, scope *varScope, selfSym *resolvedSymbol, bounds map[string][]boundTarget, resolved map[callSpan]callResultPair) valType {
	val := n.ChildByFieldName(fieldValue, fc.pf.lang)
	if val == nil {
		return valType{ref: undeterminedRef("empty reference expression")}
	}
	innerVT := idx.walkBodyResolve(fc, modPath, val, scope, selfSym, bounds, resolved)
	innerVT.refDelta++
	return innerVT
}

func (idx *resIndex) unaryExprValType(fc *fileResolveCtx, modPath string, n *gotreesitter.Node, scope *varScope, selfSym *resolvedSymbol, bounds map[string][]boundTarget, resolved map[callSpan]callResultPair) valType {
	if n.NamedChildCount() == 0 {
		return valType{ref: undeterminedRef("empty unary expression")}
	}
	innerVT := idx.walkBodyResolve(fc, modPath, n.NamedChild(n.NamedChildCount()-1), scope, selfSym, bounds, resolved)
	if n.ChildCount() > 0 && n.Child(0).Text(fc.pf.src) == "*" {
		_, refDepth := idx.receiverShape(fc, innerVT)
		if refDepth > 0 {
			innerVT.refDelta--
			return innerVT
		}
		if unwrapped, ok := idx.unwrapDerefWrapperNode(fc, innerVT); ok {
			return unwrapped
		}
	}
	return valType{ref: undeterminedRef("unary operator output type is not statically resolved")}
}

func (idx *resIndex) resolveConditionalExpr(fc *fileResolveCtx, modPath string, n *gotreesitter.Node, scope *varScope, selfSym *resolvedSymbol, bounds map[string][]boundTarget, resolved map[callSpan]callResultPair) valType {
	lang := fc.pf.lang
	child := newVarScope(scope)
	var condVT valType
	cond := n.ChildByFieldName(fieldCondition, lang)
	if cond != nil {
		condVT = idx.walkBodyResolve(fc, modPath, cond, child, selfSym, bounds, resolved)
	}
	val := n.ChildByFieldName(fieldValue, lang)
	if val != nil {
		condVT = idx.walkBodyResolve(fc, modPath, val, scope, selfSym, bounds, resolved)
	}
	pat := n.ChildByFieldName(nodePattern, lang)
	if pat != nil {
		bctx := patternBindCtx{fc: fc, modPath: modPath, selfSym: selfSym, bounds: bounds, scope: child}
		idx.bindPatternType(bctx, pat, condVT, child)
	}
	alt := n.ChildByFieldName(fieldAlternative, lang)
	for i := 0; i < n.NamedChildCount(); i++ {
		c := n.NamedChild(i)
		if c == cond || c == val || c == pat {
			continue
		}
		branchScope := child
		if c == alt || c.Type(lang) == nodeElseClause {
			branchScope = scope
		}
		idx.walkBodyResolve(fc, modPath, c, branchScope, selfSym, bounds, resolved)
	}
	return valType{}
}

func (idx *resIndex) resolveMatchExpr(fc *fileResolveCtx, modPath string, n *gotreesitter.Node, scope *varScope, selfSym *resolvedSymbol, bounds map[string][]boundTarget, resolved map[callSpan]callResultPair) valType {
	lang := fc.pf.lang
	scrutineeVT := valType{ref: undeterminedRef("match scrutinee type unknown")}
	if val := n.ChildByFieldName(fieldValue, lang); val != nil {
		if vt := idx.walkBodyResolve(fc, modPath, val, scope, selfSym, bounds, resolved); !vt.ref.IsZero() {
			scrutineeVT = vt
		}
	}
	body := n.ChildByFieldName(nodeBody, lang)
	if body == nil {
		return valType{}
	}
	for _, it := range collectAnnotatedNodes(body, lang, fc.pf.src) {
		if it.cfgTest || it.node == nil {
			continue
		}
		if it.node.Type(lang) == nodeMatchArm {
			idx.resolveMatchArm(fc, modPath, it.node, scrutineeVT, scope, selfSym, bounds, resolved)
			continue
		}
		idx.walkBodyResolve(fc, modPath, it.node, scope, selfSym, bounds, resolved)
	}
	return valType{}
}

func (idx *resIndex) resolveMatchArm(fc *fileResolveCtx, modPath string, armNode *gotreesitter.Node, scrutineeVT valType, scope *varScope, selfSym *resolvedSymbol, bounds map[string][]boundTarget, resolved map[callSpan]callResultPair) valType {
	lang := fc.pf.lang
	child := newVarScope(scope)
	if scrutineeVT.ref.IsZero() {
		scrutineeVT = valType{ref: undeterminedRef("match pattern binding type unknown")}
	}
	pat := armNode.ChildByFieldName(nodePattern, lang)
	if pat != nil {
		bctx := patternBindCtx{fc: fc, modPath: modPath, selfSym: selfSym, bounds: bounds, scope: child}
		idx.bindMatchPattern(bctx, pat, scrutineeVT, child, resolved)
	}
	for i := 0; i < armNode.NamedChildCount(); i++ {
		c := armNode.NamedChild(i)
		if c == pat {
			continue
		}
		idx.walkBodyResolve(fc, modPath, c, child, selfSym, bounds, resolved)
	}
	return valType{}
}

func (idx *resIndex) bindMatchPattern(bctx patternBindCtx, pat *gotreesitter.Node, scrutineeVT valType, child *varScope, resolved map[callSpan]callResultPair) {
	lang := bctx.fc.pf.lang
	if pat.Type(lang) != nodeMatchPattern {
		idx.bindPatternType(bctx, pat, scrutineeVT, child)
		return
	}
	guard := pat.ChildByFieldName(fieldCondition, lang)
	for i := 0; i < pat.NamedChildCount(); i++ {
		c := pat.NamedChild(i)
		if c == guard {
			continue
		}
		idx.bindPatternType(bctx, c, scrutineeVT, child)
	}
	if guard != nil {
		idx.walkBodyResolve(bctx.fc, bctx.modPath, guard, child, bctx.selfSym, bctx.bounds, resolved)
	}
}

func (idx *resIndex) valueExprValType(fc *fileResolveCtx, modPath string, ref conformance.Reference, sym *resolvedSymbol) valType {
	if sym != nil && (sym.kind == declKindConst || sym.kind == declKindVar) {
		targetFC := idx.files[sym.file]
		if targetFC != nil && sym.declIdx >= 0 && sym.declIdx < len(targetFC.df.declMetas) {
			dm := targetFC.df.declMetas[sym.declIdx]
			if dm.typeNode != nil {
				tRef, tSym := idx.resolveTypeNode(targetFC, dm.modPath, dm.typeNode, nil, nil)
				return valType{ref: tRef, sym: tSym, typeNode: dm.typeNode, nodeFile: targetFC.file, nodeMod: dm.modPath}
			}
		}
	}
	return valType{ref: ref, sym: sym, nodeFile: fc.file, nodeMod: modPath}
}

func (idx *resIndex) resolveCallExpr(fc *fileResolveCtx, modPath string, callNode *gotreesitter.Node, scope *varScope, selfSym *resolvedSymbol, bounds map[string][]boundTarget, resolved map[callSpan]callResultPair) valType {
	var firstArgVT valType
	hasFirstArg := false
	if args := callNode.ChildByFieldName(fieldArguments, fc.pf.lang); args != nil {
		for i := 0; i < args.NamedChildCount(); i++ {
			argVT := idx.walkBodyResolve(fc, modPath, args.NamedChild(i), scope, selfSym, bounds, resolved)
			if i == 0 {
				firstArgVT = argVT
				hasFirstArg = true
			}
		}
	}
	span := nodeSpan(callNode)
	fnExpr := unwrapCallFunction(callNode.ChildByFieldName(fieldFunction, fc.pf.lang), fc.pf.lang)
	if fnExpr == nil {
		resolved[span] = callResultPair{target: undeterminedRef("call expression has no function")}
		return valType{ref: undeterminedRef("missing callee")}
	}
	switch fnExpr.Type(fc.pf.lang) {
	case nodeFieldExpression:
		recvNode := fnExpr.ChildByFieldName(fieldValue, fc.pf.lang)
		fieldNode := fnExpr.ChildByFieldName(fieldField, fc.pf.lang)
		recvVT := idx.walkBodyResolve(fc, modPath, recvNode, scope, selfSym, bounds, resolved)
		if fieldNode == nil {
			resolved[span] = callResultPair{target: undeterminedRef("missing method name")}
			return valType{}
		}
		pair, retVT := idx.resolveFieldMethod(fc, modPath, scope, recvVT, fieldNode.Text(fc.pf.src))
		resolved[span] = pair
		return retVT
	case nodeIdentifier:
		fnName := fnExpr.Text(fc.pf.src)
		switch _, kind := scope.lookupLocalValue(fnName); kind {
		case localValVar:
			reason := fmt.Sprintf("%s is a local callable value; its target is not statically declared", fnName)
			resolved[span] = callResultPair{target: undeterminedRef(reason)}
			return valType{ref: undeterminedRef(fmt.Sprintf("return type of local callable %s is unknown", fnName))}
		case localValFn:
			u := localDeclUndetermined(fnName)
			resolved[span] = callResultPair{target: u}
			return valType{ref: u}
		case localValUse, localValNone:
			// Resolved against block uses or module scope below.
		}
		ref, sym := idx.lookupValueSegsInScope(fc, modPath, []string{fnName}, selfSym, bounds, scope)
		resolved[span] = callResultPair{target: ref}
		return idx.callReturnValType(ref, sym)
	case nodeScopedIdentifier:
		target, retVT := idx.resolveScopedCall(fc, modPath, fnExpr, hasFirstArg, firstArgVT, selfSym, bounds, scope)
		resolved[span] = callResultPair{target: target}
		return retVT
	default:
		idx.walkBodyResolve(fc, modPath, fnExpr, scope, selfSym, bounds, resolved)
		resolved[span] = callResultPair{target: undeterminedRef("the called value is an expression, not a declared function")}
		return valType{ref: undeterminedRef("dynamic call return type unknown")}
	}
}

func (idx *resIndex) resolveFieldMethod(fc *fileResolveCtx, modPath string, scope *varScope, recvVT valType, methodName string) (callResultPair, valType) {
	if recvVT.ref.Resolution == conformance.ResolutionUndetermined {
		return idx.resolveMethodCall(fc, modPath, scope, recvVT, methodName)
	}
	if stdWrapper := idx.provenStdGenericName(fc, recvVT); stdWrapper != "" {
		if pair, retVT, handled := idx.resolveStdContainerMethod(fc, modPath, scope, recvVT, stdWrapper, methodName); handled {
			return pair, retVT
		}
	}
	return idx.resolveMethodCall(fc, modPath, scope, recvVT, methodName)
}

func (idx *resIndex) resolveStdContainerMethod(fc *fileResolveCtx, modPath string, scope *varScope, recvVT valType, stdWrapper, methodName string) (callResultPair, valType, bool) {
	stdRecv := valType{ref: externalRef(stdPkgName, "", stdWrapper)}
	switch stdWrapper {
	case typeOptionName, typeResultName:
		if (methodName == "unwrap" || methodName == "expect") && !idx.traitMethodNames[methodName] {
			pair := callResultPair{target: externalRef(stdPkgName, stdWrapper, methodName), receiver: stdRecv.ref}
			return pair, unwrapResultOrOption(idx, fc, recvVT), true
		}
		pair, retVT := idx.resolveMethodCall(fc, modPath, scope, stdRecv, methodName)
		return pair, retVT, true
	case wrapRwLock, wrapMutex, wrapRefCell, wrapCell, "OnceCell", "OnceLock", "Weak", "UnsafeCell", "MaybeUninit", wrapNonNull:
		if stdWrapper == wrapRefCell && (methodName == methodBorrow || methodName == "borrow_mut") && !idx.traitMethodNames[methodName] {
			if elem, ok := idx.refCellInnerValType(fc, recvVT); ok {
				pair := callResultPair{target: externalRef(stdPkgName, stdWrapper, methodName), receiver: stdRecv.ref}
				return pair, elem, true
			}
		}
		pair, retVT := idx.resolveMethodCall(fc, modPath, scope, stdRecv, methodName)
		return pair, retVT, true
	default:
		return callResultPair{}, valType{}, false
	}
}

func (idx *resIndex) refCellInnerValType(fc *fileResolveCtx, vt valType) (valType, bool) {
	resFC, resMod, resScope, resBounds, tn := idx.unwrapRefAndAlias(fc, vt)
	if resFC == nil || tn == nil || tn.Type(resFC.pf.lang) != nodeGenericType {
		return valType{}, false
	}
	arg := firstTypeArg(tn, resFC.pf.lang)
	if arg == nil {
		return valType{}, false
	}
	ref, sym := idx.resolveTypeNodeInScope(resFC, resMod, arg, vt.nodeSelf, resBounds, resScope)
	return valType{
		ref: ref, sym: sym, typeNode: arg, nodeFile: resFC.file, nodeMod: resMod,
		nodeSelf: vt.nodeSelf, nodeScope: resScope, nodeBounds: resBounds,
	}, true
}

func (idx *resIndex) resolveMethodCall(fc *fileResolveCtx, modPath string, scope *varScope, recv valType, methodName string) (callResultPair, valType) {
	switch recv.ref.Resolution {
	case conformance.ResolutionDeclared:
		if recv.sym != nil {
			tk := recv.sym.key()
			mt, reason, ok := idx.lookupMethodOnType(fc, modPath, scope, tk, recv, methodName, true)
			if ok {
				target := declaredRef(mt.file, mt.owner, mt.name)
				ownerSym := mt.ownerSym
				retVT := idx.methodReturnValType(mt, &ownerSym)
				return callResultPair{target: target, receiver: recv.ref}, retVT
			}
			if reason == "" {
				reason = fmt.Sprintf("%s is not declared on %s in observed source", methodName, recv.ref.Name)
			}
			return callResultPair{
				target:   undeterminedRef(reason),
				receiver: recv.ref,
			}, valType{ref: undeterminedRef(reason)}
		}
		return callResultPair{
			target:   undeterminedRef(fmt.Sprintf("%s is not declared on %s in observed source", methodName, recv.ref.Name)),
			receiver: recv.ref,
		}, valType{ref: undeterminedRef("unresolved method return type")}
	case conformance.ResolutionExternal:
		if idx.traitMethodNames[methodName] {
			return callResultPair{
				target:   undeterminedRef(fmt.Sprintf("%s matches an observed trait and could not be statically resolved on external type %s", methodName, recv.ref.Name)),
				receiver: recv.ref,
			}, valType{ref: undeterminedRef(fmt.Sprintf("return type of call %s on %s is unobserved", methodName, recv.ref.Name))}
		}
		return callResultPair{
			target:   externalRef(recv.ref.Package, recv.ref.Name, methodName),
			receiver: recv.ref,
		}, valType{ref: undeterminedRef(fmt.Sprintf("return type of external method %s on %s is unobserved", methodName, recv.ref.Name))}
	case conformance.ResolutionLocal:
		return callResultPair{
			target:   undeterminedRef(fmt.Sprintf("method %s called on unannotated local type %s", methodName, recv.ref.Name)),
			receiver: recv.ref,
		}, valType{ref: undeterminedRef("local value method result unknown")}
	default:
		return callResultPair{
			target:   undeterminedRef(recv.ref.Reason),
			receiver: recv.ref,
		}, valType{ref: undeterminedRef(recv.ref.Reason)}
	}
}

func (idx *resIndex) targetIncludesFile(origin *targetTree, file string) bool {
	if origin == nil || file == "" {
		return true
	}
	fileCrate := idx.crateForFile(file)
	if fileCrate == nil {
		return true
	}
	if fileCrate != origin.crate {
		if fileCrate.libTarget == nil {
			return true
		}
		return len(fileCrate.libTarget.fileBaseMods[file]) > 0
	}
	return len(origin.fileBaseMods[file]) > 0
}

func (idx *resIndex) filterTargetsForOrigin(origin *targetTree, impls []methodTarget) []methodTarget {
	if len(impls) == 0 {
		return nil
	}
	var out []methodTarget
	for _, mt := range impls {
		if idx.targetIncludesFile(origin, mt.file) {
			out = append(out, mt)
		}
	}
	return out
}

func sameMethodTargetOutcome(aMT methodTarget, aOK bool, bMT methodTarget, bOK bool) bool {
	if aOK != bOK {
		return false
	}
	if !aOK {
		return true
	}
	return aMT.file == bMT.file && aMT.owner == bMT.owner && aMT.name == bMT.name && aMT.declIdx == bMT.declIdx
}

func (idx *resIndex) lookupMethodOnType(fc *fileResolveCtx, modPath string, useScope *varScope, tk typeKey, recv valType, methodName string, isMethodCall bool) (methodTarget, string, bool) {
	if fc == nil {
		return idx.lookupMethodOnTypeInCtx(fc, nil, modPath, modPath, useScope, tk, recv, methodName, isMethodCall)
	}
	ctxs := idx.fileContexts(fc.file)
	firstMT, firstReason, firstOK := idx.lookupMethodOnTypeInCtx(fc, ctxs[0].target, modPath, joinModPath(ctxs[0].modPath, modPath), useScope, tk, recv, methodName, isMethodCall)
	for _, ctx := range ctxs[1:] {
		nextMT, _, nextOK := idx.lookupMethodOnTypeInCtx(fc, ctx.target, modPath, joinModPath(ctx.modPath, modPath), useScope, tk, recv, methodName, isMethodCall)
		if !sameMethodTargetOutcome(firstMT, firstOK, nextMT, nextOK) {
			return methodTarget{}, fmt.Sprintf("method %s on %s resolves differently across crate targets sharing %s", methodName, tk.name, fc.file), false
		}
	}
	return firstMT, firstReason, firstOK
}

var stdWrapperOrRefMethods = map[string]bool{
	"clone": true, "clone_from": true,
	"eq": true, "ne": true, "partial_cmp": true, "cmp": true,
	"lt": true, "le": true, "gt": true, "ge": true,
	"max": true, "min": true, "clamp": true,
	"as_ref": true, "as_mut": true,
	methodBorrow: true, "borrow_mut": true,
	"deref": true, "deref_mut": true,
	"into": true, "try_into": true,
	"to_owned": true, "to_string": true,
	"hash": true, "hash_slice": true,
	"fmt": true, "drop": true, "into_iter": true,
}

var stdWrapperInherentMethods = map[string]map[string]bool{
	wrapCow: {
		"is_borrowed": true,
		"is_owned":    true,
		"to_mut":      true,
		"into_owned":  true,
	},
	wrapPin: {
		"as_ref":               true,
		"as_mut":               true,
		"set":                  true,
		"into_ref":             true,
		"get_ref":              true,
		"get_mut":              true,
		"into_inner_unchecked": true,
		"map_unchecked":        true,
		"map_unchecked_mut":    true,
	},
}

func (idx *resIndex) lookupMethodOnTypeInCtx(fc *fileResolveCtx, origin *targetTree, inlineMod, effectiveMod string, useScope *varScope, tk typeKey, recv valType, methodName string, isMethodCall bool) (methodTarget, string, bool) {
	wrapped, refDepth := idx.receiverShape(fc, recv)
	if isMethodCall {
		if reason := idx.blockingMethodReason(fc, origin, inlineMod, effectiveMod, useScope, tk, recv, methodName, wrapped, refDepth); reason != "" {
			return methodTarget{}, reason, false
		}
	}
	inherents := idx.filterTargetsForOrigin(origin, idx.inherentMethods[tk][methodName])
	rawTraits := idx.filterTargetsForOrigin(origin, idx.traitImpls[tk][methodName])
	inScopeTraits, hasUnknownTrait := idx.filterInScopeTraits(fc, origin, inlineMod, effectiveMod, useScope, rawTraits)
	if len(inherents) == 0 && len(rawTraits) == 0 {
		return idx.lookupTraitMethod(tk, methodName)
	}
	if len(inherents) > 0 && len(inScopeTraits) == 0 && !hasUnknownTrait {
		return selectSingleImpl(tk, methodName, "inherent", inherents)
	}
	if len(inherents) > 0 && isMethodCall && !hasUnknownTrait && allSameConcreteMethod(inherents, inScopeTraits) {
		return selectSingleImpl(tk, methodName, "inherent", inherents)
	}
	if len(inherents) > 0 {
		return methodTarget{}, fmt.Sprintf("method %s on %s has competing impls that cannot be statically resolved", methodName, tk.name), false
	}
	if hasUnknownTrait || len(inScopeTraits) > 1 {
		return methodTarget{}, fmt.Sprintf("trait method %s on %s is ambiguous or unresolved in scope", methodName, tk.name), false
	}
	if len(inScopeTraits) == 0 {
		return methodTarget{}, fmt.Sprintf("trait method %s on %s has no implementing trait in scope", methodName, tk.name), false
	}
	mt := inScopeTraits[0]
	if mt.specialized {
		return methodTarget{}, fmt.Sprintf("trait method %s on specialized type %s cannot be statically resolved", methodName, tk.name), false
	}
	if isMethodCall {
		if wrapped && mt.traitRef.Resolution == conformance.ResolutionExternal {
			return methodTarget{}, fmt.Sprintf("external trait method %s on wrapped %s may dispatch to wrapper impl", methodName, tk.name), false
		}
		if refDepth >= 2 {
			return methodTarget{}, fmt.Sprintf("trait method %s on nested reference to %s may dispatch to reference impl", methodName, tk.name), false
		}
	}
	return mt, "", true
}

func (idx *resIndex) blockingMethodReason(fc *fileResolveCtx, origin *targetTree, inlineMod, effectiveMod string, useScope *varScope, tk typeKey, recv valType, methodName string, wrapped bool, refDepth int) string {
	if wrapped {
		if stdWrapperOrRefMethods[methodName] {
			return fmt.Sprintf("method %s on wrapped %s may dispatch to std wrapper impl", methodName, tk.name)
		}
		if stdWrapper := idx.provenStdGenericName(fc, recv); stdWrapper != "" && stdWrapperInherentMethods[stdWrapper][methodName] {
			return fmt.Sprintf("method %s on %s<%s> may dispatch to wrapper inherent impl", methodName, stdWrapper, tk.name)
		}
	}
	if refDepth >= 2 && stdWrapperOrRefMethods[methodName] {
		return fmt.Sprintf("method %s on nested reference to %s may dispatch to reference impl", methodName, tk.name)
	}
	if idx.hasBlockingTraitImpl(fc, origin, inlineMod, effectiveMod, useScope, idx.filterTargetsForOrigin(origin, idx.blanketTraitImpls[methodName])) {
		return fmt.Sprintf("method %s on %s may dispatch to an in-scope blanket trait impl", methodName, tk.name)
	}
	if idx.hasBlockingTraitImpl(fc, origin, inlineMod, effectiveMod, useScope, idx.filterTargetsForOrigin(origin, idx.refTraitImpls[methodName])) {
		return fmt.Sprintf("method %s on %s may dispatch to an in-scope reference trait impl", methodName, tk.name)
	}
	if wrapped && idx.hasBlockingTraitImpl(fc, origin, inlineMod, effectiveMod, useScope, idx.filterTargetsForOrigin(origin, idx.wrapperTraitImpls[methodName])) {
		return fmt.Sprintf("method %s on %s may dispatch to an in-scope wrapper trait impl", methodName, tk.name)
	}
	return ""
}

func (idx *resIndex) hasBlockingTraitImpl(fc *fileResolveCtx, origin *targetTree, inlineMod, effectiveMod string, useScope *varScope, impls []methodTarget) bool {
	for _, mt := range impls {
		if idx.traitInScopeInCtx(fc, origin, inlineMod, effectiveMod, useScope, mt) != traitScopeAbsent {
			return true
		}
	}
	return false
}

func (idx *resIndex) filterInScopeTraits(fc *fileResolveCtx, origin *targetTree, inlineMod, effectiveMod string, useScope *varScope, impls []methodTarget) (inScope []methodTarget, hasUnknown bool) {
	for _, mt := range impls {
		switch idx.traitInScopeInCtx(fc, origin, inlineMod, effectiveMod, useScope, mt) {
		case traitScopeMatch:
			inScope = append(inScope, mt)
		case traitScopeUnknown:
			hasUnknown = true
		case traitScopeAbsent:
			// Not in scope at this call site.
		}
	}
	return inScope, hasUnknown
}

func selectSingleImpl(tk typeKey, methodName, label string, cands []methodTarget) (methodTarget, string, bool) {
	if len(cands) != 1 || cands[0].specialized {
		return methodTarget{}, fmt.Sprintf("%s method %s on %s matches multiple or specialized impls", label, methodName, tk.name), false
	}
	return cands[0], "", true
}

func allSameConcreteMethod(inherents, traits []methodTarget) bool {
	if len(inherents) != 1 || len(traits) == 0 || inherents[0].specialized {
		return false
	}
	for _, mt := range traits {
		if mt.specialized {
			return false
		}
	}
	return sameConcreteSelfKind(inherents, traits)
}

func sameConcreteSelfKind(inhMatches, traitMatches []methodTarget) bool {
	var kind selfRecvKind
	set := false
	for _, list := range [][]methodTarget{inhMatches, traitMatches} {
		for _, mt := range list {
			if mt.selfKind != selfRecvByValue && mt.selfKind != selfRecvByRef && mt.selfKind != selfRecvByMutRef {
				return false
			}
			if !set {
				kind = mt.selfKind
				set = true
			} else if mt.selfKind != kind {
				return false
			}
		}
	}
	return set
}

func (idx *resIndex) lookupTraitMethod(tk typeKey, methodName string) (methodTarget, string, bool) {
	if mt, ok := idx.traitMethods[tk][methodName]; ok {
		return mt, "", true
	}
	matches := idx.collectSupertraitMethods(tk, methodName, map[typeKey]bool{tk: true})
	if len(matches) == 1 {
		return matches[0], "", true
	}
	if len(matches) > 1 {
		return methodTarget{}, fmt.Sprintf("trait method %s on %s is ambiguous across supertraits", methodName, tk.name), false
	}
	return methodTarget{}, "", false
}

func (idx *resIndex) collectSupertraitMethods(tk typeKey, methodName string, seen map[typeKey]bool) []methodTarget {
	var out []methodTarget
	for _, super := range idx.traitSupers[tk] {
		if seen[super] {
			continue
		}
		seen[super] = true
		if mt, ok := idx.traitMethods[super][methodName]; ok {
			out = append(out, mt)
			continue
		}
		out = append(out, idx.collectSupertraitMethods(super, methodName, seen)...)
	}
	return out
}

func (idx *resIndex) resolveScopedCall(fc *fileResolveCtx, modPath string, scoped *gotreesitter.Node, hasFirstArg bool, firstArgVT valType, selfSym *resolvedSymbol, bounds map[string][]boundTarget, scope *varScope) (conformance.Reference, valType) {
	lang := fc.pf.lang
	pathNode := scoped.ChildByFieldName("path", lang)
	nameNode := scoped.ChildByFieldName(nodeName, lang)
	if nameNode == nil {
		return undeterminedRef("missing scoped callee name"), valType{}
	}
	calleeName := nameNode.Text(fc.pf.src)
	if pathNode == nil {
		return undeterminedRef(fmt.Sprintf("bare leading path ::%s cannot be statically resolved", calleeName)),
			valType{ref: undeterminedRef(fmt.Sprintf("bare leading path ::%s is unresolved", calleeName))}
	}
	if pathNode.Type(lang) == nodeBracketed {
		if target, retVT, handled := idx.resolveBracketedScopedCall(fc, modPath, pathNode, calleeName, selfSym, bounds, scope); handled {
			return target, retVT
		}
	}
	ex := &extractor{lang: lang, src: fc.pf.src}
	segs, leading, extras := ex.flattenScopedNode(pathNode)
	if len(extras) > 0 && len(segs) == 0 {
		return undeterminedRef("unsupported qualified call receiver"), valType{}
	}
	if len(segs) == 0 {
		return undeterminedRef("empty qualified call"), valType{}
	}
	ownerRef, ownerSym := idx.lookupSegsOrAbsolute(fc, modPath, segs, leading, selfSym, bounds, scope, nsType)
	if ownerRef.Resolution == conformance.ResolutionDeclared {
		if ownerSym != nil && ownerSym.kind == declKindInterface {
			return idx.resolveUnbracketedTraitCall(fc, modPath, ownerRef, ownerSym, calleeName, hasFirstArg, firstArgVT, bounds)
		}
		recvVT := valType{ref: ownerRef, sym: ownerSym, typeNode: pathNode, nodeFile: fc.file, nodeMod: modPath, nodeSelf: selfSym, nodeScope: scope, nodeBounds: bounds}
		if !leading && len(segs) == 1 && segs[0] == kwSelfType {
			if selfVT, ok := scope.getSelf(); ok {
				recvVT = selfVT
			}
		}
		return idx.resolveAssocCallOnRef(fc, modPath, scope, ownerRef, ownerSym, recvVT, calleeName)
	}
	if ownerRef.Resolution == conformance.ResolutionExternal && ownerRef.Name != "" && ownerRef.Name[0] >= 'A' && ownerRef.Name[0] <= 'Z' {
		return idx.resolveAssocCallOnRef(fc, modPath, scope, ownerRef, nil, valType{}, calleeName)
	}
	full := append(append([]string(nil), segs...), calleeName)
	fnRef, fnSym := idx.lookupSegsOrAbsolute(fc, modPath, full, leading, selfSym, bounds, scope, nsValue)
	if fnRef.Resolution != conformance.ResolutionUndetermined {
		return fnRef, idx.callReturnValType(fnRef, fnSym)
	}
	if ownerRef.Resolution == conformance.ResolutionExternal {
		return idx.resolveAssocCallOnRef(fc, modPath, scope, ownerRef, nil, valType{}, calleeName)
	}
	return fnRef, valType{ref: undeterminedRef(fnRef.Reason)}
}

func (idx *resIndex) resolveUnbracketedTraitCall(
	fc *fileResolveCtx,
	modPath string,
	traitRef conformance.Reference,
	traitSym *resolvedSymbol,
	calleeName string,
	hasFirstArg bool,
	firstArgVT valType,
	bounds map[string][]boundTarget,
) (conformance.Reference, valType) {
	tmt, reason, hasTrait := idx.lookupTraitMethod(traitSym.key(), calleeName)
	if !hasTrait {
		if reason == "" {
			reason = fmt.Sprintf("%s::%s has no declared method in observed source", traitSym.name, calleeName)
		}
		return undeterminedRef(reason), valType{ref: undeterminedRef(reason)}
	}
	if tmt.selfKind == selfRecvNone || tmt.selfKind == selfRecvArbitrary {
		r := fmt.Sprintf("trait associated function %s::%s has unobserved concrete Self", traitSym.name, calleeName)
		return undeterminedRef(r), valType{ref: undeterminedRef(r)}
	}
	if !hasFirstArg {
		r := fmt.Sprintf("trait call %s::%s receiver type is not statically known", traitSym.name, calleeName)
		return undeterminedRef(r), valType{ref: undeterminedRef(r)}
	}
	if firstArgVT.ref.Resolution == conformance.ResolutionDeclared && firstArgVT.sym != nil {
		wrapped, refDepth := idx.receiverShape(fc, firstArgVT)
		if wrapped {
			r := fmt.Sprintf("trait call %s::%s on wrapped receiver %s is undetermined", traitSym.name, calleeName, firstArgVT.sym.name)
			return undeterminedRef(r), valType{ref: undeterminedRef(r)}
		}
		if (tmt.selfKind == selfRecvByValue && refDepth >= 1) ||
			((tmt.selfKind == selfRecvByRef || tmt.selfKind == selfRecvByMutRef) && refDepth >= 2) {
			r := fmt.Sprintf("trait call %s::%s on reference receiver %s may dispatch to reference impl", traitSym.name, calleeName, firstArgVT.sym.name)
			return undeterminedRef(r), valType{ref: undeterminedRef(r)}
		}
		if firstArgVT.sym.kind == declKindInterface {
			return declaredRef(tmt.file, tmt.owner, tmt.name), idx.methodReturnValType(tmt, traitSym)
		}
		mt, implReason, ok := idx.lookupExplicitTraitImpl(fc, modPath, firstArgVT.sym.key(), traitRef, traitSym, calleeName)
		if ok {
			return declaredRef(mt.file, mt.owner, mt.name), idx.methodReturnValType(mt, firstArgVT.sym)
		}
		return undeterminedRef(implReason), valType{ref: undeterminedRef(implReason)}
	}
	if firstArgVT.typeNode != nil && isAbstractSelfTypeNode(fc, firstArgVT.typeNode, bounds) {
		return declaredRef(tmt.file, tmt.owner, tmt.name), idx.methodReturnValType(tmt, traitSym)
	}
	r := fmt.Sprintf("trait call %s::%s receiver type is not statically known", traitSym.name, calleeName)
	return undeterminedRef(r), valType{ref: undeterminedRef(r)}
}

func (idx *resIndex) lookupSegsOrAbsolute(fc *fileResolveCtx, modPath string, segs []string, leading bool, selfSym *resolvedSymbol, bounds map[string][]boundTarget, scope *varScope, ns lookupNamespace) (conformance.Reference, *resolvedSymbol) {
	if leading {
		return idx.lookupAbsoluteSegs(fc, segs, ns, 0)
	}
	return idx.lookupSegsAtDepth(fc, modPath, segs, selfSym, bounds, scope, ns, 0)
}

func (idx *resIndex) resolveBracketedScopedCall(fc *fileResolveCtx, modPath string, pathNode *gotreesitter.Node, calleeName string, selfSym *resolvedSymbol, bounds map[string][]boundTarget, scope *varScope) (conformance.Reference, valType, bool) {
	lang := fc.pf.lang
	if qt := findChildOfType(pathNode, nodeQualified, lang); qt != nil {
		target, retVT, handled := idx.resolveQualifiedTraitCall(fc, modPath, qt, calleeName, selfSym, bounds, scope)
		return target, retVT, handled
	}
	if pathNode.NamedChildCount() != 1 {
		return conformance.Reference{}, valType{}, false
	}
	inner := pathNode.NamedChild(0)
	ownerRef, ownerSym := idx.resolveTypeNodeInScope(fc, modPath, inner, selfSym, bounds, scope)
	recvVT := valType{ref: ownerRef, sym: ownerSym, typeNode: inner, nodeFile: fc.file, nodeMod: modPath, nodeSelf: selfSym, nodeScope: scope, nodeBounds: bounds}
	target, retVT := idx.resolveAssocCallOnRef(fc, modPath, scope, ownerRef, ownerSym, recvVT, calleeName)
	return target, retVT, true
}

func (idx *resIndex) resolveQualifiedTraitCall(fc *fileResolveCtx, modPath string, qt *gotreesitter.Node, calleeName string, selfSym *resolvedSymbol, bounds map[string][]boundTarget, scope *varScope) (conformance.Reference, valType, bool) {
	lang := fc.pf.lang
	alias := qt.ChildByFieldName(fieldAlias, lang)
	if alias == nil {
		return conformance.Reference{}, valType{}, false
	}
	traitRef, traitSym := idx.resolveNamedTypeNodeInScope(fc, modPath, alias, selfSym, bounds, scope)
	selfNode := qt.ChildByFieldName(nodeType, lang)
	if selfNode == nil || isAbstractSelfTypeNode(fc, selfNode, bounds) {
		target, retVT := idx.resolveAssocCallOnRef(fc, modPath, scope, traitRef, traitSym, valType{}, calleeName)
		return target, retVT, true
	}
	if idx.isWrappedOrRefTypeNode(fc, modPath, selfNode, scope) {
		reason := fmt.Sprintf("trait-qualified call %s on reference or wrapper self type is undetermined", calleeName)
		return undeterminedRef(reason), valType{ref: undeterminedRef(reason)}, true
	}
	targetSelfRef, targetSelfSym := idx.resolveConcreteSelfType(fc, modPath, selfNode, selfSym, bounds, scope)
	if targetSelfRef.Resolution != conformance.ResolutionDeclared || targetSelfSym == nil {
		reason := fmt.Sprintf("trait-qualified call %s on non-declared self type %s is undetermined", calleeName, normalizeTypeText(selfNode.Text(fc.pf.src)))
		return undeterminedRef(reason), valType{ref: undeterminedRef(reason)}, true
	}
	if targetSelfSym.kind == declKindInterface {
		target, retVT := idx.resolveAssocCallOnRef(fc, modPath, scope, traitRef, traitSym, valType{}, calleeName)
		return target, retVT, true
	}
	mt, reason, ok := idx.lookupExplicitTraitImpl(fc, modPath, targetSelfSym.key(), traitRef, traitSym, calleeName)
	if ok {
		return declaredRef(mt.file, mt.owner, mt.name), idx.methodReturnValType(mt, targetSelfSym), true
	}
	return undeterminedRef(reason), valType{ref: undeterminedRef(reason)}, true
}

func isAbstractSelfTypeNode(fc *fileResolveCtx, tn *gotreesitter.Node, bounds map[string][]boundTarget) bool {
	if fc == nil || fc.pf.lang == nil {
		return false
	}
	lang := fc.pf.lang
	tn = unwrapParenTypeNode(tn, lang)
	if tn == nil {
		return false
	}
	switch tn.Type(lang) {
	case nodeDynType:
		return true
	case nodeTypeIdentifier, nodeIdentifier:
		_, isBound := bounds[tn.Text(fc.pf.src)]
		return isBound
	default:
		return false
	}
}

func (idx *resIndex) isWrappedOrRefTypeNode(fc *fileResolveCtx, modPath string, tn *gotreesitter.Node, useScope *varScope) bool {
	if fc == nil || fc.pf.lang == nil {
		return false
	}
	lang := fc.pf.lang
	tn = unwrapParenTypeNode(tn, lang)
	if tn == nil {
		return false
	}
	switch tn.Type(lang) {
	case nodeRefType, nodePtrType:
		return true
	case nodeGenericType:
		baseName, isStd := idx.isProvenStdGenericInScope(fc, modPath, tn.ChildByFieldName(nodeType, lang), useScope)
		return isStd && (transparentWrappers[baseName] || baseName == typeResultName)
	default:
		return false
	}
}

func (idx *resIndex) resolveConcreteSelfType(fc *fileResolveCtx, modPath string, tn *gotreesitter.Node, selfSym *resolvedSymbol, bounds map[string][]boundTarget, useScope *varScope) (conformance.Reference, *resolvedSymbol) {
	lang := fc.pf.lang
	curFC := fc
	curMod := modPath
	curScope := useScope
	seen := map[typeKey]bool{}
	for step := 0; step < 8 && tn != nil && curFC != nil && curFC.pf.lang != nil; step++ {
		tn = unwrapParenTypeNode(tn, lang)
		if tn == nil {
			return undeterminedRef("missing self type"), nil
		}
		if tn.Type(lang) == nodeGenericType {
			tn = tn.ChildByFieldName(nodeType, lang)
		}
		ref, sym := idx.resolveNamedTypeNodeInScope(curFC, curMod, tn, selfSym, bounds, curScope)
		if aliasNode, targetFC, aliasMod := idx.typeAliasTarget(sym, seen); aliasNode != nil {
			curFC, curMod, curScope, tn = targetFC, aliasMod, nil, aliasNode
			lang = curFC.pf.lang
			continue
		}
		return ref, sym
	}
	return undeterminedRef("cyclic or unresolved self type"), nil
}

func (idx *resIndex) lookupExplicitTraitImpl(fc *fileResolveCtx, _ string, selfKey typeKey, traitRef conformance.Reference, traitSym *resolvedSymbol, methodName string) (methodTarget, string, bool) {
	if fc == nil {
		return idx.lookupExplicitTraitImplInCtx(nil, selfKey, traitRef, traitSym, methodName)
	}
	ctxs := idx.fileContexts(fc.file)
	firstMT, firstReason, firstOK := idx.lookupExplicitTraitImplInCtx(ctxs[0].target, selfKey, traitRef, traitSym, methodName)
	for _, ctx := range ctxs[1:] {
		nextMT, _, nextOK := idx.lookupExplicitTraitImplInCtx(ctx.target, selfKey, traitRef, traitSym, methodName)
		if !sameMethodTargetOutcome(firstMT, firstOK, nextMT, nextOK) {
			return methodTarget{}, fmt.Sprintf("trait impl %s on %s resolves differently across crate targets sharing %s", methodName, selfKey.name, fc.file), false
		}
	}
	return firstMT, firstReason, firstOK
}

func (idx *resIndex) lookupExplicitTraitImplInCtx(origin *targetTree, selfKey typeKey, traitRef conformance.Reference, traitSym *resolvedSymbol, methodName string) (methodTarget, string, bool) {
	for _, bmt := range idx.filterTargetsForOrigin(origin, idx.blanketTraitImpls[methodName]) {
		if traitTargetMatches(bmt, traitRef, traitSym) {
			return methodTarget{}, fmt.Sprintf("trait method %s on %s may dispatch to blanket trait impl", methodName, selfKey.name), false
		}
	}
	var matches []methodTarget
	for _, mt := range idx.filterTargetsForOrigin(origin, idx.traitImpls[selfKey][methodName]) {
		if traitTargetMatches(mt, traitRef, traitSym) {
			matches = append(matches, mt)
		}
	}
	if len(matches) == 0 {
		return methodTarget{}, fmt.Sprintf("trait method %s on %s has no matching trait impl in observed source", methodName, selfKey.name), false
	}
	return selectSingleImpl(selfKey, methodName, "trait", matches)
}

func traitTargetMatches(mt methodTarget, traitRef conformance.Reference, traitSym *resolvedSymbol) bool {
	if traitRef.Resolution == conformance.ResolutionDeclared && traitSym != nil {
		return mt.traitKey != nil && *mt.traitKey == traitSym.key()
	}
	if traitRef.Resolution == conformance.ResolutionExternal && mt.traitRef.Resolution == conformance.ResolutionExternal {
		if mt.traitRef.Name != traitRef.Name {
			return false
		}
		return mt.traitRef.Package == traitRef.Package || (isStdPackage(mt.traitRef.Package) && isStdPackage(traitRef.Package))
	}
	return false
}

func isStdOptionPackage(pkg string) bool {
	return pkg == stdPkgName || pkg == corePkgName ||
		pkg == "std::option" || pkg == "core::option" ||
		strings.HasPrefix(pkg, "std::prelude") || strings.HasPrefix(pkg, "core::prelude")
}

func isStdResultPackage(pkg string) bool {
	return pkg == stdPkgName || pkg == corePkgName ||
		pkg == "std::result" || pkg == "core::result" ||
		strings.HasPrefix(pkg, "std::prelude") || strings.HasPrefix(pkg, "core::prelude")
}

func isStdVariantCtor(pkg, ownerName, methodName string) bool {
	if ownerName == typeOptionName && methodName == ctorSome {
		return isStdOptionPackage(pkg)
	}
	if ownerName == typeResultName && (methodName == ctorOk || methodName == ctorErr) {
		return isStdResultPackage(pkg) || pkg == "std::io" || pkg == "std::fmt" || pkg == "core::fmt"
	}
	return false
}

func (idx *resIndex) resolveAssocCallOnRef(fc *fileResolveCtx, modPath string, scope *varScope, ownerRef conformance.Reference, ownerSym *resolvedSymbol, recvVT valType, methodName string) (conformance.Reference, valType) {
	if ownerRef.Resolution == conformance.ResolutionDeclared {
		if ownerSym == nil {
			return undeterminedRef(fmt.Sprintf("%s::%s has no resolved owner symbol", ownerRef.Name, methodName)), valType{}
		}
		tk := ownerSym.key()
		mt, reason, ok := idx.lookupMethodOnType(fc, modPath, scope, tk, recvVT, methodName, false)
		if ok {
			ownerForRet := mt.ownerSym
			return declaredRef(mt.file, mt.owner, mt.name), idx.methodReturnValType(mt, &ownerForRet)
		}
		if reason != "" {
			return undeterminedRef(reason), valType{ref: undeterminedRef(reason)}
		}
		if ownerSym.kind == declKindEnum {
			return declaredRef(ownerRef.File, "", ownerRef.Name), valType{ref: ownerRef, sym: ownerSym}
		}
		return undeterminedRef(fmt.Sprintf("%s::%s has no declared method in observed source", ownerRef.Name, methodName)), valType{}
	}
	if ownerRef.Resolution == conformance.ResolutionExternal {
		if isStdPackage(ownerRef.Package) && (isStdVariantCtor(ownerRef.Package, ownerRef.Name, methodName) || (stdRangeTypes[ownerRef.Name] && methodName == "new")) {
			return externalRef(ownerRef.Package, ownerRef.Name, methodName), valType{ref: ownerRef}
		}
		return externalRef(ownerRef.Package, ownerRef.Name, methodName),
			valType{ref: undeterminedRef(fmt.Sprintf("return type of external call %s::%s is unobserved", ownerRef.Name, methodName))}
	}
	return undeterminedRef(ownerRef.Reason), valType{}
}

func wrapFutureValType(reason string, output valType) valType {
	if output.ref.IsZero() && output.typeNode == nil {
		return valType{ref: undeterminedRef(reason)}
	}
	out := output
	return valType{
		ref:          undeterminedRef(reason),
		futureOutput: &out,
	}
}

func (idx *resIndex) callableReturnValType(fc *fileResolveCtx, dm declNodeMeta, owner *resolvedSymbol) valType {
	if fc == nil || dm.returnNode == nil {
		if dm.isAsync {
			return valType{ref: undeterminedRef("async call returns a future")}
		}
		return valType{}
	}
	bounds := idx.unsubstitutedCallableTypeParams(fc, dm)
	ref, sym := idx.resultOwnType(fc, dm.modPath, dm.returnNode, owner, bounds)
	out := valType{
		ref: ref, sym: sym, typeNode: dm.returnNode, nodeFile: fc.file, nodeMod: dm.modPath,
		nodeSelf: owner, nodeBounds: bounds,
	}
	if dm.isAsync {
		return wrapFutureValType("async call returns a future", out)
	}
	return out
}

func (idx *resIndex) methodReturnValType(mt methodTarget, fallbackSelf *resolvedSymbol) valType {
	fc := idx.files[mt.file]
	if fc == nil || mt.declIdx < 0 || mt.declIdx >= len(fc.df.declMetas) {
		return valType{}
	}
	dm := fc.df.declMetas[mt.declIdx]
	owner := idx.callableSelfSymbol(fc, dm)
	if dm.traitOwnerIdx >= 0 && fallbackSelf != nil && fallbackSelf.kind != declKindInterface {
		owner = fallbackSelf
	}
	if owner == nil {
		owner = fallbackSelf
	}
	return idx.callableReturnValType(fc, dm, owner)
}

func externalCallReturnValType(fnRef conformance.Reference) valType {
	if fnRef.Resolution != conformance.ResolutionExternal || fnRef.Owner != "" {
		return valType{ref: undeterminedRef("external call result")}
	}
	switch fnRef.Name {
	case ctorSome:
		if isStdOptionPackage(fnRef.Package) {
			return valType{ref: externalRef(fnRef.Package, "", typeOptionName)}
		}
	case ctorOk, ctorErr:
		if isStdResultPackage(fnRef.Package) {
			return valType{ref: externalRef(fnRef.Package, "", typeResultName)}
		}
	}
	return valType{ref: undeterminedRef("external call result")}
}

func (idx *resIndex) callReturnValType(fnRef conformance.Reference, fnSym *resolvedSymbol) valType {
	if fnRef.Resolution != conformance.ResolutionDeclared {
		return externalCallReturnValType(fnRef)
	}
	if fnSym == nil {
		return valType{}
	}
	if fnSym.kind == declKindStruct || fnSym.kind == declKindEnum {
		return valType{ref: fnRef, sym: fnSym}
	}
	fc := idx.files[fnRef.File]
	if fc == nil || fnSym.declIdx < 0 || fnSym.declIdx >= len(fc.df.declMetas) {
		return valType{}
	}
	return idx.callableReturnValType(fc, fc.df.declMetas[fnSym.declIdx], nil)
}
