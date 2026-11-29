package rust

import (
	"fmt"
	"strings"

	"github.com/odvcencio/gotreesitter"

	"github.com/wixregiga/arclint/internal/domain/conformance"
)

func (idx *resIndex) lookupValueSegsInScope(fc *fileResolveCtx, modPath string, segs []string, selfSym *resolvedSymbol, bounds map[string][]boundTarget, useScope *varScope) (conformance.Reference, *resolvedSymbol) {
	return idx.lookupSegsAtDepth(fc, modPath, segs, selfSym, bounds, useScope, nsValue, 0)
}

func (idx *resIndex) lookupAbsoluteSegs(fc *fileResolveCtx, segs []string, ns lookupNamespace, depth int) (conformance.Reference, *resolvedSymbol) {
	if len(segs) == 0 {
		return undeterminedRef("empty absolute type path"), nil
	}
	return idx.resolveAbsolutePath(fc, idx.crateForFile(fc.file), segs, ns, depth)
}

func (idx *resIndex) lookupSegsAtDepth(fc *fileResolveCtx, modPath string, segs []string, selfSym *resolvedSymbol, bounds map[string][]boundTarget, useScope *varScope, ns lookupNamespace, depth int) (conformance.Reference, *resolvedSymbol) {
	if len(segs) == 0 {
		return undeterminedRef("empty type path"), nil
	}
	if len(segs) == 1 && ns == nsType && segs[0] == kwSelfType {
		if selfSym != nil {
			sCopy := *selfSym
			return declaredRef(sCopy.file, "", sCopy.name), &sCopy
		}
		return undeterminedRef("Self has no enclosing type"), nil
	}
	c := idx.crateForFile(fc.file)
	ctxs := idx.fileContexts(fc.file)
	firstRef, firstSym := idx.resolveQualifiedFromScope(fc, c, ctxs[0].target, modPath, joinModPath(ctxs[0].modPath, modPath), segs, depth, useScope, bounds, ns)
	for _, ctx := range ctxs[1:] {
		nextRef, nextSym := idx.resolveQualifiedFromScope(fc, c, ctx.target, modPath, joinModPath(ctx.modPath, modPath), segs, depth, useScope, bounds, ns)
		if !sameResolvedOutcome(firstRef, firstSym, nextRef, nextSym) {
			return undeterminedRef(strings.Join(segs, "::") + " resolves differently across crate targets sharing " + fc.file), nil
		}
	}
	return firstRef, firstSym
}

func (idx *resIndex) crateForFile(file string) *crateInfo {
	if c := idx.res.fileCrate[file]; c != nil {
		return c
	}
	return idx.res.defaultCrate
}

func (idx *resIndex) fileContexts(file string) []fileModCtx {
	c := idx.crateForFile(file)
	if c == nil {
		return []fileModCtx{{target: nil, modPath: ""}}
	}
	if ctxs := c.contextsForFile(file); len(ctxs) > 0 {
		return ctxs
	}
	return []fileModCtx{{target: nil, modPath: c.fileModule[file]}}
}

func sameResolvedOutcome(aRef conformance.Reference, aSym *resolvedSymbol, bRef conformance.Reference, bSym *resolvedSymbol) bool {
	if aRef.Resolution != bRef.Resolution {
		return false
	}
	switch aRef.Resolution {
	case conformance.ResolutionDeclared:
		if aRef.File != bRef.File || aRef.Owner != bRef.Owner || aRef.Name != bRef.Name {
			return false
		}
		if (aSym == nil) != (bSym == nil) {
			return false
		}
		return aSym == nil || aSym.key() == bSym.key()
	case conformance.ResolutionExternal:
		return aRef.Package == bRef.Package && aRef.Owner == bRef.Owner && aRef.Name == bRef.Name
	case conformance.ResolutionLocal:
		return aRef.Name == bRef.Name
	default:
		return true
	}
}

func resolveBoundTargets(name string, bTargets []boundTarget) (conformance.Reference, *resolvedSymbol) {
	if len(bTargets) == 1 {
		return bTargets[0].ref, bTargets[0].sym
	}
	if len(bTargets) > 1 {
		return undeterminedRef(fmt.Sprintf("type parameter %s has multiple trait bounds", name)), nil
	}
	return undeterminedRef(fmt.Sprintf("%s is an unconstrained type parameter", name)), nil
}

func (idx *resIndex) isBlockLocalRootPath(scope *varScope, u rawImport) bool {
	if scope == nil || len(u.segments) == 0 || u.leadingColonColon {
		return false
	}
	root := u.segments[0]
	if root == kwCrate || root == kwSelf || root == kwSuper {
		return false
	}
	return scope.lookupTypeBinding(root) == blockBindLocalType
}

func filterNonBlockLocalImports(idx *resIndex, scope *varScope, imports []rawImport) []rawImport {
	var out []rawImport
	for _, imp := range imports {
		if !idx.isBlockLocalRootPath(scope, imp) {
			out = append(out, imp)
		}
	}
	return out
}

func (idx *resIndex) resolveUseList(
	fc *fileResolveCtx,
	c *crateInfo,
	origin *targetTree,
	effectiveMod string,
	scope *varScope,
	uses []rawImport,
	tail []string,
	ns lookupNamespace,
	depth int,
) (conformance.Reference, *resolvedSymbol, bool) {
	var extRef *conformance.Reference
	for _, u := range uses {
		if scope != nil && idx.isBlockLocalRootPath(scope, u) {
			return undeterminedRef(strings.Join(u.segments, "::") + " refers to a block-local declaration"), nil, true
		}
		expanded := append(append([]string(nil), u.segments...), tail...)
		if len(expanded) == len(tail)+1 && expanded[0] == tailRoot(u, tail) {
			continue
		}
		ref, sym := idx.resolveImportPath(fc, c, origin, effectiveMod, expanded, u.leadingColonColon, ns, depth+1)
		if sym != nil {
			return ref, sym, true
		}
		if ref.Resolution == conformance.ResolutionExternal && extRef == nil {
			rCopy := ref
			extRef = &rCopy
		}
	}
	if extRef != nil {
		return *extRef, nil, true
	}
	return conformance.Reference{}, nil, false
}

func tailRoot(u rawImport, tail []string) string {
	if len(tail) > 0 && len(u.segments) == 1 && u.segments[0] == useBindName(u) {
		return u.segments[0]
	}
	return ""
}

func (idx *resIndex) resolveFromBlockScope(
	fc *fileResolveCtx,
	c *crateInfo,
	origin *targetTree,
	effectiveMod string,
	segs []string,
	ns lookupNamespace,
	depth int,
	useScope *varScope,
) (conformance.Reference, *resolvedSymbol, bool) {
	uses, bk, foundScope := useScope.lookupTypeBindingWithScope(segs[0])
	switch bk {
	case blockBindNone:
		return conformance.Reference{}, nil, false
	case blockBindTypeParam:
		if len(segs) == 1 {
			ref, sym := resolveBoundTargets(segs[0], foundScope.typeParams[segs[0]])
			return ref, sym, true
		}
		return undeterminedRef(fmt.Sprintf("associated path %s on type parameter %s is undetermined", strings.Join(segs, "::"), segs[0])), nil, true
	case blockBindUse:
		return idx.resolveUseList(fc, c, origin, effectiveMod, foundScope, uses, segs[1:], ns, depth)
	case blockBindLocalType:
		return localDeclUndetermined(segs[0]), nil, true
	default:
		return conformance.Reference{}, nil, false
	}
}

func isStdPackage(pkg string) bool {
	root, _, _ := strings.Cut(pkg, "::")
	return isStdlibRoot(root)
}

func (idx *resIndex) isProvenStdGeneric(fc *fileResolveCtx, modPath string, base *gotreesitter.Node) (string, bool) {
	return idx.isProvenStdGenericInScope(fc, modPath, base, nil)
}

func (idx *resIndex) isProvenStdGenericInScope(fc *fileResolveCtx, modPath string, base *gotreesitter.Node, useScope *varScope) (string, bool) {
	if base == nil {
		return "", false
	}
	ref, _ := idx.resolveNamedTypeNodeInScope(fc, modPath, base, nil, nil, useScope)
	if ref.Resolution == conformance.ResolutionExternal && isStdPackage(ref.Package) {
		return ref.Name, true
	}
	return "", false
}

func (idx *resIndex) resolveQualifiedFromScope(
	fc *fileResolveCtx,
	c *crateInfo,
	origin *targetTree,
	inlineMod, effectiveMod string,
	segs []string,
	depth int,
	useScope *varScope,
	bounds map[string][]boundTarget,
	ns lookupNamespace,
) (conformance.Reference, *resolvedSymbol) {
	if depth > 12 || len(segs) == 0 {
		return undeterminedRef("unresolvable path"), nil
	}
	first := segs[0]

	// 1. Crate-relative paths (`crate::`, `self::`, `super::`).
	if first == kwCrate || first == kwSelf || first == kwSuper {
		targetTree, crateSegs, ok := idx.res.resolveRelativeToTarget(origin, effectiveMod, rawImport{segments: segs})
		if !ok {
			return undeterminedRef(strings.Join(segs, "::") + " cannot leave crate root"), nil
		}
		return idx.resolveInTarget(targetTree, crateSegs, ns, depth+1)
	}

	// 2. Block-local item and `use` bindings before enclosing generics, module items, and module-wide uses.
	if ns == nsType || len(segs) > 1 {
		if ref, sym, handled := idx.resolveFromBlockScope(fc, c, origin, effectiveMod, segs, ns, depth, useScope); handled {
			return ref, sym
		}
	} else if uses, foundScope, ok := useScope.lookupUseWithScope(first); ok {
		if ref, sym, handled := idx.resolveUseList(fc, c, origin, effectiveMod, foundScope, uses, segs[1:], ns, depth); handled {
			return ref, sym
		}
	}

	// 3. Function/impl generic type parameters and Rust primitives (type lookups).
	if ns == nsType {
		if bTargets, ok := bounds[first]; ok {
			if len(segs) == 1 {
				return resolveBoundTargets(first, bTargets)
			}
			return undeterminedRef(fmt.Sprintf("associated path %s on type parameter %s is undetermined", strings.Join(segs, "::"), first)), nil
		}
		if len(segs) == 1 && rustPrimitives[first] {
			return externalRef("", "", first), nil
		}
	}

	// 4. Local module item or child inline submodule item matching `ns`.
	if ref, sym, ok := idx.lookupLocalOrChildMod(fc, inlineMod, segs, ns); ok {
		return ref, sym
	}

	// 5. Explicit `use` binding in this module scope (`use crate::...` / `use std::...`).
	if uses := fc.usesByScope[inlineMod][first]; len(uses) > 0 {
		if ref, sym, handled := idx.resolveUseList(fc, c, origin, effectiveMod, nil, uses, segs[1:], ns, depth); handled {
			return ref, sym
		}
	}

	// 6. Direct stdlib root, then declared wildcard imports before std prelude.
	if isStdlibRoot(first) {
		return externalRef(normalizeStdlibPath(first, segs[1:]), "", segs[len(segs)-1]), nil
	}
	if ref, sym, ok := idx.resolveFromWildcards(fc, c, origin, inlineMod, effectiveMod, segs, ns, depth, useScope, true); ok {
		return ref, sym
	}
	if len(segs) == 1 && preludeMatchesNamespace(first, ns) {
		return externalRef(stdPkgName, "", first), nil
	}
	if ref, sym, ok := idx.resolveQualifiedFromCrate(fc, c, origin, inlineMod, effectiveMod, segs, ns, depth, useScope); ok {
		return ref, sym
	}
	return undeterminedRef(strings.Join(segs, "::") + " is neither declared in the file nor imported"), nil
}

func preludeMatchesNamespace(name string, ns lookupNamespace) bool {
	if ns == nsValue {
		return rustPreludeFuncs[name]
	}
	return rustPreludeTypes[name]
}

func (idx *resIndex) lookupLocalOrChildMod(fc *fileResolveCtx, inlineMod string, segs []string, ns lookupNamespace) (conformance.Reference, *resolvedSymbol, bool) {
	items := fc.itemsForNamespace(ns)
	if len(segs) == 1 {
		if sym, ok := items[inlineMod][segs[0]]; ok {
			return declaredRef(sym.file, "", sym.name), &sym, true
		}
		return conformance.Reference{}, nil, false
	}
	nestedMod := joinModPath(inlineMod, strings.Join(segs[:len(segs)-1], "::"))
	if sym, ok := items[nestedMod][segs[len(segs)-1]]; ok {
		return declaredRef(sym.file, "", sym.name), &sym, true
	}
	return conformance.Reference{}, nil, false
}

func (idx *resIndex) resolveDepSegs(fc *fileResolveCtx, first string, tail []string, ns lookupNamespace, depth int) (conformance.Reference, *resolvedSymbol, bool) {
	if dep, ok := idx.res.lookupDep(fc.file, first); ok {
		if dep.internalCrate != nil {
			ref, sym := idx.resolveInTarget(dep.internalCrate.libraryTarget(), tail, ns, depth+1)
			return ref, sym, true
		}
		name := first
		if len(tail) > 0 {
			name = tail[len(tail)-1]
		}
		return externalRef(dep.externalName, "", name), nil, true
	}
	return conformance.Reference{}, nil, false
}

func (idx *resIndex) resolveAbsolutePath(fc *fileResolveCtx, c *crateInfo, segs []string, ns lookupNamespace, depth int) (conformance.Reference, *resolvedSymbol) {
	if depth > 12 || len(segs) == 0 {
		return undeterminedRef("empty absolute path"), nil
	}
	first := segs[0]
	if first == kwCrate || first == kwSelf || first == kwSuper {
		return undeterminedRef("::" + strings.Join(segs, "::") + " does not name an external crate"), nil
	}
	if first == kwTest {
		if ref, sym, ok := idx.resolveDepSegs(fc, first, segs[1:], ns, depth); ok {
			return ref, sym
		}
		return externalRef(normalizeStdlibPath(first, segs[1:]), "", segs[len(segs)-1]), nil
	}
	if isStdlibRoot(first) {
		return externalRef(normalizeStdlibPath(first, segs[1:]), "", segs[len(segs)-1]), nil
	}
	if c != nil && c.libIdent != "" && first == c.libIdent {
		if lib := c.libraryTarget(); lib != nil {
			return idx.resolveInTarget(lib, segs[1:], ns, depth+1)
		}
	}
	if ref, sym, ok := idx.resolveDepSegs(fc, first, segs[1:], ns, depth); ok {
		return ref, sym
	}
	if c.isEdition2015() {
		ctxs := idx.fileContexts(fc.file)
		firstRef, firstSym := idx.resolveInTarget(ctxs[0].target, segs, ns, depth+1)
		for _, ctx := range ctxs[1:] {
			nextRef, nextSym := idx.resolveInTarget(ctx.target, segs, ns, depth+1)
			if !sameResolvedOutcome(firstRef, firstSym, nextRef, nextSym) {
				return undeterminedRef("::" + strings.Join(segs, "::") + " resolves differently across crate targets sharing " + fc.file), nil
			}
		}
		if firstRef.Resolution != conformance.ResolutionUndetermined {
			return firstRef, firstSym
		}
	}
	return undeterminedRef("::" + strings.Join(segs, "::") + " does not name an external crate"), nil
}

func (idx *resIndex) resolveQualifiedFromCrate(fc *fileResolveCtx, c *crateInfo, origin *targetTree, inlineMod, effectiveMod string, segs []string, ns lookupNamespace, depth int, useScope *varScope) (conformance.Reference, *resolvedSymbol, bool) {
	if c == nil {
		return conformance.Reference{}, nil, false
	}
	first := segs[0]
	if c.libIdent != "" && first == c.libIdent {
		if lib := c.libraryTarget(); lib != nil {
			ref, sym := idx.resolveInTarget(lib, segs[1:], ns, depth+1)
			return ref, sym, true
		}
	}
	if ref, sym, ok := idx.resolveDepSegs(fc, first, segs[1:], ns, depth); ok {
		return ref, sym, true
	}
	if ref, sym, ok := idx.resolveFromWildcards(fc, c, origin, inlineMod, effectiveMod, segs, ns, depth, useScope, false); ok {
		return ref, sym, true
	}
	if ref, sym, ok := idx.resolveInOrigin(origin, effectiveMod, segs, ns, depth+1); ok {
		return ref, sym, true
	}
	return conformance.Reference{}, nil, false
}

func (idx *resIndex) resolveInOrigin(origin *targetTree, effectiveMod string, segs []string, ns lookupNamespace, depth int) (conformance.Reference, *resolvedSymbol, bool) {
	if origin == nil {
		return conformance.Reference{}, nil, false
	}
	if effectiveMod != "" {
		relSub := joinSplitSegments(effectiveMod, segs)
		if ref, sym := idx.resolveInTarget(origin, relSub, ns, depth); ref.Resolution != conformance.ResolutionUndetermined {
			return ref, sym, true
		}
	}
	if ref, sym := idx.resolveInTarget(origin, segs, ns, depth); ref.Resolution != conformance.ResolutionUndetermined {
		return ref, sym, true
	}
	return conformance.Reference{}, nil, false
}

func (idx *resIndex) resolveFromWildcards(fc *fileResolveCtx, c *crateInfo, origin *targetTree, inlineMod, effectiveMod string, segs []string, ns lookupNamespace, depth int, useScope *varScope, declaredOnly bool) (conformance.Reference, *resolvedSymbol, bool) {
	for cur := useScope; cur != nil; cur = cur.parent {
		if len(cur.wildcards) == 0 {
			continue
		}
		filtered := filterNonBlockLocalImports(idx, cur, cur.wildcards)
		if len(filtered) == 0 {
			continue
		}
		if ref, sym, ok := idx.matchWildcardList(fc, c, origin, effectiveMod, filtered, segs, ns, depth, declaredOnly); ok {
			return ref, sym, true
		}
	}
	return idx.matchWildcardList(fc, c, origin, effectiveMod, fc.wildcardsByScope[inlineMod], segs, ns, depth, declaredOnly)
}

func (idx *resIndex) matchWildcardList(fc *fileResolveCtx, c *crateInfo, origin *targetTree, effectiveMod string, wildcards []rawImport, segs []string, ns lookupNamespace, depth int, declaredOnly bool) (conformance.Reference, *resolvedSymbol, bool) {
	var matches []*resolvedSymbol
	var extRef *conformance.Reference
	for _, wc := range wildcards {
		expanded := append(append([]string(nil), wc.segments...), segs...)
		ref, sym := idx.resolveImportPath(fc, c, origin, effectiveMod, expanded, wc.leadingColonColon, ns, depth+1)
		if sym != nil {
			sCopy := *sym
			matches = append(matches, &sCopy)
		} else if !declaredOnly && ref.Resolution == conformance.ResolutionExternal && extRef == nil {
			rCopy := ref
			extRef = &rCopy
		}
	}
	if len(matches) == 1 {
		s := matches[0]
		return declaredRef(s.file, "", s.name), s, true
	}
	if len(matches) > 1 {
		return undeterminedRef(strings.Join(segs, "::") + " matches multiple wildcard imports"), nil, true
	}
	if extRef != nil {
		return *extRef, nil, true
	}
	return conformance.Reference{}, nil, false
}

func (idx *resIndex) resolveImportPath(fc *fileResolveCtx, c *crateInfo, origin *targetTree, effectiveMod string, segs []string, leading bool, ns lookupNamespace, depth int) (conformance.Reference, *resolvedSymbol) {
	if len(segs) == 0 || depth > 12 {
		return undeterminedRef("empty import target"), nil
	}
	if leading {
		return idx.resolveAbsolutePath(fc, c, segs, ns, depth)
	}
	first := segs[0]
	if first == kwCrate || first == kwSelf || first == kwSuper {
		targetTree, crateSegs, ok := idx.res.resolveRelativeToTarget(origin, effectiveMod, rawImport{segments: segs})
		if !ok {
			return undeterminedRef(strings.Join(segs, "::") + " cannot leave crate root"), nil
		}
		return idx.resolveInTarget(targetTree, crateSegs, ns, depth+1)
	}
	if isStdlibRoot(first) {
		return externalRef(normalizeStdlibPath(first, segs[1:]), "", segs[len(segs)-1]), nil
	}
	if c == nil {
		return idx.resolveInTarget(nil, segs, ns, depth+1)
	}
	if c.libIdent != "" && first == c.libIdent {
		if lib := c.libraryTarget(); lib != nil {
			return idx.resolveInTarget(lib, segs[1:], ns, depth+1)
		}
	}
	if ref, sym, ok := idx.resolveDepSegs(fc, first, segs[1:], ns, depth); ok {
		return ref, sym
	}
	if ref, sym, ok := idx.resolveInOrigin(origin, effectiveMod, segs, ns, depth+1); ok {
		return ref, sym
	}
	return idx.resolveInTarget(origin, segs, ns, depth+1)
}

func ambiguousModAncestor(t *targetTree, segs []string, prefixLen int) string {
	for k := 0; k <= prefixLen && k <= len(segs); k++ {
		modName := strings.Join(segs[:k], "::")
		if len(t.modules[modName]) > 1 {
			return modName
		}
	}
	return ""
}

func (idx *resIndex) resolveInTarget(t *targetTree, segs []string, ns lookupNamespace, depth int) (conformance.Reference, *resolvedSymbol) {
	if t == nil || depth > 16 || len(segs) == 0 {
		return undeterminedRef("path could not be followed in crate"), nil
	}
	for prefixLen := len(segs); prefixLen >= 0; prefixLen-- {
		modName := strings.Join(segs[:prefixLen], "::")
		files := t.modules[modName]
		hasMod := len(files) > 0
		if !hasMod && prefixLen == 0 && t.rootFile != "" {
			files = []string{t.rootFile}
			hasMod = true
		}
		if !hasMod || prefixLen >= len(segs) {
			continue
		}
		if amb := ambiguousModAncestor(t, segs, prefixLen); amb != "" {
			return undeterminedRef(fmt.Sprintf("module %s resolves to multiple conditional files", amb)), nil
		}
		file := files[0]
		if sym, ok := idx.lookupInlineSymbol(file, segs[prefixLen:], ns); ok {
			decl := declaredRef(sym.file, "", sym.name)
			for rePrefix := len(segs) - 1; rePrefix >= prefixLen; rePrefix-- {
				reMod := strings.Join(segs[:rePrefix], "::")
				reName := segs[rePrefix]
				if len(t.reexports[reMod][reName]) == 0 && len(t.stdlibReexports[reMod][reName]) == 0 {
					continue
				}
				if reRef, reSym, handled := idx.followReexport(t, reMod, segs[rePrefix:], ns, depth); handled && !sameResolvedOutcome(decl, &sym, reRef, reSym) {
					return undeterminedRef(fmt.Sprintf("%s in %s resolves to both local declaration and re-export", reName, reMod)), nil
				}
			}
			return decl, &sym
		}
		for rePrefix := len(segs) - 1; rePrefix >= prefixLen; rePrefix-- {
			reMod := strings.Join(segs[:rePrefix], "::")
			if ref, sym, handled := idx.followReexport(t, reMod, segs[rePrefix:], ns, depth); handled {
				return ref, sym
			}
		}
		break
	}
	return undeterminedRef(strings.Join(segs, "::") + " has no declared symbol in crate"), nil
}

func (idx *resIndex) lookupInlineSymbol(file string, tail []string, ns lookupNamespace) (resolvedSymbol, bool) {
	fc := idx.files[file]
	if fc == nil || len(tail) == 0 {
		return resolvedSymbol{}, false
	}
	inlineMod := strings.Join(tail[:len(tail)-1], "::")
	sym, ok := fc.itemsForNamespace(ns)[inlineMod][tail[len(tail)-1]]
	return sym, ok
}

type reexportMatch struct {
	ref conformance.Reference
	sym *resolvedSymbol
}

func appendUniqueResolvedMatch(matches []reexportMatch, ref conformance.Reference, sym *resolvedSymbol) []reexportMatch {
	for _, existing := range matches {
		if sameResolvedOutcome(existing.ref, existing.sym, ref, sym) {
			return matches
		}
	}
	return append(matches, reexportMatch{ref: ref, sym: sym})
}

func finalizeReexportMatches(nextIdent, modName string, matches []reexportMatch, ambiguousRef conformance.Reference, hasAmbiguous bool) (conformance.Reference, *resolvedSymbol, bool) {
	if len(matches) > 1 || (len(matches) == 1 && hasAmbiguous) {
		return undeterminedRef(fmt.Sprintf("re-export %s in %s maps to multiple targets", nextIdent, modName)), nil, true
	}
	if len(matches) == 1 {
		return matches[0].ref, matches[0].sym, true
	}
	if hasAmbiguous {
		return ambiguousRef, nil, true
	}
	return conformance.Reference{}, nil, false
}

func (idx *resIndex) followReexport(t *targetTree, modName string, tailSegs []string, ns lookupNamespace, depth int) (conformance.Reference, *resolvedSymbol, bool) {
	nextIdent := tailSegs[0]
	var matches []reexportMatch
	var ambiguousRef conformance.Reference
	hasAmbiguous := false
	recordBranch := func(ref conformance.Reference, sym *resolvedSymbol) {
		if sym != nil || ref.Resolution == conformance.ResolutionExternal {
			matches = appendUniqueResolvedMatch(matches, ref, sym)
		} else if ref.Resolution == conformance.ResolutionUndetermined && strings.Contains(ref.Reason, "multiple") {
			if !hasAmbiguous {
				ambiguousRef = ref
				hasAmbiguous = true
			}
		}
	}
	for _, target := range t.reexports[modName][nextIdent] {
		tail := append(append([]string(nil), target.segments...), tailSegs[1:]...)
		if len(tail) > 0 {
			ref, sym := idx.resolveInTarget(target.target, tail, ns, depth+1)
			recordBranch(ref, sym)
		}
	}
	for _, base := range t.stdlibReexports[modName][nextIdent] {
		if len(base) > 0 {
			full := append(append([]string(nil), base...), tailSegs[1:]...)
			ref := externalRef(normalizeStdlibPath(full[0], full[1:]), "", full[len(full)-1])
			matches = appendUniqueResolvedMatch(matches, ref, nil)
		}
	}
	if ref, sym, ok := finalizeReexportMatches(nextIdent, modName, matches, ambiguousRef, hasAmbiguous); ok {
		return ref, sym, true
	}
	for _, wc := range t.wildcards[modName] {
		tail := append(append([]string(nil), wc.segments...), tailSegs...)
		ref, sym := idx.resolveInTarget(wc.target, tail, ns, depth+1)
		recordBranch(ref, sym)
	}
	for _, base := range t.stdlibWildcards[modName] {
		if len(base) == 0 {
			continue
		}
		if len(base) >= 2 || isKnownStdlibTopModule(base[0], nextIdent) {
			full := append(append([]string(nil), base...), tailSegs...)
			ref := externalRef(normalizeStdlibPath(full[0], full[1:]), "", full[len(full)-1])
			matches = appendUniqueResolvedMatch(matches, ref, nil)
		}
	}
	return finalizeReexportMatches(nextIdent, modName, matches, ambiguousRef, hasAmbiguous)
}

func (idx *resIndex) traitInScopeInCtx(fc *fileResolveCtx, origin *targetTree, inlineMod, effectiveMod string, useScope *varScope, mt methodTarget) traitScopeState {
	if mt.traitKey != nil {
		if fc != nil && mt.traitKey.file == fc.file && mt.traitKey.modPath == inlineMod {
			return traitScopeMatch
		}
		if fc == nil {
			return traitScopeAbsent
		}
		c := idx.crateForFile(fc.file)
		if idx.checkScopeHierarchyForTrait(fc, origin, inlineMod, c, effectiveMod, useScope, mt) {
			return traitScopeMatch
		}
		return traitScopeAbsent
	}
	if mt.traitRef.Resolution == conformance.ResolutionExternal {
		if isStdPackage(mt.traitRef.Package) && rustPreludeTypes[mt.traitRef.Name] {
			return traitScopeMatch
		}
		if fc == nil {
			return traitScopeAbsent
		}
		c := idx.crateForFile(fc.file)
		if idx.checkScopeHierarchyForTrait(fc, origin, inlineMod, c, effectiveMod, useScope, mt) {
			return traitScopeMatch
		}
		return traitScopeAbsent
	}
	return traitScopeUnknown
}

func (idx *resIndex) checkScopeHierarchyForTrait(fc *fileResolveCtx, origin *targetTree, inlineMod string, c *crateInfo, effectiveMod string, useScope *varScope, mt methodTarget) bool {
	for cur := useScope; cur != nil; cur = cur.parent {
		if idx.checkUseMapsForTrait(fc, origin, inlineMod, c, effectiveMod, cur, cur.uses, cur.anonUses, cur.wildcards, mt) {
			return true
		}
	}
	return idx.checkUseMapsForTrait(fc, origin, inlineMod, c, effectiveMod, nil, fc.usesByScope[inlineMod], fc.anonUsesByScope[inlineMod], fc.wildcardsByScope[inlineMod], mt)
}

func (idx *resIndex) checkUseMapsForTrait(
	fc *fileResolveCtx,
	origin *targetTree,
	inlineMod string,
	c *crateInfo,
	effectiveMod string,
	blockScope *varScope,
	uses map[string][]rawImport,
	anonUses []rawImport,
	wildcards []rawImport,
	mt methodTarget,
) bool {
	for _, list := range uses {
		for _, u := range list {
			if idx.isBlockLocalRootPath(blockScope, u) {
				continue
			}
			if idx.traitSegmentsMatch(fc, origin, inlineMod, c, effectiveMod, u.segments, u.leadingColonColon, mt) {
				return true
			}
		}
	}
	for _, u := range anonUses {
		if idx.isBlockLocalRootPath(blockScope, u) {
			continue
		}
		if idx.traitSegmentsMatch(fc, origin, inlineMod, c, effectiveMod, u.segments, u.leadingColonColon, mt) {
			return true
		}
	}
	for _, wc := range wildcards {
		if idx.isBlockLocalRootPath(blockScope, wc) {
			continue
		}
		if idx.wildcardImportsTrait(fc, origin, inlineMod, c, effectiveMod, wc, mt) {
			return true
		}
	}
	return false
}

func (idx *resIndex) traitSegmentsMatch(fc *fileResolveCtx, origin *targetTree, inlineMod string, c *crateInfo, effectiveMod string, segs []string, leading bool, mt methodTarget) bool {
	if len(segs) == 0 {
		return false
	}
	if mt.traitKey != nil {
		if !leading {
			if _, sym, ok := idx.lookupLocalOrChildMod(fc, inlineMod, segs, nsType); ok {
				return sym != nil && sym.key() == *mt.traitKey
			}
		}
		_, sym := idx.resolveImportPath(fc, c, origin, effectiveMod, segs, leading, nsType, 0)
		return sym != nil && sym.key() == *mt.traitKey
	}
	if mt.traitRef.Resolution != conformance.ResolutionExternal {
		return false
	}
	ref, sym := idx.resolveImportPath(fc, c, origin, effectiveMod, segs, leading, nsType, 0)
	return sym == nil && ref.Resolution == conformance.ResolutionExternal && sameExternalRef(ref.Package, ref.Name, mt.traitRef.Package, mt.traitRef.Name)
}

func sameExternalRef(aPkg, aName, bPkg, bName string) bool {
	if aName == "" || aName != bName {
		return false
	}
	if aPkg == bPkg {
		return true
	}
	if aPkg == "" || bPkg == "" {
		return false
	}
	if isStdPackage(aPkg) && isStdPackage(bPkg) {
		_, aRest, _ := strings.Cut(aPkg, "::")
		_, bRest, _ := strings.Cut(bPkg, "::")
		if aRest == bRest {
			return true
		}
		if rustPreludeTypes[aName] && (aRest == "" || bRest == "") {
			return true
		}
	}
	return false
}

func (idx *resIndex) wildcardImportsTrait(fc *fileResolveCtx, origin *targetTree, inlineMod string, c *crateInfo, effectiveMod string, wc rawImport, mt methodTarget) bool {
	if traitName := mt.traitRef.Name; traitName != "" {
		expanded := append(append([]string(nil), wc.segments...), traitName)
		if idx.traitSegmentsMatch(fc, origin, inlineMod, c, effectiveMod, expanded, wc.leadingColonColon, mt) {
			return true
		}
	}
	if c == nil || wc.leadingColonColon {
		return false
	}
	target, modSegs, ok := idx.res.resolveRelativeToTarget(origin, effectiveMod, wc)
	if !ok || target == nil {
		return false
	}
	return idx.targetModReexportsTrait(target, strings.Join(modSegs, "::"), mt, map[string]bool{}, 0)
}

func (idx *resIndex) targetModReexportsTrait(t *targetTree, modName string, mt methodTarget, seen map[string]bool, depth int) bool {
	if t == nil || depth > 8 {
		return false
	}
	seenKey := t.rootFile + "::" + modName
	if seen[seenKey] {
		return false
	}
	seen[seenKey] = true
	for _, list := range t.reexports[modName] {
		for _, rt := range list {
			if idx.reexportMatchesTrait(rt, mt) {
				return true
			}
		}
	}
	for _, rt := range t.anonReexports[modName] {
		if idx.reexportMatchesTrait(rt, mt) {
			return true
		}
	}
	for _, wc := range t.wildcards[modName] {
		if idx.targetModReexportsTrait(wc.target, strings.Join(wc.segments, "::"), mt, seen, depth+1) {
			return true
		}
	}
	return false
}

func (idx *resIndex) reexportMatchesTrait(rt reexportTarget, mt methodTarget) bool {
	if len(rt.segments) == 0 {
		return false
	}
	if mt.traitKey != nil {
		if rt.target == nil {
			return false
		}
		_, sym := idx.resolveInTarget(rt.target, rt.segments, nsType, 0)
		return sym != nil && sym.key() == *mt.traitKey
	}
	if mt.traitRef.Resolution != conformance.ResolutionExternal || !isStdlibRoot(rt.segments[0]) {
		return false
	}
	ext := externalRef(normalizeStdlibPath(rt.segments[0], rt.segments[1:]), "", rt.segments[len(rt.segments)-1])
	return sameExternalRef(ext.Package, ext.Name, mt.traitRef.Package, mt.traitRef.Name)
}
