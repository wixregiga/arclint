package rust

import (
	"fmt"
	"strings"

	"github.com/odvcencio/gotreesitter"

	"github.com/wixregiga/arclint/internal/domain/conformance"
)

const (
	stdPkgName      = "std"
	unitTypeText    = "()"
	typeOptionName  = "Option"
	typeResultName  = "Result"
	traitFn         = "Fn"
	traitFnMut      = "FnMut"
	traitFnOnce     = "FnOnce"
	nodeGenericType = "generic_type"
	nodeRefType     = "reference_type"
	nodePtrType     = "pointer_type"
	nodeDynType     = "dynamic_type"
	nodeAbsType     = "abstract_type"
	nodeBoundedType = "bounded_type"
	nodeFuncType    = "function_type"
	nodeTupleType   = "tuple_type"
	nodeArrayType   = "array_type"
	nodeUnitType    = "unit_type"
	nodeParenType   = "parenthesized_type"
	nodePrimType    = "primitive_type"
	nodeQualified   = "qualified_type"
	nodeBracketed   = "bracketed_type"
	nodeTypeArgs    = "type_arguments"
	nodeTypeBinding = "type_binding"
	nodeLetDecl     = "let_declaration"
	nodeLifetime    = "lifetime"
	wrapBox         = "Box"
	wrapRc          = "Rc"
	wrapArc         = "Arc"
	wrapCell        = "Cell"
	wrapRefCell     = "RefCell"
	wrapMutex       = "Mutex"
	wrapRwLock      = "RwLock"
)

var transparentWrappers = map[string]bool{
	wrapBox:        true,
	wrapRc:         true,
	wrapArc:        true,
	"Weak":         true,
	"NonNull":      true,
	wrapCell:       true,
	wrapRefCell:    true,
	"UnsafeCell":   true,
	wrapMutex:      true,
	wrapRwLock:     true,
	"OnceCell":     true,
	"OnceLock":     true,
	"Pin":          true,
	"ManuallyDrop": true,
	"MaybeUninit":  true,
	"Cow":          true,
	typeOptionName: true,
}

var markerTraits = map[string]bool{
	"Send":   true,
	"Sync":   true,
	"Sized":  true,
	"Unpin":  true,
	"Copy":   true,
	"Clone":  true,
	"Debug":  true,
	"Unwind": true,
}

var rustPrimitives = map[string]bool{
	"bool": true, "char": true, "str": true,
	"i8": true, "i16": true, "i32": true, "i64": true, "i128": true, "isize": true,
	"u8": true, "u16": true, "u32": true, "u64": true, "u128": true, "usize": true,
	"f32": true, "f64": true,
}

var rustPreludeTypes = map[string]bool{
	"String": true, "Vec": true, wrapBox: true, wrapRc: true, wrapArc: true,
	typeOptionName: true, typeResultName: true,
	"ToOwned": true, "Clone": true, "Copy": true, "Send": true, "Sync": true,
	"Default": true, "Drop": true, "Iterator": true, "IntoIterator": true,
	"PartialEq": true, "Eq": true, "PartialOrd": true, "Ord": true, "Hash": true,
	traitFn: true, traitFnMut: true, traitFnOnce: true,
	"From": true, "Into": true, "TryFrom": true, "TryInto": true, "AsRef": true, "AsMut": true,
}

var rustPreludeFuncs = map[string]bool{
	"Some": true, "None": true, "Ok": true, "Err": true, "drop": true,
}

type typeKey struct {
	file string
	name string
}

type resolvedSymbol struct {
	kind    string
	file    string
	modPath string
	name    string
	declIdx int
	itemIdx int
}

type methodTarget struct {
	file    string
	owner   string
	name    string
	declIdx int
	fnNode  *gotreesitter.Node
}

type fieldTarget struct {
	name     string
	typeNode *gotreesitter.Node
	modPath  string
}

type fileResolveCtx struct {
	file             string
	pf               parsedFile
	df               *fileDeclFacts
	itemsByScope     map[string]map[string]resolvedSymbol
	usesByScope      map[string]map[string]rawImport
	wildcardsByScope map[string][]rawImport
}

type valType struct {
	ref      conformance.Reference
	typeNode *gotreesitter.Node // original syntax node when available
	nodeFile string             // file where typeNode lives
	nodeMod  string
	elem     *valType // carried element type for iterators/containers
}

type resIndex struct {
	res             *resolver
	files           map[string]*fileResolveCtx
	symbolsByFile   map[typeKey]resolvedSymbol
	structFields    map[typeKey]map[string]fieldTarget
	inherentMethods map[typeKey]map[string]methodTarget
	traitMethods    map[typeKey]map[string]methodTarget
	traitImpls      map[typeKey]map[string]methodTarget
	traitSupers     map[typeKey][]typeKey
	allMethodNames  map[string]bool
}

func resolveFacts(res *resolver, parsed map[string]parsedFile, decls map[string]*fileDeclFacts, out map[string]conformance.LanguageFacts, wantFields, wantResolved bool) {
	idx := buildResIndex(res, parsed, decls)
	for rel, fc := range idx.files {
		f, ok := out[rel]
		if !ok || f.ParseFailure != "" {
			continue
		}
		if wantFields {
			idx.resolveFileFieldTypes(fc)
			f.FieldTypesAvailable = true
		}
		if wantResolved {
			idx.resolveFileCalls(fc)
			f.ResolvedCallsAvailable = true
		}
		f.Declarations = fc.df.decls
		f.Calls = fc.df.calls
		out[rel] = f
	}
}

func buildResIndex(res *resolver, parsed map[string]parsedFile, decls map[string]*fileDeclFacts) *resIndex {
	idx := &resIndex{
		res:             res,
		files:           make(map[string]*fileResolveCtx, len(decls)),
		symbolsByFile:   map[typeKey]resolvedSymbol{},
		structFields:    map[typeKey]map[string]fieldTarget{},
		inherentMethods: map[typeKey]map[string]methodTarget{},
		traitMethods:    map[typeKey]map[string]methodTarget{},
		traitImpls:      map[typeKey]map[string]methodTarget{},
		traitSupers:     map[typeKey][]typeKey{},
		allMethodNames:  map[string]bool{},
	}
	for rel, df := range decls {
		pf := parsed[rel]
		fc := &fileResolveCtx{
			file:             rel,
			pf:               pf,
			df:               df,
			itemsByScope:     map[string]map[string]resolvedSymbol{},
			usesByScope:      map[string]map[string]rawImport{},
			wildcardsByScope: map[string][]rawImport{},
		}
		idx.files[rel] = fc
		idx.indexFileItems(fc)
		idx.indexFileUses(fc)
	}
	// Second pass: attach struct fields, trait bounds, and impl methods once all types exist.
	for _, fc := range idx.files {
		idx.indexTraitBoundsAndMethods(fc)
		idx.indexImpls(fc)
	}
	return idx
}

func (idx *resIndex) indexFileItems(fc *fileResolveCtx) {
	for itemIdx, it := range fc.df.items {
		sym := resolvedSymbol{
			kind:    it.kind,
			file:    fc.file,
			modPath: it.modPath,
			name:    it.name,
			declIdx: it.declIndex,
			itemIdx: itemIdx,
		}
		if fc.itemsByScope[it.modPath] == nil {
			fc.itemsByScope[it.modPath] = map[string]resolvedSymbol{}
		}
		fc.itemsByScope[it.modPath][it.name] = sym
		idx.symbolsByFile[typeKey{file: fc.file, name: it.name}] = sym
		if it.kind == declKindStruct {
			fields := make(map[string]fieldTarget, len(it.fieldIdxs))
			for _, fIdx := range it.fieldIdxs {
				d := fc.df.decls[fIdx]
				m := fc.df.declMetas[fIdx]
				fields[d.Name] = fieldTarget{name: d.Name, typeNode: m.typeNode, modPath: m.modPath}
			}
			idx.structFields[typeKey{file: fc.file, name: it.name}] = fields
		}
	}
}

func (idx *resIndex) indexFileUses(fc *fileResolveCtx) {
	for _, u := range fc.pf.uses {
		if u.wildcard {
			fc.wildcardsByScope[""] = append(fc.wildcardsByScope[""], u)
			continue
		}
		bind := u.alias
		if bind == "" && len(u.segments) > 0 {
			bind = u.segments[len(u.segments)-1]
		}
		if bind == "" {
			continue
		}
		if fc.usesByScope[""] == nil {
			fc.usesByScope[""] = map[string]rawImport{}
		}
		fc.usesByScope[""][bind] = u
	}
}

func (idx *resIndex) indexTraitBoundsAndMethods(fc *fileResolveCtx) {
	for _, it := range fc.df.items {
		if it.kind != declKindInterface {
			continue
		}
		tk := typeKey{file: fc.file, name: it.name}
		if idx.traitMethods[tk] == nil {
			idx.traitMethods[tk] = map[string]methodTarget{}
		}
		for _, mIdx := range it.methodIdxs {
			d := fc.df.decls[mIdx]
			m := fc.df.declMetas[mIdx]
			idx.traitMethods[tk][d.Name] = methodTarget{
				file: fc.file, owner: it.name, name: d.Name, declIdx: mIdx, fnNode: m.node,
			}
			idx.allMethodNames[d.Name] = true
		}
		if it.boundsNode != nil {
			idx.traitSupers[tk] = append(idx.traitSupers[tk], idx.resolveTraitBounds(fc, it.modPath, it.boundsNode)...)
		}
	}
}

func (idx *resIndex) resolveTraitBounds(fc *fileResolveCtx, modPath string, boundsNode *gotreesitter.Node) []typeKey {
	if boundsNode == nil {
		return nil
	}
	var out []typeKey
	lang := fc.pf.lang
	for i := 0; i < boundsNode.NamedChildCount(); i++ {
		c := boundsNode.NamedChild(i)
		ref, _ := idx.resolveNamedTypeNode(fc, modPath, c, "", nil)
		if ref.Resolution == conformance.ResolutionDeclared {
			out = append(out, typeKey{file: ref.File, name: ref.Name})
		}
	}
	_ = lang
	return out
}

func (idx *resIndex) indexImpls(fc *fileResolveCtx) {
	for _, imp := range fc.df.impls {
		bounds := collectBounds(fc, imp.modPath, imp.typeParams, imp.whereNode, idx)
		selfRef, _ := idx.resolveTypeNode(fc, imp.modPath, imp.selfNode, "", bounds)
		var ownerKeys []typeKey
		if selfRef.Resolution == conformance.ResolutionDeclared {
			ownerKeys = append(ownerKeys, typeKey{file: selfRef.File, name: selfRef.Name})
		} else if sym, ok := fc.itemsByScope[imp.modPath][imp.ownerName]; ok {
			ownerKeys = append(ownerKeys, typeKey{file: sym.file, name: sym.name})
		} else if sym, ok := idx.symbolsByFile[typeKey{file: fc.file, name: imp.ownerName}]; ok {
			ownerKeys = append(ownerKeys, typeKey{file: sym.file, name: sym.name})
		}
		for _, okKey := range ownerKeys {
			dest := idx.inherentMethods
			if imp.traitNode != nil {
				dest = idx.traitImpls
			}
			if dest[okKey] == nil {
				dest[okKey] = map[string]methodTarget{}
			}
			for _, mIdx := range imp.methodIdxs {
				d := fc.df.decls[mIdx]
				m := fc.df.declMetas[mIdx]
				dest[okKey][d.Name] = methodTarget{
					file: fc.file, owner: okKey.name, name: d.Name, declIdx: mIdx, fnNode: m.node,
				}
				idx.allMethodNames[d.Name] = true
			}
		}
	}
}

func (idx *resIndex) resolveFileFieldTypes(fc *fileResolveCtx) {
	for i := range fc.df.decls {
		d := &fc.df.decls[i]
		m := fc.df.declMetas[i]
		switch d.Kind {
		case declKindField:
			ownerItem, ownerFound := idx.symbolsByFile[typeKey{file: fc.file, name: d.Owner}]
			var bounds map[string][]conformance.Reference
			if ownerFound {
				it := fc.df.items[ownerItem.itemIdx]
				bounds = collectBounds(fc, it.modPath, it.typeParams, it.whereNode, idx)
			}
			if m.typeNode == nil {
				d.Type = undeterminedRef(d.Name + " has no declared type")
				d.Holds = []conformance.Reference{d.Type}
				continue
			}
			d.Type = idx.fieldOwnType(fc, m.modPath, m.typeNode, d.Owner, bounds)
			d.Holds = idx.collectHolds(fc, m.modPath, m.typeNode, d.Owner, bounds)
		case declKindFunc, declKindMethod:
			if m.returnNode == nil || normalizeTypeText(m.returnNode.Text(fc.pf.src)) == unitTypeText {
				d.Type = undeterminedRef("the function declares no result")
				continue
			}
			bounds := idx.callableBounds(fc, m)
			selfOwner := idx.callableSelfOwner(fc, m, d.Owner)
			d.Type = idx.resultOwnType(fc, m.modPath, m.returnNode, selfOwner, bounds)
		}
	}
}

func (idx *resIndex) callableBounds(fc *fileResolveCtx, m declNodeMeta) map[string][]conformance.Reference {
	merged := map[string][]conformance.Reference{}
	if m.implOwnerIdx >= 0 {
		imp := fc.df.impls[m.implOwnerIdx]
		for k, v := range collectBounds(fc, imp.modPath, imp.typeParams, imp.whereNode, idx) {
			merged[k] = append(merged[k], v...)
		}
	}
	if m.traitOwnerIdx >= 0 {
		it := fc.df.items[m.traitOwnerIdx]
		for k, v := range collectBounds(fc, it.modPath, it.typeParams, it.whereNode, idx) {
			merged[k] = append(merged[k], v...)
		}
	}
	for k, v := range collectBounds(fc, m.modPath, m.typeParams, m.whereNode, idx) {
		merged[k] = append(merged[k], v...)
	}
	return merged
}

func (idx *resIndex) callableSelfOwner(fc *fileResolveCtx, m declNodeMeta, fallbackOwner string) string {
	if m.implOwnerIdx >= 0 {
		return fc.df.impls[m.implOwnerIdx].ownerName
	}
	if m.traitOwnerIdx >= 0 {
		return fc.df.items[m.traitOwnerIdx].name
	}
	return fallbackOwner
}

func collectBounds(fc *fileResolveCtx, modPath string, typeParams, whereNode *gotreesitter.Node, idx *resIndex) map[string][]conformance.Reference {
	out := map[string][]conformance.Reference{}
	if fc.pf.lang == nil {
		return out
	}
	lang := fc.pf.lang
	addBound := func(param string, boundsNode *gotreesitter.Node) {
		if param == "" || boundsNode == nil {
			return
		}
		for i := 0; i < boundsNode.NamedChildCount(); i++ {
			b := boundsNode.NamedChild(i)
			ref, _ := idx.resolveNamedTypeNode(fc, modPath, b, "", nil)
			if isMarkerTraitRef(ref) {
				continue
			}
			out[param] = append(out[param], ref)
		}
	}
	if typeParams != nil {
		for i := 0; i < typeParams.NamedChildCount(); i++ {
			tp := typeParams.NamedChild(i)
			if tp.Type(lang) != "type_parameter" {
				continue
			}
			nm := tp.ChildByFieldName(nodeName, lang)
			if nm == nil && tp.NamedChildCount() > 0 && tp.NamedChild(0).Type(lang) == nodeTypeIdentifier {
				nm = tp.NamedChild(0)
			}
			if nm == nil {
				continue
			}
			addBound(nm.Text(fc.pf.src), tp.ChildByFieldName("bounds", lang))
		}
	}
	if whereNode != nil {
		for i := 0; i < whereNode.NamedChildCount(); i++ {
			wp := whereNode.NamedChild(i)
			if wp.Type(lang) != "where_predicate" {
				continue
			}
			left := wp.ChildByFieldName("left", lang)
			if left == nil {
				continue
			}
			param := baseTypeIdent(left, lang, fc.pf.src)
			addBound(param, wp.ChildByFieldName("bounds", lang))
		}
	}
	return out
}

func isMarkerTraitRef(ref conformance.Reference) bool {
	return ref.Resolution == conformance.ResolutionExternal && markerTraits[ref.Name]
}

func (idx *resIndex) fieldOwnType(fc *fileResolveCtx, modPath string, tn *gotreesitter.Node, selfOwner string, bounds map[string][]conformance.Reference) conformance.Reference {
	ref, _ := idx.resolveOwnType(fc, modPath, tn, selfOwner, bounds, false, map[typeKey]bool{})
	return ref
}

func (idx *resIndex) resultOwnType(fc *fileResolveCtx, modPath string, tn *gotreesitter.Node, selfOwner string, bounds map[string][]conformance.Reference) conformance.Reference {
	ref, _ := idx.resolveOwnType(fc, modPath, tn, selfOwner, bounds, true, map[typeKey]bool{})
	return ref
}

// resolveOwnType follows Rust references, pointers, smart pointers, Option,
// (optionally) Result<T, E>, and repository type aliases targeting repo types.
func (idx *resIndex) resolveOwnType(fc *fileResolveCtx, modPath string, tn *gotreesitter.Node, selfOwner string, bounds map[string][]conformance.Reference, unwrapResult bool, seen map[typeKey]bool) (conformance.Reference, *resolvedSymbol) {
	if tn == nil {
		return undeterminedRef("missing type node"), nil
	}
	lang := fc.pf.lang
	switch tn.Type(lang) {
	case nodeRefType, nodePtrType, nodeParenType:
		inner := tn.ChildByFieldName(nodeType, lang)
		if inner == nil && tn.NamedChildCount() > 0 {
			inner = tn.NamedChild(tn.NamedChildCount() - 1)
		}
		return idx.resolveOwnType(fc, modPath, inner, selfOwner, bounds, unwrapResult, seen)
	case nodeDynType, nodeAbsType:
		tr := tn.ChildByFieldName(nodeTrait, lang)
		if tr == nil && tn.NamedChildCount() > 0 {
			tr = tn.NamedChild(0)
		}
		return idx.resolveOwnType(fc, modPath, tr, selfOwner, bounds, unwrapResult, seen)
	case nodeBoundedType:
		return idx.resolveBoundedType(fc, modPath, tn, selfOwner, bounds, seen)
	case nodeFuncType:
		return localRef(normalizeTypeText(tn.Text(fc.pf.src))), nil
	case nodeArrayType, nodeTupleType, nodeUnitType:
		return localRef(normalizeTypeText(tn.Text(fc.pf.src))), nil
	case nodeGenericType:
		base := tn.ChildByFieldName(nodeType, lang)
		baseName := baseTypeIdent(base, lang, fc.pf.src)
		if transparentWrappers[baseName] || (unwrapResult && baseName == typeResultName) {
			if firstArg := firstTypeArg(tn, lang); firstArg != nil {
				return idx.resolveOwnType(fc, modPath, firstArg, selfOwner, bounds, unwrapResult, seen)
			}
		}
		return idx.resolveNamedTypeNode(fc, modPath, base, selfOwner, bounds)
	default:
		ref, sym := idx.resolveNamedTypeNode(fc, modPath, tn, selfOwner, bounds)
		aliasNode, targetFC, aliasMod := idx.typeAliasTarget(sym, seen)
		if aliasNode == nil {
			return ref, sym
		}
		rhsRef, rhsSym := idx.resolveOwnType(targetFC, aliasMod, aliasNode, "", nil, unwrapResult, seen)
		if rhsRef.Resolution == conformance.ResolutionDeclared {
			return rhsRef, rhsSym
		}
		return ref, sym
	}
}

func (idx *resIndex) typeAliasTarget(sym *resolvedSymbol, seen map[typeKey]bool) (*gotreesitter.Node, *fileResolveCtx, string) {
	if sym == nil || sym.kind != declKindType {
		return nil, nil, ""
	}
	key := typeKey{file: sym.file, name: sym.name}
	if seen[key] {
		return nil, nil, ""
	}
	seen[key] = true
	targetFC := idx.files[sym.file]
	if targetFC == nil || sym.itemIdx >= len(targetFC.df.items) {
		return nil, nil, ""
	}
	aliasNode := targetFC.df.items[sym.itemIdx].targetNode
	if aliasNode == nil {
		return nil, nil, ""
	}
	return aliasNode, targetFC, sym.modPath
}

func (idx *resIndex) resolveBoundedType(fc *fileResolveCtx, modPath string, tn *gotreesitter.Node, selfOwner string, bounds map[string][]conformance.Reference, seen map[typeKey]bool) (conformance.Reference, *resolvedSymbol) {
	for i := 0; i < tn.NamedChildCount(); i++ {
		c := tn.NamedChild(i)
		ref, sym := idx.resolveOwnType(fc, modPath, c, selfOwner, bounds, false, seen)
		if isMarkerTraitRef(ref) || c.Type(fc.pf.lang) == nodeLifetime {
			continue
		}
		return ref, sym
	}
	return localRef(normalizeTypeText(tn.Text(fc.pf.src))), nil
}

func (idx *resIndex) collectHolds(fc *fileResolveCtx, modPath string, tn *gotreesitter.Node, selfOwner string, bounds map[string][]conformance.Reference) []conformance.Reference {
	var out []conformance.Reference
	seen := map[typeKey]bool{}
	idx.walkHolds(fc, modPath, tn, selfOwner, bounds, seen, &out)
	return out
}

func (idx *resIndex) walkHolds(fc *fileResolveCtx, modPath string, tn *gotreesitter.Node, selfOwner string, bounds map[string][]conformance.Reference, seen map[typeKey]bool, out *[]conformance.Reference) {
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
		idx.walkHolds(fc, modPath, inner, selfOwner, bounds, seen, out)
	case nodeDynType, nodeAbsType:
		tr := tn.ChildByFieldName(nodeTrait, lang)
		if tr == nil && tn.NamedChildCount() > 0 {
			tr = tn.NamedChild(0)
		}
		idx.walkHolds(fc, modPath, tr, selfOwner, bounds, seen, out)
	case nodeBoundedType:
		for i := 0; i < tn.NamedChildCount(); i++ {
			c := tn.NamedChild(i)
			if c.Type(lang) == nodeLifetime {
				continue
			}
			idx.walkHolds(fc, modPath, c, selfOwner, bounds, seen, out)
		}
	case nodeFuncType, nodeUnitType:
		// Function pointers and closure traits hold no domain value types.
		return
	case nodeArrayType:
		idx.walkHolds(fc, modPath, tn.ChildByFieldName("element", lang), selfOwner, bounds, seen, out)
	case nodeTupleType:
		for i := 0; i < tn.NamedChildCount(); i++ {
			idx.walkHolds(fc, modPath, tn.NamedChild(i), selfOwner, bounds, seen, out)
		}
	case nodeGenericType:
		base := tn.ChildByFieldName(nodeType, lang)
		baseName := baseTypeIdent(base, lang, fc.pf.src)
		if fnLikeTrait(baseName) {
			return
		}
		if !transparentWrappers[baseName] && baseName != typeResultName {
			baseRef, _ := idx.resolveNamedTypeNode(fc, modPath, base, selfOwner, bounds)
			*out = append(*out, baseRef)
		}
		if args := tn.ChildByFieldName(nodeTypeArgs, lang); args != nil {
			for i := 0; i < args.NamedChildCount(); i++ {
				arg := args.NamedChild(i)
				if arg.Type(lang) == nodeLifetime || arg.Type(lang) == nodeTypeBinding {
					continue
				}
				idx.walkHolds(fc, modPath, arg, selfOwner, bounds, seen, out)
			}
		}
	default:
		ref, sym := idx.resolveNamedTypeNode(fc, modPath, tn, selfOwner, bounds)
		*out = append(*out, ref)
		if aliasNode, targetFC, aliasMod := idx.typeAliasTarget(sym, seen); aliasNode != nil {
			idx.walkHolds(targetFC, aliasMod, aliasNode, "", nil, seen, out)
		}
	}
}

func fnLikeTrait(name string) bool {
	return name == traitFn || name == traitFnMut || name == traitFnOnce
}

func firstTypeArg(genericNode *gotreesitter.Node, lang *gotreesitter.Language) *gotreesitter.Node {
	args := genericNode.ChildByFieldName(nodeTypeArgs, lang)
	if args == nil {
		return nil
	}
	for i := 0; i < args.NamedChildCount(); i++ {
		c := args.NamedChild(i)
		if c.Type(lang) != nodeLifetime && c.Type(lang) != nodeTypeBinding {
			return c
		}
	}
	return nil
}

func (idx *resIndex) resolveTypeNode(fc *fileResolveCtx, modPath string, tn *gotreesitter.Node, selfOwner string, bounds map[string][]conformance.Reference) (conformance.Reference, *resolvedSymbol) {
	return idx.resolveOwnType(fc, modPath, tn, selfOwner, bounds, false, map[typeKey]bool{})
}

func (idx *resIndex) resolveNamedTypeNode(fc *fileResolveCtx, modPath string, tn *gotreesitter.Node, selfOwner string, bounds map[string][]conformance.Reference) (conformance.Reference, *resolvedSymbol) {
	if tn == nil {
		return undeterminedRef("missing type node"), nil
	}
	lang := fc.pf.lang
	switch tn.Type(lang) {
	case nodePrimType:
		return externalRef("", "", tn.Text(fc.pf.src)), nil
	case nodeScopedTypeIdentifier, nodeScopedIdentifier:
		ex := &extractor{lang: lang, src: fc.pf.src}
		segs, _, _ := ex.flattenScopedNode(tn)
		return idx.lookupSegs(fc, modPath, segs, selfOwner, bounds)
	case nodeTypeIdentifier, nodeIdentifier, kwCrate, kwSelf, kwSuper:
		name := tn.Text(fc.pf.src)
		return idx.lookupSegs(fc, modPath, []string{name}, selfOwner, bounds)
	case nodeGenericType:
		return idx.resolveNamedTypeNode(fc, modPath, tn.ChildByFieldName(nodeType, lang), selfOwner, bounds)
	case nodeFuncType:
		return localRef(normalizeTypeText(tn.Text(fc.pf.src))), nil
	}
	return undeterminedRef(fmt.Sprintf("unsupported type form %q", normalizeTypeText(tn.Text(fc.pf.src)))), nil
}

func (idx *resIndex) lookupSegs(fc *fileResolveCtx, modPath string, segs []string, selfOwner string, bounds map[string][]conformance.Reference) (conformance.Reference, *resolvedSymbol) {
	if len(segs) == 0 {
		return undeterminedRef("empty type path"), nil
	}
	if len(segs) == 1 {
		if ref, sym, handled := idx.lookupSingleSegment(fc, modPath, segs[0], selfOwner, bounds); handled {
			return ref, sym
		}
	}

	c := idx.res.fileCrate[fc.file]
	if c == nil {
		c = idx.res.defaultCrate
	}
	fileMod := ""
	if c != nil {
		fileMod = c.fileModule[fc.file]
	}
	effectiveMod := joinModPath(fileMod, modPath)

	return idx.resolveQualifiedFromScope(fc, c, modPath, effectiveMod, segs, 0)
}

func (idx *resIndex) lookupSingleSegment(fc *fileResolveCtx, modPath, name, selfOwner string, bounds map[string][]conformance.Reference) (conformance.Reference, *resolvedSymbol, bool) {
	if name == "Self" {
		if selfOwner != "" {
			if sym, ok := idx.symbolsByFile[typeKey{file: fc.file, name: selfOwner}]; ok {
				return declaredRef(sym.file, "", sym.name), &sym, true
			}
		}
		return undeterminedRef("Self has no enclosing type"), nil, true
	}
	if bRefs, ok := bounds[name]; ok && len(bRefs) > 0 {
		return idx.lookupBoundRef(name, bRefs), idx.boundSymbol(bRefs), true
	}
	if _, isBound := bounds[name]; isBound || isSingleTypeParamName(fc, modPath, name) {
		return undeterminedRef(fmt.Sprintf("%s is an unconstrained type parameter", name)), nil, true
	}
	if rustPrimitives[name] {
		return externalRef("", "", name), nil, true
	}
	return conformance.Reference{}, nil, false
}

func (idx *resIndex) lookupBoundRef(name string, bRefs []conformance.Reference) conformance.Reference {
	if len(bRefs) == 1 {
		return bRefs[0]
	}
	return undeterminedRef(fmt.Sprintf("type parameter %s has multiple trait bounds", name))
}

func (idx *resIndex) boundSymbol(bRefs []conformance.Reference) *resolvedSymbol {
	if len(bRefs) != 1 || bRefs[0].Resolution != conformance.ResolutionDeclared {
		return nil
	}
	if sym, ok := idx.symbolsByFile[typeKey{file: bRefs[0].File, name: bRefs[0].Name}]; ok {
		return &sym
	}
	return nil
}

func isSingleTypeParamName(fc *fileResolveCtx, modPath, name string) bool {
	if len(name) == 1 && name >= "A" && name <= "Z" {
		if _, declared := fc.itemsByScope[modPath][name]; !declared {
			if _, imported := fc.usesByScope[""][name]; !imported {
				return true
			}
		}
	}
	return false
}

func (idx *resIndex) resolveQualifiedFromScope(fc *fileResolveCtx, c *crateInfo, inlineMod, effectiveMod string, segs []string, depth int) (conformance.Reference, *resolvedSymbol) {
	if depth > 12 || len(segs) == 0 {
		return undeterminedRef("unresolvable path"), nil
	}
	first := segs[0]

	// 1. Crate-relative paths (`crate::`, `self::`, `super::`).
	if first == kwCrate || first == kwSelf || first == kwSuper {
		targetCrate, crateSegs, ok := idx.res.resolveRelativeToCrate(c, effectiveMod, rawImport{segments: segs})
		if !ok {
			return undeterminedRef(strings.Join(segs, "::") + " cannot leave crate root"), nil
		}
		return idx.resolveInCrate(targetCrate, crateSegs, depth+1)
	}

	// 2. Local item or child inline submodule item.
	if ref, sym, ok := idx.lookupLocalOrChildMod(fc, inlineMod, segs); ok {
		return ref, sym
	}

	// 3. Explicit `use` binding in this file (`use crate::...` / `use std::...`).
	if u, ok := fc.usesByScope[""][first]; ok {
		expanded := append(append([]string(nil), u.segments...), segs[1:]...)
		// Avoid self-loop if `use foo;` has identical single segment.
		if len(expanded) != len(segs) || expanded[0] != first {
			return idx.resolveImportPath(fc, c, effectiveMod, expanded, depth+1)
		}
	}

	// 4. Direct module/external/stdlib root reference.
	if isStdlibRoot(first) {
		return externalRef(normalizeStdlibPath(first, segs[1:]), "", segs[len(segs)-1]), nil
	}
	if len(segs) == 1 && (rustPreludeTypes[first] || rustPreludeFuncs[first]) {
		return externalRef(stdPkgName, "", first), nil
	}
	if ref, sym, ok := idx.resolveQualifiedFromCrate(fc, c, effectiveMod, segs, depth); ok {
		return ref, sym
	}
	return undeterminedRef(strings.Join(segs, "::") + " is neither declared in the file nor imported"), nil
}

func (idx *resIndex) lookupLocalOrChildMod(fc *fileResolveCtx, inlineMod string, segs []string) (conformance.Reference, *resolvedSymbol, bool) {
	first := segs[0]
	if len(segs) == 1 {
		if sym, ok := fc.itemsByScope[inlineMod][first]; ok {
			return declaredRef(sym.file, "", sym.name), &sym, true
		}
		if sym, ok := fc.itemsByScope[""][first]; ok {
			return declaredRef(sym.file, "", sym.name), &sym, true
		}
		return conformance.Reference{}, nil, false
	}
	if len(segs) == 2 {
		nestedMod := joinModPath(inlineMod, first)
		if sym, ok := fc.itemsByScope[nestedMod][segs[1]]; ok {
			return declaredRef(sym.file, "", sym.name), &sym, true
		}
	}
	return conformance.Reference{}, nil, false
}

func (idx *resIndex) resolveQualifiedFromCrate(fc *fileResolveCtx, c *crateInfo, effectiveMod string, segs []string, depth int) (conformance.Reference, *resolvedSymbol, bool) {
	if c == nil {
		return conformance.Reference{}, nil, false
	}
	first := segs[0]
	if c.libIdent != "" && first == c.libIdent {
		ref, sym := idx.resolveInCrate(c, segs[1:], depth+1)
		return ref, sym, true
	}
	if dep, ok := idx.res.lookupDep(fc.file, first); ok {
		if dep.internalCrate != nil {
			ref, sym := idx.resolveInCrate(dep.internalCrate, segs[1:], depth+1)
			return ref, sym, true
		}
		return externalRef(dep.externalName, "", segs[len(segs)-1]), nil, true
	}
	if ref, sym, ok := idx.resolveFromWildcards(fc, c, effectiveMod, segs, depth); ok {
		return ref, sym, true
	}
	// Sibling submodule relative path (Rust 2018+).
	if _, ok := c.modules[joinModPath(effectiveMod, first)]; ok {
		ref, sym := idx.resolveInCrate(c, append(splitModPath(effectiveMod), segs...), depth+1)
		return ref, sym, true
	}
	if _, ok := c.modules[first]; ok {
		ref, sym := idx.resolveInCrate(c, segs, depth+1)
		return ref, sym, true
	}
	return conformance.Reference{}, nil, false
}

func (idx *resIndex) resolveFromWildcards(fc *fileResolveCtx, c *crateInfo, effectiveMod string, segs []string, depth int) (conformance.Reference, *resolvedSymbol, bool) {
	var matches []*resolvedSymbol
	var extRef *conformance.Reference
	for _, wc := range fc.wildcardsByScope[""] {
		expanded := append(append([]string(nil), wc.segments...), segs...)
		ref, sym := idx.resolveImportPath(fc, c, effectiveMod, expanded, depth+1)
		if sym != nil {
			sCopy := *sym
			matches = append(matches, &sCopy)
		} else if ref.Resolution == conformance.ResolutionExternal && extRef == nil {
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

func (idx *resIndex) resolveImportPath(fc *fileResolveCtx, c *crateInfo, effectiveMod string, segs []string, depth int) (conformance.Reference, *resolvedSymbol) {
	if len(segs) == 0 || depth > 12 {
		return undeterminedRef("empty import target"), nil
	}
	first := segs[0]
	if first == kwCrate || first == kwSelf || first == kwSuper {
		targetCrate, crateSegs, ok := idx.res.resolveRelativeToCrate(c, effectiveMod, rawImport{segments: segs})
		if !ok {
			return undeterminedRef(strings.Join(segs, "::") + " cannot leave crate root"), nil
		}
		return idx.resolveInCrate(targetCrate, crateSegs, depth+1)
	}
	if isStdlibRoot(first) {
		return externalRef(normalizeStdlibPath(first, segs[1:]), "", segs[len(segs)-1]), nil
	}
	if c == nil {
		return idx.resolveInCrate(c, segs, depth+1)
	}
	if c.libIdent != "" && first == c.libIdent {
		return idx.resolveInCrate(c, segs[1:], depth+1)
	}
	if dep, ok := idx.res.lookupDep(fc.file, first); ok {
		if dep.internalCrate != nil {
			return idx.resolveInCrate(dep.internalCrate, segs[1:], depth+1)
		}
		return externalRef(dep.externalName, "", segs[len(segs)-1]), nil
	}
	if len(c.modules) > 0 {
		if effectiveMod != "" {
			relSub := joinSplitSegments(effectiveMod, segs)
			if hasModulePrefix(c, relSub, len(splitModPath(effectiveMod))+1) {
				return idx.resolveInCrate(c, relSub, depth+1)
			}
		}
		if ref, sym := idx.resolveInCrate(c, segs, depth+1); ref.Resolution != conformance.ResolutionUndetermined {
			return ref, sym
		}
	}
	return idx.resolveInCrate(c, segs, depth+1)
}

// resolveInCrate walks crate-root-relative path segments inside `c`,
// following pub use re-exports to locate the declaring symbol/file.
func (idx *resIndex) resolveInCrate(c *crateInfo, segs []string, depth int) (conformance.Reference, *resolvedSymbol) {
	if c == nil || depth > 16 || len(segs) == 0 {
		return undeterminedRef("path could not be followed in crate"), nil
	}
	for prefixLen := len(segs); prefixLen >= 0; prefixLen-- {
		modName := strings.Join(segs[:prefixLen], "::")
		file, hasMod := c.modules[modName]
		if !hasMod && prefixLen == 0 && c.libRoot != "" {
			file = c.libRoot
			hasMod = true
		}
		if !hasMod || prefixLen >= len(segs) {
			continue
		}
		if sym, ok := idx.lookupInlineSymbol(file, segs[prefixLen:]); ok {
			return declaredRef(sym.file, "", sym.name), &sym
		}
		if ref, sym, handled := idx.followReexport(c, modName, segs[prefixLen:], depth); handled {
			return ref, sym
		}
		break
	}
	return undeterminedRef(strings.Join(segs, "::") + " has no declared symbol in crate"), nil
}

func (idx *resIndex) lookupInlineSymbol(file string, tail []string) (resolvedSymbol, bool) {
	fc := idx.files[file]
	if fc == nil || len(tail) == 0 {
		return resolvedSymbol{}, false
	}
	inlineMod := strings.Join(tail[:len(tail)-1], "::")
	sym, ok := fc.itemsByScope[inlineMod][tail[len(tail)-1]]
	return sym, ok
}

func (idx *resIndex) followReexport(c *crateInfo, modName string, tailSegs []string, depth int) (conformance.Reference, *resolvedSymbol, bool) {
	nextIdent := tailSegs[0]
	if target, ok := c.reexports[modName][nextIdent]; ok {
		tail := append(append([]string(nil), target.segments...), tailSegs[1:]...)
		if len(tail) > 0 {
			ref, sym := idx.resolveInCrate(target.targetCrate, tail, depth+1)
			return ref, sym, true
		}
	}
	for _, wc := range c.wildcards[modName] {
		tail := append(append([]string(nil), wc.segments...), tailSegs...)
		ref, sym := idx.resolveInCrate(wc.targetCrate, tail, depth+1)
		if sym != nil || ref.Resolution == conformance.ResolutionExternal {
			return ref, sym, true
		}
	}
	return conformance.Reference{}, nil, false
}

// ---- Call Resolution inside Function Bodies ---------------------------

type varScope struct {
	parent *varScope
	vars   map[string]valType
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

func (s *varScope) get(name string) (valType, bool) {
	for cur := s; cur != nil; cur = cur.parent {
		if vt, ok := cur.vars[name]; ok {
			return vt, true
		}
	}
	return valType{}, false
}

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
	resolved := make(map[uint32]callResultPair, len(fc.df.callMetas))
	for fnNode, metas := range byFn {
		if fnNode == nil || len(metas) == 0 {
			continue
		}
		meta0 := metas[0]
		scope := idx.buildFunctionScope(fc, meta0)
		bounds := map[string][]conformance.Reference{}
		selfOwner := meta0.ownerName
		if meta0.fnMetaIdx >= 0 && meta0.fnMetaIdx < len(fc.df.declMetas) {
			dm := fc.df.declMetas[meta0.fnMetaIdx]
			bounds = idx.callableBounds(fc, dm)
			selfOwner = idx.callableSelfOwner(fc, dm, meta0.ownerName)
		}
		body := fnNode.ChildByFieldName(nodeBody, fc.pf.lang)
		if body != nil {
			idx.walkBodyResolve(fc, meta0.modPath, body, scope, selfOwner, bounds, resolved)
		}
	}
	for i, cm := range fc.df.callMetas {
		if cm.node == nil {
			fc.df.calls[i].Target = undeterminedRef("call syntax node unavailable")
			continue
		}
		if resPair, ok := resolved[cm.node.StartByte()]; ok && !resPair.target.IsZero() {
			fc.df.calls[i].Target = resPair.target
			fc.df.calls[i].Receiver = resPair.receiver
		} else {
			fc.df.calls[i].Target = undeterminedRef("call target could not be statically resolved")
		}
	}
}

func (idx *resIndex) buildFunctionScope(fc *fileResolveCtx, meta callNodeMeta) *varScope {
	scope := newVarScope(nil)
	bounds := map[string][]conformance.Reference{}
	selfOwner := meta.ownerName
	if meta.fnMetaIdx >= 0 && meta.fnMetaIdx < len(fc.df.declMetas) {
		dm := fc.df.declMetas[meta.fnMetaIdx]
		bounds = idx.callableBounds(fc, dm)
		selfOwner = idx.callableSelfOwner(fc, dm, meta.ownerName)
	}
	if selfOwner != "" {
		if sym, ok := idx.symbolsByFile[typeKey{file: fc.file, name: selfOwner}]; ok {
			scope.set(kwSelf, valType{ref: declaredRef(sym.file, "", sym.name), nodeFile: fc.file, nodeMod: meta.modPath})
		}
	}
	paramsNode := meta.fnNode.ChildByFieldName("parameters", fc.pf.lang)
	if paramsNode == nil {
		return scope
	}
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
		ref, _ := idx.resolveTypeNode(fc, meta.modPath, tn, selfOwner, bounds)
		idx.bindPatternType(fc, pat, valType{ref: ref, typeNode: tn, nodeFile: fc.file, nodeMod: meta.modPath}, scope)
	}
	return scope
}

func (idx *resIndex) bindPatternType(fc *fileResolveCtx, pat *gotreesitter.Node, vt valType, scope *varScope) {
	if pat == nil {
		return
	}
	lang := fc.pf.lang
	switch pat.Type(lang) {
	case nodeIdentifier:
		scope.set(pat.Text(fc.pf.src), vt)
	case nodeMutPattern, "ref_pattern", "reference_pattern":
		for i := 0; i < pat.NamedChildCount(); i++ {
			idx.bindPatternType(fc, pat.NamedChild(i), vt, scope)
		}
	case nodeTupleStructPattern:
		// e.g. Some(x) / Ok(x) when vt.typeNode is Option<T> or Result<T, E>.
		innerVT := unwrapPatternPayload(idx, fc, vt)
		for i := 0; i < pat.NamedChildCount(); i++ {
			c := pat.NamedChild(i)
			if c == pat.ChildByFieldName(nodeType, lang) {
				continue
			}
			idx.bindPatternType(fc, c, innerVT, scope)
		}
	}
}

func unwrapPatternPayload(idx *resIndex, fc *fileResolveCtx, vt valType) valType {
	if vt.typeNode == nil {
		return valType{ref: undeterminedRef("unwrapped pattern value type unknown")}
	}
	resFC := idx.files[vt.nodeFile]
	if resFC == nil {
		resFC = fc
	}
	ref, _ := idx.resultOwnType(resFC, vt.nodeMod, vt.typeNode, "", nil), (*resolvedSymbol)(nil)
	if !ref.IsZero() && ref.Resolution != conformance.ResolutionUndetermined {
		return valType{ref: ref, nodeFile: vt.nodeFile, nodeMod: vt.nodeMod}
	}
	return vt
}

func (idx *resIndex) walkBodyResolve(fc *fileResolveCtx, modPath string, n *gotreesitter.Node, scope *varScope, selfOwner string, bounds map[string][]conformance.Reference, resolved map[uint32]callResultPair) valType {
	if n == nil {
		return valType{ref: undeterminedRef("empty expression")}
	}
	lang := fc.pf.lang
	switch n.Type(lang) {
	case nodeModItem, nodeStructItem, nodeEnumItem, nodeTraitItem, nodeImplItem, nodeFunctionItem:
		return valType{}
	case nodeBlock:
		child := newVarScope(scope)
		var last valType
		for _, it := range collectAnnotatedNodes(n, lang, fc.pf.src) {
			if it.cfgTest || it.node == nil {
				continue
			}
			last = idx.walkBodyResolve(fc, modPath, it.node, child, selfOwner, bounds, resolved)
		}
		return last
	case nodeLetDecl:
		var valVT valType
		if val := n.ChildByFieldName("value", lang); val != nil {
			valVT = idx.walkBodyResolve(fc, modPath, val, scope, selfOwner, bounds, resolved)
		}
		if tn := n.ChildByFieldName(nodeType, lang); tn != nil {
			ref, _ := idx.resolveTypeNode(fc, modPath, tn, selfOwner, bounds)
			valVT = valType{ref: ref, typeNode: tn, nodeFile: fc.file, nodeMod: modPath}
		}
		if alt := n.ChildByFieldName("alternative", lang); alt != nil {
			idx.walkBodyResolve(fc, modPath, alt, scope, selfOwner, bounds, resolved)
		}
		idx.bindPatternType(fc, n.ChildByFieldName(nodePattern, lang), valVT, scope)
		return valType{}
	case nodeClosureExpr:
		child := newVarScope(scope)
		if params := n.ChildByFieldName("parameters", lang); params != nil {
			for i := 0; i < params.NamedChildCount(); i++ {
				p := params.NamedChild(i)
				if p.Type(lang) == nodeParameter {
					if tn := p.ChildByFieldName(nodeType, lang); tn != nil {
						ref, _ := idx.resolveTypeNode(fc, modPath, tn, selfOwner, bounds)
						idx.bindPatternType(fc, p.ChildByFieldName(nodePattern, lang), valType{ref: ref, typeNode: tn, nodeFile: fc.file, nodeMod: modPath}, child)
					}
				}
			}
		}
		return idx.walkBodyResolve(fc, modPath, n.ChildByFieldName(nodeBody, lang), child, selfOwner, bounds, resolved)
	case "if_expression", "while_expression":
		child := newVarScope(scope)
		var condVT valType
		cond := n.ChildByFieldName("condition", lang)
		if cond != nil {
			condVT = idx.walkBodyResolve(fc, modPath, cond, scope, selfOwner, bounds, resolved)
		}
		val := n.ChildByFieldName("value", lang)
		if val != nil {
			condVT = idx.walkBodyResolve(fc, modPath, val, scope, selfOwner, bounds, resolved)
		}
		pat := n.ChildByFieldName(nodePattern, lang)
		if pat != nil {
			idx.bindPatternType(fc, pat, condVT, child)
		}
		for i := 0; i < n.NamedChildCount(); i++ {
			c := n.NamedChild(i)
			if c == cond || c == val || c == pat {
				continue
			}
			idx.walkBodyResolve(fc, modPath, c, child, selfOwner, bounds, resolved)
		}
		return valType{}
	case "for_expression":
		child := newVarScope(scope)
		var iterVT valType
		if val := n.ChildByFieldName("value", lang); val != nil {
			iterVT = idx.walkBodyResolve(fc, modPath, val, scope, selfOwner, bounds, resolved)
		}
		elemVT := idx.loopElementValType(fc, iterVT, selfOwner, bounds)
		if pat := n.ChildByFieldName(nodePattern, lang); pat != nil {
			idx.bindPatternType(fc, pat, elemVT, child)
		}
		if body := n.ChildByFieldName(nodeBody, lang); body != nil {
			idx.walkBodyResolve(fc, modPath, body, child, selfOwner, bounds, resolved)
		}
		return valType{}
	case "index_expression":
		var recvVT valType
		if n.NamedChildCount() > 0 {
			recvVT = idx.walkBodyResolve(fc, modPath, n.NamedChild(0), scope, selfOwner, bounds, resolved)
		}
		for i := 1; i < n.NamedChildCount(); i++ {
			idx.walkBodyResolve(fc, modPath, n.NamedChild(i), scope, selfOwner, bounds, resolved)
		}
		if elemVT, ok := idx.elementValType(fc, recvVT, selfOwner, bounds); ok {
			return elemVT
		}
		return valType{ref: undeterminedRef("indexed element type unknown")}
	case "let_condition":
		val := n.ChildByFieldName("value", lang)
		valVT := idx.walkBodyResolve(fc, modPath, val, scope, selfOwner, bounds, resolved)
		idx.bindPatternType(fc, n.ChildByFieldName(nodePattern, lang), valVT, scope)
		return valVT
	case "match_arm":
		child := newVarScope(scope)
		for i := 0; i < n.NamedChildCount(); i++ {
			idx.walkBodyResolve(fc, modPath, n.NamedChild(i), child, selfOwner, bounds, resolved)
		}
		return valType{}
	case "try_expression":
		if n.NamedChildCount() > 0 {
			inner := idx.walkBodyResolve(fc, modPath, n.NamedChild(0), scope, selfOwner, bounds, resolved)
			return unwrapResultOrOption(idx, fc, inner)
		}
	case "reference_expression":
		if val := n.ChildByFieldName("value", lang); val != nil {
			return idx.walkBodyResolve(fc, modPath, val, scope, selfOwner, bounds, resolved)
		}
	case "unary_expression":
		if n.NamedChildCount() > 0 {
			return idx.walkBodyResolve(fc, modPath, n.NamedChild(n.NamedChildCount()-1), scope, selfOwner, bounds, resolved)
		}
	case "parenthesized_expression":
		if n.NamedChildCount() == 1 {
			return idx.walkBodyResolve(fc, modPath, n.NamedChild(0), scope, selfOwner, bounds, resolved)
		}
	case nodeIdentifier, kwSelf:
		if vt, ok := scope.get(n.Text(fc.pf.src)); ok {
			return vt
		}
		ref, _ := idx.lookupSegs(fc, modPath, []string{n.Text(fc.pf.src)}, selfOwner, bounds)
		return valType{ref: ref, nodeFile: fc.file, nodeMod: modPath}
	case nodeFieldExpression:
		recvVT := idx.walkBodyResolve(fc, modPath, n.ChildByFieldName("value", lang), scope, selfOwner, bounds, resolved)
		fieldNode := n.ChildByFieldName("field", lang)
		if fieldNode == nil {
			return valType{ref: undeterminedRef("missing field name")}
		}
		return idx.resolveFieldAccess(recvVT, fieldNode.Text(fc.pf.src))
	case "struct_expression":
		nm := n.ChildByFieldName(nodeName, lang)
		for i := 0; i < n.NamedChildCount(); i++ {
			c := n.NamedChild(i)
			if c != nm {
				idx.walkBodyResolve(fc, modPath, c, scope, selfOwner, bounds, resolved)
			}
		}
		if nm != nil {
			ref, _ := idx.resolveNamedTypeNode(fc, modPath, nm, selfOwner, bounds)
			return valType{ref: ref, typeNode: nm, nodeFile: fc.file, nodeMod: modPath}
		}
		return valType{}
	case nodeCallExpression:
		return idx.resolveCallExpr(fc, modPath, n, scope, selfOwner, bounds, resolved)
	}
	for i := 0; i < n.NamedChildCount(); i++ {
		idx.walkBodyResolve(fc, modPath, n.NamedChild(i), scope, selfOwner, bounds, resolved)
	}
	return valType{ref: undeterminedRef("expression type not statically tracked")}
}

func unwrapResultOrOption(idx *resIndex, fc *fileResolveCtx, vt valType) valType {
	if vt.elem != nil {
		return *vt.elem
	}
	if vt.typeNode == nil {
		return vt
	}
	resFC, resMod, inner := idx.unwrapRefAndAlias(fc, vt)
	if resFC == nil || inner == nil || inner.Type(resFC.pf.lang) != nodeGenericType {
		return vt
	}
	baseName := baseTypeIdent(inner.ChildByFieldName(nodeType, resFC.pf.lang), resFC.pf.lang, resFC.pf.src)
	if baseName != typeOptionName && baseName != typeResultName {
		return vt
	}
	arg := typeArgAt(inner, resFC.pf.lang, 0)
	if arg == nil {
		return vt
	}
	ref, _ := idx.resolveTypeNode(resFC, resMod, arg, "", nil)
	if !ref.IsZero() && ref.Resolution != conformance.ResolutionUndetermined {
		return valType{ref: ref, typeNode: arg, nodeFile: resFC.file, nodeMod: resMod}
	}
	return vt
}

func (idx *resIndex) unwrapLockWrapper(fc *fileResolveCtx, vt valType, selfOwner string, bounds map[string][]conformance.Reference) valType {
	if vt.typeNode == nil {
		return vt
	}
	resFC, resMod, inner := idx.unwrapRefAndAlias(fc, vt)
	if resFC == nil || inner == nil || inner.Type(resFC.pf.lang) != nodeGenericType {
		return vt
	}
	baseName := baseTypeIdent(inner.ChildByFieldName(nodeType, resFC.pf.lang), resFC.pf.lang, resFC.pf.src)
	switch baseName {
	case wrapRwLock, wrapMutex, wrapRefCell, wrapCell, "OnceCell", "OnceLock":
	default:
		return vt
	}
	arg := typeArgAt(inner, resFC.pf.lang, 0)
	if arg == nil {
		return vt
	}
	ref, _ := idx.resolveTypeNode(resFC, resMod, arg, selfOwner, bounds)
	return valType{ref: ref, typeNode: arg, nodeFile: resFC.file, nodeMod: resMod}
}

func (idx *resIndex) unwrapRefAndAlias(fc *fileResolveCtx, vt valType) (*fileResolveCtx, string, *gotreesitter.Node) {
	resFC := idx.files[vt.nodeFile]
	if resFC == nil {
		resFC = fc
	}
	resMod := vt.nodeMod
	tn := vt.typeNode
	seen := map[typeKey]bool{}
	for step := 0; step < 8 && tn != nil; step++ {
		lang := resFC.pf.lang
		switch tn.Type(lang) {
		case nodeRefType, nodePtrType, nodeParenType:
			next := tn.ChildByFieldName(nodeType, lang)
			if next == nil && tn.NamedChildCount() > 0 {
				next = tn.NamedChild(tn.NamedChildCount() - 1)
			}
			tn = next
			continue
		case nodeTypeIdentifier, nodeScopedTypeIdentifier:
			_, sym := idx.resolveNamedTypeNode(resFC, resMod, tn, "", nil)
			if aliasNode, targetFC, aliasMod := idx.typeAliasTarget(sym, seen); aliasNode != nil {
				tn, resFC, resMod = aliasNode, targetFC, aliasMod
				continue
			}
		}
		break
	}
	return resFC, resMod, tn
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

func (idx *resIndex) loopElementValType(fc *fileResolveCtx, iterVT valType, selfOwner string, bounds map[string][]conformance.Reference) valType {
	if elemVT, ok := idx.elementValType(fc, iterVT, selfOwner, bounds); ok {
		return elemVT
	}
	return iterVT
}

func (idx *resIndex) elementValType(fc *fileResolveCtx, vt valType, selfOwner string, bounds map[string][]conformance.Reference) (valType, bool) {
	if vt.elem != nil {
		return *vt.elem, true
	}
	resFC, resMod, tn := idx.unwrapRefAndAlias(fc, vt)
	if resFC == nil || tn == nil {
		return valType{}, false
	}
	lang := resFC.pf.lang
	switch tn.Type(lang) {
	case nodeArrayType:
		elemNode := tn.ChildByFieldName("element", lang)
		if elemNode == nil {
			return valType{}, false
		}
		ref, _ := idx.resolveTypeNode(resFC, resMod, elemNode, selfOwner, bounds)
		return valType{ref: ref, typeNode: elemNode, nodeFile: resFC.file, nodeMod: resMod}, true
	case nodeGenericType:
		baseName := baseTypeIdent(tn.ChildByFieldName(nodeType, lang), lang, resFC.pf.src)
		argIdx, ok := collectionElemArgIndex(baseName)
		if !ok {
			return valType{}, false
		}
		arg := typeArgAt(tn, lang, argIdx)
		if arg == nil {
			return valType{}, false
		}
		ref, _ := idx.resolveTypeNode(resFC, resMod, arg, selfOwner, bounds)
		return valType{ref: ref, typeNode: arg, nodeFile: resFC.file, nodeMod: resMod}, true
	}
	return valType{}, false
}

func collectionElemArgIndex(name string) (int, bool) {
	switch name {
	case "Vec", "VecDeque", "LinkedList", "HashSet", "BTreeSet", typeOptionName, typeResultName,
		wrapBox, wrapRc, wrapArc, wrapRwLock, wrapMutex, wrapRefCell, wrapCell, "Slice":
		return 0, true
	case "HashMap", "BTreeMap":
		return 1, true
	default:
		return 0, false
	}
}

func (idx *resIndex) resolveFieldAccess(recv valType, fieldName string) valType {
	switch recv.ref.Resolution {
	case conformance.ResolutionDeclared:
		return idx.resolveDeclaredFieldAccess(recv, fieldName)
	case conformance.ResolutionExternal:
		return valType{ref: externalRef(recv.ref.Package, recv.ref.Name, fieldName)}
	case conformance.ResolutionLocal, conformance.ResolutionUndetermined:
		return valType{ref: undeterminedRef(fmt.Sprintf("receiver type of field %s is undetermined", fieldName))}
	default:
		return valType{ref: undeterminedRef(fmt.Sprintf("receiver type of field %s is undetermined", fieldName))}
	}
}

func (idx *resIndex) resolveDeclaredFieldAccess(recv valType, fieldName string) valType {
	tk := typeKey{file: recv.ref.File, name: recv.ref.Name}
	ft, exists := idx.structFields[tk][fieldName]
	targetFC := idx.files[recv.ref.File]
	if !exists || targetFC == nil || ft.typeNode == nil {
		return valType{ref: undeterminedRef(fmt.Sprintf("field %s on %s could not be resolved", fieldName, recv.ref.Name))}
	}
	ownerSym := idx.symbolsByFile[tk]
	var bounds map[string][]conformance.Reference
	if ownerSym.itemIdx < len(targetFC.df.items) {
		it := targetFC.df.items[ownerSym.itemIdx]
		bounds = collectBounds(targetFC, it.modPath, it.typeParams, it.whereNode, idx)
	}
	ref := idx.fieldOwnType(targetFC, ft.modPath, ft.typeNode, recv.ref.Name, bounds)
	return valType{ref: ref, typeNode: ft.typeNode, nodeFile: recv.ref.File, nodeMod: ft.modPath}
}

func (idx *resIndex) resolveCallExpr(fc *fileResolveCtx, modPath string, callNode *gotreesitter.Node, scope *varScope, selfOwner string, bounds map[string][]conformance.Reference, resolved map[uint32]callResultPair) valType {
	args := callNode.ChildByFieldName("arguments", fc.pf.lang)
	walkArgs := func(closureHint *valType) {
		if args == nil {
			return
		}
		for i := 0; i < args.NamedChildCount(); i++ {
			idx.walkCallArg(fc, modPath, args.NamedChild(i), scope, selfOwner, bounds, closureHint, resolved)
		}
	}
	fnExpr := unwrapCallFunction(callNode.ChildByFieldName("function", fc.pf.lang), fc.pf.lang)
	if fnExpr == nil {
		walkArgs(nil)
		resolved[callNode.StartByte()] = callResultPair{target: undeterminedRef("call expression has no function")}
		return valType{ref: undeterminedRef("missing callee")}
	}
	switch fnExpr.Type(fc.pf.lang) {
	case nodeFieldExpression:
		recvNode := fnExpr.ChildByFieldName("value", fc.pf.lang)
		fieldNode := fnExpr.ChildByFieldName("field", fc.pf.lang)
		recvVT := idx.walkBodyResolve(fc, modPath, recvNode, scope, selfOwner, bounds, resolved)
		if fieldNode == nil {
			walkArgs(nil)
			resolved[callNode.StartByte()] = callResultPair{target: undeterminedRef("missing method name")}
			return valType{}
		}
		methodName := fieldNode.Text(fc.pf.src)
		walkArgs(idx.closureArgHint(fc, recvVT, methodName, selfOwner, bounds))
		pair, retVT := idx.resolveFieldMethod(fc, recvVT, methodName, selfOwner, bounds)
		resolved[callNode.StartByte()] = pair
		return retVT
	case nodeIdentifier:
		walkArgs(nil)
		fnName := fnExpr.Text(fc.pf.src)
		ref, _ := idx.lookupSegs(fc, modPath, []string{fnName}, selfOwner, bounds)
		resolved[callNode.StartByte()] = callResultPair{target: ref}
		return idx.callReturnValType(ref, fnName)
	case nodeScopedIdentifier:
		walkArgs(nil)
		target, retVT := idx.resolveScopedCall(fc, modPath, fnExpr, selfOwner, bounds)
		resolved[callNode.StartByte()] = callResultPair{target: target}
		return retVT
	default:
		walkArgs(nil)
		idx.walkBodyResolve(fc, modPath, fnExpr, scope, selfOwner, bounds, resolved)
		resolved[callNode.StartByte()] = callResultPair{target: undeterminedRef("the called value is an expression, not a declared function")}
		return valType{ref: undeterminedRef("dynamic call return type unknown")}
	}
}

func (idx *resIndex) walkCallArg(fc *fileResolveCtx, modPath string, arg *gotreesitter.Node, scope *varScope, selfOwner string, bounds map[string][]conformance.Reference, closureHint *valType, resolved map[uint32]callResultPair) {
	lang := fc.pf.lang
	if arg == nil || arg.Type(lang) != nodeClosureExpr || closureHint == nil {
		idx.walkBodyResolve(fc, modPath, arg, scope, selfOwner, bounds, resolved)
		return
	}
	child := newVarScope(scope)
	if params := arg.ChildByFieldName("parameters", lang); params != nil {
		idx.bindClosureParams(fc, modPath, params, child, selfOwner, bounds, closureHint)
	}
	idx.walkBodyResolve(fc, modPath, arg.ChildByFieldName(nodeBody, lang), child, selfOwner, bounds, resolved)
}

func (idx *resIndex) bindClosureParams(fc *fileResolveCtx, modPath string, params *gotreesitter.Node, scope *varScope, selfOwner string, bounds map[string][]conformance.Reference, hint *valType) {
	lang := fc.pf.lang
	for i := 0; i < params.NamedChildCount(); i++ {
		p := params.NamedChild(i)
		if p.Type(lang) == nodeParameter {
			if tn := p.ChildByFieldName(nodeType, lang); tn != nil {
				ref, _ := idx.resolveTypeNode(fc, modPath, tn, selfOwner, bounds)
				idx.bindPatternType(fc, p.ChildByFieldName(nodePattern, lang), valType{ref: ref, typeNode: tn, nodeFile: fc.file, nodeMod: modPath}, scope)
				continue
			}
			idx.bindPatternType(fc, p.ChildByFieldName(nodePattern, lang), *hint, scope)
			continue
		}
		idx.bindPatternType(fc, p, *hint, scope)
	}
}

func (idx *resIndex) closureArgHint(fc *fileResolveCtx, recvVT valType, methodName, selfOwner string, bounds map[string][]conformance.Reference) *valType {
	switch methodName {
	case "position", "any", "all", "find", "filter", "map", "flat_map", "for_each", "retain",
		"is_some_and", "and_then", "inspect", "map_or", "map_or_else", "ok_or_else", "unwrap_or_else":
	default:
		return nil
	}
	if recvVT.elem != nil {
		cp := *recvVT.elem
		return &cp
	}
	if elem, ok := idx.elementValType(fc, recvVT, selfOwner, bounds); ok {
		return &elem
	}
	return nil
}

func (idx *resIndex) outerGenericName(fc *fileResolveCtx, vt valType) string {
	resFC, _, tn := idx.unwrapRefAndAlias(fc, vt)
	if resFC == nil || tn == nil || tn.Type(resFC.pf.lang) != nodeGenericType {
		return ""
	}
	return baseTypeIdent(tn.ChildByFieldName(nodeType, resFC.pf.lang), resFC.pf.lang, resFC.pf.src)
}

func (idx *resIndex) resolveFieldMethod(fc *fileResolveCtx, recvVT valType, methodName, selfOwner string, bounds map[string][]conformance.Reference) (callResultPair, valType) {
	outer := idx.outerGenericName(fc, recvVT)
	if recvVT.ref.Resolution == conformance.ResolutionDeclared && outer == "" {
		if mt, ok := idx.lookupMethodOnType(typeKey{file: recvVT.ref.File, name: recvVT.ref.Name}, methodName, map[typeKey]bool{}); ok {
			target := declaredRef(mt.file, mt.owner, mt.name)
			return callResultPair{target: target, receiver: recvVT.ref}, idx.methodReturnValType(mt, recvVT.ref.Name)
		}
	}
	if pair, retVT, handled := idx.resolveStdWrapperMethod(fc, recvVT, outer, methodName, selfOwner, bounds); handled {
		return pair, retVT
	}
	return idx.resolveMethodCall(recvVT, methodName)
}

func (idx *resIndex) resolveStdWrapperMethod(fc *fileResolveCtx, recvVT valType, outer, methodName, selfOwner string, bounds map[string][]conformance.Reference) (callResultPair, valType, bool) {
	target := externalRef(stdPkgName, "", methodName)
	pair := callResultPair{target: target, receiver: recvVT.ref}
	switch methodName {
	case "clone", "to_owned", "cloned", "copied":
		return pair, recvVT, true
	case "unwrap", "expect", "ok", "unwrap_or", "unwrap_or_else", "unwrap_or_default":
		return pair, unwrapResultOrOption(idx, fc, recvVT), true
	case "read", "write", "lock", "try_lock", "borrow", "borrow_mut":
		return pair, idx.unwrapLockWrapper(fc, recvVT, selfOwner, bounds), true
	case "iter", "iter_mut", "into_iter", "values", "values_mut", "get", "first", "last", "pop", "filter", "inspect":
		if elem, ok := idx.elementValType(fc, recvVT, selfOwner, bounds); ok {
			return pair, valType{ref: target, elem: &elem}, true
		}
		if recvVT.elem != nil {
			return pair, valType{ref: target, elem: recvVT.elem}, true
		}
	case "ok_or", "ok_or_else", "or", "or_else", "and":
		if outer == typeOptionName || outer == typeResultName || recvVT.elem != nil {
			return pair, recvVT, true
		}
	}
	return callResultPair{}, valType{}, false
}

func (idx *resIndex) resolveMethodCall(recv valType, methodName string) (callResultPair, valType) {
	if recv.ref.Resolution == conformance.ResolutionDeclared {
		tk := typeKey{file: recv.ref.File, name: recv.ref.Name}
		if mt, ok := idx.lookupMethodOnType(tk, methodName, map[typeKey]bool{}); ok {
			target := declaredRef(mt.file, mt.owner, mt.name)
			retVT := idx.methodReturnValType(mt, recv.ref.Name)
			return callResultPair{target: target, receiver: recv.ref}, retVT
		}
		if !idx.allMethodNames[methodName] {
			return callResultPair{
				target:   externalRef("", "", methodName),
				receiver: recv.ref,
			}, valType{ref: undeterminedRef(fmt.Sprintf("%s is not declared on %s", methodName, recv.ref.Name))}
		}
		return callResultPair{
			target:   undeterminedRef(fmt.Sprintf("%s is not declared on %s in observed source", methodName, recv.ref.Name)),
			receiver: recv.ref,
		}, valType{ref: undeterminedRef("unresolved method return type")}
	}
	if recv.ref.Resolution == conformance.ResolutionExternal {
		return callResultPair{
			target:   externalRef(recv.ref.Package, recv.ref.Name, methodName),
			receiver: recv.ref,
		}, valType{ref: externalRef(recv.ref.Package, recv.ref.Name, methodName)}
	}
	if recv.ref.Resolution == conformance.ResolutionLocal {
		return callResultPair{
			target:   externalRef(stdPkgName, "", methodName),
			receiver: recv.ref,
		}, valType{ref: undeterminedRef("local value method result unknown")}
	}
	return callResultPair{
		target:   undeterminedRef(recv.ref.Reason),
		receiver: recv.ref,
	}, valType{ref: undeterminedRef(recv.ref.Reason)}
}

func (idx *resIndex) lookupMethodOnType(tk typeKey, methodName string, seen map[typeKey]bool) (methodTarget, bool) {
	if seen[tk] {
		return methodTarget{}, false
	}
	seen[tk] = true
	if mt, ok := idx.inherentMethods[tk][methodName]; ok {
		return mt, true
	}
	if mt, ok := idx.traitImpls[tk][methodName]; ok {
		return mt, true
	}
	if mt, ok := idx.traitMethods[tk][methodName]; ok {
		return mt, true
	}
	for _, super := range idx.traitSupers[tk] {
		if mt, ok := idx.lookupMethodOnType(super, methodName, seen); ok {
			return mt, true
		}
	}
	return methodTarget{}, false
}

func (idx *resIndex) resolveScopedCall(fc *fileResolveCtx, modPath string, scoped *gotreesitter.Node, selfOwner string, bounds map[string][]conformance.Reference) (conformance.Reference, valType) {
	lang := fc.pf.lang
	pathNode := scoped.ChildByFieldName("path", lang)
	nameNode := scoped.ChildByFieldName(nodeName, lang)
	if nameNode == nil {
		return undeterminedRef("missing scoped callee name"), valType{}
	}
	calleeName := nameNode.Text(fc.pf.src)
	if pathNode == nil {
		return externalRef("", "", calleeName), valType{}
	}
	if pathNode.Type(lang) == nodeBracketed {
		// e.g. <R as RoleRepository>::save
		if qt := findChildOfType(pathNode, nodeQualified, lang); qt != nil {
			if alias := qt.ChildByFieldName("alias", lang); alias != nil {
				traitRef, _ := idx.resolveNamedTypeNode(fc, modPath, alias, selfOwner, bounds)
				return idx.resolveAssocCallOnRef(traitRef, calleeName)
			}
		}
	}
	ex := &extractor{lang: lang, src: fc.pf.src}
	segs, _, extras := ex.flattenScopedNode(pathNode)
	if len(extras) > 0 && len(segs) == 0 {
		return undeterminedRef("unsupported qualified call receiver"), valType{}
	}
	if len(segs) == 0 {
		return undeterminedRef("empty qualified call"), valType{}
	}
	// First check if pathNode names a declared or external type (`Type::assoc`, `HashSet::with_capacity`).
	ownerRef, _ := idx.lookupSegs(fc, modPath, segs, selfOwner, bounds)
	if ownerRef.Resolution == conformance.ResolutionDeclared {
		return idx.resolveAssocCallOnRef(ownerRef, calleeName)
	}
	if ownerRef.Resolution == conformance.ResolutionExternal && ownerRef.Name != "" && ownerRef.Name[0] >= 'A' && ownerRef.Name[0] <= 'Z' {
		return idx.resolveAssocCallOnRef(ownerRef, calleeName)
	}
	// Otherwise resolve full `path::fn` as a module-level function (`crate::m::helper`, `std::mem::drop`).
	full := append(append([]string(nil), segs...), calleeName)
	fnRef, _ := idx.lookupSegs(fc, modPath, full, selfOwner, bounds)
	if fnRef.Resolution != conformance.ResolutionUndetermined {
		return fnRef, idx.callReturnValType(fnRef, calleeName)
	}
	if ownerRef.Resolution == conformance.ResolutionExternal {
		return idx.resolveAssocCallOnRef(ownerRef, calleeName)
	}
	return fnRef, valType{ref: undeterminedRef(fnRef.Reason)}
}

func (idx *resIndex) resolveAssocCallOnRef(ownerRef conformance.Reference, methodName string) (conformance.Reference, valType) {
	if ownerRef.Resolution == conformance.ResolutionDeclared {
		tk := typeKey{file: ownerRef.File, name: ownerRef.Name}
		if mt, ok := idx.lookupMethodOnType(tk, methodName, map[typeKey]bool{}); ok {
			return declaredRef(mt.file, mt.owner, mt.name), idx.methodReturnValType(mt, ownerRef.Name)
		}
		if sym, ok := idx.symbolsByFile[tk]; ok && sym.kind == declKindEnum {
			return declaredRef(ownerRef.File, "", ownerRef.Name), valType{ref: ownerRef}
		}
		return undeterminedRef(fmt.Sprintf("%s::%s has no declared method in observed source", ownerRef.Name, methodName)), valType{}
	}
	if ownerRef.Resolution == conformance.ResolutionExternal {
		return externalRef(ownerRef.Package, ownerRef.Name, methodName), valType{ref: externalRef(ownerRef.Package, "", ownerRef.Name)}
	}
	return undeterminedRef(ownerRef.Reason), valType{}
}

func (idx *resIndex) methodReturnValType(mt methodTarget, selfOwner string) valType {
	fc := idx.files[mt.file]
	if fc == nil || mt.declIdx < 0 || mt.declIdx >= len(fc.df.declMetas) {
		return valType{}
	}
	dm := fc.df.declMetas[mt.declIdx]
	if dm.returnNode == nil {
		return valType{}
	}
	bounds := idx.callableBounds(fc, dm)
	owner := idx.callableSelfOwner(fc, dm, selfOwner)
	ref := idx.resultOwnType(fc, dm.modPath, dm.returnNode, owner, bounds)
	return valType{ref: ref, typeNode: dm.returnNode, nodeFile: fc.file, nodeMod: dm.modPath}
}

func (idx *resIndex) callReturnValType(fnRef conformance.Reference, fnName string) valType {
	if fnRef.Resolution != conformance.ResolutionDeclared {
		if fnName == "Ok" || fnName == "Some" {
			return valType{ref: fnRef}
		}
		return valType{ref: undeterminedRef("external call result")}
	}
	sym, ok := idx.symbolsByFile[typeKey{file: fnRef.File, name: fnRef.Name}]
	if !ok {
		return valType{}
	}
	if sym.kind == declKindStruct || sym.kind == declKindEnum {
		return valType{ref: fnRef}
	}
	fc := idx.files[fnRef.File]
	if fc == nil || sym.declIdx < 0 || sym.declIdx >= len(fc.df.declMetas) {
		return valType{}
	}
	dm := fc.df.declMetas[sym.declIdx]
	if dm.returnNode == nil {
		return valType{}
	}
	bounds := idx.callableBounds(fc, dm)
	ref := idx.resultOwnType(fc, dm.modPath, dm.returnNode, "", bounds)
	return valType{ref: ref, typeNode: dm.returnNode, nodeFile: fc.file, nodeMod: dm.modPath}
}

func declaredRef(file, owner, name string) conformance.Reference {
	return conformance.Reference{Resolution: conformance.ResolutionDeclared, File: file, Owner: owner, Name: name}
}

func externalRef(pkg, owner, name string) conformance.Reference {
	return conformance.Reference{Resolution: conformance.ResolutionExternal, Package: pkg, Owner: owner, Name: name}
}

func localRef(name string) conformance.Reference {
	return conformance.Reference{Resolution: conformance.ResolutionLocal, Name: name}
}

func undeterminedRef(reason string) conformance.Reference {
	if strings.TrimSpace(reason) == "" {
		reason = "type could not be statically resolved"
	}
	return conformance.Reference{Resolution: conformance.ResolutionUndetermined, Reason: reason}
}
