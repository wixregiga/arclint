package rust

import (
	"strings"

	"github.com/odvcencio/gotreesitter"

	"github.com/wixregiga/arclint/internal/domain/conformance"
)

const (
	stdPkgName        = "std"
	corePkgName       = "core"
	kwSelfType        = "Self"
	unitTypeText      = "()"
	typeOptionName    = "Option"
	typeResultName    = "Result"
	typeVecName       = "Vec"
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
	nodeWherePred     = "where_predicate"
	nodeParenExpr     = "parenthesized_expression"
	nodeRefExpr       = "reference_expression"
	nodeUnaryExpr     = "unary_expression"
	nodeTryExpr       = "try_expression"
	nodeAwaitExpr     = "await_expression"
	nodeAsyncBlock    = "async_block"
	nodeIndexExpr     = "index_expression"
	nodeRangeExpr     = "range_expression"
	nodeTupleExpr     = "tuple_expression"
	nodeStructExpr    = "struct_expression"
	nodeIfExpr        = "if_expression"
	nodeWhileExpr     = "while_expression"
	nodeForExpr       = "for_expression"
	nodeMatchExpr     = "match_expression"
	nodeElseClause    = "else_clause"
	nodeMatchPattern  = "match_pattern"
	nodeLetCondition  = "let_condition"
	nodeRefPattern    = "ref_pattern"
	nodeReferencePat  = "reference_pattern"
	nodeTuplePattern  = "tuple_pattern"
	nodeSlicePattern  = "slice_pattern"
	nodeOrPattern     = "or_pattern"
	nodeCapturedPat   = "captured_pattern"
	nodeFieldPattern  = "field_pattern"
	nodeShorthandPat  = "shorthand_field_identifier"
	fieldValue        = "value"
	fieldField        = "field"
	fieldParameters   = "parameters"
	fieldArguments    = "arguments"
	fieldElement      = "element"
	fieldLeft         = "left"
	fieldBounds       = "bounds"
	fieldCondition    = "condition"
	fieldAlternative  = "alternative"
	fieldAlias        = "alias"
	fieldFunction     = "function"
	wrapBox           = "Box"
	wrapRc            = "Rc"
	wrapArc           = "Arc"
	wrapCell          = "Cell"
	wrapRefCell       = "RefCell"
	wrapMutex         = "Mutex"
	wrapRwLock        = "RwLock"
	wrapPin           = "Pin"
	wrapCow           = "Cow"
	wrapNonNull       = "NonNull"
	methodBorrow      = "borrow"
)

var transparentWrappers = map[string]bool{
	wrapBox:        true,
	wrapRc:         true,
	wrapArc:        true,
	"Weak":         true,
	wrapNonNull:    true,
	wrapCell:       true,
	wrapRefCell:    true,
	"UnsafeCell":   true,
	wrapMutex:      true,
	wrapRwLock:     true,
	"OnceCell":     true,
	"OnceLock":     true,
	wrapPin:        true,
	"ManuallyDrop": true,
	"MaybeUninit":  true,
	wrapCow:        true,
	typeOptionName: true,
}

var derefWrappers = map[string]bool{
	wrapBox:        true,
	wrapRc:         true,
	wrapArc:        true,
	wrapPin:        true,
	wrapCow:        true,
	"ManuallyDrop": true,
	wrapNonNull:    true,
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
	"String": true, typeVecName: true, wrapBox: true, wrapRc: true, wrapArc: true,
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

type selfRecvKind uint8

const (
	selfRecvNone selfRecvKind = iota
	selfRecvByValue
	selfRecvByRef
	selfRecvByMutRef
	selfRecvArbitrary
)

type implSelfKind uint8

const (
	implSelfNominal implSelfKind = iota
	implSelfWrapper
	implSelfRef
	implSelfBlanket
)

type lookupNamespace uint8

const (
	nsType lookupNamespace = iota
	nsValue
)

type traitScopeState uint8

const (
	traitScopeAbsent traitScopeState = iota
	traitScopeMatch
	traitScopeUnknown
)

type methodTarget struct {
	file        string
	owner       string
	ownerSym    resolvedSymbol
	name        string
	declIdx     int
	fnNode      *gotreesitter.Node
	selfKind    selfRecvKind
	specialized bool
	traitRef    conformance.Reference
	traitKey    *typeKey
}

type fieldTarget struct {
	name          string
	typeNode      *gotreesitter.Node
	modPath       string
	cratePrefixed bool
}

type fileResolveCtx struct {
	file             string
	pf               parsedFile
	df               *fileDeclFacts
	typeItemsByScope map[string]map[string]resolvedSymbol
	valItemsByScope  map[string]map[string]resolvedSymbol
	implOwners       []*resolvedSymbol
	usesByScope      map[string]map[string][]rawImport
	anonUsesByScope  map[string][]rawImport
	wildcardsByScope map[string][]rawImport
}

type valType struct {
	ref          conformance.Reference
	sym          *resolvedSymbol
	typeNode     *gotreesitter.Node
	nodeFile     string
	nodeMod      string
	nodeSelf     *resolvedSymbol
	nodeScope    *varScope
	nodeBounds   map[string][]boundTarget
	refDelta     int8
	isRange      bool
	futureOutput *valType
}

type boundTarget struct {
	ref conformance.Reference
	sym *resolvedSymbol
}

type resIndex struct {
	res               *resolver
	files             map[string]*fileResolveCtx
	structFields      map[typeKey]map[string]fieldTarget
	inherentMethods   map[typeKey]map[string][]methodTarget
	traitMethods      map[typeKey]map[string]methodTarget
	traitImpls        map[typeKey]map[string][]methodTarget
	traitSupers       map[typeKey][]typeKey
	traitMethodNames  map[string]bool
	wrapperTraitImpls map[string][]methodTarget
	refTraitImpls     map[string][]methodTarget
	blanketTraitImpls map[string][]methodTarget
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
			f = f.WithFieldTypes(fc.df.decls)
		} else {
			f.Declarations = fc.df.decls
		}
		if wantResolved {
			idx.resolveFileCalls(fc)
			f = f.WithResolvedCalls(fc.df.calls)
		} else {
			f.Calls = fc.df.calls
		}
		out[rel] = f
	}
}

func buildResIndex(res *resolver, parsed map[string]parsedFile, decls map[string]*fileDeclFacts) *resIndex {
	idx := &resIndex{
		res:               res,
		files:             make(map[string]*fileResolveCtx, len(decls)),
		structFields:      map[typeKey]map[string]fieldTarget{},
		inherentMethods:   map[typeKey]map[string][]methodTarget{},
		traitMethods:      map[typeKey]map[string]methodTarget{},
		traitImpls:        map[typeKey]map[string][]methodTarget{},
		traitSupers:       map[typeKey][]typeKey{},
		traitMethodNames:  map[string]bool{},
		wrapperTraitImpls: map[string][]methodTarget{},
		refTraitImpls:     map[string][]methodTarget{},
		blanketTraitImpls: map[string][]methodTarget{},
	}
	for rel, df := range decls {
		pf := parsed[rel]
		fc := &fileResolveCtx{
			file:             rel,
			pf:               pf,
			df:               df,
			typeItemsByScope: map[string]map[string]resolvedSymbol{},
			valItemsByScope:  map[string]map[string]resolvedSymbol{},
			usesByScope:      map[string]map[string][]rawImport{},
			anonUsesByScope:  map[string][]rawImport{},
			wildcardsByScope: map[string][]rawImport{},
		}
		idx.files[rel] = fc
		idx.indexFileItems(fc)
		idx.indexFileUses(fc)
	}
	// Index traits before impls so default trait methods are visible to trait impl blocks.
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
		switch it.kind {
		case declKindStruct, declKindEnum, declKindInterface, declKindType:
			if fc.typeItemsByScope[it.modPath] == nil {
				fc.typeItemsByScope[it.modPath] = map[string]resolvedSymbol{}
			}
			fc.typeItemsByScope[it.modPath][it.name] = sym
			if it.kind == declKindStruct && isValueStructNode(it.node, fc.pf.lang) {
				if fc.valItemsByScope[it.modPath] == nil {
					fc.valItemsByScope[it.modPath] = map[string]resolvedSymbol{}
				}
				fc.valItemsByScope[it.modPath][it.name] = sym
			}
		case declKindFunc, declKindConst, declKindVar:
			if fc.valItemsByScope[it.modPath] == nil {
				fc.valItemsByScope[it.modPath] = map[string]resolvedSymbol{}
			}
			fc.valItemsByScope[it.modPath][it.name] = sym
		}
		if it.kind == declKindStruct {
			fields := make(map[string]fieldTarget, len(it.fieldIdxs))
			for _, fIdx := range it.fieldIdxs {
				d := fc.df.decls[fIdx]
				m := fc.df.declMetas[fIdx]
				fields[d.Name] = fieldTarget{name: d.Name, typeNode: m.typeNode, modPath: m.modPath, cratePrefixed: m.cratePrefixed}
			}
			idx.structFields[sym.key()] = fields
		}
	}
}

func isValueStructNode(n *gotreesitter.Node, lang *gotreesitter.Language) bool {
	if n == nil || lang == nil {
		return false
	}
	body := n.ChildByFieldName(nodeBody, lang)
	return body == nil || body.Type(lang) != nodeFieldDeclList
}

func (fc *fileResolveCtx) itemsForNamespace(ns lookupNamespace) map[string]map[string]resolvedSymbol {
	if ns == nsValue {
		return fc.valItemsByScope
	}
	return fc.typeItemsByScope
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
			fc.usesByScope[scopeKey] = map[string][]rawImport{}
		}
		fc.usesByScope[scopeKey][bind] = append(fc.usesByScope[scopeKey][bind], u)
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
		kind := idx.classifyImplSelf(fc, imp, bounds)
		if kind != implSelfNominal {
			idx.indexBlockingImpl(fc, implIdx, imp, kind, bounds)
			continue
		}
		_, selfSym := idx.resolveTypeNode(fc, imp.modPath, imp.selfNode, nil, bounds)
		if selfSym == nil {
			if sym, ok := fc.typeItemsByScope[imp.modPath][imp.ownerName]; ok {
				sCopy := sym
				selfSym = &sCopy
			}
		}
		if selfSym == nil {
			continue
		}
		fc.implOwners[implIdx] = selfSym
		okKey := selfSym.key()
		specialized := idx.isSpecializedImpl(fc, imp)
		if imp.traitNode == nil {
			idx.indexInherentImpl(fc, okKey, selfSym, imp, specialized)
			continue
		}
		idx.indexTraitImpl(fc, okKey, selfSym, imp, bounds, specialized)
	}
}

func (idx *resIndex) classifyImplSelf(fc *fileResolveCtx, imp implMeta, bounds map[string][]boundTarget) implSelfKind {
	curFC := fc
	curMod := imp.modPath
	tn := imp.selfNode
	seen := map[typeKey]bool{}
	for step := 0; step < 8 && tn != nil && curFC != nil && curFC.pf.lang != nil; step++ {
		lang := curFC.pf.lang
		tn = unwrapParenTypeNode(tn, lang)
		if tn == nil {
			return implSelfNominal
		}
		switch tn.Type(lang) {
		case nodeRefType, nodePtrType:
			return implSelfRef
		case nodeGenericType:
			base := tn.ChildByFieldName(nodeType, lang)
			if baseName, isStd := idx.isProvenStdGeneric(curFC, curMod, base); isStd && (transparentWrappers[baseName] || baseName == typeResultName) {
				return implSelfWrapper
			}
			return implSelfNominal
		case nodeTypeIdentifier, nodeIdentifier:
			if step == 0 {
				if _, isParam := bounds[tn.Text(curFC.pf.src)]; isParam {
					return implSelfBlanket
				}
			}
			_, sym := idx.resolveNamedTypeNode(curFC, curMod, tn, nil, nil)
			if aliasNode, targetFC, aliasMod := idx.typeAliasTarget(sym, seen); aliasNode != nil {
				curFC, curMod, tn = targetFC, aliasMod, aliasNode
				continue
			}
			return implSelfNominal
		case nodeScopedTypeIdentifier:
			_, sym := idx.resolveNamedTypeNode(curFC, curMod, tn, nil, nil)
			if aliasNode, targetFC, aliasMod := idx.typeAliasTarget(sym, seen); aliasNode != nil {
				curFC, curMod, tn = targetFC, aliasMod, aliasNode
				continue
			}
			return implSelfNominal
		default:
			return implSelfNominal
		}
	}
	return implSelfNominal
}

func (idx *resIndex) indexBlockingImpl(fc *fileResolveCtx, implIdx int, imp implMeta, kind implSelfKind, bounds map[string][]boundTarget) {
	if kind == implSelfWrapper && fc.pf.lang != nil {
		if tn := unwrapParenTypeNode(imp.selfNode, fc.pf.lang); tn != nil && tn.Type(fc.pf.lang) == nodeGenericType {
			if inner := firstTypeArg(tn, fc.pf.lang); inner != nil && !nodeMentionsTypeParam(inner, fc.pf.lang, fc.pf.src, bounds) {
				_, innerSym := idx.resolveOwnType(fc, imp.modPath, inner, nil, bounds, nil, false, map[typeKey]bool{}, nil)
				fc.implOwners[implIdx] = innerSym
			}
		}
	}
	if imp.traitNode == nil {
		return
	}
	var bucket map[string][]methodTarget
	switch kind {
	case implSelfWrapper:
		bucket = idx.wrapperTraitImpls
	case implSelfRef:
		bucket = idx.refTraitImpls
	case implSelfBlanket:
		bucket = idx.blanketTraitImpls
	case implSelfNominal:
		return
	}
	traitRef, traitSym := idx.resolveNamedTypeNode(fc, imp.modPath, imp.traitNode, fc.implOwners[implIdx], bounds)
	var traitKey *typeKey
	if traitRef.Resolution == conformance.ResolutionDeclared && traitSym != nil {
		tk := traitSym.key()
		traitKey = &tk
	}
	seenMethods := make(map[string]bool, len(imp.methodIdxs))
	for _, mIdx := range imp.methodIdxs {
		name := fc.df.decls[mIdx].Name
		seenMethods[name] = true
		bucket[name] = append(bucket[name], methodTarget{
			file: fc.file, name: name, traitRef: traitRef, traitKey: traitKey,
		})
	}
	if traitKey != nil {
		for mName := range idx.traitMethods[*traitKey] {
			if seenMethods[mName] {
				continue
			}
			bucket[mName] = append(bucket[mName], methodTarget{
				file: fc.file, name: mName, traitRef: traitRef, traitKey: traitKey,
			})
		}
	}
}

func nodeMentionsTypeParam(tn *gotreesitter.Node, lang *gotreesitter.Language, src []byte, bounds map[string][]boundTarget) bool {
	if tn == nil || lang == nil || len(bounds) == 0 {
		return false
	}
	if tn.Type(lang) == nodeTypeIdentifier || tn.Type(lang) == nodeIdentifier {
		_, ok := bounds[tn.Text(src)]
		return ok
	}
	for i := 0; i < tn.NamedChildCount(); i++ {
		if nodeMentionsTypeParam(tn.NamedChild(i), lang, src, bounds) {
			return true
		}
	}
	return false
}

func (idx *resIndex) isSpecializedImpl(fc *fileResolveCtx, imp implMeta) bool {
	if fc == nil || imp.selfNode == nil || fc.pf.lang == nil {
		return false
	}
	lang := fc.pf.lang
	tn := unwrapParenTypeNode(imp.selfNode, lang)
	if tn == nil || tn.Type(lang) != nodeGenericType {
		return false
	}
	args := tn.ChildByFieldName(nodeTypeArgs, lang)
	if args == nil {
		return false
	}
	declaredParams := map[string]bool{}
	if imp.typeParams != nil {
		for i := 0; i < imp.typeParams.NamedChildCount(); i++ {
			if pName, _ := declaredTypeParam(imp.typeParams.NamedChild(i), lang, fc.pf.src); pName != "" {
				declaredParams[pName] = true
			}
		}
	}
	seenParams := map[string]bool{}
	for i := 0; i < args.NamedChildCount(); i++ {
		c := args.NamedChild(i)
		switch c.Type(lang) {
		case nodeLifetime, nodeTypeBinding:
			continue
		case nodeTypeIdentifier, nodeIdentifier:
			name := c.Text(fc.pf.src)
			if !declaredParams[name] || seenParams[name] {
				return true
			}
			seenParams[name] = true
		default:
			return true
		}
	}
	return false
}

func (idx *resIndex) indexInherentImpl(fc *fileResolveCtx, okKey typeKey, selfSym *resolvedSymbol, imp implMeta, specialized bool) {
	if idx.inherentMethods[okKey] == nil {
		idx.inherentMethods[okKey] = map[string][]methodTarget{}
	}
	for _, mIdx := range imp.methodIdxs {
		d := fc.df.decls[mIdx]
		m := fc.df.declMetas[mIdx]
		idx.inherentMethods[okKey][d.Name] = append(idx.inherentMethods[okKey][d.Name], methodTarget{
			file: fc.file, owner: selfSym.name, ownerSym: *selfSym, name: d.Name, declIdx: mIdx, fnNode: m.node,
			selfKind: methodSelfKind(m.node, imp.selfNode, fc.pf.lang, fc.pf.src), specialized: specialized,
		})
	}
}

func (idx *resIndex) indexTraitImpl(fc *fileResolveCtx, okKey typeKey, selfSym *resolvedSymbol, imp implMeta, bounds map[string][]boundTarget, specialized bool) {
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
			selfKind: methodSelfKind(m.node, imp.selfNode, fc.pf.lang, fc.pf.src), specialized: specialized, traitRef: traitRef, traitKey: traitKey,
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
		def.specialized = specialized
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
	params := fnNode.ChildByFieldName(fieldParameters, lang)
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

func unwrapTypeField(tn *gotreesitter.Node, lang *gotreesitter.Language) *gotreesitter.Node {
	inner := tn.ChildByFieldName(nodeType, lang)
	if inner == nil && tn.NamedChildCount() > 0 {
		inner = tn.NamedChild(tn.NamedChildCount() - 1)
	}
	return inner
}

func unwrapParenTypeNode(tn *gotreesitter.Node, lang *gotreesitter.Language) *gotreesitter.Node {
	for tn != nil && tn.Type(lang) == nodeParenType {
		tn = unwrapTypeField(tn, lang)
	}
	return tn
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

func declaredTypeParamNames(typeParams *gotreesitter.Node, lang *gotreesitter.Language, src []byte) (names []string, hasOther bool) {
	if typeParams == nil || lang == nil {
		return nil, false
	}
	for i := 0; i < typeParams.NamedChildCount(); i++ {
		c := typeParams.NamedChild(i)
		switch c.Type(lang) {
		case nodeLifetime, nodeLifetimeParam:
			continue
		case nodeConstrainedTypeParam:
			if left := c.ChildByFieldName(fieldLeft, lang); left != nil && (left.Type(lang) == nodeLifetime || left.Type(lang) == nodeLifetimeParam) {
				continue
			}
		}
		param, _ := declaredTypeParam(c, lang, src)
		if param != "" {
			names = append(names, param)
		} else {
			hasOther = true
		}
	}
	return names, hasOther
}

func (idx *resIndex) unsubstitutedCallableTypeParams(fc *fileResolveCtx, m declNodeMeta) map[string][]boundTarget {
	if fc == nil || fc.pf.lang == nil {
		return nil
	}
	var out map[string][]boundTarget
	addNames := func(typeParams *gotreesitter.Node) {
		names, _ := declaredTypeParamNames(typeParams, fc.pf.lang, fc.pf.src)
		for _, name := range names {
			if out == nil {
				out = make(map[string][]boundTarget)
			}
			out[name] = nil
		}
	}
	if m.implOwnerIdx >= 0 && m.implOwnerIdx < len(fc.df.impls) {
		addNames(fc.df.impls[m.implOwnerIdx].typeParams)
	}
	if m.traitOwnerIdx >= 0 && m.traitOwnerIdx < len(fc.df.items) {
		addNames(fc.df.items[m.traitOwnerIdx].typeParams)
	}
	addNames(m.typeParams)
	return out
}

func (idx *resIndex) callableSelfSymbol(fc *fileResolveCtx, m declNodeMeta) *resolvedSymbol {
	if m.implOwnerIdx >= 0 && m.implOwnerIdx < len(fc.implOwners) {
		return fc.implOwners[m.implOwnerIdx]
	}
	if m.traitOwnerIdx >= 0 && m.traitOwnerIdx < len(fc.df.items) {
		it := fc.df.items[m.traitOwnerIdx]
		if sym, ok := fc.typeItemsByScope[it.modPath][it.name]; ok {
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
			if wp.Type(lang) != nodeWherePred {
				continue
			}
			left := wp.ChildByFieldName(fieldLeft, lang)
			if left == nil {
				continue
			}
			param := baseTypeIdent(left, lang, fc.pf.src)
			addBound(param, wp.ChildByFieldName(fieldBounds, lang))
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
			nm = tp.ChildByFieldName(fieldLeft, lang)
		}
		if nm == nil && tp.NamedChildCount() > 0 && tp.NamedChild(0).Type(lang) == nodeTypeIdentifier {
			nm = tp.NamedChild(0)
		}
		if nm == nil {
			return "", nil
		}
		return nm.Text(src), tp.ChildByFieldName(fieldBounds, lang)
	}
	return "", nil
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
			if left := c.ChildByFieldName(fieldLeft, lang); left != nil && (left.Type(lang) == nodeLifetime || left.Type(lang) == nodeLifetimeParam) {
				continue
			}
			return true
		default:
			return true
		}
	}
	return false
}

func isMarkerTraitRef(ref conformance.Reference) bool {
	return ref.Resolution == conformance.ResolutionExternal && markerTraits[ref.Name]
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
