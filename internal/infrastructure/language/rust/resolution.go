package rust

import (
	"fmt"
	"strings"

	"github.com/odvcencio/gotreesitter"

	"github.com/wixregiga/arclint/internal/domain/conformance"
)

const (
	stdPkgName        = "std"
	kwSelfType        = "Self"
	unitTypeText      = "()"
	typeOptionName    = "Option"
	typeResultName    = "Result"
	ctorSome          = "Some"
	ctorOk            = "Ok"
	ctorErr           = "Err"
	traitFn           = "Fn"
	traitFnMut        = "FnMut"
	traitFnOnce       = "FnOnce"
	nodeGenericType   = "generic_type"
	nodeRefType       = "reference_type"
	nodePtrType       = "pointer_type"
	nodeDynType       = "dynamic_type"
	nodeAbsType       = "abstract_type"
	nodeBoundedType   = "bounded_type"
	nodeFuncType      = "function_type"
	nodeTupleType     = "tuple_type"
	nodeArrayType     = "array_type"
	nodeUnitType      = "unit_type"
	nodeParenType     = "parenthesized_type"
	nodePrimType      = "primitive_type"
	nodeQualified     = "qualified_type"
	nodeBracketed     = "bracketed_type"
	nodeTypeArgs      = "type_arguments"
	nodeTypeBinding   = "type_binding"
	nodeLetDecl       = "let_declaration"
	nodeLifetime      = "lifetime"
	nodeLifetimeParam = "lifetime_parameter"
	nodeMutableSpec   = "mutable_specifier"
	nodeMatchArm      = "match_arm"
	nodeSourceFile    = "source_file"
	wrapBox           = "Box"
	wrapRc            = "Rc"
	wrapArc           = "Arc"
	wrapCell          = "Cell"
	wrapRefCell       = "RefCell"
	wrapMutex         = "Mutex"
	wrapRwLock        = "RwLock"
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

var rustPreludeVariants = map[string]bool{
	ctorSome: true, "None": true, ctorOk: true, ctorErr: true,
}

var rustPreludeFuncs = map[string]bool{
	ctorSome: true, "None": true, ctorOk: true, ctorErr: true, "drop": true,
}

type typeKey struct {
	file    string
	modPath string
	name    string
}

type resolvedSymbol struct {
	kind    string
	file    string
	modPath string
	name    string
	declIdx int
	itemIdx int
}

func (s resolvedSymbol) key() typeKey {
	return typeKey{file: s.file, modPath: s.modPath, name: s.name}
}

type methodTarget struct {
	file     string
	owner    string
	ownerSym resolvedSymbol
	name     string
	declIdx  int
	fnNode   *gotreesitter.Node
	selfKind selfRecvKind
	specArgs []specArg
	traitRef conformance.Reference
	traitKey *typeKey
}

type selfRecvKind uint8

const (
	selfRecvNone selfRecvKind = iota
	selfRecvByValue
	selfRecvByRef
	selfRecvByMutRef
	selfRecvArbitrary
)

type exprRecvForm uint8

const (
	exprRecvUnset exprRecvForm = iota
	exprRecvUnknown
	exprRecvOwned
	exprRecvRef
	exprRecvMutRef
)

type specArgKind uint8

const (
	specArgUnknown specArgKind = iota
	specArgUnconstrainedParam
	specArgBoundedParam
	specArgDeclared
	specArgExternal
)

type specMatchState uint8

const (
	specMismatch specMatchState = iota
	specMatch
	specUnknown
)

type specArg struct {
	kind     specArgKind
	tk       typeKey
	pkg      string
	name     string
	typeArgs []specArg
}

type traitScopeState uint8

const (
	traitScopeAbsent traitScopeState = iota
	traitScopeMatch
	traitScopeUnknown
)

type lookupNamespace uint8

const (
	nsType lookupNamespace = iota
	nsValue
)

type localTypeKind uint8

const (
	localTypeOpaque localTypeKind = iota
	localTypeAlias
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

type localTypeDecl struct {
	kind     localTypeKind
	name     string
	typeNode *gotreesitter.Node
	file     string
	modPath  string
	scope    *varScope
	span     callSpan
}

func localDeclUndetermined(name string) conformance.Reference {
	return undeterminedRef(name + " is declared locally in block")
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
	implOwners       []*resolvedSymbol
	usesByScope      map[string]map[string]rawImport
	anonUsesByScope  map[string][]rawImport
	wildcardsByScope map[string][]rawImport
}

type valType struct {
	ref          conformance.Reference
	sym          *resolvedSymbol
	typeNode     *gotreesitter.Node // original syntax node when available
	nodeFile     string             // file where typeNode lives
	nodeMod      string
	nodeSelf     *resolvedSymbol    // enclosing Self type for typeNode (e.g., -> Result<Self, E>)
	nodeSelfNode *gotreesitter.Node // enclosing impl self_node when Self carries specialization args
	nodeSelfFile string
	nodeSelfMod  string
	nodeScope    *varScope // lexical block scope for block-local `use` bindings
	recvForm     exprRecvForm
}

type boundTarget struct {
	ref conformance.Reference
	sym *resolvedSymbol
}

type resIndex struct {
	res              *resolver
	files            map[string]*fileResolveCtx
	structFields     map[typeKey]map[string]fieldTarget
	inherentMethods  map[typeKey]map[string][]methodTarget
	traitMethods     map[typeKey]map[string]methodTarget
	traitImpls       map[typeKey]map[string][]methodTarget
	traitSupers      map[typeKey][]typeKey
	traitMethodNames map[string]bool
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
		res:              res,
		files:            make(map[string]*fileResolveCtx, len(decls)),
		structFields:     map[typeKey]map[string]fieldTarget{},
		inherentMethods:  map[typeKey]map[string][]methodTarget{},
		traitMethods:     map[typeKey]map[string]methodTarget{},
		traitImpls:       map[typeKey]map[string][]methodTarget{},
		traitSupers:      map[typeKey][]typeKey{},
		traitMethodNames: map[string]bool{},
	}
	for rel, df := range decls {
		pf := parsed[rel]
		fc := &fileResolveCtx{
			file:             rel,
			pf:               pf,
			df:               df,
			itemsByScope:     map[string]map[string]resolvedSymbol{},
			usesByScope:      map[string]map[string]rawImport{},
			anonUsesByScope:  map[string][]rawImport{},
			wildcardsByScope: map[string][]rawImport{},
		}
		idx.files[rel] = fc
		idx.indexFileItems(fc)
		idx.indexFileUses(fc)
	}
	// Second pass: index traits before impls so default trait methods are visible to trait impl blocks.
	for _, fc := range idx.files {
		idx.indexTraitBoundsAndMethods(fc)
	}
	for _, fc := range idx.files {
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
		if it.kind == declKindStruct {
			fields := make(map[string]fieldTarget, len(it.fieldIdxs))
			for _, fIdx := range it.fieldIdxs {
				d := fc.df.decls[fIdx]
				m := fc.df.declMetas[fIdx]
				fields[d.Name] = fieldTarget{name: d.Name, typeNode: m.typeNode, modPath: m.modPath}
			}
			idx.structFields[sym.key()] = fields
		}
	}
}

func useBindName(u rawImport) string {
	if u.wildcard {
		return ""
	}
	if u.alias != "" {
		return u.alias
	}
	if len(u.segments) > 0 {
		return u.segments[len(u.segments)-1]
	}
	return ""
}

func (idx *resIndex) indexFileUses(fc *fileResolveCtx) {
	for _, u := range fc.pf.uses {
		if u.blockLocal {
			continue
		}
		scopeKey := strings.Join(u.inlineModPrefix, "::")
		if u.wildcard {
			fc.wildcardsByScope[scopeKey] = append(fc.wildcardsByScope[scopeKey], u)
			continue
		}
		if u.alias == "_" {
			fc.anonUsesByScope[scopeKey] = append(fc.anonUsesByScope[scopeKey], u)
			continue
		}
		bind := useBindName(u)
		if bind == "" {
			continue
		}
		if fc.usesByScope[scopeKey] == nil {
			fc.usesByScope[scopeKey] = map[string]rawImport{}
		}
		fc.usesByScope[scopeKey][bind] = u
	}
}

func (idx *resIndex) indexTraitBoundsAndMethods(fc *fileResolveCtx) {
	for itemIdx, it := range fc.df.items {
		if it.kind != declKindInterface {
			continue
		}
		ownerSym := resolvedSymbol{
			kind:    it.kind,
			file:    fc.file,
			modPath: it.modPath,
			name:    it.name,
			declIdx: it.declIndex,
			itemIdx: itemIdx,
		}
		tk := ownerSym.key()
		if idx.traitMethods[tk] == nil {
			idx.traitMethods[tk] = map[string]methodTarget{}
		}
		for _, mIdx := range it.methodIdxs {
			d := fc.df.decls[mIdx]
			m := fc.df.declMetas[mIdx]
			idx.traitMethods[tk][d.Name] = methodTarget{
				file: fc.file, owner: it.name, ownerSym: ownerSym, name: d.Name, declIdx: mIdx, fnNode: m.node,
				selfKind: methodSelfKind(m.node, nil, fc.pf.lang, fc.pf.src),
			}
			idx.traitMethodNames[d.Name] = true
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
	for i := 0; i < boundsNode.NamedChildCount(); i++ {
		c := boundsNode.NamedChild(i)
		ref, sym := idx.resolveNamedTypeNode(fc, modPath, c, nil, nil)
		if ref.Resolution == conformance.ResolutionDeclared && sym != nil {
			out = append(out, sym.key())
		}
	}
	return out
}

func (idx *resIndex) indexImpls(fc *fileResolveCtx) {
	fc.implOwners = make([]*resolvedSymbol, len(fc.df.impls))
	for implIdx, imp := range fc.df.impls {
		bounds := collectBounds(fc, imp.modPath, imp.typeParams, imp.whereNode, idx)
		_, selfSym := idx.resolveTypeNode(fc, imp.modPath, imp.selfNode, nil, bounds)
		if selfSym == nil {
			if sym, ok := fc.itemsByScope[imp.modPath][imp.ownerName]; ok {
				sCopy := sym
				selfSym = &sCopy
			}
		}
		if selfSym == nil {
			continue
		}
		fc.implOwners[implIdx] = selfSym
		okKey := selfSym.key()
		specArgs := idx.extractImplSpecArgs(fc, imp)
		if imp.traitNode == nil {
			idx.indexInherentImpl(fc, okKey, selfSym, imp, specArgs)
			continue
		}
		idx.indexTraitImpl(fc, okKey, selfSym, imp, bounds, specArgs)
	}
}

func (idx *resIndex) indexInherentImpl(fc *fileResolveCtx, okKey typeKey, selfSym *resolvedSymbol, imp implMeta, specArgs []specArg) {
	if idx.inherentMethods[okKey] == nil {
		idx.inherentMethods[okKey] = map[string][]methodTarget{}
	}
	for _, mIdx := range imp.methodIdxs {
		d := fc.df.decls[mIdx]
		m := fc.df.declMetas[mIdx]
		idx.inherentMethods[okKey][d.Name] = append(idx.inherentMethods[okKey][d.Name], methodTarget{
			file: fc.file, owner: selfSym.name, ownerSym: *selfSym, name: d.Name, declIdx: mIdx, fnNode: m.node,
			selfKind: methodSelfKind(m.node, imp.selfNode, fc.pf.lang, fc.pf.src), specArgs: specArgs,
		})
	}
}

func (idx *resIndex) indexTraitImpl(fc *fileResolveCtx, okKey typeKey, selfSym *resolvedSymbol, imp implMeta, bounds map[string][]boundTarget, specArgs []specArg) {
	traitRef, traitSym := idx.resolveNamedTypeNode(fc, imp.modPath, imp.traitNode, selfSym, bounds)
	var traitKey *typeKey
	if traitRef.Resolution == conformance.ResolutionDeclared && traitSym != nil {
		tk := traitSym.key()
		traitKey = &tk
	}
	if idx.traitImpls[okKey] == nil {
		idx.traitImpls[okKey] = map[string][]methodTarget{}
	}
	overridden := make(map[string]bool, len(imp.methodIdxs))
	for _, mIdx := range imp.methodIdxs {
		d := fc.df.decls[mIdx]
		m := fc.df.declMetas[mIdx]
		overridden[d.Name] = true
		idx.traitImpls[okKey][d.Name] = append(idx.traitImpls[okKey][d.Name], methodTarget{
			file: fc.file, owner: selfSym.name, ownerSym: *selfSym, name: d.Name, declIdx: mIdx, fnNode: m.node,
			selfKind: methodSelfKind(m.node, imp.selfNode, fc.pf.lang, fc.pf.src), specArgs: specArgs, traitRef: traitRef, traitKey: traitKey,
		})
	}
	if traitKey == nil {
		return
	}
	for mName, tmt := range idx.traitMethods[*traitKey] {
		if overridden[mName] {
			continue
		}
		def := tmt
		def.ownerSym = *selfSym
		if imp.selfNode != nil && fc.pf.lang != nil {
			if unwrapped := unwrapParenTypeNode(imp.selfNode, fc.pf.lang); unwrapped != nil && (unwrapped.Type(fc.pf.lang) == nodeRefType || unwrapped.Type(fc.pf.lang) == nodePtrType) {
				def.selfKind = selfRecvArbitrary
			}
		}
		def.specArgs = specArgs
		def.traitRef = traitRef
		def.traitKey = traitKey
		idx.traitImpls[okKey][mName] = append(idx.traitImpls[okKey][mName], def)
	}
}

func methodSelfKind(fnNode, selfNode *gotreesitter.Node, lang *gotreesitter.Language, src []byte) selfRecvKind {
	if fnNode == nil || lang == nil {
		return selfRecvNone
	}
	if selfNode != nil {
		unwrapped := unwrapParenTypeNode(selfNode, lang)
		if unwrapped != nil && (unwrapped.Type(lang) == nodeRefType || unwrapped.Type(lang) == nodePtrType) {
			return selfRecvArbitrary
		}
	}
	params := fnNode.ChildByFieldName("parameters", lang)
	if params == nil || params.NamedChildCount() == 0 {
		return selfRecvNone
	}
	first := params.NamedChild(0)
	switch first.Type(lang) {
	case nodeSelfParameter:
		if first.ChildByFieldName(nodeType, lang) != nil {
			return selfRecvArbitrary
		}
		hasRef := false
		for i := 0; i < first.ChildCount(); i++ {
			if first.Child(i).Text(src) == "&" {
				hasRef = true
				break
			}
		}
		if !hasRef {
			return selfRecvByValue
		}
		if findChildOfType(first, nodeMutableSpec, lang) != nil {
			return selfRecvByMutRef
		}
		return selfRecvByRef
	case nodeParameter:
		if pat := first.ChildByFieldName(nodePattern, lang); pat != nil && pat.Text(src) == kwSelf {
			return selfRecvArbitrary
		}
	}
	return selfRecvNone
}

func (idx *resIndex) extractImplSpecArgs(fc *fileResolveCtx, imp implMeta) []specArg {
	if fc == nil || imp.selfNode == nil || fc.pf.lang == nil {
		return nil
	}
	paramBounds := implTypeParamBounds(imp.typeParams, imp.whereNode, fc.pf.lang, fc.pf.src)
	tn := unwrapParenTypeNode(imp.selfNode, fc.pf.lang)
	if tn == nil || tn.Type(fc.pf.lang) != nodeGenericType {
		return nil
	}
	args := idx.extractNodeSpecArgs(fc, imp.modPath, nil, nil, tn, paramBounds)
	return markRepeatedParams(args)
}

func unwrapParenTypeNode(tn *gotreesitter.Node, lang *gotreesitter.Language) *gotreesitter.Node {
	for tn != nil && tn.Type(lang) == nodeParenType {
		next := tn.ChildByFieldName(nodeType, lang)
		if next == nil && tn.NamedChildCount() > 0 {
			next = tn.NamedChild(tn.NamedChildCount() - 1)
		}
		tn = next
	}
	return tn
}

func implTypeParamBounds(typeParams, whereNode *gotreesitter.Node, lang *gotreesitter.Language, src []byte) map[string]bool {
	out := map[string]bool{}
	if lang == nil {
		return out
	}
	if typeParams != nil {
		for i := 0; i < typeParams.NamedChildCount(); i++ {
			param, boundsNode := declaredTypeParam(typeParams.NamedChild(i), lang, src)
			if param == "" {
				continue
			}
			out[param] = out[param] || hasNonLifetimeBound(boundsNode, lang)
		}
	}
	if whereNode != nil {
		for i := 0; i < whereNode.NamedChildCount(); i++ {
			wp := whereNode.NamedChild(i)
			if wp.Type(lang) != "where_predicate" {
				continue
			}
			param := baseTypeIdent(wp.ChildByFieldName("left", lang), lang, src)
			if param == "" {
				continue
			}
			if _, ok := out[param]; ok && hasNonLifetimeBound(wp.ChildByFieldName("bounds", lang), lang) {
				out[param] = true
			}
		}
	}
	return out
}

func hasNonLifetimeBound(boundsNode *gotreesitter.Node, lang *gotreesitter.Language) bool {
	if boundsNode == nil {
		return false
	}
	for i := 0; i < boundsNode.NamedChildCount(); i++ {
		if boundsNode.NamedChild(i).Type(lang) != nodeLifetime {
			return true
		}
	}
	return false
}

func (idx *resIndex) resolveFileFieldTypes(fc *fileResolveCtx) {
	for i := range fc.df.decls {
		d := &fc.df.decls[i]
		m := fc.df.declMetas[i]
		switch d.Kind {
		case declKindField:
			ownerItem, ownerFound := fc.itemsByScope[m.modPath][d.Owner]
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
			d.Type, _ = idx.fieldOwnType(fc, m.modPath, m.typeNode, selfSym, bounds)
			d.Holds = idx.collectHolds(fc, m.modPath, m.typeNode, selfSym, bounds)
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

func (idx *resIndex) callableBounds(fc *fileResolveCtx, m declNodeMeta) map[string][]boundTarget {
	merged := map[string][]boundTarget{}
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

func (idx *resIndex) callableSelfSymbol(fc *fileResolveCtx, m declNodeMeta) *resolvedSymbol {
	if m.implOwnerIdx >= 0 && m.implOwnerIdx < len(fc.implOwners) {
		return fc.implOwners[m.implOwnerIdx]
	}
	if m.traitOwnerIdx >= 0 && m.traitOwnerIdx < len(fc.df.items) {
		it := fc.df.items[m.traitOwnerIdx]
		if sym, ok := fc.itemsByScope[it.modPath][it.name]; ok {
			sCopy := sym
			return &sCopy
		}
	}
	return nil
}

func collectBounds(fc *fileResolveCtx, modPath string, typeParams, whereNode *gotreesitter.Node, idx *resIndex) map[string][]boundTarget {
	return collectBoundsInScope(fc, modPath, typeParams, whereNode, nil, idx)
}

func collectBoundsInScope(fc *fileResolveCtx, modPath string, typeParams, whereNode *gotreesitter.Node, useScope *varScope, idx *resIndex) map[string][]boundTarget {
	out := map[string][]boundTarget{}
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
			ref, sym := idx.resolveNamedTypeNodeInScope(fc, modPath, b, nil, nil, useScope)
			if isMarkerTraitRef(ref) {
				continue
			}
			out[param] = append(out[param], boundTarget{ref: ref, sym: sym})
		}
	}
	if typeParams != nil {
		collectDeclaredTypeParams(typeParams, lang, fc.pf.src, addBound, out)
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

func collectDeclaredTypeParams(typeParams *gotreesitter.Node, lang *gotreesitter.Language, src []byte, addBound func(string, *gotreesitter.Node), out map[string][]boundTarget) {
	for i := 0; i < typeParams.NamedChildCount(); i++ {
		param, boundsNode := declaredTypeParam(typeParams.NamedChild(i), lang, src)
		if param == "" {
			continue
		}
		if _, exists := out[param]; !exists {
			out[param] = nil
		}
		addBound(param, boundsNode)
	}
}

func declaredTypeParam(tp *gotreesitter.Node, lang *gotreesitter.Language, src []byte) (string, *gotreesitter.Node) {
	if tp == nil {
		return "", nil
	}
	switch tp.Type(lang) {
	case nodeTypeIdentifier:
		return tp.Text(src), nil
	case nodeTypeParam, nodeConstrainedTypeParam, nodeOptionalTypeParam:
		nm := tp.ChildByFieldName(nodeName, lang)
		if nm == nil {
			nm = tp.ChildByFieldName("left", lang)
		}
		if nm == nil && tp.NamedChildCount() > 0 && tp.NamedChild(0).Type(lang) == nodeTypeIdentifier {
			nm = tp.NamedChild(0)
		}
		if nm == nil {
			return "", nil
		}
		return nm.Text(src), tp.ChildByFieldName("bounds", lang)
	}
	return "", nil
}

func isMarkerTraitRef(ref conformance.Reference) bool {
	return ref.Resolution == conformance.ResolutionExternal && markerTraits[ref.Name]
}

func (idx *resIndex) fieldOwnType(fc *fileResolveCtx, modPath string, tn *gotreesitter.Node, selfSym *resolvedSymbol, bounds map[string][]boundTarget) (conformance.Reference, *resolvedSymbol) {
	return idx.resolveOwnType(fc, modPath, tn, selfSym, bounds, nil, false, map[typeKey]bool{}, map[callSpan]bool{})
}

func (idx *resIndex) resultOwnType(fc *fileResolveCtx, modPath string, tn *gotreesitter.Node, selfSym *resolvedSymbol, bounds map[string][]boundTarget) (conformance.Reference, *resolvedSymbol) {
	return idx.resolveOwnType(fc, modPath, tn, selfSym, bounds, nil, true, map[typeKey]bool{}, map[callSpan]bool{})
}

// resolveOwnType follows Rust references, pointers, smart pointers, Option,
// (optionally) Result<T, E>, and repository type aliases targeting repo types.
func (idx *resIndex) resolveOwnType(fc *fileResolveCtx, modPath string, tn *gotreesitter.Node, selfSym *resolvedSymbol, bounds map[string][]boundTarget, useScope *varScope, unwrapResult bool, seen map[typeKey]bool, seenLocal map[callSpan]bool) (conformance.Reference, *resolvedSymbol) {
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
		return idx.resolveOwnType(fc, modPath, inner, selfSym, bounds, useScope, unwrapResult, seen, seenLocal)
	case nodeDynType, nodeAbsType:
		tr := tn.ChildByFieldName(nodeTrait, lang)
		if tr == nil && tn.NamedChildCount() > 0 {
			tr = tn.NamedChild(0)
		}
		return idx.resolveOwnType(fc, modPath, tr, selfSym, bounds, useScope, unwrapResult, seen, seenLocal)
	case nodeBoundedType:
		return idx.resolveBoundedType(fc, modPath, tn, selfSym, bounds, useScope, seen, seenLocal)
	case nodeFuncType:
		return localRef(normalizeTypeText(tn.Text(fc.pf.src))), nil
	case nodeArrayType, nodeTupleType, nodeUnitType:
		return localRef(normalizeTypeText(tn.Text(fc.pf.src))), nil
	case nodeGenericType:
		base := tn.ChildByFieldName(nodeType, lang)
		if baseName, isStd := idx.isProvenStdGenericInScope(fc, modPath, base, useScope); isStd {
			if transparentWrappers[baseName] || (unwrapResult && baseName == typeResultName) {
				if firstArg := firstTypeArg(tn, lang); firstArg != nil {
					return idx.resolveOwnType(fc, modPath, firstArg, selfSym, bounds, useScope, unwrapResult, seen, seenLocal)
				}
			}
		}
		if decl, ok := lookupLocalTypeAliasNode(base, lang, fc.pf.src, useScope); ok {
			return idx.expandLocalTypeAliasOwn(decl, unwrapResult, seen, seenLocal)
		}
		return idx.resolveNamedTypeNodeInScope(fc, modPath, base, selfSym, bounds, useScope)
	default:
		if decl, ok := lookupLocalTypeAliasNode(tn, lang, fc.pf.src, useScope); ok {
			return idx.expandLocalTypeAliasOwn(decl, unwrapResult, seen, seenLocal)
		}
		ref, sym := idx.resolveNamedTypeNodeInScope(fc, modPath, tn, selfSym, bounds, useScope)
		aliasNode, targetFC, aliasMod := idx.typeAliasTarget(sym, seen)
		if aliasNode == nil {
			return ref, sym
		}
		rhsRef, rhsSym := idx.resolveOwnType(targetFC, aliasMod, aliasNode, nil, nil, nil, unwrapResult, seen, seenLocal)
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
	key := sym.key()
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

func (idx *resIndex) resolveBoundedType(fc *fileResolveCtx, modPath string, tn *gotreesitter.Node, selfSym *resolvedSymbol, bounds map[string][]boundTarget, useScope *varScope, seen map[typeKey]bool, seenLocal map[callSpan]bool) (conformance.Reference, *resolvedSymbol) {
	for i := 0; i < tn.NamedChildCount(); i++ {
		c := tn.NamedChild(i)
		ref, sym := idx.resolveOwnType(fc, modPath, c, selfSym, bounds, useScope, false, seen, seenLocal)
		if isMarkerTraitRef(ref) || c.Type(fc.pf.lang) == nodeLifetime {
			continue
		}
		return ref, sym
	}
	return localRef(normalizeTypeText(tn.Text(fc.pf.src))), nil
}

func (idx *resIndex) collectHolds(fc *fileResolveCtx, modPath string, tn *gotreesitter.Node, selfSym *resolvedSymbol, bounds map[string][]boundTarget) []conformance.Reference {
	var out []conformance.Reference
	seen := map[typeKey]bool{}
	idx.walkHolds(fc, modPath, tn, selfSym, bounds, seen, &out)
	return out
}

func (idx *resIndex) walkHolds(fc *fileResolveCtx, modPath string, tn *gotreesitter.Node, selfSym *resolvedSymbol, bounds map[string][]boundTarget, seen map[typeKey]bool, out *[]conformance.Reference) {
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
		idx.walkHolds(fc, modPath, inner, selfSym, bounds, seen, out)
	case nodeDynType, nodeAbsType:
		tr := tn.ChildByFieldName(nodeTrait, lang)
		if tr == nil && tn.NamedChildCount() > 0 {
			tr = tn.NamedChild(0)
		}
		idx.walkHolds(fc, modPath, tr, selfSym, bounds, seen, out)
	case nodeBoundedType:
		for i := 0; i < tn.NamedChildCount(); i++ {
			c := tn.NamedChild(i)
			if c.Type(lang) == nodeLifetime {
				continue
			}
			idx.walkHolds(fc, modPath, c, selfSym, bounds, seen, out)
		}
	case nodeFuncType, nodeUnitType:
		// Function pointers and closure traits hold no domain value types.
		return
	case nodeArrayType:
		idx.walkHolds(fc, modPath, tn.ChildByFieldName("element", lang), selfSym, bounds, seen, out)
	case nodeTupleType:
		for i := 0; i < tn.NamedChildCount(); i++ {
			idx.walkHolds(fc, modPath, tn.NamedChild(i), selfSym, bounds, seen, out)
		}
	case nodeGenericType:
		base := tn.ChildByFieldName(nodeType, lang)
		if fnLikeTrait(baseTypeIdent(base, lang, fc.pf.src)) {
			return
		}
		baseName, isStd := idx.isProvenStdGeneric(fc, modPath, base)
		if !isStd || (!transparentWrappers[baseName] && baseName != typeResultName) {
			baseRef, _ := idx.resolveNamedTypeNode(fc, modPath, base, selfSym, bounds)
			*out = append(*out, baseRef)
		}
		if args := tn.ChildByFieldName(nodeTypeArgs, lang); args != nil {
			for i := 0; i < args.NamedChildCount(); i++ {
				arg := args.NamedChild(i)
				if arg.Type(lang) == nodeLifetime || arg.Type(lang) == nodeTypeBinding {
					continue
				}
				idx.walkHolds(fc, modPath, arg, selfSym, bounds, seen, out)
			}
		}
	default:
		ref, sym := idx.resolveNamedTypeNode(fc, modPath, tn, selfSym, bounds)
		*out = append(*out, ref)
		if aliasNode, targetFC, aliasMod := idx.typeAliasTarget(sym, seen); aliasNode != nil {
			idx.walkHolds(targetFC, aliasMod, aliasNode, nil, nil, seen, out)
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

func (idx *resIndex) resolveTypeNode(fc *fileResolveCtx, modPath string, tn *gotreesitter.Node, selfSym *resolvedSymbol, bounds map[string][]boundTarget) (conformance.Reference, *resolvedSymbol) {
	return idx.resolveTypeNodeInScope(fc, modPath, tn, selfSym, bounds, nil)
}

func (idx *resIndex) resolveTypeNodeInScope(fc *fileResolveCtx, modPath string, tn *gotreesitter.Node, selfSym *resolvedSymbol, bounds map[string][]boundTarget, useScope *varScope) (conformance.Reference, *resolvedSymbol) {
	return idx.resolveOwnType(fc, modPath, tn, selfSym, bounds, useScope, false, map[typeKey]bool{}, map[callSpan]bool{})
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
		segs, _, _ := ex.flattenScopedNode(tn)
		return idx.lookupSegsAtDepth(fc, modPath, segs, selfSym, bounds, useScope, nsType, depth)
	case nodeTypeIdentifier, nodeIdentifier, kwCrate, kwSelf, kwSuper:
		name := tn.Text(fc.pf.src)
		return idx.lookupSegsAtDepth(fc, modPath, []string{name}, selfSym, bounds, useScope, nsType, depth)
	case nodeGenericType:
		return idx.resolveNamedTypeNodeAtDepth(fc, modPath, tn.ChildByFieldName(nodeType, lang), selfSym, bounds, useScope, depth)
	case nodeFuncType:
		return localRef(normalizeTypeText(tn.Text(fc.pf.src))), nil
	}
	return undeterminedRef(fmt.Sprintf("unsupported type form %q", normalizeTypeText(tn.Text(fc.pf.src)))), nil
}

func (idx *resIndex) lookupSegsInScope(fc *fileResolveCtx, modPath string, segs []string, selfSym *resolvedSymbol, bounds map[string][]boundTarget, useScope *varScope) (conformance.Reference, *resolvedSymbol) {
	return idx.lookupSegsAtDepth(fc, modPath, segs, selfSym, bounds, useScope, nsType, 0)
}

func (idx *resIndex) lookupValueSegsInScope(fc *fileResolveCtx, modPath string, segs []string, selfSym *resolvedSymbol, bounds map[string][]boundTarget, useScope *varScope) (conformance.Reference, *resolvedSymbol) {
	return idx.lookupSegsAtDepth(fc, modPath, segs, selfSym, bounds, useScope, nsValue, 0)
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

	c := idx.res.fileCrate[fc.file]
	if c == nil {
		c = idx.res.defaultCrate
	}
	fileMod := ""
	if c != nil {
		fileMod = c.fileModule[fc.file]
	}
	effectiveMod := joinModPath(fileMod, modPath)

	return idx.resolveQualifiedFromScope(fc, c, modPath, effectiveMod, segs, depth, useScope, bounds, ns)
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

func lookupLocalTypeAliasNode(tn *gotreesitter.Node, lang *gotreesitter.Language, src []byte, useScope *varScope) (localTypeDecl, bool) {
	if tn == nil || lang == nil || useScope == nil {
		return localTypeDecl{}, false
	}
	kind := tn.Type(lang)
	if kind != nodeTypeIdentifier && kind != nodeIdentifier {
		return localTypeDecl{}, false
	}
	decl, _, bk := useScope.lookupTypeBinding(tn.Text(src))
	if bk == blockBindLocalType && decl.kind == localTypeAlias && decl.typeNode != nil {
		return decl, true
	}
	return localTypeDecl{}, false
}

func (idx *resIndex) expandLocalTypeAliasOwn(decl localTypeDecl, unwrapResult bool, seen map[typeKey]bool, seenLocal map[callSpan]bool) (conformance.Reference, *resolvedSymbol) {
	if seenLocal[decl.span] {
		return undeterminedRef("cyclic block-local type alias " + decl.name), nil
	}
	seenLocal[decl.span] = true
	defer delete(seenLocal, decl.span)
	aliasFC := idx.files[decl.file]
	if aliasFC == nil || decl.typeNode == nil {
		return undeterminedRef("missing block-local type alias target"), nil
	}
	return idx.resolveOwnType(aliasFC, decl.modPath, decl.typeNode, nil, nil, decl.scope, unwrapResult, seen, seenLocal)
}

func (idx *resIndex) resolveLocalAliasNamed(decl localTypeDecl, depth int) (conformance.Reference, *resolvedSymbol) {
	if depth > 12 {
		return undeterminedRef("cyclic block-local type alias " + decl.name), nil
	}
	aliasFC := idx.files[decl.file]
	if aliasFC == nil || aliasFC.pf.lang == nil || decl.typeNode == nil {
		return undeterminedRef("missing block-local type alias target"), nil
	}
	lang := aliasFC.pf.lang
	tn := unwrapParenTypeNode(decl.typeNode, lang)
	if tn == nil {
		return undeterminedRef("missing block-local type alias target"), nil
	}
	switch tn.Type(lang) {
	case nodePrimType:
		return externalRef("", "", tn.Text(aliasFC.pf.src)), nil
	case nodeFuncType:
		return localRef(normalizeTypeText(tn.Text(aliasFC.pf.src))), nil
	case nodeDynType:
		tr := tn.ChildByFieldName(nodeTrait, lang)
		if tr == nil && tn.NamedChildCount() > 0 {
			tr = tn.NamedChild(0)
		}
		if tr == nil {
			return undeterminedRef("missing trait object target"), nil
		}
		ref, sym := idx.resolveNamedTypeNodeAtDepth(aliasFC, decl.modPath, tr, nil, nil, decl.scope, depth+1)
		return idx.followModuleAliasChain(ref, sym)
	case nodeGenericType:
		base := tn.ChildByFieldName(nodeType, lang)
		ref, sym := idx.resolveNamedTypeNodeAtDepth(aliasFC, decl.modPath, base, nil, nil, decl.scope, depth+1)
		return idx.followModuleAliasChain(ref, sym)
	case nodeTypeIdentifier, nodeIdentifier:
		ref, sym := idx.lookupSegsAtDepth(aliasFC, decl.modPath, []string{tn.Text(aliasFC.pf.src)}, nil, nil, decl.scope, nsType, depth+1)
		return idx.followModuleAliasChain(ref, sym)
	case nodeScopedTypeIdentifier, nodeScopedIdentifier:
		ex := &extractor{lang: lang, src: aliasFC.pf.src}
		segs, _, _ := ex.flattenScopedNode(tn)
		ref, sym := idx.lookupSegsAtDepth(aliasFC, decl.modPath, segs, nil, nil, decl.scope, nsType, depth+1)
		return idx.followModuleAliasChain(ref, sym)
	default:
		return undeterminedRef(fmt.Sprintf("unsupported type form %q", normalizeTypeText(tn.Text(aliasFC.pf.src)))), nil
	}
}

func (idx *resIndex) followModuleAliasChain(ref conformance.Reference, sym *resolvedSymbol) (conformance.Reference, *resolvedSymbol) {
	if sym == nil || sym.kind != declKindType {
		return ref, sym
	}
	seen := map[typeKey]bool{}
	aliasNode, targetFC, aliasMod := idx.typeAliasTarget(sym, seen)
	if aliasNode == nil {
		return ref, sym
	}
	rhsRef, rhsSym := idx.resolveOwnType(targetFC, aliasMod, aliasNode, nil, nil, nil, false, seen, map[callSpan]bool{})
	if rhsRef.Resolution == conformance.ResolutionDeclared {
		return rhsRef, rhsSym
	}
	return ref, sym
}

func (idx *resIndex) isBlockLocalRootPath(scope *varScope, u rawImport) bool {
	if scope == nil || len(u.segments) == 0 || u.leadingColonColon {
		return false
	}
	root := u.segments[0]
	if root == kwCrate || root == kwSelf || root == kwSuper {
		return false
	}
	_, _, bk := scope.lookupTypeBinding(root)
	return bk == blockBindLocalType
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

func (idx *resIndex) resolveFromBlockScope(
	fc *fileResolveCtx,
	c *crateInfo,
	effectiveMod string,
	segs []string,
	depth int,
	useScope *varScope,
) (conformance.Reference, *resolvedSymbol, bool) {
	decl, u, bk, foundScope := useScope.lookupTypeBindingWithScope(segs[0])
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
		if idx.isBlockLocalRootPath(foundScope, u) {
			return undeterminedRef(strings.Join(u.segments, "::") + " refers to a block-local declaration"), nil, true
		}
		expanded := append(append([]string(nil), u.segments...), segs[1:]...)
		if len(expanded) != len(segs) || expanded[0] != segs[0] {
			ref, sym := idx.resolveImportPath(fc, c, effectiveMod, expanded, depth+1)
			return ref, sym, true
		}
		return conformance.Reference{}, nil, false
	case blockBindLocalType:
		if len(segs) == 1 && decl.kind == localTypeAlias && decl.typeNode != nil {
			ref, sym := idx.resolveLocalAliasNamed(decl, depth+1)
			return ref, sym, true
		}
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

func (idx *resIndex) provenStdGenericName(fc *fileResolveCtx, vt valType) string {
	resFC, resMod, resScope, tn := idx.unwrapRefAndAlias(fc, vt)
	if resFC == nil || tn == nil || tn.Type(resFC.pf.lang) != nodeGenericType {
		return ""
	}
	name, ok := idx.isProvenStdGenericInScope(resFC, resMod, tn.ChildByFieldName(nodeType, resFC.pf.lang), resScope)
	if !ok {
		return ""
	}
	return name
}

func (idx *resIndex) resolveQualifiedFromScope(
	fc *fileResolveCtx,
	c *crateInfo,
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
		targetTree, crateSegs, ok := idx.res.resolveRelativeToTarget(c.targetForFile(fc.file), effectiveMod, rawImport{segments: segs})
		if !ok {
			return undeterminedRef(strings.Join(segs, "::") + " cannot leave crate root"), nil
		}
		return idx.resolveInTarget(targetTree, crateSegs, depth+1)
	}

	// 2. Block-local item and `use` bindings before enclosing generics, module items, and module-wide uses.
	if ns == nsType || len(segs) > 1 {
		if ref, sym, handled := idx.resolveFromBlockScope(fc, c, effectiveMod, segs, depth, useScope); handled {
			return ref, sym
		}
	} else if u, foundScope, ok := useScope.lookupUseWithScope(first); ok {
		if idx.isBlockLocalRootPath(foundScope, u) {
			return undeterminedRef(strings.Join(u.segments, "::") + " refers to a block-local declaration"), nil
		}
		expanded := append(append([]string(nil), u.segments...), segs[1:]...)
		if len(expanded) != len(segs) || expanded[0] != first {
			return idx.resolveImportPath(fc, c, effectiveMod, expanded, depth+1)
		}
	}

	// 3. Function/impl generic type parameters and Rust primitives (single-segment type lookups).
	if len(segs) == 1 && ns == nsType {
		if bTargets, ok := bounds[first]; ok {
			return resolveBoundTargets(first, bTargets)
		}
		if rustPrimitives[first] {
			return externalRef("", "", first), nil
		}
	}

	// 4. Local module item or child inline submodule item.
	if ref, sym, ok := idx.lookupLocalOrChildMod(fc, inlineMod, segs); ok {
		return ref, sym
	}

	// 5. Explicit `use` binding in this module scope (`use crate::...` / `use std::...`).
	if u, ok := fc.usesByScope[inlineMod][first]; ok {
		expanded := append(append([]string(nil), u.segments...), segs[1:]...)
		// Avoid self-loop if `use foo;` has identical single segment.
		if len(expanded) != len(segs) || expanded[0] != first {
			return idx.resolveImportPath(fc, c, effectiveMod, expanded, depth+1)
		}
	}

	// 6. Direct module/external/stdlib root reference.
	if isStdlibRoot(first) {
		return externalRef(normalizeStdlibPath(first, segs[1:]), "", segs[len(segs)-1]), nil
	}
	if len(segs) == 1 && (rustPreludeTypes[first] || rustPreludeFuncs[first]) {
		return externalRef(stdPkgName, "", first), nil
	}
	if ref, sym, ok := idx.resolveQualifiedFromCrate(fc, c, inlineMod, effectiveMod, segs, depth, useScope); ok {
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
		return conformance.Reference{}, nil, false
	}
	nestedMod := joinModPath(inlineMod, strings.Join(segs[:len(segs)-1], "::"))
	if sym, ok := fc.itemsByScope[nestedMod][segs[len(segs)-1]]; ok {
		return declaredRef(sym.file, "", sym.name), &sym, true
	}
	return conformance.Reference{}, nil, false
}

func (idx *resIndex) resolveQualifiedFromCrate(fc *fileResolveCtx, c *crateInfo, inlineMod, effectiveMod string, segs []string, depth int, useScope *varScope) (conformance.Reference, *resolvedSymbol, bool) {
	if c == nil {
		return conformance.Reference{}, nil, false
	}
	first := segs[0]
	if c.libIdent != "" && first == c.libIdent {
		if lib := c.libraryTarget(); lib != nil {
			ref, sym := idx.resolveInTarget(lib, segs[1:], depth+1)
			return ref, sym, true
		}
	}
	if dep, ok := idx.res.lookupDep(fc.file, first); ok {
		if dep.internalCrate != nil {
			ref, sym := idx.resolveInTarget(dep.internalCrate.libraryTarget(), segs[1:], depth+1)
			return ref, sym, true
		}
		return externalRef(dep.externalName, "", segs[len(segs)-1]), nil, true
	}
	if ref, sym, ok := idx.resolveFromWildcards(fc, c, inlineMod, effectiveMod, segs, depth, useScope); ok {
		return ref, sym, true
	}
	origin := c.targetForFile(fc.file)
	if origin == nil {
		return conformance.Reference{}, nil, false
	}
	// Sibling submodule or inline module re-export path (Rust 2018+).
	if effectiveMod != "" {
		relSub := joinSplitSegments(effectiveMod, segs)
		if hasModulePrefix(origin, relSub, len(splitModPath(effectiveMod))+1) {
			ref, sym := idx.resolveInTarget(origin, relSub, depth+1)
			return ref, sym, true
		}
	}
	if hasModulePrefix(origin, segs, 1) {
		ref, sym := idx.resolveInTarget(origin, segs, depth+1)
		return ref, sym, true
	}
	return conformance.Reference{}, nil, false
}

func (idx *resIndex) resolveFromWildcards(fc *fileResolveCtx, c *crateInfo, inlineMod, effectiveMod string, segs []string, depth int, useScope *varScope) (conformance.Reference, *resolvedSymbol, bool) {
	for cur := useScope; cur != nil; cur = cur.parent {
		if len(cur.wildcards) == 0 {
			continue
		}
		filtered := filterNonBlockLocalImports(idx, cur, cur.wildcards)
		if len(filtered) == 0 {
			continue
		}
		if ref, sym, ok := idx.matchWildcardList(fc, c, effectiveMod, filtered, segs, depth); ok {
			return ref, sym, true
		}
	}
	return idx.matchWildcardList(fc, c, effectiveMod, fc.wildcardsByScope[inlineMod], segs, depth)
}

func (idx *resIndex) matchWildcardList(fc *fileResolveCtx, c *crateInfo, effectiveMod string, wildcards []rawImport, segs []string, depth int) (conformance.Reference, *resolvedSymbol, bool) {
	var matches []*resolvedSymbol
	var extRef *conformance.Reference
	for _, wc := range wildcards {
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
	origin := c.targetForFile(fc.file)
	first := segs[0]
	if first == kwCrate || first == kwSelf || first == kwSuper {
		targetTree, crateSegs, ok := idx.res.resolveRelativeToTarget(origin, effectiveMod, rawImport{segments: segs})
		if !ok {
			return undeterminedRef(strings.Join(segs, "::") + " cannot leave crate root"), nil
		}
		return idx.resolveInTarget(targetTree, crateSegs, depth+1)
	}
	if isStdlibRoot(first) {
		return externalRef(normalizeStdlibPath(first, segs[1:]), "", segs[len(segs)-1]), nil
	}
	if c == nil {
		return idx.resolveInTarget(nil, segs, depth+1)
	}
	if c.libIdent != "" && first == c.libIdent {
		if lib := c.libraryTarget(); lib != nil {
			return idx.resolveInTarget(lib, segs[1:], depth+1)
		}
	}
	if dep, ok := idx.res.lookupDep(fc.file, first); ok {
		if dep.internalCrate != nil {
			return idx.resolveInTarget(dep.internalCrate.libraryTarget(), segs[1:], depth+1)
		}
		return externalRef(dep.externalName, "", segs[len(segs)-1]), nil
	}
	if origin != nil && len(origin.modules) > 0 {
		if effectiveMod != "" {
			relSub := joinSplitSegments(effectiveMod, segs)
			if hasModulePrefix(origin, relSub, len(splitModPath(effectiveMod))+1) {
				return idx.resolveInTarget(origin, relSub, depth+1)
			}
		}
		if ref, sym := idx.resolveInTarget(origin, segs, depth+1); ref.Resolution != conformance.ResolutionUndetermined {
			return ref, sym
		}
	}
	return idx.resolveInTarget(origin, segs, depth+1)
}

// resolveInTarget walks target-root-relative path segments inside `t`,
// following pub use re-exports to locate the declaring symbol/file.
func (idx *resIndex) resolveInTarget(t *targetTree, segs []string, depth int) (conformance.Reference, *resolvedSymbol) {
	if t == nil || depth > 16 || len(segs) == 0 {
		return undeterminedRef("path could not be followed in crate"), nil
	}
	for prefixLen := len(segs); prefixLen >= 0; prefixLen-- {
		modName := strings.Join(segs[:prefixLen], "::")
		file, hasMod := t.modules[modName]
		if !hasMod && prefixLen == 0 && t.rootFile != "" {
			file = t.rootFile
			hasMod = true
		}
		if !hasMod || prefixLen >= len(segs) {
			continue
		}
		if sym, ok := idx.lookupInlineSymbol(file, segs[prefixLen:]); ok {
			return declaredRef(sym.file, "", sym.name), &sym
		}
		for rePrefix := len(segs) - 1; rePrefix >= prefixLen; rePrefix-- {
			reMod := strings.Join(segs[:rePrefix], "::")
			if ref, sym, handled := idx.followReexport(t, reMod, segs[rePrefix:], depth); handled {
				return ref, sym
			}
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

func (idx *resIndex) followReexport(t *targetTree, modName string, tailSegs []string, depth int) (conformance.Reference, *resolvedSymbol, bool) {
	nextIdent := tailSegs[0]
	if target, ok := t.reexports[modName][nextIdent]; ok {
		tail := append(append([]string(nil), target.segments...), tailSegs[1:]...)
		if len(tail) > 0 {
			ref, sym := idx.resolveInTarget(target.target, tail, depth+1)
			return ref, sym, true
		}
	}
	for _, wc := range t.wildcards[modName] {
		tail := append(append([]string(nil), wc.segments...), tailSegs...)
		ref, sym := idx.resolveInTarget(wc.target, tail, depth+1)
		if sym != nil || ref.Resolution == conformance.ResolutionExternal {
			return ref, sym, true
		}
	}
	return conformance.Reference{}, nil, false
}

// ---- Call Resolution inside Function Bodies ---------------------------

type varScope struct {
	parent      *varScope
	vars        map[string]valType
	localConsts map[string]bool
	localFns    map[string]*gotreesitter.Node
	typeDecls   map[string]localTypeDecl
	typeParams  map[string][]boundTarget
	uses        map[string]rawImport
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

func (s *varScope) setLocalFn(name string, fnNode *gotreesitter.Node) {
	if name == "" || name == "_" || fnNode == nil {
		return
	}
	if s.localFns == nil {
		s.localFns = map[string]*gotreesitter.Node{}
	}
	s.localFns[name] = fnNode
}

func (s *varScope) setTypeDecl(name string, decl localTypeDecl) {
	if name == "" || name == "_" {
		return
	}
	if s.typeDecls == nil {
		s.typeDecls = map[string]localTypeDecl{}
	}
	s.typeDecls[name] = decl
}

func (s *varScope) getSelf() (valType, bool) {
	for cur := s; cur != nil; cur = cur.parent {
		if vt, ok := cur.vars[kwSelf]; ok {
			return vt, true
		}
	}
	return valType{}, false
}

func (s *varScope) lookupLocalValue(name string) (valType, *gotreesitter.Node, *varScope, localValKind) {
	for cur := s; cur != nil; cur = cur.parent {
		if vt, ok := cur.vars[name]; ok {
			return vt, nil, nil, localValVar
		}
		if fnNode, ok := cur.localFns[name]; ok {
			return valType{}, fnNode, cur, localValFn
		}
		if _, ok := cur.uses[name]; ok {
			return valType{}, nil, cur, localValUse
		}
	}
	return valType{}, nil, nil, localValNone
}

func (s *varScope) lookupTypeBindingWithScope(name string) (localTypeDecl, rawImport, blockBindKind, *varScope) {
	for cur := s; cur != nil; cur = cur.parent {
		if decl, ok := cur.typeDecls[name]; ok {
			return decl, rawImport{}, blockBindLocalType, cur
		}
		if _, ok := cur.typeParams[name]; ok {
			return localTypeDecl{}, rawImport{}, blockBindTypeParam, cur
		}
		if u, ok := cur.uses[name]; ok {
			return localTypeDecl{}, u, blockBindUse, cur
		}
	}
	return localTypeDecl{}, rawImport{}, blockBindNone, nil
}

func (s *varScope) lookupTypeBinding(name string) (localTypeDecl, rawImport, blockBindKind) {
	decl, u, bk, _ := s.lookupTypeBindingWithScope(name)
	return decl, u, bk
}

func (s *varScope) lookupUseWithScope(name string) (rawImport, *varScope, bool) {
	for cur := s; cur != nil; cur = cur.parent {
		if u, ok := cur.uses[name]; ok {
			return u, cur, true
		}
	}
	return rawImport{}, nil, false
}

type callSpan struct {
	start uint32
	end   uint32
}

func nodeSpan(n *gotreesitter.Node) callSpan {
	return callSpan{start: n.StartByte(), end: n.EndByte()}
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
			enclosing = idx.buildEnclosingBlockScope(fc, meta0.modPath, fnNode)
			lang := fc.pf.lang
			bounds = collectBoundsInScope(fc, meta0.modPath, fnNode.ChildByFieldName(nodeTypeParameters, lang), findChildOfType(fnNode, nodeWhereClause, lang), enclosing, idx)
		}
		scope := idx.buildFunctionScope(fc, meta0, enclosing, selfSym, bounds)
		body := fnNode.ChildByFieldName(nodeBody, fc.pf.lang)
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

func (idx *resIndex) buildEnclosingBlockScope(fc *fileResolveCtx, modPath string, fnNode *gotreesitter.Node) *varScope {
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
		idx.seedBlockItems(fc, modPath, items, scope)
	}
	return scope
}

func (idx *resIndex) buildFunctionScope(fc *fileResolveCtx, meta callNodeMeta, enclosing *varScope, selfSym *resolvedSymbol, bounds map[string][]boundTarget) *varScope {
	scope := newVarScope(enclosing)
	if len(bounds) > 0 {
		scope.typeParams = bounds
	}
	var selfNode *gotreesitter.Node
	var selfFile, selfMod string
	if meta.implBlockIdx >= 0 && meta.implBlockIdx < len(fc.df.impls) {
		imp := fc.df.impls[meta.implBlockIdx]
		if imp.selfNode != nil {
			selfNode = imp.selfNode
			selfFile = fc.file
			selfMod = imp.modPath
		}
	}
	if selfSym != nil {
		sCopy := *selfSym
		selfVT := valType{
			ref: declaredRef(sCopy.file, "", sCopy.name), sym: &sCopy,
			nodeFile: sCopy.file, nodeMod: sCopy.modPath, nodeSelf: &sCopy,
			nodeSelfNode: selfNode, nodeSelfFile: selfFile, nodeSelfMod: selfMod,
			recvForm: selfExprRecvForm(meta.fnNode, selfNode, fc.pf.lang, fc.pf.src),
		}
		if selfNode != nil {
			selfVT.typeNode = selfNode
			selfVT.nodeFile = selfFile
			selfVT.nodeMod = selfMod
		}
		scope.set(kwSelf, selfVT)
	}
	paramsNode := meta.fnNode.ChildByFieldName("parameters", fc.pf.lang)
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
			nodeSelf: selfSym, nodeSelfNode: selfNode, nodeSelfFile: selfFile, nodeSelfMod: selfMod,
			nodeScope: scope,
		}, scope)
	}
	return scope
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
	case "shorthand_field_identifier":
		scope.set(pat.Text(bctx.fc.pf.src), vt)
	case nodeMutPattern, "ref_pattern", "reference_pattern":
		idx.bindNamedPatternChildren(bctx, pat, nil, vt, scope)
	case nodeTupleStructPattern:
		innerVT := unwrapTupleStructPayload(idx, bctx.fc, pat, vt)
		idx.bindNamedPatternChildren(bctx, pat, pat.ChildByFieldName(nodeType, lang), innerVT, scope)
	case "captured_pattern":
		if nm := pat.ChildByFieldName(nodeName, lang); nm != nil {
			idx.bindPatternType(bctx, nm, vt, scope)
		}
		if sub := pat.ChildByFieldName(nodePattern, lang); sub != nil {
			idx.bindPatternType(bctx, sub, vt, scope)
		}
	case "tuple_pattern", "slice_pattern", "or_pattern":
		innerVT := destructuredUnknown(vt, "destructured pattern binding type unknown")
		idx.bindNamedPatternChildren(bctx, pat, nil, innerVT, scope)
	case nodeStructPattern:
		innerVT := destructuredUnknown(vt, "destructured struct pattern binding type unknown")
		idx.bindNamedPatternChildren(bctx, pat, pat.ChildByFieldName(nodeType, lang), innerVT, scope)
	case "field_pattern":
		if sub := pat.ChildByFieldName(nodePattern, lang); sub != nil {
			idx.bindPatternType(bctx, sub, vt, scope)
			return
		}
		if alias := pat.ChildByFieldName("alias", lang); alias != nil {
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
		if _, isFn := cur.localFns[name]; isFn {
			return false
		}
		if _, isUse := cur.uses[name]; isUse {
			break
		}
	}
	ref, sym := idx.lookupValueSegsInScope(bctx.fc, bctx.modPath, []string{name}, bctx.selfSym, bctx.bounds, bctx.scope)
	if ref.Resolution == conformance.ResolutionDeclared && sym != nil {
		return sym.kind == declKindConst || sym.kind == declKindVar || idx.isValueNamespaceStruct(sym)
	}
	return false
}

func (idx *resIndex) isValueNamespaceStruct(sym *resolvedSymbol) bool {
	if sym == nil || sym.kind != declKindStruct {
		return false
	}
	fc := idx.files[sym.file]
	if fc == nil || sym.itemIdx < 0 || sym.itemIdx >= len(fc.df.items) || fc.pf.lang == nil {
		return false
	}
	n := fc.df.items[sym.itemIdx].node
	if n == nil {
		return false
	}
	body := n.ChildByFieldName(nodeBody, fc.pf.lang)
	return body == nil || body.Type(fc.pf.lang) != nodeFieldDeclList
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
				idx.bindPatternType(bctx, pat, valType{ref: ref, sym: sym, typeNode: tn, nodeFile: fc.file, nodeMod: modPath, nodeSelf: selfSym, nodeScope: child}, child)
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
	resFC, resMod, resScope, inner := idx.unwrapRefAndAlias(fc, vt)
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
	ref, sym := idx.resolveTypeNodeInScope(resFC, resMod, arg, vt.nodeSelf, nil, resScope)
	return valType{
		ref: ref, sym: sym, typeNode: arg, nodeFile: resFC.file, nodeMod: resMod,
		nodeSelf: vt.nodeSelf, nodeSelfNode: vt.nodeSelfNode, nodeSelfFile: vt.nodeSelfFile, nodeSelfMod: vt.nodeSelfMod,
		nodeScope: resScope,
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
		idx.seedBlockItems(fc, modPath, items, child)
		var last valType
		for _, it := range items {
			if it.cfgTest || it.node == nil {
				continue
			}
			last = idx.walkBodyResolve(fc, modPath, it.node, child, selfSym, bounds, resolved)
		}
		return last
	case nodeLetDecl:
		var valVT valType
		if val := n.ChildByFieldName("value", lang); val != nil {
			valVT = idx.walkBodyResolve(fc, modPath, val, scope, selfSym, bounds, resolved)
		}
		if tn := n.ChildByFieldName(nodeType, lang); tn != nil {
			ref, sym := idx.resolveTypeNodeInScope(fc, modPath, tn, selfSym, bounds, scope)
			valVT = valType{ref: ref, sym: sym, typeNode: tn, nodeFile: fc.file, nodeMod: modPath, nodeSelf: selfSym, nodeScope: scope}
			if selfVT, hasSelf := scope.getSelf(); hasSelf {
				valVT.nodeSelfNode, valVT.nodeSelfFile, valVT.nodeSelfMod = selfVT.nodeSelfNode, selfVT.nodeSelfFile, selfVT.nodeSelfMod
			}
		}
		if alt := n.ChildByFieldName("alternative", lang); alt != nil {
			idx.walkBodyResolve(fc, modPath, alt, scope, selfSym, bounds, resolved)
		}
		if valVT.ref.IsZero() {
			valVT = valType{ref: undeterminedRef("let binding type could not be determined")}
		}
		bctx := patternBindCtx{fc: fc, modPath: modPath, selfSym: selfSym, bounds: bounds, scope: scope}
		idx.bindPatternType(bctx, n.ChildByFieldName(nodePattern, lang), valVT, scope)
		return valType{}
	case nodeClosureExpr:
		child := newVarScope(scope)
		idx.bindClosureParams(fc, modPath, n.ChildByFieldName("parameters", lang), child, selfSym, bounds)
		return idx.walkBodyResolve(fc, modPath, n.ChildByFieldName(nodeBody, lang), child, selfSym, bounds, resolved)
	case "if_expression", "while_expression":
		return idx.resolveConditionalExpr(fc, modPath, n, scope, selfSym, bounds, resolved)
	case "for_expression":
		child := newVarScope(scope)
		var iterVT valType
		if val := n.ChildByFieldName("value", lang); val != nil {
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
	case "index_expression":
		var recvVT valType
		if n.NamedChildCount() > 0 {
			recvVT = idx.walkBodyResolve(fc, modPath, n.NamedChild(0), scope, selfSym, bounds, resolved)
		}
		for i := 1; i < n.NamedChildCount(); i++ {
			idx.walkBodyResolve(fc, modPath, n.NamedChild(i), scope, selfSym, bounds, resolved)
		}
		if elemVT, ok := idx.elementValType(fc, recvVT, selfSym, bounds); ok {
			return elemVT
		}
		return valType{ref: undeterminedRef("indexed element type unknown")}
	case "let_condition":
		val := n.ChildByFieldName("value", lang)
		valVT := idx.walkBodyResolve(fc, modPath, val, scope, selfSym, bounds, resolved)
		bctx := patternBindCtx{fc: fc, modPath: modPath, selfSym: selfSym, bounds: bounds, scope: scope}
		idx.bindPatternType(bctx, n.ChildByFieldName(nodePattern, lang), valVT, scope)
		return valVT
	case "match_expression":
		return idx.resolveMatchExpr(fc, modPath, n, scope, selfSym, bounds, resolved)
	case nodeMatchArm:
		return idx.resolveMatchArm(fc, modPath, n, valType{ref: undeterminedRef("match pattern binding type unknown")}, scope, selfSym, bounds, resolved)
	case "try_expression":
		if n.NamedChildCount() > 0 {
			inner := idx.walkBodyResolve(fc, modPath, n.NamedChild(0), scope, selfSym, bounds, resolved)
			return unwrapResultOrOption(idx, fc, inner)
		}
	case "reference_expression":
		return idx.refExprValType(fc, modPath, n, scope, selfSym, bounds, resolved)
	case "unary_expression":
		return idx.unaryExprValType(fc, modPath, n, scope, selfSym, bounds, resolved)
	case "parenthesized_expression":
		if n.NamedChildCount() == 1 {
			return idx.walkBodyResolve(fc, modPath, n.NamedChild(0), scope, selfSym, bounds, resolved)
		}
	case nodeIdentifier, kwSelf:
		name := n.Text(fc.pf.src)
		switch vt, _, _, kind := scope.lookupLocalValue(name); kind {
		case localValVar:
			return vt
		case localValFn:
			return valType{ref: localDeclUndetermined(name)}
		case localValUse, localValNone:
			ref, sym := idx.lookupValueSegsInScope(fc, modPath, []string{name}, selfSym, bounds, scope)
			return idx.valueExprValType(fc, modPath, ref, sym)
		}
	case nodeFieldExpression:
		recvVT := idx.walkBodyResolve(fc, modPath, n.ChildByFieldName("value", lang), scope, selfSym, bounds, resolved)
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
				idx.walkBodyResolve(fc, modPath, c, scope, selfSym, bounds, resolved)
			}
		}
		if nm != nil {
			ref, sym := idx.resolveNamedTypeNodeInScope(fc, modPath, nm, selfSym, bounds, scope)
			return valType{ref: ref, sym: sym, typeNode: nm, nodeFile: fc.file, nodeMod: modPath, nodeSelf: selfSym, nodeScope: scope, recvForm: exprRecvOwned}
		}
		return valType{}
	case nodeCallExpression:
		return idx.resolveCallExpr(fc, modPath, n, scope, selfSym, bounds, resolved)
	}
	for i := 0; i < n.NamedChildCount(); i++ {
		idx.walkBodyResolve(fc, modPath, n.NamedChild(i), scope, selfSym, bounds, resolved)
	}
	return valType{ref: undeterminedRef("expression type not statically tracked")}
}

func selfExprRecvForm(fnNode, selfNode *gotreesitter.Node, lang *gotreesitter.Language, src []byte) exprRecvForm {
	switch methodSelfKind(fnNode, selfNode, lang, src) {
	case selfRecvByValue:
		return exprRecvOwned
	case selfRecvByRef:
		return exprRecvRef
	case selfRecvByMutRef:
		return exprRecvMutRef
	case selfRecvNone, selfRecvArbitrary:
		return exprRecvUnknown
	default:
		return exprRecvUnknown
	}
}

func (idx *resIndex) refExprValType(fc *fileResolveCtx, modPath string, n *gotreesitter.Node, scope *varScope, selfSym *resolvedSymbol, bounds map[string][]boundTarget, resolved map[callSpan]callResultPair) valType {
	val := n.ChildByFieldName("value", fc.pf.lang)
	if val == nil {
		return valType{ref: undeterminedRef("empty reference expression")}
	}
	innerVT := idx.walkBodyResolve(fc, modPath, val, scope, selfSym, bounds, resolved)
	if idx.receiverExprForm(fc, innerVT) != exprRecvOwned {
		innerVT.recvForm = exprRecvUnknown
		return innerVT
	}
	if findChildOfType(n, nodeMutableSpec, fc.pf.lang) != nil {
		innerVT.recvForm = exprRecvMutRef
	} else {
		innerVT.recvForm = exprRecvRef
	}
	return innerVT
}

func (idx *resIndex) unaryExprValType(fc *fileResolveCtx, modPath string, n *gotreesitter.Node, scope *varScope, selfSym *resolvedSymbol, bounds map[string][]boundTarget, resolved map[callSpan]callResultPair) valType {
	if n.NamedChildCount() == 0 {
		return valType{ref: undeterminedRef("empty unary expression")}
	}
	innerVT := idx.walkBodyResolve(fc, modPath, n.NamedChild(n.NamedChildCount()-1), scope, selfSym, bounds, resolved)
	if n.ChildCount() > 0 && n.Child(0).Text(fc.pf.src) == "*" {
		innerForm := idx.receiverExprForm(fc, innerVT)
		if innerForm == exprRecvRef || innerForm == exprRecvMutRef {
			innerVT.recvForm = exprRecvOwned
			return innerVT
		}
	}
	innerVT.recvForm = exprRecvUnknown
	return innerVT
}

func hasNonLifetimeTypeParam(typeParams *gotreesitter.Node, lang *gotreesitter.Language) bool {
	if typeParams == nil || lang == nil {
		return false
	}
	for i := 0; i < typeParams.NamedChildCount(); i++ {
		c := typeParams.NamedChild(i)
		switch c.Type(lang) {
		case nodeLifetime, nodeLifetimeParam:
			continue
		case nodeConstrainedTypeParam:
			if left := c.ChildByFieldName("left", lang); left != nil && (left.Type(lang) == nodeLifetime || left.Type(lang) == nodeLifetimeParam) {
				continue
			}
			return true
		default:
			return true
		}
	}
	return false
}

func (idx *resIndex) seedBlockItems(fc *fileResolveCtx, modPath string, items []annotatedItem, child *varScope) {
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
					child.uses = map[string]rawImport{}
				}
				child.uses[bind] = u
			}
		case nodeTypeItem:
			nm := n.ChildByFieldName(nodeName, lang)
			if nm == nil {
				continue
			}
			name := nm.Text(fc.pf.src)
			typeParams := n.ChildByFieldName(nodeTypeParameters, lang)
			targetNode := n.ChildByFieldName(nodeType, lang)
			kind := localTypeOpaque
			if targetNode != nil && !hasNonLifetimeTypeParam(typeParams, lang) {
				kind = localTypeAlias
			}
			child.setTypeDecl(name, localTypeDecl{
				kind: kind, name: name, typeNode: targetNode,
				file: fc.file, modPath: modPath, scope: child, span: nodeSpan(n),
			})
		case nodeStructItem:
			nm := n.ChildByFieldName(nodeName, lang)
			if nm == nil {
				continue
			}
			name := nm.Text(fc.pf.src)
			child.setTypeDecl(name, localTypeDecl{kind: localTypeOpaque, name: name, file: fc.file, modPath: modPath, span: nodeSpan(n)})
			body := n.ChildByFieldName(nodeBody, lang)
			if body == nil || body.Type(lang) != nodeFieldDeclList {
				child.set(name, valType{ref: localDeclUndetermined(name)})
				child.setLocalConst(name)
			}
		case nodeEnumItem, nodeTraitItem, nodeUnionItem, nodeModItem:
			if nm := n.ChildByFieldName(nodeName, lang); nm != nil {
				name := nm.Text(fc.pf.src)
				child.setTypeDecl(name, localTypeDecl{kind: localTypeOpaque, name: name, file: fc.file, modPath: modPath, span: nodeSpan(n)})
			}
		case nodeExternCrateDecl:
			bind := ""
			if al := n.ChildByFieldName("alias", lang); al != nil {
				bind = al.Text(fc.pf.src)
			} else if nm := n.ChildByFieldName(nodeName, lang); nm != nil {
				bind = nm.Text(fc.pf.src)
			}
			if bind != "" && bind != "_" {
				child.setTypeDecl(bind, localTypeDecl{kind: localTypeOpaque, name: bind, file: fc.file, modPath: modPath, span: nodeSpan(n)})
			}
		case nodeFunctionItem:
			if nm := n.ChildByFieldName(nodeName, lang); nm != nil {
				child.setLocalFn(nm.Text(fc.pf.src), n)
			}
		}
	}
	idx.seedBlockValues(fc, modPath, items, child)
}

func (idx *resIndex) seedBlockValues(fc *fileResolveCtx, modPath string, items []annotatedItem, child *varScope) {
	lang := fc.pf.lang
	for _, it := range items {
		if it.cfgTest || it.node == nil {
			continue
		}
		n := it.node
		kind := n.Type(lang)
		if kind != nodeConstItem && kind != nodeStaticItem {
			continue
		}
		nm := n.ChildByFieldName(nodeName, lang)
		if nm == nil {
			continue
		}
		name := nm.Text(fc.pf.src)
		if name == "" || name == "_" {
			continue
		}
		tn := n.ChildByFieldName(nodeType, lang)
		if tn != nil {
			ref, sym := idx.resolveTypeNodeInScope(fc, modPath, tn, nil, nil, child)
			child.set(name, valType{ref: ref, sym: sym, typeNode: tn, nodeFile: fc.file, nodeMod: modPath, nodeScope: child})
		} else {
			child.set(name, valType{ref: localDeclUndetermined(name)})
		}
		if kind == nodeConstItem {
			child.setLocalConst(name)
		}
	}
}

func (idx *resIndex) resolveConditionalExpr(fc *fileResolveCtx, modPath string, n *gotreesitter.Node, scope *varScope, selfSym *resolvedSymbol, bounds map[string][]boundTarget, resolved map[callSpan]callResultPair) valType {
	lang := fc.pf.lang
	child := newVarScope(scope)
	var condVT valType
	cond := n.ChildByFieldName("condition", lang)
	if cond != nil {
		// Walk in child so `let_condition` reads outer bindings via parent while installing pattern bindings only in child.
		condVT = idx.walkBodyResolve(fc, modPath, cond, child, selfSym, bounds, resolved)
	}
	val := n.ChildByFieldName("value", lang)
	if val != nil {
		condVT = idx.walkBodyResolve(fc, modPath, val, scope, selfSym, bounds, resolved)
	}
	pat := n.ChildByFieldName(nodePattern, lang)
	if pat != nil {
		bctx := patternBindCtx{fc: fc, modPath: modPath, selfSym: selfSym, bounds: bounds, scope: child}
		idx.bindPatternType(bctx, pat, condVT, child)
	}
	alt := n.ChildByFieldName("alternative", lang)
	for i := 0; i < n.NamedChildCount(); i++ {
		c := n.NamedChild(i)
		if c == cond || c == val || c == pat {
			continue
		}
		branchScope := child
		if c == alt || c.Type(lang) == "else_clause" {
			branchScope = scope
		}
		idx.walkBodyResolve(fc, modPath, c, branchScope, selfSym, bounds, resolved)
	}
	return valType{}
}

func (idx *resIndex) resolveMatchExpr(fc *fileResolveCtx, modPath string, n *gotreesitter.Node, scope *varScope, selfSym *resolvedSymbol, bounds map[string][]boundTarget, resolved map[callSpan]callResultPair) valType {
	lang := fc.pf.lang
	scrutineeVT := valType{ref: undeterminedRef("match scrutinee type unknown")}
	if val := n.ChildByFieldName("value", lang); val != nil {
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
	if pat.Type(lang) != "match_pattern" {
		idx.bindPatternType(bctx, pat, scrutineeVT, child)
		return
	}
	guard := pat.ChildByFieldName("condition", lang)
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

func unwrapResultOrOption(idx *resIndex, fc *fileResolveCtx, vt valType) valType {
	if vt.typeNode == nil {
		return vt
	}
	resFC, resMod, resScope, inner := idx.unwrapRefAndAlias(fc, vt)
	if resFC == nil || inner == nil || inner.Type(resFC.pf.lang) != nodeGenericType {
		return vt
	}
	baseName, isStd := idx.isProvenStdGenericInScope(resFC, resMod, inner.ChildByFieldName(nodeType, resFC.pf.lang), resScope)
	if !isStd || (baseName != typeOptionName && baseName != typeResultName) {
		return vt
	}
	arg := typeArgAt(inner, resFC.pf.lang, 0)
	if arg == nil {
		return vt
	}
	ref, sym := idx.resolveTypeNodeInScope(resFC, resMod, arg, vt.nodeSelf, nil, resScope)
	return valType{
		ref: ref, sym: sym, typeNode: arg, nodeFile: resFC.file, nodeMod: resMod,
		nodeSelf: vt.nodeSelf, nodeSelfNode: vt.nodeSelfNode, nodeSelfFile: vt.nodeSelfFile, nodeSelfMod: vt.nodeSelfMod,
		nodeScope: resScope,
	}
}

func (idx *resIndex) unwrapRefAndAlias(fc *fileResolveCtx, vt valType) (*fileResolveCtx, string, *varScope, *gotreesitter.Node) {
	resFC := idx.files[vt.nodeFile]
	if resFC == nil {
		resFC = fc
	}
	resMod := vt.nodeMod
	resScope := vt.nodeScope
	tn := vt.typeNode
	seen := map[typeKey]bool{}
	seenLocal := map[callSpan]bool{}
	for step := 0; step < 8 && tn != nil; step++ {
		lang := resFC.pf.lang
		if kind := tn.Type(lang); kind == nodeRefType || kind == nodePtrType || kind == nodeParenType {
			next := tn.ChildByFieldName(nodeType, lang)
			if next == nil && tn.NamedChildCount() > 0 {
				next = tn.NamedChild(tn.NamedChildCount() - 1)
			}
			tn = next
			continue
		}
		nextFC, nextMod, nextScope, nextTN, advanced := idx.unwrapAliasStep(resFC, resMod, resScope, tn, seen, seenLocal)
		if !advanced || nextFC == nil {
			break
		}
		resFC, resMod, resScope, tn = nextFC, nextMod, nextScope, nextTN
	}
	return resFC, resMod, resScope, tn
}

func (idx *resIndex) localFnReturnValType(fc *fileResolveCtx, modPath string, fnNode *gotreesitter.Node, fnScope *varScope) valType {
	if fc == nil || fnNode == nil || fc.pf.lang == nil {
		return valType{}
	}
	lang := fc.pf.lang
	retNode := fnNode.ChildByFieldName(nodeReturnType, lang)
	if retNode == nil || normalizeTypeText(retNode.Text(fc.pf.src)) == unitTypeText {
		return valType{ref: undeterminedRef("local function declares no result")}
	}
	fnBounds := collectBoundsInScope(fc, modPath, fnNode.ChildByFieldName(nodeTypeParameters, lang), findChildOfType(fnNode, nodeWhereClause, lang), fnScope, idx)
	retScope := newVarScope(fnScope)
	if len(fnBounds) > 0 {
		retScope.typeParams = fnBounds
	}
	ref, sym := idx.resolveOwnType(fc, modPath, retNode, nil, fnBounds, retScope, true, map[typeKey]bool{}, map[callSpan]bool{})
	return valType{ref: ref, sym: sym, typeNode: retNode, nodeFile: fc.file, nodeMod: modPath, nodeScope: retScope}
}

type localAliasStep uint8

const (
	localAliasNone localAliasStep = iota
	localAliasFollow
	localAliasStop
)

func (idx *resIndex) stepLocalTypeBinding(resFC *fileResolveCtx, resScope *varScope, tn *gotreesitter.Node, seenLocal map[callSpan]bool) (localTypeDecl, localAliasStep) {
	if resFC == nil || resFC.pf.lang == nil || tn == nil || resScope == nil {
		return localTypeDecl{}, localAliasNone
	}
	lang := resFC.pf.lang
	kind := tn.Type(lang)
	if kind == nodeGenericType {
		base := tn.ChildByFieldName(nodeType, lang)
		if decl, ok := lookupLocalTypeAliasNode(base, lang, resFC.pf.src, resScope); ok {
			if seenLocal[decl.span] {
				return localTypeDecl{}, localAliasStop
			}
			seenLocal[decl.span] = true
			return decl, localAliasFollow
		}
		return localTypeDecl{}, localAliasNone
	}
	if kind != nodeTypeIdentifier && kind != nodeIdentifier {
		return localTypeDecl{}, localAliasNone
	}
	decl, _, bk := resScope.lookupTypeBinding(tn.Text(resFC.pf.src))
	switch bk {
	case blockBindLocalType:
		if decl.kind == localTypeAlias && decl.typeNode != nil && !seenLocal[decl.span] {
			seenLocal[decl.span] = true
			return decl, localAliasFollow
		}
		return localTypeDecl{}, localAliasStop
	case blockBindTypeParam:
		return localTypeDecl{}, localAliasStop
	case blockBindNone, blockBindUse:
		return localTypeDecl{}, localAliasNone
	default:
		return localTypeDecl{}, localAliasNone
	}
}

func (idx *resIndex) unwrapAliasStep(resFC *fileResolveCtx, resMod string, resScope *varScope, tn *gotreesitter.Node, seen map[typeKey]bool, seenLocal map[callSpan]bool) (*fileResolveCtx, string, *varScope, *gotreesitter.Node, bool) {
	switch decl, step := idx.stepLocalTypeBinding(resFC, resScope, tn, seenLocal); step {
	case localAliasFollow:
		return idx.files[decl.file], decl.modPath, decl.scope, decl.typeNode, true
	case localAliasStop:
		return resFC, resMod, resScope, tn, false
	case localAliasNone:
		// Fall through to module-level type alias lookup.
	}
	lang := resFC.pf.lang
	switch tn.Type(lang) {
	case nodeTypeIdentifier, nodeScopedTypeIdentifier:
		_, sym := idx.resolveNamedTypeNodeInScope(resFC, resMod, tn, nil, nil, resScope)
		if aliasNode, targetFC, aliasMod := idx.typeAliasTarget(sym, seen); aliasNode != nil {
			return targetFC, aliasMod, nil, aliasNode, true
		}
	}
	return resFC, resMod, resScope, tn, false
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

func (idx *resIndex) loopElementValType(fc *fileResolveCtx, iterVT valType, selfSym *resolvedSymbol, bounds map[string][]boundTarget) valType {
	if elemVT, ok := idx.elementValType(fc, iterVT, selfSym, bounds); ok {
		return elemVT
	}
	return iterVT
}

func (idx *resIndex) elementValType(fc *fileResolveCtx, vt valType, selfSym *resolvedSymbol, bounds map[string][]boundTarget) (valType, bool) {
	resFC, resMod, resScope, tn := idx.unwrapRefAndAlias(fc, vt)
	if resFC == nil || tn == nil {
		return valType{}, false
	}
	ownerSelf := selfSym
	if ownerSelf == nil {
		ownerSelf = vt.nodeSelf
	}
	lang := resFC.pf.lang
	switch tn.Type(lang) {
	case nodeArrayType:
		elemNode := tn.ChildByFieldName("element", lang)
		if elemNode == nil {
			return valType{}, false
		}
		ref, sym := idx.resolveTypeNodeInScope(resFC, resMod, elemNode, ownerSelf, bounds, resScope)
		return valType{ref: ref, sym: sym, typeNode: elemNode, nodeFile: resFC.file, nodeMod: resMod, nodeSelf: ownerSelf, nodeScope: resScope}, true
	case nodeGenericType:
		baseName, isStd := idx.isProvenStdGenericInScope(resFC, resMod, tn.ChildByFieldName(nodeType, lang), resScope)
		if !isStd {
			return valType{}, false
		}
		argIdx, ok := collectionElemArgIndex(baseName)
		if !ok {
			return valType{}, false
		}
		arg := typeArgAt(tn, lang, argIdx)
		if arg == nil {
			return valType{}, false
		}
		ref, sym := idx.resolveTypeNodeInScope(resFC, resMod, arg, ownerSelf, bounds, resScope)
		return valType{ref: ref, sym: sym, typeNode: arg, nodeFile: resFC.file, nodeMod: resMod, nodeSelf: ownerSelf, nodeScope: resScope}, true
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
		return valType{ref: undeterminedRef(fmt.Sprintf("field %s on external type %s is unobserved", fieldName, recv.ref.Name))}
	case conformance.ResolutionLocal, conformance.ResolutionUndetermined:
		return valType{ref: undeterminedRef(fmt.Sprintf("receiver type of field %s is undetermined", fieldName))}
	default:
		return valType{ref: undeterminedRef(fmt.Sprintf("receiver type of field %s is undetermined", fieldName))}
	}
}

func (idx *resIndex) resolveDeclaredFieldAccess(recv valType, fieldName string) valType {
	if recv.sym == nil {
		return valType{ref: undeterminedRef(fmt.Sprintf("field %s on %s has no resolved owner symbol", fieldName, recv.ref.Name))}
	}
	tk := recv.sym.key()
	ft, exists := idx.structFields[tk][fieldName]
	targetFC := idx.files[tk.file]
	if !exists || targetFC == nil || ft.typeNode == nil {
		return valType{ref: undeterminedRef(fmt.Sprintf("field %s on %s could not be resolved", fieldName, recv.ref.Name))}
	}
	var bounds map[string][]boundTarget
	if recv.sym.itemIdx >= 0 && recv.sym.itemIdx < len(targetFC.df.items) {
		it := targetFC.df.items[recv.sym.itemIdx]
		bounds = collectBounds(targetFC, it.modPath, it.typeParams, it.whereNode, idx)
	}
	ref, sym := idx.fieldOwnType(targetFC, ft.modPath, ft.typeNode, recv.sym, bounds)
	return valType{
		ref: ref, sym: sym, typeNode: ft.typeNode, nodeFile: tk.file, nodeMod: ft.modPath,
		nodeSelf: recv.sym, nodeSelfNode: recv.nodeSelfNode, nodeSelfFile: recv.nodeSelfFile, nodeSelfMod: recv.nodeSelfMod,
	}
}

func (idx *resIndex) resolveCallExpr(fc *fileResolveCtx, modPath string, callNode *gotreesitter.Node, scope *varScope, selfSym *resolvedSymbol, bounds map[string][]boundTarget, resolved map[callSpan]callResultPair) valType {
	if args := callNode.ChildByFieldName("arguments", fc.pf.lang); args != nil {
		for i := 0; i < args.NamedChildCount(); i++ {
			idx.walkBodyResolve(fc, modPath, args.NamedChild(i), scope, selfSym, bounds, resolved)
		}
	}
	span := nodeSpan(callNode)
	fnExpr := unwrapCallFunction(callNode.ChildByFieldName("function", fc.pf.lang), fc.pf.lang)
	if fnExpr == nil {
		resolved[span] = callResultPair{target: undeterminedRef("call expression has no function")}
		return valType{ref: undeterminedRef("missing callee")}
	}
	switch fnExpr.Type(fc.pf.lang) {
	case nodeFieldExpression:
		recvNode := fnExpr.ChildByFieldName("value", fc.pf.lang)
		fieldNode := fnExpr.ChildByFieldName("field", fc.pf.lang)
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
		switch _, fnNode, fnScope, kind := scope.lookupLocalValue(fnName); kind {
		case localValVar:
			reason := fmt.Sprintf("%s is a local callable value; its target is not statically declared", fnName)
			resolved[span] = callResultPair{target: undeterminedRef(reason)}
			return valType{ref: undeterminedRef(fmt.Sprintf("return type of local callable %s is unknown", fnName))}
		case localValFn:
			resolved[span] = callResultPair{target: localDeclUndetermined(fnName)}
			return idx.localFnReturnValType(fc, modPath, fnNode, fnScope)
		case localValUse, localValNone:
			// Resolved against block uses or module scope below.
		}
		ref, sym := idx.lookupValueSegsInScope(fc, modPath, []string{fnName}, selfSym, bounds, scope)
		resolved[span] = callResultPair{target: ref}
		return idx.callReturnValType(ref, sym, fnName)
	case nodeScopedIdentifier:
		target, retVT := idx.resolveScopedCall(fc, modPath, fnExpr, selfSym, bounds, scope)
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
	case wrapRwLock, wrapMutex, wrapRefCell, wrapCell, "OnceCell", "OnceLock":
		if stdWrapper == wrapRefCell && (methodName == "borrow" || methodName == "borrow_mut") && !idx.traitMethodNames[methodName] {
			if elem, ok := idx.elementValType(fc, recvVT, nil, nil); ok {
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

func (idx *resIndex) lookupMethodOnType(fc *fileResolveCtx, modPath string, useScope *varScope, tk typeKey, recv valType, methodName string, isMethodCall bool) (methodTarget, string, bool) {
	recvArgs, recvKnown := idx.extractRecvSpecArgs(fc, recv)
	traitImpls := idx.traitImpls[tk][methodName]
	inherents := idx.inherentMethods[tk][methodName]
	if !isMethodCall {
		if len(inherents) > 0 {
			mt, reason, ok, stop := idx.selectInherentMethod(tk, methodName, inherents, recvArgs, recvKnown, len(traitImpls) > 0)
			if ok || stop {
				return mt, reason, ok
			}
		}
		if len(traitImpls) > 0 {
			return idx.selectTraitImplMethod(fc, modPath, useScope, tk, recv, recvArgs, recvKnown, methodName, traitImpls, false)
		}
		return idx.lookupTraitMethod(tk, methodName)
	}
	if len(inherents) == 0 && len(traitImpls) == 0 {
		return idx.lookupTraitMethod(tk, methodName)
	}
	if len(traitImpls) == 0 {
		mt, reason, ok, _ := idx.selectInherentMethod(tk, methodName, inherents, recvArgs, recvKnown, false)
		return mt, reason, ok
	}
	if len(inherents) == 0 {
		return idx.selectTraitImplMethod(fc, modPath, useScope, tk, recv, recvArgs, recvKnown, methodName, traitImpls, true)
	}
	return idx.lookupCompetingMethods(fc, modPath, useScope, tk, recv, recvArgs, recvKnown, methodName, inherents, traitImpls)
}

func (idx *resIndex) partitionInherentCandidates(inherents []methodTarget, recvArgs []specArg, recvKnown bool) (matches, unknowns []methodTarget) {
	for _, mt := range inherents {
		switch matchImplSpec(mt.specArgs, recvArgs, recvKnown) {
		case specMatch:
			matches = append(matches, mt)
		case specUnknown:
			unknowns = append(unknowns, mt)
		case specMismatch:
			// Specialization provably differs from receiver type.
		}
	}
	return matches, unknowns
}

func (idx *resIndex) selectInherentMethod(tk typeKey, methodName string, inherents []methodTarget, recvArgs []specArg, recvKnown, hasTraitFallback bool) (methodTarget, string, bool, bool) {
	matches, unknowns := idx.partitionInherentCandidates(inherents, recvArgs, recvKnown)
	if len(matches) == 1 && len(unknowns) == 0 {
		return matches[0], "", true, true
	}
	if len(matches) > 1 || (len(matches) > 0 && len(unknowns) > 0) {
		return methodTarget{}, fmt.Sprintf("method %s on %s matches multiple inherent impls", methodName, tk.name), false, true
	}
	if len(matches) == 0 && len(unknowns) == 0 {
		if hasTraitFallback {
			return methodTarget{}, "", false, false
		}
		return methodTarget{}, fmt.Sprintf("no inherent impl of %s matches specialization of %s", methodName, tk.name), false, true
	}
	if len(unknowns) == 1 && len(inherents) == 1 && !hasTraitFallback && allParamSpecs(unknowns[0].specArgs) {
		return unknowns[0], "", true, true
	}
	return methodTarget{}, fmt.Sprintf("method %s on specialized type %s cannot be statically resolved", methodName, tk.name), false, true
}

func (idx *resIndex) partitionTraitCandidates(fc *fileResolveCtx, modPath string, useScope *varScope, recvArgs []specArg, recvKnown bool, impls []methodTarget) (inScope, unknownSpec []methodTarget, hasUnknownTrait bool) {
	for _, mt := range impls {
		specState := matchImplSpec(mt.specArgs, recvArgs, recvKnown)
		if specState == specMismatch {
			continue
		}
		switch idx.traitInScopeStatus(fc, modPath, useScope, mt) {
		case traitScopeMatch:
			if specState == specUnknown {
				unknownSpec = append(unknownSpec, mt)
				continue
			}
			inScope = append(inScope, mt)
		case traitScopeUnknown:
			hasUnknownTrait = true
		case traitScopeAbsent:
			// Not in scope at this call site.
		}
	}
	return inScope, unknownSpec, hasUnknownTrait
}

func (idx *resIndex) selectTraitImplMethod(fc *fileResolveCtx, modPath string, useScope *varScope, tk typeKey, recv valType, recvArgs []specArg, recvKnown bool, methodName string, impls []methodTarget, isMethodCall bool) (methodTarget, string, bool) {
	inScope, unknownSpec, hasUnknownTrait := idx.partitionTraitCandidates(fc, modPath, useScope, recvArgs, recvKnown, impls)
	return idx.finishTraitSelection(fc, tk, recv, methodName, inScope, unknownSpec, hasUnknownTrait, isMethodCall)
}

func (idx *resIndex) finishTraitSelection(fc *fileResolveCtx, tk typeKey, recv valType, methodName string, inScope, unknownSpec []methodTarget, hasUnknownTrait, isMethodCall bool) (methodTarget, string, bool) {
	if isMethodCall && len(inScope) > 1 && !hasUnknownTrait && len(unknownSpec) == 0 && !sameConcreteSelfKind(nil, inScope) {
		return idx.selectByReceiverOrder(fc, recv, tk, methodName, nil, inScope)
	}
	if len(inScope) > 1 {
		return methodTarget{}, fmt.Sprintf("trait method %s on %s is ambiguous across multiple traits in scope", methodName, tk.name), false
	}
	if hasUnknownTrait {
		return methodTarget{}, fmt.Sprintf("trait method %s on %s has an unresolved trait impl", methodName, tk.name), false
	}
	if len(inScope) == 1 && len(unknownSpec) == 0 {
		return inScope[0], "", true
	}
	if len(inScope) == 0 && len(unknownSpec) == 1 && allParamSpecs(unknownSpec[0].specArgs) {
		return unknownSpec[0], "", true
	}
	if len(unknownSpec) > 0 {
		return methodTarget{}, fmt.Sprintf("trait method %s on specialized type %s cannot be statically resolved", methodName, tk.name), false
	}
	return methodTarget{}, fmt.Sprintf("trait method %s on %s has no implementing trait in scope", methodName, tk.name), false
}

func (idx *resIndex) lookupCompetingMethods(
	fc *fileResolveCtx,
	modPath string,
	useScope *varScope,
	tk typeKey,
	recv valType,
	recvArgs []specArg,
	recvKnown bool,
	methodName string,
	inherents []methodTarget,
	traitImpls []methodTarget,
) (methodTarget, string, bool) {
	inhMatches, inhUnknowns := idx.partitionInherentCandidates(inherents, recvArgs, recvKnown)
	traitMatches, traitUnknownSpec, hasUnknownTrait := idx.partitionTraitCandidates(fc, modPath, useScope, recvArgs, recvKnown, traitImpls)

	if len(inhMatches) == 0 && len(inhUnknowns) == 0 {
		return idx.finishTraitSelection(fc, tk, recv, methodName, traitMatches, traitUnknownSpec, hasUnknownTrait, true)
	}
	if len(traitMatches) == 0 && len(traitUnknownSpec) == 0 && !hasUnknownTrait {
		mt, reason, ok, _ := idx.selectInherentMethod(tk, methodName, inherents, recvArgs, recvKnown, false)
		return mt, reason, ok
	}
	if hasUnknownTrait || len(inhUnknowns) > 0 || len(traitUnknownSpec) > 0 {
		return methodTarget{}, fmt.Sprintf("method %s on %s has competing inherent and trait impls that cannot be statically resolved", methodName, tk.name), false
	}
	if sameConcreteSelfKind(inhMatches, traitMatches) {
		if len(inhMatches) == 1 {
			return inhMatches[0], "", true
		}
		return methodTarget{}, fmt.Sprintf("method %s on %s matches multiple inherent impls", methodName, tk.name), false
	}
	return idx.selectByReceiverOrder(fc, recv, tk, methodName, inhMatches, traitMatches)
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

func (idx *resIndex) selectByReceiverOrder(fc *fileResolveCtx, recv valType, tk typeKey, methodName string, inhMatches, traitMatches []methodTarget) (methodTarget, string, bool) {
	if !allConcreteReceivers(inhMatches) || !allConcreteReceivers(traitMatches) {
		return methodTarget{}, fmt.Sprintf("method %s on %s depends on receiver adjustment across competing impls", methodName, tk.name), false
	}
	var order []selfRecvKind
	switch idx.receiverExprForm(fc, recv) {
	case exprRecvOwned:
		order = []selfRecvKind{selfRecvByValue, selfRecvByRef, selfRecvByMutRef}
	case exprRecvRef:
		order = []selfRecvKind{selfRecvByRef, selfRecvByValue}
	case exprRecvMutRef:
		order = []selfRecvKind{selfRecvByMutRef, selfRecvByValue, selfRecvByRef}
	case exprRecvUnset, exprRecvUnknown:
		return methodTarget{}, fmt.Sprintf("method %s on %s depends on receiver adjustment across competing impls", methodName, tk.name), false
	}
	for _, want := range order {
		if mt, reason, matched, amb := matchAtSelfKind(tk, methodName, want, inhMatches); matched || amb {
			return mt, reason, matched
		}
		if mt, reason, matched, amb := matchAtSelfKind(tk, methodName, want, traitMatches); matched || amb {
			return mt, reason, matched
		}
	}
	return methodTarget{}, fmt.Sprintf("no method %s on %s matches receiver type", methodName, tk.name), false
}

func allConcreteReceivers(cands []methodTarget) bool {
	for _, mt := range cands {
		if mt.selfKind == selfRecvArbitrary || mt.selfKind == selfRecvNone {
			return false
		}
	}
	return true
}

func matchAtSelfKind(tk typeKey, methodName string, want selfRecvKind, cands []methodTarget) (methodTarget, string, bool, bool) {
	var hits []methodTarget
	for _, mt := range cands {
		if mt.selfKind == want {
			hits = append(hits, mt)
		}
	}
	if len(hits) == 1 {
		return hits[0], "", true, false
	}
	if len(hits) > 1 {
		return methodTarget{}, fmt.Sprintf("method %s on %s is ambiguous at receiver form", methodName, tk.name), false, true
	}
	return methodTarget{}, "", false, false
}

func (idx *resIndex) receiverExprForm(fc *fileResolveCtx, vt valType) exprRecvForm {
	if vt.recvForm != exprRecvUnset {
		return vt.recvForm
	}
	resFC := idx.files[vt.nodeFile]
	if resFC == nil {
		resFC = fc
	}
	resMod := vt.nodeMod
	resScope := vt.nodeScope
	tn := vt.typeNode
	if tn == nil && vt.nodeSelfNode != nil {
		resFC = idx.files[vt.nodeSelfFile]
		if resFC == nil {
			resFC = fc
		}
		resMod = vt.nodeSelfMod
		resScope = nil
		tn = vt.nodeSelfNode
	}
	return idx.typeNodeExprRecvForm(resFC, resMod, resScope, tn, vt, map[typeKey]bool{}, map[callSpan]bool{}, 0)
}

func (idx *resIndex) typeNodeExprRecvForm(resFC *fileResolveCtx, resMod string, resScope *varScope, tn *gotreesitter.Node, vt valType, seen map[typeKey]bool, seenLocal map[callSpan]bool, depth int) exprRecvForm {
	if resFC == nil || resFC.pf.lang == nil || tn == nil || depth > 8 {
		return exprRecvUnknown
	}
	lang := resFC.pf.lang
	switch tn.Type(lang) {
	case nodeParenType:
		return idx.typeNodeExprRecvForm(resFC, resMod, resScope, unwrapParenTypeNode(tn, lang), vt, seen, seenLocal, depth+1)
	case nodeRefType:
		inner := tn.ChildByFieldName(nodeType, lang)
		if inner == nil && tn.NamedChildCount() > 0 {
			inner = tn.NamedChild(tn.NamedChildCount() - 1)
		}
		if idx.typeNodeExprRecvForm(resFC, resMod, resScope, inner, vt, seen, seenLocal, depth+1) != exprRecvOwned {
			return exprRecvUnknown
		}
		if findChildOfType(tn, nodeMutableSpec, lang) != nil {
			return exprRecvMutRef
		}
		return exprRecvRef
	case nodeGenericType:
		base := tn.ChildByFieldName(nodeType, lang)
		if baseName, isStd := idx.isProvenStdGenericInScope(resFC, resMod, base, resScope); isStd && transparentWrappers[baseName] {
			return exprRecvUnknown
		}
		switch decl, step := idx.stepLocalTypeBinding(resFC, resScope, tn, seenLocal); step {
		case localAliasFollow:
			return idx.typeNodeExprRecvForm(idx.files[decl.file], decl.modPath, decl.scope, decl.typeNode, vt, seen, seenLocal, depth+1)
		case localAliasStop:
			return exprRecvUnknown
		case localAliasNone:
			return exprRecvOwned
		}
		return exprRecvOwned
	case nodeTypeIdentifier, nodeScopedTypeIdentifier, nodeIdentifier:
		if tn.Type(lang) == nodeTypeIdentifier && tn.Text(resFC.pf.src) == kwSelfType {
			nextFC := idx.files[vt.nodeSelfFile]
			if vt.nodeSelfNode == nil || nextFC == nil {
				return exprRecvUnknown
			}
			return idx.typeNodeExprRecvForm(nextFC, vt.nodeSelfMod, nil, vt.nodeSelfNode, vt, seen, seenLocal, depth+1)
		}
		switch decl, step := idx.stepLocalTypeBinding(resFC, resScope, tn, seenLocal); step {
		case localAliasFollow:
			return idx.typeNodeExprRecvForm(idx.files[decl.file], decl.modPath, decl.scope, decl.typeNode, vt, seen, seenLocal, depth+1)
		case localAliasStop:
			return exprRecvUnknown
		case localAliasNone:
			// Check module-level type alias below.
		}
		_, sym := idx.resolveNamedTypeNodeInScope(resFC, resMod, tn, nil, nil, resScope)
		if aliasNode, targetFC, aliasMod := idx.typeAliasTarget(sym, seen); aliasNode != nil {
			return idx.typeNodeExprRecvForm(targetFC, aliasMod, nil, aliasNode, vt, seen, seenLocal, depth+1)
		}
		return exprRecvOwned
	default:
		return exprRecvUnknown
	}
}

func (idx *resIndex) traitInScopeStatus(fc *fileResolveCtx, modPath string, useScope *varScope, mt methodTarget) traitScopeState {
	if mt.traitKey != nil {
		if fc != nil && mt.traitKey.file == fc.file && mt.traitKey.modPath == modPath {
			return traitScopeMatch
		}
		if idx.scopeImportsTrait(fc, modPath, useScope, mt) {
			return traitScopeMatch
		}
		return traitScopeAbsent
	}
	if mt.traitRef.Resolution == conformance.ResolutionExternal {
		if isStdPackage(mt.traitRef.Package) && rustPreludeTypes[mt.traitRef.Name] {
			return traitScopeMatch
		}
		if idx.scopeImportsTrait(fc, modPath, useScope, mt) {
			return traitScopeMatch
		}
		return traitScopeAbsent
	}
	return traitScopeUnknown
}

func (idx *resIndex) scopeImportsTrait(fc *fileResolveCtx, modPath string, useScope *varScope, mt methodTarget) bool {
	if fc == nil {
		return false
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

	for cur := useScope; cur != nil; cur = cur.parent {
		if idx.checkUseMapsForTrait(fc, modPath, c, effectiveMod, cur, cur.uses, cur.anonUses, cur.wildcards, mt) {
			return true
		}
	}
	return idx.checkUseMapsForTrait(fc, modPath, c, effectiveMod, nil, fc.usesByScope[modPath], fc.anonUsesByScope[modPath], fc.wildcardsByScope[modPath], mt)
}

func (idx *resIndex) checkUseMapsForTrait(
	fc *fileResolveCtx,
	inlineMod string,
	c *crateInfo,
	effectiveMod string,
	blockScope *varScope,
	uses map[string]rawImport,
	anonUses []rawImport,
	wildcards []rawImport,
	mt methodTarget,
) bool {
	for _, u := range uses {
		if idx.isBlockLocalRootPath(blockScope, u) {
			continue
		}
		if idx.traitSegmentsMatch(fc, inlineMod, c, effectiveMod, u.segments, mt) {
			return true
		}
	}
	for _, u := range anonUses {
		if idx.isBlockLocalRootPath(blockScope, u) {
			continue
		}
		if idx.traitSegmentsMatch(fc, inlineMod, c, effectiveMod, u.segments, mt) {
			return true
		}
	}
	for _, wc := range wildcards {
		if idx.isBlockLocalRootPath(blockScope, wc) {
			continue
		}
		if idx.wildcardImportsTrait(fc, inlineMod, c, effectiveMod, wc, mt) {
			return true
		}
	}
	return false
}

func (idx *resIndex) traitSegmentsMatch(fc *fileResolveCtx, inlineMod string, c *crateInfo, effectiveMod string, segs []string, mt methodTarget) bool {
	if len(segs) == 0 {
		return false
	}
	if mt.traitKey != nil {
		if _, sym, ok := idx.lookupLocalOrChildMod(fc, inlineMod, segs); ok {
			return sym != nil && sym.key() == *mt.traitKey
		}
		_, sym := idx.resolveImportPath(fc, c, effectiveMod, segs, 0)
		return sym != nil && sym.key() == *mt.traitKey
	}
	if mt.traitRef.Resolution != conformance.ResolutionExternal {
		return false
	}
	ref, sym := idx.resolveImportPath(fc, c, effectiveMod, segs, 0)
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

func (idx *resIndex) wildcardImportsTrait(fc *fileResolveCtx, inlineMod string, c *crateInfo, effectiveMod string, wc rawImport, mt methodTarget) bool {
	if traitName := mt.traitRef.Name; traitName != "" {
		expanded := append(append([]string(nil), wc.segments...), traitName)
		if idx.traitSegmentsMatch(fc, inlineMod, c, effectiveMod, expanded, mt) {
			return true
		}
	}
	if c == nil {
		return false
	}
	origin := c.targetForFile(fc.file)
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
	for _, rt := range t.reexports[modName] {
		if idx.reexportMatchesTrait(rt, mt) {
			return true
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
		_, sym := idx.resolveInTarget(rt.target, rt.segments, 0)
		return sym != nil && sym.key() == *mt.traitKey
	}
	if mt.traitRef.Resolution != conformance.ResolutionExternal || !isStdlibRoot(rt.segments[0]) {
		return false
	}
	ext := externalRef(normalizeStdlibPath(rt.segments[0], rt.segments[1:]), "", rt.segments[len(rt.segments)-1])
	return sameExternalRef(ext.Package, ext.Name, mt.traitRef.Package, mt.traitRef.Name)
}

func (idx *resIndex) extractRecvSpecArgs(fc *fileResolveCtx, vt valType) ([]specArg, bool) {
	if vt.typeNode == nil && vt.nodeSelfNode == nil {
		return nil, false
	}
	resFC := idx.files[vt.nodeFile]
	if resFC == nil {
		resFC = fc
	}
	resMod := vt.nodeMod
	resScope := vt.nodeScope
	tn := vt.typeNode
	if tn == nil {
		resFC = idx.files[vt.nodeSelfFile]
		if resFC == nil {
			resFC = fc
		}
		resMod = vt.nodeSelfMod
		resScope = nil
		tn = vt.nodeSelfNode
	}
	seen := map[typeKey]bool{}
	seenLocal := map[callSpan]bool{}
	for step := 0; step < 8 && tn != nil && resFC != nil; step++ {
		lang := resFC.pf.lang
		switch tn.Type(lang) {
		case nodeRefType, nodePtrType, nodeParenType:
			next := tn.ChildByFieldName(nodeType, lang)
			if next == nil && tn.NamedChildCount() > 0 {
				next = tn.NamedChild(tn.NamedChildCount() - 1)
			}
			tn = next
			continue
		case nodeGenericType:
			base := tn.ChildByFieldName(nodeType, lang)
			if baseName, isStd := idx.isProvenStdGenericInScope(resFC, resMod, base, resScope); isStd && transparentWrappers[baseName] && baseName != typeOptionName {
				if inner := firstTypeArg(tn, lang); inner != nil {
					tn = inner
					continue
				}
			}
			switch decl, lStep := idx.stepLocalTypeBinding(resFC, resScope, tn, seenLocal); lStep {
			case localAliasFollow:
				tn, resFC, resMod, resScope = decl.typeNode, idx.files[decl.file], decl.modPath, decl.scope
				continue
			case localAliasStop:
				return nil, false
			case localAliasNone:
				return idx.extractNodeSpecArgs(resFC, resMod, resScope, vt.nodeSelf, tn, nil), true
			}
			return nil, false
		case nodeTypeIdentifier, nodeScopedTypeIdentifier, nodeIdentifier:
			if tn.Type(lang) == nodeTypeIdentifier && tn.Text(resFC.pf.src) == kwSelfType {
				nextFC := idx.files[vt.nodeSelfFile]
				if vt.nodeSelfNode == nil || nextFC == nil {
					return nil, false
				}
				tn, resFC, resMod, resScope = vt.nodeSelfNode, nextFC, vt.nodeSelfMod, nil
				continue
			}
			switch decl, lStep := idx.stepLocalTypeBinding(resFC, resScope, tn, seenLocal); lStep {
			case localAliasFollow:
				tn, resFC, resMod, resScope = decl.typeNode, idx.files[decl.file], decl.modPath, decl.scope
				continue
			case localAliasStop:
				return nil, false
			case localAliasNone:
				// Check module-level type alias below.
			}
			_, sym := idx.resolveNamedTypeNodeInScope(resFC, resMod, tn, nil, nil, resScope)
			if aliasNode, targetFC, aliasMod := idx.typeAliasTarget(sym, seen); aliasNode != nil {
				tn, resFC, resMod, resScope = aliasNode, targetFC, aliasMod, nil
				continue
			}
			return nil, false
		default:
			return nil, false
		}
	}
	return nil, false
}

func (idx *resIndex) extractNodeSpecArgs(fc *fileResolveCtx, modPath string, scope *varScope, selfSym *resolvedSymbol, genericNode *gotreesitter.Node, paramBounds map[string]bool) []specArg {
	args := genericNode.ChildByFieldName(nodeTypeArgs, fc.pf.lang)
	if args == nil {
		return nil
	}
	var out []specArg
	for i := 0; i < args.NamedChildCount(); i++ {
		c := args.NamedChild(i)
		switch c.Type(fc.pf.lang) {
		case nodeLifetime, nodeTypeBinding:
			continue
		}
		out = append(out, idx.buildSpecArg(fc, modPath, c, scope, selfSym, paramBounds, map[typeKey]bool{}, map[callSpan]bool{}, 0))
	}
	return out
}

func (idx *resIndex) buildSpecArg(fc *fileResolveCtx, modPath string, tn *gotreesitter.Node, scope *varScope, selfSym *resolvedSymbol, paramBounds map[string]bool, seen map[typeKey]bool, seenLocal map[callSpan]bool, depth int) specArg {
	if fc == nil || tn == nil || fc.pf.lang == nil || depth > 8 {
		return specArg{kind: specArgUnknown}
	}
	lang := fc.pf.lang
	switch tn.Type(lang) {
	case nodeParenType:
		return idx.buildSpecArg(fc, modPath, unwrapParenTypeNode(tn, lang), scope, selfSym, paramBounds, seen, seenLocal, depth+1)
	case nodeUnitType:
		return specArg{kind: specArgExternal, name: unitTypeText}
	case nodePrimType:
		return specArg{kind: specArgExternal, name: tn.Text(fc.pf.src)}
	case nodeRefType, nodePtrType, nodeArrayType, nodeTupleType, nodeDynType:
		return idx.buildCompoundSpecArg(fc, modPath, tn, scope, selfSym, paramBounds, seen, seenLocal, depth)
	case nodeTypeIdentifier, nodeScopedTypeIdentifier, nodeIdentifier, nodeGenericType:
		return idx.buildNamedSpecArg(fc, modPath, tn, scope, selfSym, paramBounds, seen, seenLocal, depth)
	default:
		return specArg{kind: specArgUnknown}
	}
}

func (idx *resIndex) buildCompoundSpecArg(fc *fileResolveCtx, modPath string, tn *gotreesitter.Node, scope *varScope, selfSym *resolvedSymbol, paramBounds map[string]bool, seen map[typeKey]bool, seenLocal map[callSpan]bool, depth int) specArg {
	lang := fc.pf.lang
	switch tn.Type(lang) {
	case nodeRefType, nodePtrType:
		inner := tn.ChildByFieldName(nodeType, lang)
		if inner == nil && tn.NamedChildCount() > 0 {
			inner = tn.NamedChild(tn.NamedChildCount() - 1)
		}
		name := "&"
		isPtr := tn.Type(lang) == nodePtrType
		isMut := findChildOfType(tn, nodeMutableSpec, lang) != nil
		if isPtr && isMut {
			name = "*mut"
		} else if isPtr {
			name = "*const"
		} else if isMut {
			name = "&mut"
		}
		return specArg{
			kind:     specArgExternal,
			name:     name,
			typeArgs: []specArg{idx.buildSpecArg(fc, modPath, inner, scope, selfSym, paramBounds, seen, seenLocal, depth+1)},
		}
	case nodeArrayType:
		if tn.ChildByFieldName("length", lang) != nil {
			return specArg{kind: specArgUnknown}
		}
		elem := tn.ChildByFieldName("element", lang)
		return specArg{
			kind:     specArgExternal,
			name:     "[]",
			typeArgs: []specArg{idx.buildSpecArg(fc, modPath, elem, scope, selfSym, paramBounds, seen, seenLocal, depth+1)},
		}
	case nodeTupleType:
		elems := make([]specArg, 0, tn.NamedChildCount())
		for i := 0; i < tn.NamedChildCount(); i++ {
			elems = append(elems, idx.buildSpecArg(fc, modPath, tn.NamedChild(i), scope, selfSym, paramBounds, seen, seenLocal, depth+1))
		}
		return specArg{kind: specArgExternal, name: "tuple", typeArgs: elems}
	case nodeDynType:
		tr := tn.ChildByFieldName(nodeTrait, lang)
		if tr == nil && tn.NamedChildCount() > 0 {
			tr = tn.NamedChild(0)
		}
		return specArg{
			kind:     specArgExternal,
			name:     "dyn",
			typeArgs: []specArg{idx.buildSpecArg(fc, modPath, tr, scope, selfSym, paramBounds, seen, seenLocal, depth+1)},
		}
	default:
		return specArg{kind: specArgUnknown}
	}
}

func (idx *resIndex) buildNamedSpecArg(fc *fileResolveCtx, modPath string, tn *gotreesitter.Node, scope *varScope, selfSym *resolvedSymbol, paramBounds map[string]bool, seen map[typeKey]bool, seenLocal map[callSpan]bool, depth int) specArg {
	lang := fc.pf.lang
	if tn.Type(lang) == nodeTypeIdentifier || tn.Type(lang) == nodeIdentifier {
		ident := tn.Text(fc.pf.src)
		if bounded, isParam := paramBounds[ident]; isParam {
			if bounded {
				return specArg{kind: specArgBoundedParam, name: ident}
			}
			return specArg{kind: specArgUnconstrainedParam, name: ident}
		}
	}
	switch decl, step := idx.stepLocalTypeBinding(fc, scope, tn, seenLocal); step {
	case localAliasFollow:
		defer delete(seenLocal, decl.span)
		return idx.buildSpecArg(idx.files[decl.file], decl.modPath, decl.typeNode, decl.scope, nil, nil, seen, seenLocal, depth+1)
	case localAliasStop:
		return specArg{kind: specArgUnknown}
	case localAliasNone:
		// Continue to generic type / module alias resolution below.
	}
	var argList []specArg
	baseNode := tn
	if tn.Type(lang) == nodeGenericType {
		baseNode = tn.ChildByFieldName(nodeType, lang)
		argList = idx.extractNodeSpecArgs(fc, modPath, scope, selfSym, tn, paramBounds)
	}
	ref, sym := idx.resolveNamedTypeNodeInScope(fc, modPath, baseNode, selfSym, nil, scope)
	switch ref.Resolution {
	case conformance.ResolutionDeclared:
		if sym == nil {
			return specArg{kind: specArgUnknown}
		}
		if len(argList) == 0 {
			if aliasNode, targetFC, aliasMod := idx.typeAliasTarget(sym, seen); aliasNode != nil {
				return idx.buildSpecArg(targetFC, aliasMod, aliasNode, nil, nil, nil, seen, seenLocal, depth+1)
			}
		}
		return specArg{kind: specArgDeclared, tk: sym.key(), typeArgs: argList}
	case conformance.ResolutionExternal:
		return specArg{kind: specArgExternal, pkg: ref.Package, name: ref.Name, typeArgs: argList}
	case conformance.ResolutionLocal, conformance.ResolutionUndetermined:
		return specArg{kind: specArgUnknown}
	default:
		return specArg{kind: specArgUnknown}
	}
}

func markRepeatedParams(args []specArg) []specArg {
	if len(args) == 0 {
		return args
	}
	counts := map[string]int{}
	countSpecParams(args, counts)
	hasRepeat := false
	for _, n := range counts {
		if n > 1 {
			hasRepeat = true
			break
		}
	}
	if !hasRepeat {
		return args
	}
	return downgradeRepeatedParams(args, counts)
}

func countSpecParams(args []specArg, counts map[string]int) {
	for _, a := range args {
		if a.kind == specArgUnconstrainedParam && a.name != "" {
			counts[a.name]++
		}
		if len(a.typeArgs) > 0 {
			countSpecParams(a.typeArgs, counts)
		}
	}
}

func downgradeRepeatedParams(args []specArg, counts map[string]int) []specArg {
	out := make([]specArg, len(args))
	for i, a := range args {
		if a.kind == specArgUnconstrainedParam && counts[a.name] > 1 {
			a.kind = specArgBoundedParam
		}
		if len(a.typeArgs) > 0 {
			a.typeArgs = downgradeRepeatedParams(a.typeArgs, counts)
		}
		out[i] = a
	}
	return out
}

func allUnconstrainedParams(args []specArg) bool {
	for _, a := range args {
		if a.kind != specArgUnconstrainedParam {
			return false
		}
	}
	return true
}

func allParamSpecs(args []specArg) bool {
	for _, a := range args {
		if a.kind != specArgUnconstrainedParam && a.kind != specArgBoundedParam {
			return false
		}
	}
	return true
}

func matchImplSpec(implArgs, recvArgs []specArg, recvKnown bool) specMatchState {
	if len(implArgs) == 0 || allUnconstrainedParams(implArgs) {
		return specMatch
	}
	if !recvKnown || len(recvArgs) == 0 {
		return specUnknown
	}
	return matchSpecArgList(implArgs, recvArgs, false)
}

func matchSpecArgList(implArgs, recvArgs []specArg, isTuple bool) specMatchState {
	if len(implArgs) != len(recvArgs) {
		if isTuple {
			return specMismatch
		}
		return specUnknown
	}
	overall := specMatch
	for i := range implArgs {
		switch matchSpecArg(implArgs[i], recvArgs[i]) {
		case specMismatch:
			return specMismatch
		case specUnknown:
			overall = specUnknown
		case specMatch:
			// Keep checking remaining arguments for a definite mismatch.
		}
	}
	return overall
}

func matchSpecArg(implArg, recvArg specArg) specMatchState {
	switch implArg.kind {
	case specArgUnconstrainedParam:
		return specMatch
	case specArgBoundedParam, specArgUnknown:
		return specUnknown
	case specArgDeclared:
		switch recvArg.kind {
		case specArgUnknown, specArgBoundedParam, specArgUnconstrainedParam:
			return specUnknown
		case specArgExternal:
			return specMismatch
		case specArgDeclared:
			if implArg.tk != recvArg.tk {
				return specMismatch
			}
			return matchSpecArgList(implArg.typeArgs, recvArg.typeArgs, false)
		default:
			return specUnknown
		}
	case specArgExternal:
		switch recvArg.kind {
		case specArgUnknown, specArgBoundedParam, specArgUnconstrainedParam:
			return specUnknown
		case specArgDeclared:
			return specMismatch
		case specArgExternal:
			if !sameExternalRef(implArg.pkg, implArg.name, recvArg.pkg, recvArg.name) {
				return specMismatch
			}
			return matchSpecArgList(implArg.typeArgs, recvArg.typeArgs, implArg.name == "tuple")
		default:
			return specUnknown
		}
	default:
		return specUnknown
	}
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

func (idx *resIndex) lookupTraitImplForTrait(tk typeKey, methodName string, traitRef conformance.Reference, traitSym *resolvedSymbol, recvArgs []specArg, recvKnown bool) (methodTarget, bool) {
	var matches []methodTarget
	for _, mt := range idx.traitImpls[tk][methodName] {
		if !traitMatchesTarget(mt, traitRef, traitSym) {
			continue
		}
		if matchImplSpec(mt.specArgs, recvArgs, recvKnown) == specMismatch {
			continue
		}
		matches = append(matches, mt)
	}
	if len(matches) != 1 {
		return methodTarget{}, false
	}
	mt := matches[0]
	if st := matchImplSpec(mt.specArgs, recvArgs, recvKnown); st == specUnknown && !allParamSpecs(mt.specArgs) {
		return methodTarget{}, false
	}
	return mt, true
}

func traitMatchesTarget(mt methodTarget, traitRef conformance.Reference, traitSym *resolvedSymbol) bool {
	if traitSym != nil && mt.traitKey != nil {
		return *mt.traitKey == traitSym.key()
	}
	if traitSym == nil && traitRef.Resolution == conformance.ResolutionExternal && mt.traitRef.Resolution == conformance.ResolutionExternal {
		return sameExternalRef(mt.traitRef.Package, mt.traitRef.Name, traitRef.Package, traitRef.Name)
	}
	return false
}

func (idx *resIndex) resolveScopedCall(fc *fileResolveCtx, modPath string, scoped *gotreesitter.Node, selfSym *resolvedSymbol, bounds map[string][]boundTarget, scope *varScope) (conformance.Reference, valType) {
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
	segs, _, extras := ex.flattenScopedNode(pathNode)
	if len(extras) > 0 && len(segs) == 0 {
		return undeterminedRef("unsupported qualified call receiver"), valType{}
	}
	if len(segs) == 0 {
		return undeterminedRef("empty qualified call"), valType{}
	}
	// First check if pathNode names a declared or external type (`Type::assoc`, `HashSet::with_capacity`).
	ownerRef, ownerSym := idx.lookupSegsInScope(fc, modPath, segs, selfSym, bounds, scope)
	if ownerRef.Resolution == conformance.ResolutionDeclared {
		recvVT := valType{ref: ownerRef, sym: ownerSym, typeNode: pathNode, nodeFile: fc.file, nodeMod: modPath, nodeSelf: selfSym, nodeScope: scope}
		if len(segs) == 1 && segs[0] == kwSelfType {
			if selfVT, ok := scope.getSelf(); ok {
				recvVT = selfVT
			}
		} else if selfVT, hasSelf := scope.getSelf(); hasSelf {
			recvVT.nodeSelfNode, recvVT.nodeSelfFile, recvVT.nodeSelfMod = selfVT.nodeSelfNode, selfVT.nodeSelfFile, selfVT.nodeSelfMod
		}
		return idx.resolveAssocCallOnRef(fc, modPath, scope, ownerRef, ownerSym, recvVT, calleeName)
	}
	if ownerRef.Resolution == conformance.ResolutionExternal && ownerRef.Name != "" && ownerRef.Name[0] >= 'A' && ownerRef.Name[0] <= 'Z' {
		return idx.resolveAssocCallOnRef(fc, modPath, scope, ownerRef, nil, valType{}, calleeName)
	}
	// Otherwise resolve full `path::fn` as a module-level function (`crate::m::helper`, `std::mem::drop`).
	full := append(append([]string(nil), segs...), calleeName)
	fnRef, fnSym := idx.lookupValueSegsInScope(fc, modPath, full, selfSym, bounds, scope)
	if fnRef.Resolution != conformance.ResolutionUndetermined {
		return fnRef, idx.callReturnValType(fnRef, fnSym, calleeName)
	}
	if ownerRef.Resolution == conformance.ResolutionExternal {
		return idx.resolveAssocCallOnRef(fc, modPath, scope, ownerRef, nil, valType{}, calleeName)
	}
	return fnRef, valType{ref: undeterminedRef(fnRef.Reason)}
}

func (idx *resIndex) resolveBracketedScopedCall(fc *fileResolveCtx, modPath string, pathNode *gotreesitter.Node, calleeName string, selfSym *resolvedSymbol, bounds map[string][]boundTarget, scope *varScope) (conformance.Reference, valType, bool) {
	lang := fc.pf.lang
	if qt := findChildOfType(pathNode, nodeQualified, lang); qt != nil {
		alias := qt.ChildByFieldName("alias", lang)
		if alias == nil {
			return conformance.Reference{}, valType{}, false
		}
		traitRef, traitSym := idx.resolveNamedTypeNodeInScope(fc, modPath, alias, selfSym, bounds, scope)
		target, retVT := idx.resolveAssocCallOnRef(fc, modPath, scope, traitRef, traitSym, valType{}, calleeName)
		return target, idx.bracketedImplReturnType(fc, modPath, scope, qt, traitRef, traitSym, calleeName, selfSym, bounds, retVT), true
	}
	if pathNode.NamedChildCount() != 1 {
		return conformance.Reference{}, valType{}, false
	}
	inner := pathNode.NamedChild(0)
	ownerRef, ownerSym := idx.resolveTypeNodeInScope(fc, modPath, inner, selfSym, bounds, scope)
	recvVT := valType{ref: ownerRef, sym: ownerSym, typeNode: inner, nodeFile: fc.file, nodeMod: modPath, nodeSelf: selfSym, nodeScope: scope}
	if selfVT, hasSelf := scope.getSelf(); hasSelf {
		recvVT.nodeSelfNode, recvVT.nodeSelfFile, recvVT.nodeSelfMod = selfVT.nodeSelfNode, selfVT.nodeSelfFile, selfVT.nodeSelfMod
	}
	target, retVT := idx.resolveAssocCallOnRef(fc, modPath, scope, ownerRef, ownerSym, recvVT, calleeName)
	return target, retVT, true
}

func (idx *resIndex) bracketedImplReturnType(fc *fileResolveCtx, modPath string, scope *varScope, qt *gotreesitter.Node, traitRef conformance.Reference, traitSym *resolvedSymbol, methodName string, selfSym *resolvedSymbol, bounds map[string][]boundTarget, traitRet valType) valType {
	typeNode := qt.ChildByFieldName(nodeType, fc.pf.lang)
	if typeNode == nil {
		return traitRet
	}
	typeRef, typeSym := idx.resolveTypeNodeInScope(fc, modPath, typeNode, selfSym, bounds, scope)
	if typeSym == nil || typeSym.kind == declKindInterface {
		return traitRet
	}
	recvVT := valType{ref: typeRef, sym: typeSym, typeNode: typeNode, nodeFile: fc.file, nodeMod: modPath, nodeSelf: selfSym, nodeScope: scope}
	if selfVT, hasSelf := scope.getSelf(); hasSelf {
		recvVT.nodeSelfNode, recvVT.nodeSelfFile, recvVT.nodeSelfMod = selfVT.nodeSelfNode, selfVT.nodeSelfFile, selfVT.nodeSelfMod
	}
	recvArgs, recvKnown := idx.extractRecvSpecArgs(fc, recvVT)
	if mt, ok := idx.lookupTraitImplForTrait(typeSym.key(), methodName, traitRef, traitSym, recvArgs, recvKnown); ok {
		typeSymCopy := *typeSym
		return idx.methodReturnValType(mt, &typeSymCopy)
	}
	return traitRet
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
		return externalRef(ownerRef.Package, ownerRef.Name, methodName),
			valType{ref: undeterminedRef(fmt.Sprintf("return type of external call %s::%s is unobserved", ownerRef.Name, methodName))}
	}
	return undeterminedRef(ownerRef.Reason), valType{}
}

func (idx *resIndex) methodReturnValType(mt methodTarget, fallbackSelf *resolvedSymbol) valType {
	fc := idx.files[mt.file]
	if fc == nil || mt.declIdx < 0 || mt.declIdx >= len(fc.df.declMetas) {
		return valType{}
	}
	dm := fc.df.declMetas[mt.declIdx]
	if dm.returnNode == nil {
		return valType{}
	}
	bounds := idx.callableBounds(fc, dm)
	owner := idx.callableSelfSymbol(fc, dm)
	if dm.traitOwnerIdx >= 0 && fallbackSelf != nil && fallbackSelf.kind != declKindInterface {
		owner = fallbackSelf
	}
	if owner == nil {
		owner = fallbackSelf
	}
	var selfNode *gotreesitter.Node
	var selfFile, selfMod string
	if dm.implOwnerIdx >= 0 && dm.implOwnerIdx < len(fc.df.impls) {
		imp := fc.df.impls[dm.implOwnerIdx]
		if imp.selfNode != nil {
			selfNode = imp.selfNode
			selfFile = fc.file
			selfMod = imp.modPath
		}
	}
	ref, sym := idx.resultOwnType(fc, dm.modPath, dm.returnNode, owner, bounds)
	return valType{
		ref: ref, sym: sym, typeNode: dm.returnNode, nodeFile: fc.file, nodeMod: dm.modPath,
		nodeSelf: owner, nodeSelfNode: selfNode, nodeSelfFile: selfFile, nodeSelfMod: selfMod,
	}
}

func (idx *resIndex) callReturnValType(fnRef conformance.Reference, fnSym *resolvedSymbol, fnName string) valType {
	if fnRef.Resolution != conformance.ResolutionDeclared {
		if fnName == ctorOk || fnName == ctorSome {
			return valType{ref: fnRef}
		}
		return valType{ref: undeterminedRef("external call result")}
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
	dm := fc.df.declMetas[fnSym.declIdx]
	if dm.returnNode == nil {
		return valType{}
	}
	bounds := idx.callableBounds(fc, dm)
	ref, sym := idx.resultOwnType(fc, dm.modPath, dm.returnNode, nil, bounds)
	return valType{ref: ref, sym: sym, typeNode: dm.returnNode, nodeFile: fc.file, nodeMod: dm.modPath}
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
