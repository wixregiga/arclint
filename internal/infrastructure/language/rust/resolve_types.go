package rust

import (
	"fmt"

	"github.com/odvcencio/gotreesitter"

	"github.com/wixregiga/arclint/internal/domain/conformance"
)

type holdsSite struct {
	file   string
	src    []byte
	offset uint32
}

func (idx *resIndex) resolveFileFieldTypes(fc *fileResolveCtx) {
	for i := range fc.df.decls {
		d := &fc.df.decls[i]
		m := fc.df.declMetas[i]
		switch d.Kind {
		case declKindField:
			ownerItem, ownerFound := fc.typeItemsByScope[m.modPath][d.Owner]
			var bounds map[string][]boundTarget
			var selfSym *resolvedSymbol
			if ownerFound {
				sCopy := ownerItem
				selfSym = &sCopy
				it := fc.df.items[ownerItem.itemIdx]
				bounds = collectBounds(fc, it.modPath, it.typeParams, it.whereNode, idx)
			}
			if m.typeNode == nil {
				d.Type = undeterminedRef(d.Name + " has no declared type")
				d.Holds = []conformance.Reference{d.Type}
				continue
			}
			d.Type, _ = idx.fieldOwnTypeMaybeCrate(fc, m.modPath, m.typeNode, m.cratePrefixed, selfSym, bounds)
			d.Holds = idx.collectHoldsMaybeCrate(fc, m.modPath, m.typeNode, m.cratePrefixed, selfSym, bounds, nil)
		case declKindFunc, declKindMethod:
			if m.returnNode == nil || normalizeTypeText(m.returnNode.Text(fc.pf.src)) == unitTypeText {
				d.Type = undeterminedRef("the function declares no result")
				continue
			}
			bounds := idx.callableBounds(fc, m)
			selfSym := idx.callableSelfSymbol(fc, m)
			d.Type, _ = idx.resultOwnType(fc, m.modPath, m.returnNode, selfSym, bounds)
		}
	}
}

func (idx *resIndex) fieldOwnTypeMaybeCrate(fc *fileResolveCtx, modPath string, tn *gotreesitter.Node, cratePrefixed bool, selfSym *resolvedSymbol, bounds map[string][]boundTarget) (conformance.Reference, *resolvedSymbol) {
	if cratePrefixed {
		return idx.resolveCratePrefixedType(fc, modPath, tn, selfSym, bounds, nil, false, map[typeKey]bool{}, nil)
	}
	return idx.resolveOwnType(fc, modPath, tn, selfSym, bounds, nil, false, map[typeKey]bool{}, nil)
}

func (idx *resIndex) resolveCratePrefixedType(fc *fileResolveCtx, modPath string, tn *gotreesitter.Node, selfSym *resolvedSymbol, bounds map[string][]boundTarget, useScope *varScope, unwrapResult bool, seen map[typeKey]bool, siteOut *holdsSite) (conformance.Reference, *resolvedSymbol) {
	if tn == nil || fc == nil || fc.pf.lang == nil {
		return idx.resolveOwnType(fc, modPath, tn, selfSym, bounds, useScope, unwrapResult, seen, siteOut)
	}
	lang := fc.pf.lang
	switch tn.Type(lang) {
	case nodeGenericType:
		base := tn.ChildByFieldName(nodeType, lang)
		if siteOut != nil {
			off := tn.StartByte()
			if base != nil {
				off = typeLeafOffset(base, lang)
			}
			*siteOut = holdsSite{file: fc.file, src: fc.pf.src, offset: off}
		}
		ex := &extractor{lang: lang, src: fc.pf.src}
		segs, _, _ := ex.flattenScopedNode(base)
		if len(segs) == 0 {
			return idx.resolveOwnType(fc, modPath, tn, selfSym, bounds, useScope, unwrapResult, seen, siteOut)
		}
		return idx.lookupSegsAtDepth(fc, modPath, append([]string{kwCrate}, segs...), selfSym, bounds, useScope, nsType, 0)
	case nodeScopedTypeIdentifier, nodeScopedIdentifier:
		if siteOut != nil {
			*siteOut = holdsSite{file: fc.file, src: fc.pf.src, offset: typeLeafOffset(tn, lang)}
		}
		ex := &extractor{lang: lang, src: fc.pf.src}
		segs, _, _ := ex.flattenScopedNode(tn)
		if len(segs) == 0 {
			return idx.resolveOwnType(fc, modPath, tn, selfSym, bounds, useScope, unwrapResult, seen, siteOut)
		}
		ref, sym := idx.lookupSegsAtDepth(fc, modPath, append([]string{kwCrate}, segs...), selfSym, bounds, useScope, nsType, 0)
		if aliasNode, targetFC, aliasMod := idx.typeAliasTarget(sym, seen); aliasNode != nil {
			rhsRef, rhsSym := idx.resolveOwnType(targetFC, aliasMod, aliasNode, nil, nil, nil, unwrapResult, seen, siteOut)
			if rhsRef.Resolution == conformance.ResolutionDeclared {
				return rhsRef, rhsSym
			}
		}
		return ref, sym
	default:
		return idx.resolveOwnType(fc, modPath, tn, selfSym, bounds, useScope, unwrapResult, seen, siteOut)
	}
}

func (idx *resIndex) collectHoldsMaybeCrate(fc *fileResolveCtx, modPath string, tn *gotreesitter.Node, cratePrefixed bool, selfSym *resolvedSymbol, bounds map[string][]boundTarget, sites *[]holdsSite) []conformance.Reference {
	var out []conformance.Reference
	seen := map[typeKey]bool{}
	if cratePrefixed {
		idx.walkCratePrefixedHolds(fc, modPath, tn, selfSym, bounds, seen, &out, sites)
		return out
	}
	idx.walkHolds(fc, modPath, tn, selfSym, bounds, seen, &out, sites)
	return out
}

func (idx *resIndex) walkCratePrefixedHolds(fc *fileResolveCtx, modPath string, tn *gotreesitter.Node, selfSym *resolvedSymbol, bounds map[string][]boundTarget, seen map[typeKey]bool, out *[]conformance.Reference, sites *[]holdsSite) {
	if tn == nil || fc == nil || fc.pf.lang == nil {
		idx.walkHolds(fc, modPath, tn, selfSym, bounds, seen, out, sites)
		return
	}
	lang := fc.pf.lang
	switch tn.Type(lang) {
	case nodeGenericType:
		base := tn.ChildByFieldName(nodeType, lang)
		ex := &extractor{lang: lang, src: fc.pf.src}
		segs, _, _ := ex.flattenScopedNode(base)
		if len(segs) > 0 {
			baseRef, _ := idx.lookupSegsAtDepth(fc, modPath, append([]string{kwCrate}, segs...), selfSym, bounds, nil, nsType, 0)
			if out != nil {
				*out = append(*out, baseRef)
			}
			if sites != nil {
				off := tn.StartByte()
				if base != nil {
					off = typeLeafOffset(base, lang)
				}
				*sites = append(*sites, holdsSite{file: fc.file, src: fc.pf.src, offset: off})
			}
		}
		if args := tn.ChildByFieldName(nodeTypeArgs, lang); args != nil {
			for i := 0; i < args.NamedChildCount(); i++ {
				arg := args.NamedChild(i)
				if arg.Type(lang) == nodeLifetime || arg.Type(lang) == nodeTypeBinding {
					continue
				}
				idx.walkHolds(fc, modPath, arg, selfSym, bounds, seen, out, sites)
			}
		}
	case nodeScopedTypeIdentifier, nodeScopedIdentifier:
		ex := &extractor{lang: lang, src: fc.pf.src}
		segs, _, _ := ex.flattenScopedNode(tn)
		if len(segs) == 0 {
			idx.walkHolds(fc, modPath, tn, selfSym, bounds, seen, out, sites)
			return
		}
		ref, sym := idx.lookupSegsAtDepth(fc, modPath, append([]string{kwCrate}, segs...), selfSym, bounds, nil, nsType, 0)
		if out != nil {
			*out = append(*out, ref)
		}
		if sites != nil {
			*sites = append(*sites, holdsSite{file: fc.file, src: fc.pf.src, offset: typeLeafOffset(tn, lang)})
		}
		if aliasNode, targetFC, aliasMod := idx.typeAliasTarget(sym, seen); aliasNode != nil {
			idx.walkHolds(targetFC, aliasMod, aliasNode, nil, nil, seen, out, sites)
		}
	default:
		idx.walkHolds(fc, modPath, tn, selfSym, bounds, seen, out, sites)
	}
}

func (idx *resIndex) resultOwnType(fc *fileResolveCtx, modPath string, tn *gotreesitter.Node, selfSym *resolvedSymbol, bounds map[string][]boundTarget) (conformance.Reference, *resolvedSymbol) {
	return idx.resolveOwnType(fc, modPath, tn, selfSym, bounds, nil, true, map[typeKey]bool{}, nil)
}

func (idx *resIndex) resolveTypeNode(fc *fileResolveCtx, modPath string, tn *gotreesitter.Node, selfSym *resolvedSymbol, bounds map[string][]boundTarget) (conformance.Reference, *resolvedSymbol) {
	return idx.resolveTypeNodeInScope(fc, modPath, tn, selfSym, bounds, nil)
}

func (idx *resIndex) resolveTypeNodeInScope(fc *fileResolveCtx, modPath string, tn *gotreesitter.Node, selfSym *resolvedSymbol, bounds map[string][]boundTarget, useScope *varScope) (conformance.Reference, *resolvedSymbol) {
	return idx.resolveOwnType(fc, modPath, tn, selfSym, bounds, useScope, false, map[typeKey]bool{}, nil)
}

func (idx *resIndex) resolveNamedTypeNode(fc *fileResolveCtx, modPath string, tn *gotreesitter.Node, selfSym *resolvedSymbol, bounds map[string][]boundTarget) (conformance.Reference, *resolvedSymbol) {
	return idx.resolveNamedTypeNodeInScope(fc, modPath, tn, selfSym, bounds, nil)
}

func (idx *resIndex) resolveNamedTypeNodeInScope(fc *fileResolveCtx, modPath string, tn *gotreesitter.Node, selfSym *resolvedSymbol, bounds map[string][]boundTarget, useScope *varScope) (conformance.Reference, *resolvedSymbol) {
	return idx.resolveNamedTypeNodeAtDepth(fc, modPath, tn, selfSym, bounds, useScope, 0)
}

func (idx *resIndex) resolveNamedTypeNodeAtDepth(fc *fileResolveCtx, modPath string, tn *gotreesitter.Node, selfSym *resolvedSymbol, bounds map[string][]boundTarget, useScope *varScope, depth int) (conformance.Reference, *resolvedSymbol) {
	if tn == nil {
		return undeterminedRef("missing type node"), nil
	}
	lang := fc.pf.lang
	switch tn.Type(lang) {
	case nodePrimType:
		return externalRef("", "", tn.Text(fc.pf.src)), nil
	case nodeScopedTypeIdentifier, nodeScopedIdentifier:
		ex := &extractor{lang: lang, src: fc.pf.src}
		segs, leading, _ := ex.flattenScopedNode(tn)
		if leading {
			return idx.lookupAbsoluteSegs(fc, segs, nsType, depth)
		}
		return idx.lookupSegsAtDepth(fc, modPath, segs, selfSym, bounds, useScope, nsType, depth)
	case nodeTypeIdentifier, nodeIdentifier, kwCrate, kwSelf, kwSuper:
		return idx.lookupSegsAtDepth(fc, modPath, []string{tn.Text(fc.pf.src)}, selfSym, bounds, useScope, nsType, depth)
	case nodeGenericType:
		return idx.resolveNamedTypeNodeAtDepth(fc, modPath, tn.ChildByFieldName(nodeType, lang), selfSym, bounds, useScope, depth)
	case nodeFuncType:
		return localRef(normalizeTypeText(tn.Text(fc.pf.src))), nil
	}
	return undeterminedRef(fmt.Sprintf("unsupported type form %q", normalizeTypeText(tn.Text(fc.pf.src)))), nil
}

// resolveOwnType follows Rust references, pointers, smart pointers, Option,
// (optionally) Result<T, E>, and non-generic type aliases targeting repo types.
func (idx *resIndex) resolveOwnType(fc *fileResolveCtx, modPath string, tn *gotreesitter.Node, selfSym *resolvedSymbol, bounds map[string][]boundTarget, useScope *varScope, unwrapResult bool, seen map[typeKey]bool, siteOut *holdsSite) (conformance.Reference, *resolvedSymbol) {
	if tn == nil {
		return undeterminedRef("missing type node"), nil
	}
	lang := fc.pf.lang
	setSite := func(n *gotreesitter.Node) {
		if siteOut != nil && n != nil {
			*siteOut = holdsSite{file: fc.file, src: fc.pf.src, offset: typeLeafOffset(n, lang)}
		}
	}
	switch tn.Type(lang) {
	case nodeRefType, nodePtrType, nodeParenType:
		return idx.resolveOwnType(fc, modPath, unwrapTypeField(tn, lang), selfSym, bounds, useScope, unwrapResult, seen, siteOut)
	case nodeDynType, nodeAbsType:
		tr := tn.ChildByFieldName(nodeTrait, lang)
		if tr == nil && tn.NamedChildCount() > 0 {
			tr = tn.NamedChild(0)
		}
		return idx.resolveOwnType(fc, modPath, tr, selfSym, bounds, useScope, unwrapResult, seen, siteOut)
	case nodeBoundedType:
		return idx.resolveBoundedType(fc, modPath, tn, selfSym, bounds, useScope, seen, siteOut)
	case nodeFuncType, nodeArrayType, nodeTupleType, nodeUnitType:
		setSite(tn)
		return localRef(normalizeTypeText(tn.Text(fc.pf.src))), nil
	case nodeGenericType:
		base := tn.ChildByFieldName(nodeType, lang)
		if baseName, isStd := idx.isProvenStdGenericInScope(fc, modPath, base, useScope); isStd {
			if transparentWrappers[baseName] || (unwrapResult && baseName == typeResultName) {
				if firstArg := firstTypeArg(tn, lang); firstArg != nil {
					return idx.resolveOwnType(fc, modPath, firstArg, selfSym, bounds, useScope, unwrapResult, seen, siteOut)
				}
			}
		}
		setSite(tn)
		return idx.resolveNamedTypeNodeInScope(fc, modPath, base, selfSym, bounds, useScope)
	default:
		ref, sym := idx.resolveNamedTypeNodeInScope(fc, modPath, tn, selfSym, bounds, useScope)
		setSite(tn)
		if aliasNode, targetFC, aliasMod := idx.typeAliasTarget(sym, seen); aliasNode != nil {
			rhsRef, rhsSym := idx.resolveOwnType(targetFC, aliasMod, aliasNode, nil, nil, nil, unwrapResult, seen, siteOut)
			if rhsRef.Resolution == conformance.ResolutionDeclared {
				return rhsRef, rhsSym
			}
		}
		setSite(tn)
		return ref, sym
	}
}

func (idx *resIndex) resolveBoundedType(fc *fileResolveCtx, modPath string, tn *gotreesitter.Node, selfSym *resolvedSymbol, bounds map[string][]boundTarget, useScope *varScope, seen map[typeKey]bool, siteOut *holdsSite) (conformance.Reference, *resolvedSymbol) {
	for i := 0; i < tn.NamedChildCount(); i++ {
		c := tn.NamedChild(i)
		if c.Type(fc.pf.lang) == nodeLifetime {
			continue
		}
		ref, sym := idx.resolveOwnType(fc, modPath, c, selfSym, bounds, useScope, false, seen, siteOut)
		if isMarkerTraitRef(ref) {
			continue
		}
		return ref, sym
	}
	if siteOut != nil {
		*siteOut = holdsSite{file: fc.file, src: fc.pf.src, offset: tn.StartByte()}
	}
	return localRef(normalizeTypeText(tn.Text(fc.pf.src))), nil
}

func (idx *resIndex) typeAliasTarget(sym *resolvedSymbol, seen map[typeKey]bool) (*gotreesitter.Node, *fileResolveCtx, string) {
	if sym == nil || sym.kind != declKindType {
		return nil, nil, ""
	}
	key := sym.key()
	if seen[key] {
		return nil, nil, ""
	}
	seen[key] = true
	targetFC := idx.files[sym.file]
	if targetFC == nil || sym.itemIdx >= len(targetFC.df.items) {
		return nil, nil, ""
	}
	it := targetFC.df.items[sym.itemIdx]
	if it.targetNode == nil || hasNonLifetimeTypeParam(it.typeParams, targetFC.pf.lang) {
		return nil, nil, ""
	}
	return it.targetNode, targetFC, sym.modPath
}

func (idx *resIndex) walkHolds(fc *fileResolveCtx, modPath string, tn *gotreesitter.Node, selfSym *resolvedSymbol, bounds map[string][]boundTarget, seen map[typeKey]bool, out *[]conformance.Reference, sites *[]holdsSite) {
	if tn == nil {
		return
	}
	lang := fc.pf.lang
	switch tn.Type(lang) {
	case nodeRefType, nodePtrType, nodeParenType:
		idx.walkHolds(fc, modPath, unwrapTypeField(tn, lang), selfSym, bounds, seen, out, sites)
	case nodeDynType, nodeAbsType:
		tr := tn.ChildByFieldName(nodeTrait, lang)
		if tr == nil && tn.NamedChildCount() > 0 {
			tr = tn.NamedChild(0)
		}
		idx.walkHolds(fc, modPath, tr, selfSym, bounds, seen, out, sites)
	case nodeBoundedType:
		for i := 0; i < tn.NamedChildCount(); i++ {
			c := tn.NamedChild(i)
			if c.Type(lang) == nodeLifetime {
				continue
			}
			idx.walkHolds(fc, modPath, c, selfSym, bounds, seen, out, sites)
		}
	case nodeFuncType, nodeUnitType:
		return
	case nodeArrayType:
		idx.walkHolds(fc, modPath, tn.ChildByFieldName(fieldElement, lang), selfSym, bounds, seen, out, sites)
	case nodeTupleType:
		for i := 0; i < tn.NamedChildCount(); i++ {
			idx.walkHolds(fc, modPath, tn.NamedChild(i), selfSym, bounds, seen, out, sites)
		}
	case nodeGenericType:
		base := tn.ChildByFieldName(nodeType, lang)
		if fnLikeTrait(baseTypeIdent(base, lang, fc.pf.src)) {
			return
		}
		baseName, isStd := idx.isProvenStdGeneric(fc, modPath, base)
		if !isStd || (!transparentWrappers[baseName] && baseName != typeResultName) {
			if out != nil {
				baseRef, _ := idx.resolveNamedTypeNode(fc, modPath, base, selfSym, bounds)
				*out = append(*out, baseRef)
			}
			if sites != nil {
				off := tn.StartByte()
				if base != nil {
					off = typeLeafOffset(base, lang)
				}
				*sites = append(*sites, holdsSite{file: fc.file, src: fc.pf.src, offset: off})
			}
		}
		if args := tn.ChildByFieldName(nodeTypeArgs, lang); args != nil {
			for i := 0; i < args.NamedChildCount(); i++ {
				arg := args.NamedChild(i)
				if arg.Type(lang) == nodeLifetime || arg.Type(lang) == nodeTypeBinding {
					continue
				}
				idx.walkHolds(fc, modPath, arg, selfSym, bounds, seen, out, sites)
			}
		}
	default:
		ref, sym := idx.resolveNamedTypeNode(fc, modPath, tn, selfSym, bounds)
		if out != nil {
			*out = append(*out, ref)
		}
		if sites != nil {
			*sites = append(*sites, holdsSite{file: fc.file, src: fc.pf.src, offset: typeLeafOffset(tn, lang)})
		}
		if aliasNode, targetFC, aliasMod := idx.typeAliasTarget(sym, seen); aliasNode != nil {
			idx.walkHolds(targetFC, aliasMod, aliasNode, nil, nil, seen, out, sites)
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

func fnLikeTrait(name string) bool {
	return name == traitFn || name == traitFnMut || name == traitFnOnce
}

func firstTypeArg(genericNode *gotreesitter.Node, lang *gotreesitter.Language) *gotreesitter.Node {
	return typeArgAt(genericNode, lang, 0)
}

func typeArgAt(genericNode *gotreesitter.Node, lang *gotreesitter.Language, wantIdx int) *gotreesitter.Node {
	args := genericNode.ChildByFieldName(nodeTypeArgs, lang)
	if args == nil {
		return nil
	}
	pos := 0
	for i := 0; i < args.NamedChildCount(); i++ {
		c := args.NamedChild(i)
		if c.Type(lang) == nodeLifetime || c.Type(lang) == nodeTypeBinding {
			continue
		}
		if pos == wantIdx {
			return c
		}
		pos++
	}
	return nil
}

func (idx *resIndex) unwrapRefAndAlias(fc *fileResolveCtx, vt valType) (*fileResolveCtx, string, *varScope, map[string][]boundTarget, *gotreesitter.Node) {
	resFC := idx.files[vt.nodeFile]
	if resFC == nil {
		resFC = fc
	}
	resMod := vt.nodeMod
	resScope := vt.nodeScope
	resBounds := vt.nodeBounds
	tn := vt.typeNode
	seen := map[typeKey]bool{}
	for step := 0; step < 8 && tn != nil && resFC != nil && resFC.pf.lang != nil; step++ {
		lang := resFC.pf.lang
		if kind := tn.Type(lang); kind == nodeRefType || kind == nodePtrType || kind == nodeParenType {
			tn = unwrapTypeField(tn, lang)
			continue
		}
		if kind := tn.Type(lang); kind == nodeTypeIdentifier || kind == nodeScopedTypeIdentifier {
			if tn.Text(resFC.pf.src) != kwSelfType {
				_, sym := idx.resolveNamedTypeNodeInScope(resFC, resMod, tn, nil, resBounds, resScope)
				if aliasNode, targetFC, aliasMod := idx.typeAliasTarget(sym, seen); aliasNode != nil {
					resFC, resMod, resScope, resBounds, tn = targetFC, aliasMod, nil, nil, aliasNode
					continue
				}
			}
		}
		break
	}
	return resFC, resMod, resScope, resBounds, tn
}

func (idx *resIndex) receiverShape(fc *fileResolveCtx, vt valType) (wrapped bool, refDepth int) {
	resFC := idx.files[vt.nodeFile]
	if resFC == nil {
		resFC = fc
	}
	resMod := vt.nodeMod
	resScope := vt.nodeScope
	resBounds := vt.nodeBounds
	tn := vt.typeNode
	seen := map[typeKey]bool{}
	for step := 0; step < 8 && tn != nil && resFC != nil && resFC.pf.lang != nil; step++ {
		lang := resFC.pf.lang
		switch tn.Type(lang) {
		case nodeParenType:
			tn = unwrapTypeField(tn, lang)
		case nodeRefType:
			refDepth++
			tn = unwrapTypeField(tn, lang)
		case nodeGenericType:
			base := tn.ChildByFieldName(nodeType, lang)
			if baseName, isStd := idx.isProvenStdGenericInScope(resFC, resMod, base, resScope); isStd && (transparentWrappers[baseName] || baseName == typeResultName) {
				wrapped = true
			}
			tn = nil
		case nodeTypeIdentifier, nodeScopedTypeIdentifier, nodeIdentifier:
			if tn.Text(resFC.pf.src) == kwSelfType {
				tn = nil
				continue
			}
			_, sym := idx.resolveNamedTypeNodeInScope(resFC, resMod, tn, nil, resBounds, resScope)
			if aliasNode, targetFC, aliasMod := idx.typeAliasTarget(sym, seen); aliasNode != nil {
				resFC, resMod, resScope, resBounds, tn = targetFC, aliasMod, nil, nil, aliasNode
				continue
			}
			tn = nil
		default:
			tn = nil
		}
	}
	refDepth += int(vt.refDelta)
	if refDepth < 0 {
		refDepth = 0
	}
	return wrapped, refDepth
}

func (idx *resIndex) unwrapDerefWrapperNode(fc *fileResolveCtx, vt valType) (valType, bool) {
	resFC, resMod, resScope, resBounds, inner := idx.unwrapRefAndAlias(fc, vt)
	if resFC == nil || inner == nil || inner.Type(resFC.pf.lang) != nodeGenericType {
		return valType{}, false
	}
	baseName, isStd := idx.isProvenStdGenericInScope(resFC, resMod, inner.ChildByFieldName(nodeType, resFC.pf.lang), resScope)
	if !isStd || !derefWrappers[baseName] {
		return valType{}, false
	}
	firstArg := firstTypeArg(inner, resFC.pf.lang)
	if firstArg == nil {
		return valType{}, false
	}
	ref, sym := idx.resolveTypeNodeInScope(resFC, resMod, firstArg, vt.nodeSelf, resBounds, resScope)
	return valType{
		ref: ref, sym: sym, typeNode: firstArg, nodeFile: resFC.file, nodeMod: resMod,
		nodeSelf: vt.nodeSelf, nodeScope: resScope, nodeBounds: resBounds,
	}, true
}

func (idx *resIndex) provenStdGenericName(fc *fileResolveCtx, vt valType) string {
	resFC, resMod, resScope, _, tn := idx.unwrapRefAndAlias(fc, vt)
	if resFC == nil || tn == nil || tn.Type(resFC.pf.lang) != nodeGenericType {
		return ""
	}
	name, ok := idx.isProvenStdGenericInScope(resFC, resMod, tn.ChildByFieldName(nodeType, resFC.pf.lang), resScope)
	if !ok {
		return ""
	}
	return name
}

func unwrapResultOrOption(idx *resIndex, fc *fileResolveCtx, vt valType) valType {
	if vt.typeNode == nil {
		return vt
	}
	resFC, resMod, resScope, resBounds, inner := idx.unwrapRefAndAlias(fc, vt)
	if resFC == nil || inner == nil || inner.Type(resFC.pf.lang) != nodeGenericType {
		return vt
	}
	baseName, isStd := idx.isProvenStdGenericInScope(resFC, resMod, inner.ChildByFieldName(nodeType, resFC.pf.lang), resScope)
	if !isStd || (baseName != typeOptionName && baseName != typeResultName) {
		return vt
	}
	arg := firstTypeArg(inner, resFC.pf.lang)
	if arg == nil {
		return vt
	}
	ref, sym := idx.resolveTypeNodeInScope(resFC, resMod, arg, vt.nodeSelf, resBounds, resScope)
	return valType{
		ref: ref, sym: sym, typeNode: arg, nodeFile: resFC.file, nodeMod: resMod,
		nodeSelf: vt.nodeSelf, nodeScope: resScope, nodeBounds: resBounds,
	}
}

func (idx *resIndex) loopElementValType(fc *fileResolveCtx, iterVT valType, selfSym *resolvedSymbol, bounds map[string][]boundTarget) valType {
	if elemVT, ok := idx.elementValType(fc, iterVT, selfSym, bounds, true); ok {
		return elemVT
	}
	return valType{ref: undeterminedRef("iterator element type could not be determined")}
}

func (idx *resIndex) elementValType(fc *fileResolveCtx, vt valType, selfSym *resolvedSymbol, bounds map[string][]boundTarget, forLoop bool) (valType, bool) {
	resFC, resMod, resScope, resBounds, tn := idx.unwrapRefAndAlias(fc, vt)
	if resFC == nil || tn == nil {
		return valType{}, false
	}
	ownerSelf := vt.nodeSelf
	elemBounds := resBounds
	if vt.nodeFile == "" {
		ownerSelf = selfSym
		elemBounds = bounds
	}
	lang := resFC.pf.lang
	switch tn.Type(lang) {
	case nodeArrayType:
		elemNode := tn.ChildByFieldName(fieldElement, lang)
		if elemNode == nil {
			return valType{}, false
		}
		ref, sym := idx.resolveTypeNodeInScope(resFC, resMod, elemNode, ownerSelf, elemBounds, resScope)
		return valType{ref: ref, sym: sym, typeNode: elemNode, nodeFile: resFC.file, nodeMod: resMod, nodeSelf: ownerSelf, nodeScope: resScope, nodeBounds: elemBounds}, true
	case nodeGenericType:
		baseName, isStd := idx.isProvenStdGenericInScope(resFC, resMod, tn.ChildByFieldName(nodeType, lang), resScope)
		if !isStd {
			return valType{}, false
		}
		argIdx, ok := collectionElemArgIndex(baseName, forLoop)
		if !ok {
			return valType{}, false
		}
		arg := typeArgAt(tn, lang, argIdx)
		if arg == nil {
			return valType{}, false
		}
		ref, sym := idx.resolveTypeNodeInScope(resFC, resMod, arg, ownerSelf, elemBounds, resScope)
		return valType{ref: ref, sym: sym, typeNode: arg, nodeFile: resFC.file, nodeMod: resMod, nodeSelf: ownerSelf, nodeScope: resScope, nodeBounds: elemBounds}, true
	}
	return valType{}, false
}

func collectionElemArgIndex(name string, forLoop bool) (int, bool) {
	if forLoop {
		switch name {
		case typeVecName, "VecDeque", "LinkedList", "HashSet", "BTreeSet", typeOptionName, typeResultName:
			return 0, true
		default:
			return 0, false
		}
	}
	switch name {
	case typeVecName, "VecDeque", "Slice":
		return 0, true
	case "HashMap", "BTreeMap":
		return 1, true
	default:
		return 0, false
	}
}

func (idx *resIndex) resolveFieldAccess(fc *fileResolveCtx, recv valType, fieldName string) valType {
	switch recv.ref.Resolution {
	case conformance.ResolutionDeclared:
		return idx.resolveDeclaredFieldAccess(fc, recv, fieldName)
	case conformance.ResolutionExternal:
		return valType{ref: undeterminedRef(fmt.Sprintf("field %s on external type %s is unobserved", fieldName, recv.ref.Name))}
	case conformance.ResolutionLocal, conformance.ResolutionUndetermined:
		return valType{ref: undeterminedRef(fmt.Sprintf("receiver type of field %s is undetermined", fieldName))}
	default:
		return valType{ref: undeterminedRef(fmt.Sprintf("receiver type of field %s is undetermined", fieldName))}
	}
}

func (idx *resIndex) resolveDeclaredFieldAccess(fc *fileResolveCtx, recv valType, fieldName string) valType {
	if recv.sym == nil {
		return valType{ref: undeterminedRef(fmt.Sprintf("field %s on %s has no resolved owner symbol", fieldName, recv.ref.Name))}
	}
	tk := recv.sym.key()
	ft, exists := idx.structFields[tk][fieldName]
	targetFC := idx.files[tk.file]
	if !exists || targetFC == nil || ft.typeNode == nil {
		return valType{ref: undeterminedRef(fmt.Sprintf("field %s on %s could not be resolved", fieldName, recv.ref.Name))}
	}
	if recv.sym.itemIdx < 0 || recv.sym.itemIdx >= len(targetFC.df.items) {
		ref, sym := idx.fieldOwnTypeMaybeCrate(targetFC, ft.modPath, ft.typeNode, ft.cratePrefixed, recv.sym, nil)
		return valType{
			ref: ref, sym: sym, typeNode: ft.typeNode, nodeFile: tk.file, nodeMod: ft.modPath,
			nodeSelf: recv.sym,
		}
	}
	it := targetFC.df.items[recv.sym.itemIdx]
	paramNames, hasOther := declaredTypeParamNames(it.typeParams, targetFC.pf.lang, targetFC.pf.src)
	if len(paramNames) == 0 {
		ref, sym := idx.fieldOwnTypeMaybeCrate(targetFC, ft.modPath, ft.typeNode, ft.cratePrefixed, recv.sym, nil)
		return valType{
			ref: ref, sym: sym, typeNode: ft.typeNode, nodeFile: tk.file, nodeMod: ft.modPath,
			nodeSelf: recv.sym,
		}
	}
	return idx.resolveGenericFieldAccess(fc, recv, targetFC, tk, paramNames, hasOther, ft)
}

func (idx *resIndex) resolveGenericFieldAccess(
	fc *fileResolveCtx,
	recv valType,
	targetFC *fileResolveCtx,
	tk typeKey,
	paramNames []string,
	hasOther bool,
	ft fieldTarget,
) valType {
	fieldBounds := make(map[string][]boundTarget, len(paramNames))
	for _, p := range paramNames {
		fieldBounds[p] = nil
	}
	if !hasOther {
		if vt, ok := idx.substituteFieldTypeParam(fc, recv, targetFC, tk, paramNames, ft, fieldBounds); ok {
			return vt
		}
	}
	ref, sym := idx.fieldOwnTypeMaybeCrate(targetFC, ft.modPath, ft.typeNode, ft.cratePrefixed, recv.sym, fieldBounds)
	return valType{
		ref: ref, sym: sym, typeNode: ft.typeNode, nodeFile: tk.file, nodeMod: ft.modPath,
		nodeSelf: recv.sym, nodeBounds: fieldBounds,
	}
}

func (idx *resIndex) substituteFieldTypeParam(
	fc *fileResolveCtx,
	recv valType,
	targetFC *fileResolveCtx,
	tk typeKey,
	paramNames []string,
	ft fieldTarget,
	fieldBounds map[string][]boundTarget,
) (valType, bool) {
	resFC, resMod, resScope, resBounds, recvTN := idx.unwrapRefAndAlias(fc, recv)
	if resFC == nil || resFC.pf.lang == nil || recvTN == nil || recvTN.Type(resFC.pf.lang) != nodeGenericType {
		return valType{}, false
	}
	lang := resFC.pf.lang
	baseRef, baseSym := idx.resolveNamedTypeNodeInScope(resFC, resMod, recvTN.ChildByFieldName(nodeType, lang), recv.nodeSelf, resBounds, resScope)
	if baseRef.Resolution != conformance.ResolutionDeclared || baseSym == nil || baseSym.key() != tk {
		return valType{}, false
	}
	paramArgs := make(map[string]*gotreesitter.Node, len(paramNames))
	for i, p := range paramNames {
		arg := typeArgAt(recvTN, lang, i)
		if arg == nil || normalizeTypeText(arg.Text(resFC.pf.src)) == "_" {
			continue
		}
		paramArgs[p] = arg
		if arg.Type(lang) == nodeTypeIdentifier {
			if bt, ok := resBounds[arg.Text(resFC.pf.src)]; ok {
				fieldBounds[p] = bt
			}
		}
	}
	param, refDepth := unwrapFieldParamIdent(ft.typeNode, targetFC.pf.lang, targetFC.pf.src)
	if param == "" {
		return valType{}, false
	}
	arg, ok := paramArgs[param]
	if !ok {
		return valType{}, false
	}
	argRef, argSym := idx.resolveTypeNodeInScope(resFC, resMod, arg, recv.nodeSelf, resBounds, resScope)
	return valType{
		ref: argRef, sym: argSym, typeNode: arg,
		nodeFile: resFC.file, nodeMod: resMod, nodeSelf: recv.nodeSelf,
		nodeScope: resScope, nodeBounds: resBounds, refDelta: refDepth,
	}, true
}

func unwrapFieldParamIdent(tn *gotreesitter.Node, lang *gotreesitter.Language, src []byte) (string, int8) {
	var refDepth int8
	for tn != nil {
		switch tn.Type(lang) {
		case nodeParenType:
			tn = unwrapTypeField(tn, lang)
		case nodeRefType:
			if refDepth < 127 {
				refDepth++
			}
			tn = unwrapTypeField(tn, lang)
		case nodeTypeIdentifier:
			return tn.Text(src), refDepth
		default:
			return "", 0
		}
	}
	return "", 0
}
