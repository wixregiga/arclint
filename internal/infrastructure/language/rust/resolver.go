package rust

import (
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"github.com/wixregiga/arclint/internal/domain/conformance"
	"github.com/wixregiga/arclint/internal/domain/rule"
)

type depTarget struct {
	internalCrate *crateInfo
	externalName  string
}

type reexportTarget struct {
	target   *targetTree
	segments []string
}

type fileModCtx struct {
	target  *targetTree
	modPath string
}

type targetTree struct {
	crate           *crateInfo
	rootFile        string
	modules         map[string][]string
	fileBaseMods    map[string][]string
	blockedMods     map[string]bool
	reexports       map[string]map[string][]reexportTarget
	anonReexports   map[string][]reexportTarget
	wildcards       map[string][]reexportTarget
	stdlibReexports map[string]map[string][][]string
	stdlibWildcards map[string][][]string
}

func (t *targetTree) hasModScope(modName string) bool {
	if t == nil {
		return false
	}
	if len(t.modules[modName]) > 0 {
		return true
	}
	return len(t.reexports[modName]) > 0 ||
		len(t.anonReexports[modName]) > 0 ||
		len(t.wildcards[modName]) > 0 ||
		len(t.stdlibReexports[modName]) > 0 ||
		len(t.stdlibWildcards[modName]) > 0
}

func newTargetTree(c *crateInfo, rootFile string) *targetTree {
	return &targetTree{
		crate:           c,
		rootFile:        rootFile,
		modules:         map[string][]string{},
		fileBaseMods:    map[string][]string{},
		blockedMods:     map[string]bool{},
		reexports:       map[string]map[string][]reexportTarget{},
		anonReexports:   map[string][]reexportTarget{},
		wildcards:       map[string][]reexportTarget{},
		stdlibReexports: map[string]map[string][][]string{},
		stdlibWildcards: map[string][][]string{},
	}
}

func equalStrSlice(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func appendUniqueSegs(dst [][]string, segs []string) [][]string {
	if len(segs) == 0 {
		return dst
	}
	for _, existing := range dst {
		if equalStrSlice(existing, segs) {
			return dst
		}
	}
	return append(dst, segs)
}

func (t *targetTree) addReexport(modName, bindName string, target reexportTarget) {
	if t == nil || bindName == "" {
		return
	}
	if t.reexports[modName] == nil {
		t.reexports[modName] = map[string][]reexportTarget{}
	}
	for _, existing := range t.reexports[modName][bindName] {
		if existing.target == target.target && equalStrSlice(existing.segments, target.segments) {
			return
		}
	}
	t.reexports[modName][bindName] = append(t.reexports[modName][bindName], target)
}

func (t *targetTree) addStdlibReexport(modName, bindName string, segs []string) {
	if t == nil || bindName == "" || len(segs) == 0 {
		return
	}
	if t.stdlibReexports[modName] == nil {
		t.stdlibReexports[modName] = map[string][][]string{}
	}
	t.stdlibReexports[modName][bindName] = appendUniqueSegs(t.stdlibReexports[modName][bindName], segs)
}

func (t *targetTree) addModuleFile(modPath, file string) {
	if t == nil || file == "" {
		return
	}
	if !containsStr(t.modules[modPath], file) {
		t.modules[modPath] = append(t.modules[modPath], file)
	}
}

func (t *targetTree) addFileBaseMod(file, modPath string) {
	if t == nil || file == "" {
		return
	}
	if !containsStr(t.fileBaseMods[file], modPath) {
		t.fileBaseMods[file] = append(t.fileBaseMods[file], modPath)
	}
}

type crateInfo struct {
	dir         string
	packageName string
	edition     string
	libIdent    string
	libRoot     string
	binRoots    []string
	deps        map[string]depTarget

	// Separate module trees for the library target (if any) and each binary/example/test target
	// so crate-relative lookups resolve within the originating target's tree.
	libTarget    *targetTree
	binTargets   []*targetTree
	fileModule   map[string]string
	fileTarget   map[string]*targetTree
	fileContexts map[string][]fileModCtx
}

func (c *crateInfo) isEdition2015() bool {
	return c != nil && c.edition == "2015"
}

func (c *crateInfo) isModBlocked(modPath string) bool {
	if c == nil || modPath == "" {
		return false
	}
	checks := make([]*targetTree, 0, 1+len(c.binTargets))
	checks = append(checks, c.libTarget)
	checks = append(checks, c.binTargets...)
	for _, t := range checks {
		if t == nil {
			continue
		}
		for blocked := range t.blockedMods {
			if modPath == blocked || strings.HasPrefix(modPath, blocked+"::") {
				return true
			}
		}
	}
	return false
}

func (c *crateInfo) targetForFile(file string) *targetTree {
	if c == nil {
		return nil
	}
	if t := c.fileTarget[file]; t != nil {
		return t
	}
	if c.libTarget != nil {
		return c.libTarget
	}
	if len(c.binTargets) > 0 {
		return c.binTargets[0]
	}
	return nil
}

func (c *crateInfo) libraryTarget() *targetTree {
	if c == nil {
		return nil
	}
	return c.libTarget
}

func (c *crateInfo) contextsForFile(file string) []fileModCtx {
	if c == nil {
		return nil
	}
	if ctxs := c.fileContexts[file]; len(ctxs) > 0 {
		return ctxs
	}
	if origin := c.targetForFile(file); origin != nil {
		return []fileModCtx{{target: origin, modPath: c.fileModule[file]}}
	}
	return nil
}

func (c *crateInfo) isTargetRoot(file string) bool {
	if c == nil || file == "" {
		return false
	}
	if file == c.libRoot {
		return true
	}
	return containsStr(c.binRoots, file)
}

type resolver struct {
	files            map[string]bool
	parsed           map[string]parsedFile
	cratesByDir      map[string]*crateInfo
	crates           []*crateInfo
	fileCrate        map[string]*crateInfo
	fileAliases      map[string]map[string]string
	reachedProd      map[string]bool
	cfgTestOnlyFiles map[string]bool
	defaultCrate     *crateInfo
}

func normalizeCrateIdent(name string) string {
	return strings.ReplaceAll(strings.TrimSpace(name), "-", "_")
}

func newResolver(root string, files []conformance.ObservedFile, parsed map[string]parsedFile) *resolver {
	r := &resolver{
		files:            make(map[string]bool, len(files)),
		parsed:           parsed,
		cratesByDir:      map[string]*crateInfo{},
		fileCrate:        map[string]*crateInfo{},
		fileAliases:      map[string]map[string]string{},
		reachedProd:      map[string]bool{},
		cfgTestOnlyFiles: map[string]bool{},
	}
	for _, f := range files {
		r.files[f.Path] = true
	}

	var manifests []string
	for _, f := range files {
		if path.Base(f.Path) == "Cargo.toml" {
			manifests = append(manifests, f.Path)
		}
	}
	sort.Strings(manifests)

	var workspaces []*workspaceInfo
	var pending []*pendingCrate

	for _, mf := range manifests {
		dir := path.Dir(mf)
		if dir == "." {
			dir = ""
		}
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(mf)))
		if err != nil {
			continue
		}
		doc, ok := parseCargoTOML(data)
		if !ok {
			continue
		}
		if doc.hasWorkspace {
			workspaces = append(workspaces, &workspaceInfo{
				dir:        dir,
				members:    compileGlobs(doc.wsMembers),
				exclude:    compileGlobs(doc.wsExclude),
				deps:       doc.wsDeps,
				pkgEdition: doc.wsPkgEdition,
			})
		}
		if doc.packageName != "" {
			libIdent := normalizeCrateIdent(doc.packageName)
			if doc.libName != "" {
				libIdent = normalizeCrateIdent(doc.libName)
			}
			ed := doc.edition
			if !doc.wsEdition && ed == "" {
				ed = "2015"
			}
			crate := &crateInfo{
				dir:          dir,
				packageName:  doc.packageName,
				edition:      ed,
				libIdent:     libIdent,
				deps:         map[string]depTarget{},
				fileModule:   map[string]string{},
				fileTarget:   map[string]*targetTree{},
				fileContexts: map[string][]fileModCtx{},
			}
			crate.libRoot = r.findLibRoot(dir, doc.libPath)
			crate.binRoots = r.findBinRoots(dir, doc.targetPaths)
			r.cratesByDir[dir] = crate
			r.crates = append(r.crates, crate)
			pending = append(pending, &pendingCrate{crate: crate, rawDeps: doc.deps, wsEdition: doc.wsEdition})
		}
	}

	// Sort crates deepest-directory-first so nested crates own their own files.
	sort.Slice(r.crates, func(i, j int) bool {
		di, dj := r.crates[i].dir, r.crates[j].dir
		if len(di) != len(dj) {
			return len(di) > len(dj)
		}
		return di < dj
	})

	populateImplicitWorkspaceMembers(workspaces, r.cratesByDir, pending)

	// Resolve crate dependencies (path deps, workspace inheritance, external crates).
	for _, pc := range pending {
		ws := enclosingWorkspace(pc.crate.dir, workspaces)
		if pc.wsEdition {
			if ws != nil && ws.pkgEdition != "" {
				pc.crate.edition = ws.pkgEdition
			} else {
				pc.crate.edition = "2021"
			}
		}
		for localAlias, rd := range pc.rawDeps {
			dt, renamed := r.resolveDepTarget(pc.crate.dir, localAlias, rd, ws)
			bindKey := localAlias
			if !renamed && dt.internalCrate != nil &&
				localAlias == normalizeCrateIdent(dt.internalCrate.packageName) &&
				dt.internalCrate.libIdent != "" {
				bindKey = dt.internalCrate.libIdent
			}
			pc.crate.deps[bindKey] = dt
		}
	}

	// Synthesize an implicit fallback crate if no Cargo.toml exists.
	r.defaultCrate = &crateInfo{
		dir:          "",
		edition:      "2021",
		libIdent:     "",
		deps:         map[string]depTarget{},
		fileModule:   map[string]string{},
		fileTarget:   map[string]*targetTree{},
		fileContexts: map[string][]fileModCtx{},
	}
	if lib := r.findLibRoot("", ""); lib != "" {
		r.defaultCrate.libRoot = lib
	}
	r.defaultCrate.binRoots = r.findBinRoots("", nil)

	for _, f := range files {
		if rule.LanguageOf(f.Path) != rule.LanguageRust {
			continue
		}
		crate := r.findEnclosingCrate(f.Path)
		r.fileCrate[f.Path] = crate
		r.collectFileExternAliases(f.Path)
	}

	for _, c := range r.crates {
		r.walkCrateTargets(c)
	}
	r.walkCrateTargets(r.defaultCrate)

	r.markCfgTestOnlyFiles()

	for _, c := range r.crates {
		r.attachFallbackModules(c)
	}
	r.attachFallbackModules(r.defaultCrate)

	for _, c := range r.crates {
		r.collectReexports(c)
	}
	r.collectReexports(r.defaultCrate)
	return r
}

func lookupWorkspaceDep(localAlias string, rd rawDep, ws *workspaceInfo) (rawDep, bool) {
	if !rd.workspace || ws == nil {
		return rawDep{}, false
	}
	lookupKey := localAlias
	if rd.pkg != "" {
		lookupKey = normalizeCrateIdent(rd.pkg)
	}
	wsDep, ok := ws.deps[lookupKey]
	return wsDep, ok
}

func (r *resolver) resolveDepTarget(crateDir, localAlias string, rd rawDep, ws *workspaceInfo) (depTarget, bool) {
	baseDir := crateDir
	effective := rd
	explicitPkg := rd.pkg
	if wsDep, ok := lookupWorkspaceDep(localAlias, rd, ws); ok {
		baseDir = ws.dir
		effective = wsDep
		if rd.pkg != "" {
			effective.pkg = rd.pkg
		}
		if wsDep.pkg != "" {
			explicitPkg = wsDep.pkg
		}
	}
	renamed := rd.pkg != "" || explicitPkg != ""
	if effective.depPath != "" {
		joined := path.Clean(path.Join(baseDir, effective.depPath))
		if joined == "." {
			joined = ""
		}
		if target, ok := r.cratesByDir[joined]; ok {
			return depTarget{internalCrate: target}, renamed
		}
	}
	// If workspace = true refers directly to a workspace member package name.
	pkgName := effective.pkg
	if pkgName == "" {
		pkgName = localAlias
	}
	normPkg := normalizeCrateIdent(pkgName)
	if rd.workspace && ws != nil {
		for _, c := range r.crates {
			if normalizeCrateIdent(c.packageName) == normPkg || c.libIdent == normPkg {
				if enclosingWorkspace(c.dir, []*workspaceInfo{ws}) == ws {
					return depTarget{internalCrate: c}, renamed
				}
			}
		}
	}
	return depTarget{externalName: normPkg}, renamed
}

func (r *resolver) findEnclosingCrate(rel string) *crateInfo {
	for _, c := range r.crates {
		if c.dir == "" || strings.HasPrefix(rel, c.dir+"/") {
			return c
		}
	}
	return r.defaultCrate
}

func (r *resolver) crateIdentFor(rel string) string {
	c := r.fileCrate[rel]
	if c == nil {
		return ""
	}
	return c.libIdent
}

func (r *resolver) collectFileExternAliases(rel string) {
	pf := r.parsed[rel]
	if len(pf.externs) == 0 {
		return
	}
	aliases := map[string]string{}
	for _, ex := range pf.externs {
		if len(ex.inlineModPrefix) > 0 || ex.blockLocal {
			continue
		}
		name := normalizeCrateIdent(ex.path)
		if ex.alias != "" {
			aliases[ex.alias] = name
		}
	}
	if len(aliases) > 0 {
		r.fileAliases[rel] = aliases
	}
}

func (r *resolver) walkCrateTargets(c *crateInfo) {
	if c.libRoot != "" {
		c.libTarget = newTargetTree(c, c.libRoot)
		r.walkModTree(c.libTarget, c.libRoot, "", map[string]bool{}, map[string]bool{}, 0)
	}
	for _, binRoot := range c.binRoots {
		bt := newTargetTree(c, binRoot)
		c.binTargets = append(c.binTargets, bt)
		r.walkModTree(bt, binRoot, "", map[string]bool{}, map[string]bool{}, 0)
	}
}

func (r *resolver) attachFallbackModules(c *crateInfo) {
	// Directory-based fallback for files not reached from lib/bin roots
	// (e.g., partial fixtures without lib.rs or standalone files),
	// skipping files loaded solely by #[cfg(test)] mod declarations.
	srcPrefix := joinRepoRel(c.dir, "src")
	var fallback *targetTree
	var unmapped []string
	for f, fc := range r.fileCrate {
		if fc != c || r.cfgTestOnlyFiles[f] {
			continue
		}
		if _, seen := c.fileModule[f]; seen {
			continue
		}
		unmapped = append(unmapped, f)
	}
	sort.Strings(unmapped)
	for _, f := range unmapped {
		modPath := fallbackModulePath(c.dir, srcPrefix, f)
		if c.isModBlocked(modPath) {
			continue
		}
		if fallback == nil {
			fallback = c.selectFallbackTarget()
		}
		if modPath != "" {
			if len(fallback.modules[modPath]) > 0 {
				continue
			}
			fallback.addModuleFile(modPath, f)
		}
		recordFileContext(c, fallback, f, modPath)
	}
}

func recordFileContext(c *crateInfo, t *targetTree, file, modPath string) {
	t.addFileBaseMod(file, modPath)
	if _, exists := c.fileModule[file]; !exists {
		c.fileModule[file] = modPath
	}
	if _, exists := c.fileTarget[file]; !exists {
		c.fileTarget[file] = t
	}
	for _, existing := range c.fileContexts[file] {
		if existing.target == t && existing.modPath == modPath {
			return
		}
	}
	c.fileContexts[file] = append(c.fileContexts[file], fileModCtx{target: t, modPath: modPath})
}

func (r *resolver) markCfgTestOnlyFiles() {
	var queue []string
	seen := map[string]bool{}
	var prodFiles []string
	for file, pf := range r.parsed {
		if pf.testOnly {
			continue
		}
		prodFiles = append(prodFiles, file)
	}
	sort.Strings(prodFiles)

	enqueueMod := func(c *crateInfo, parentFile string, m rawImport) {
		for _, childPath := range r.resolveModFiles(c, parentFile, m) {
			if r.reachedProd[childPath] || c.isTargetRoot(childPath) || seen[childPath] {
				continue
			}
			seen[childPath] = true
			r.cfgTestOnlyFiles[childPath] = true
			queue = append(queue, childPath)
		}
	}

	for _, file := range prodFiles {
		c := r.fileCrate[file]
		if c == nil {
			continue
		}
		for _, m := range r.parsed[file].cfgTestMods {
			enqueueMod(c, file, m)
		}
	}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		c := r.fileCrate[cur]
		if c == nil {
			continue
		}
		pf := r.parsed[cur]
		for _, m := range pf.mods {
			enqueueMod(c, cur, m)
		}
		for _, m := range pf.cfgTestMods {
			enqueueMod(c, cur, m)
		}
	}
}

func (c *crateInfo) selectFallbackTarget() *targetTree {
	if c.libTarget != nil {
		return c.libTarget
	}
	if len(c.binTargets) == 1 {
		return c.binTargets[0]
	}
	fb := newTargetTree(c, "")
	if len(c.binTargets) == 0 {
		c.libTarget = fb
	}
	return fb
}

func fallbackModulePath(crateDir, srcPrefix, file string) string {
	rel := file
	if srcPrefix != "" && strings.HasPrefix(file, srcPrefix+"/") {
		rel = strings.TrimPrefix(file, srcPrefix+"/")
	} else if crateDir != "" && strings.HasPrefix(file, crateDir+"/") {
		rel = strings.TrimPrefix(file, crateDir+"/")
	}
	if rel == "lib.rs" || rel == "main.rs" {
		return ""
	}
	rel = strings.TrimSuffix(rel, ".rs")
	rel = strings.TrimSuffix(rel, "/mod")
	if rel == "" {
		return ""
	}
	return strings.ReplaceAll(rel, "/", "::")
}

func (r *resolver) walkModTree(t *targetTree, file, modPath string, visited, active map[string]bool, depth int) {
	if depth > 32 || active[file] {
		return
	}
	visitKey := modPath + "\x00" + file
	if visited[visitKey] {
		return
	}
	visited[visitKey] = true
	active[file] = true
	defer delete(active, file)

	r.reachedProd[file] = true
	t.addModuleFile(modPath, file)
	recordFileContext(t.crate, t, file, modPath)

	pf := r.parsed[file]
	for _, m := range pf.mods {
		childMod := joinModSegments(modPath, m.inlineModPrefix, m.path)
		targets := r.resolveModFiles(t.crate, file, m)
		if len(targets) == 0 && (m.hasAttrPath || m.attrPath != "") {
			t.blockedMods[childMod] = true
			continue
		}
		for _, childPath := range targets {
			r.walkModTree(t, childPath, childMod, visited, active, depth+1)
		}
	}
}

func joinModSegments(base string, inlinePrefix []string, name string) string {
	var parts []string
	if base != "" {
		parts = append(parts, base)
	}
	for _, seg := range inlinePrefix {
		parts = append(parts, stripRawIdent(seg))
	}
	parts = append(parts, stripRawIdent(name))
	return strings.Join(parts, "::")
}

func (r *resolver) resolveModFiles(c *crateInfo, parentFile string, m rawImport) []string {
	parentDir := path.Dir(parentFile)
	if parentDir == "." {
		parentDir = ""
	}
	var searchDir string
	baseName := path.Base(parentFile)
	isRoot := c != nil && (parentFile == c.libRoot || containsStr(c.binRoots, parentFile))
	if isRoot || baseName == "mod.rs" {
		searchDir = parentDir
	} else {
		stem := strings.TrimSuffix(baseName, ".rs")
		searchDir = joinRepoRel(parentDir, stem)
	}
	inlineSub := strings.Join(m.inlineModPrefix, "/")
	attrBase := parentDir
	if inlineSub != "" {
		attrBase = joinRepoRel(searchDir, inlineSub)
	}
	if m.hasAttrPath || m.attrPath != "" {
		if m.attrPath == "" {
			return nil
		}
		cand := joinRepoRel(attrBase, m.attrPath)
		if r.files[cand] {
			return []string{cand}
		}
		return nil
	}

	var targets []string
	seen := map[string]bool{}
	addTarget := func(cand string) {
		if cand != "" && r.files[cand] && !seen[cand] {
			seen[cand] = true
			targets = append(targets, cand)
		}
	}
	for _, extra := range m.extraAttrPaths {
		addTarget(joinRepoRel(attrBase, extra))
	}
	if inlineSub != "" {
		searchDir = joinRepoRel(searchDir, inlineSub)
	}
	modName := stripRawIdent(m.path)
	if direct := joinRepoRel(searchDir, modName+".rs"); r.files[direct] {
		addTarget(direct)
	} else {
		addTarget(joinRepoRel(searchDir, modName+"/mod.rs"))
	}
	return targets
}

func (r *resolver) collectReexports(c *crateInfo) {
	files := make([]string, 0, len(r.parsed))
	for file := range r.parsed {
		if r.fileCrate[file] == c && !r.cfgTestOnlyFiles[file] {
			files = append(files, file)
		}
	}
	sort.Strings(files)
	for _, file := range files {
		pf := r.parsed[file]
		ctxs := c.contextsForFile(file)
		for _, ctx := range ctxs {
			origin := ctx.target
			if origin == nil {
				continue
			}
			for _, u := range pf.uses {
				if !u.exported || u.blockLocal || len(u.segments) == 0 {
					continue
				}
				useMod := joinModPath(ctx.modPath, strings.Join(u.inlineModPrefix, "::"))
				if recordStdlibReexport(c, origin, useMod, u) {
					continue
				}
				target, resolvedSegs, ok := r.resolveRelativeToTarget(origin, useMod, u)
				if !ok {
					continue
				}
				if u.wildcard {
					origin.wildcards[useMod] = append(origin.wildcards[useMod], reexportTarget{
						target:   target,
						segments: resolvedSegs,
					})
					continue
				}
				if u.alias == "_" {
					origin.anonReexports[useMod] = append(origin.anonReexports[useMod], reexportTarget{
						target:   target,
						segments: resolvedSegs,
					})
					continue
				}
				bindName := stripRawIdent(u.alias)
				if bindName == "" {
					bindName = stripRawIdent(u.segments[len(u.segments)-1])
				}
				origin.addReexport(useMod, bindName, reexportTarget{
					target:   target,
					segments: resolvedSegs,
				})
			}
		}
	}
}

func recordStdlibReexport(c *crateInfo, origin *targetTree, useMod string, u rawImport) bool {
	first := stripRawIdent(u.segments[0])
	if !isStdlibRoot(first) {
		return false
	}
	if _, isDep := c.deps[first]; first == kwTest && isDep {
		return false
	}
	if !u.leadingColonColon {
		relSub := joinSplitSegments(useMod, u.segments)
		minLen := len(splitModPath(useMod)) + 1
		if (useMod != "" && hasModulePrefix(origin, relSub, minLen)) || hasModulePrefix(origin, u.segments, 1) {
			return false
		}
	}
	if u.wildcard {
		origin.stdlibWildcards[useMod] = append(origin.stdlibWildcards[useMod], normalizedSegments(u.segments))
		return true
	}
	if u.alias == "_" {
		return true
	}
	bindName := stripRawIdent(u.alias)
	if bindName == "" {
		bindName = stripRawIdent(u.segments[len(u.segments)-1])
	}
	origin.addStdlibReexport(useMod, bindName, normalizedSegments(u.segments))
	return true
}

func normalizedSegments(segs []string) []string {
	out := make([]string, len(segs))
	for i, s := range segs {
		out[i] = stripRawIdent(s)
	}
	return out
}

// resolveRelativeToTarget translates a path inside `modPath` of `origin`
// into `(targetTree, segmentsFromTargetRoot)`.
func (r *resolver) resolveRelativeToTarget(origin *targetTree, modPath string, u rawImport) (*targetTree, []string, bool) {
	if origin == nil || origin.crate == nil || len(u.segments) == 0 {
		return nil, nil, false
	}
	c := origin.crate
	segs := normalizedSegments(u.segments)
	root := segs[0]
	if u.leadingColonColon {
		if root == c.libIdent && c.libIdent != "" {
			lib := c.libraryTarget()
			return lib, segs[1:], lib != nil
		}
		if dep, ok := c.deps[root]; ok && dep.internalCrate != nil {
			lib := dep.internalCrate.libraryTarget()
			return lib, segs[1:], lib != nil
		}
		if c.isEdition2015() && hasModulePrefix(origin, segs, 1) {
			return origin, segs, true
		}
		return nil, nil, false
	}
	switch {
	case root == kwCrate:
		return origin, segs[1:], true
	case root == kwSelf:
		return origin, joinSplitSegments(modPath, segs[1:]), true
	case root == kwSuper:
		parts := splitModPath(modPath)
		rest := segs
		for len(rest) > 0 && rest[0] == kwSuper {
			if len(parts) == 0 {
				return nil, nil, false
			}
			parts = parts[:len(parts)-1]
			rest = rest[1:]
		}
		return origin, append(parts, rest...), true
	case root == c.libIdent && c.libIdent != "":
		lib := c.libraryTarget()
		return lib, segs[1:], lib != nil
	default:
		if modPath != "" {
			sub := joinSplitSegments(modPath, segs)
			minLen := len(splitModPath(modPath)) + 1
			if hasModulePrefix(origin, sub, minLen) {
				return origin, sub, true
			}
		}
		if dep, ok := c.deps[root]; ok && dep.internalCrate != nil {
			lib := dep.internalCrate.libraryTarget()
			return lib, segs[1:], lib != nil
		}
		if hasModulePrefix(origin, segs, 1) {
			return origin, segs, true
		}
		if modPath == "" {
			return origin, segs, true
		}
		return nil, nil, false
	}
}

func hasModulePrefix(t *targetTree, segs []string, minLen int) bool {
	if t == nil || minLen < 1 {
		return false
	}
	for l := len(segs); l >= minLen; l-- {
		if t.hasModScope(strings.Join(segs[:l], "::")) {
			return true
		}
	}
	return false
}

func splitModPath(modPath string) []string {
	if modPath == "" {
		return nil
	}
	return strings.Split(modPath, "::")
}

func joinSplitSegments(modPath string, tail []string) []string {
	parts := splitModPath(modPath)
	out := make([]string, 0, len(parts)+len(tail))
	out = append(out, parts...)
	out = append(out, normalizedSegments(tail)...)
	return out
}

func matchingBaseMod(bases []string, modName string) string {
	best := ""
	bestLen := -1
	for _, b := range bases {
		if b == modName {
			return b
		}
		if b == "" || strings.HasPrefix(modName, b+"::") {
			if len(b) > bestLen {
				best = b
				bestLen = len(b)
			}
		}
	}
	return best
}

func appendUniqueStr(dst []string, s string) []string {
	if s == "" || containsStr(dst, s) {
		return dst
	}
	return append(dst, s)
}

func (r *resolver) fileDeclaresTail(t *targetTree, file, modName string, tailSegs []string) bool {
	if len(tailSegs) == 0 {
		return true
	}
	pf, ok := r.parsed[file]
	if !ok {
		return false
	}
	inlineBase := ""
	if baseMod := matchingBaseMod(t.fileBaseMods[file], modName); len(t.fileBaseMods[file]) > 0 {
		switch {
		case modName == baseMod:
			inlineBase = ""
		case baseMod == "":
			inlineBase = modName
		case strings.HasPrefix(modName, baseMod+"::"):
			inlineBase = strings.TrimPrefix(modName, baseMod+"::")
		}
	}
	curMod := inlineBase
	for i := 0; i < len(tailSegs); i++ {
		sym := stripRawIdent(tailSegs[i])
		if pf.declaredNames[curMod][sym] {
			nextInline := joinModPath(curMod, sym)
			if i+1 < len(tailSegs) {
				if _, isInlineMod := pf.declaredNames[nextInline]; isInlineMod {
					curMod = nextInline
					continue
				}
			}
			return true
		}
		return false
	}
	return false
}

// resolveModuleTargets finds all declaring files inside `t` for module-relative
// path segments, following pub use re-exports up to a fixed depth.
func (r *resolver) resolveModuleTargets(t *targetTree, segs []string, depth int, seen map[string]bool, requireSymbol bool) []string {
	if t == nil || t.crate == nil || depth > 16 {
		return nil
	}
	normSegs := normalizedSegments(segs)
	key := "m|" + t.crate.dir + "|" + t.rootFile + "|" + boolTag(requireSymbol) + "::" + strings.Join(normSegs, "::")
	if seen[key] {
		return nil
	}
	seen[key] = true

	// Longest module prefix match.
	for prefixLen := len(normSegs); prefixLen >= 0; prefixLen-- {
		modName := strings.Join(normSegs[:prefixLen], "::")
		files := t.modules[modName]
		if len(files) == 0 && prefixLen == 0 && t.rootFile != "" {
			files = []string{t.rootFile}
		}
		if len(files) == 0 {
			continue
		}
		if prefixLen == len(normSegs) {
			return append([]string(nil), files...)
		}
		var out []string
		for rePrefix := len(normSegs) - 1; rePrefix >= prefixLen; rePrefix-- {
			reMod := strings.Join(normSegs[:rePrefix], "::")
			for _, resolved := range r.followModuleReexports(t, reMod, normSegs[rePrefix:], depth, seen, requireSymbol) {
				out = appendUniqueStr(out, resolved)
			}
		}
		if len(out) > 0 {
			for _, file := range files {
				if r.fileDeclaresTail(t, file, modName, normSegs[prefixLen:]) {
					out = appendUniqueStr(out, file)
				}
			}
			return out
		}
		for _, file := range files {
			if !requireSymbol || r.fileDeclaresTail(t, file, modName, normSegs[prefixLen:]) {
				out = appendUniqueStr(out, file)
			}
		}
		return out
	}
	return nil
}

func boolTag(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

func (r *resolver) followModuleReexports(t *targetTree, modName string, tailSegs []string, depth int, seen map[string]bool, requireSymbol bool) []string {
	if len(tailSegs) == 0 {
		return nil
	}
	var out []string
	nextIdent := stripRawIdent(tailSegs[0])
	if reexports := t.reexports[modName]; reexports != nil {
		for _, target := range reexports[nextIdent] {
			tail := append(append([]string(nil), target.segments...), tailSegs[1:]...)
			for _, resolved := range r.resolveModuleTargets(target.target, tail, depth+1, seen, requireSymbol) {
				out = appendUniqueStr(out, resolved)
			}
		}
	}
	for _, wc := range t.wildcards[modName] {
		tail := append(append([]string(nil), wc.segments...), tailSegs...)
		for _, resolved := range r.resolveModuleTargets(wc.target, tail, depth+1, seen, true) {
			out = appendUniqueStr(out, resolved)
		}
	}
	return out
}

func (r *resolver) anyFileDeclaresTail(t *targetTree, files []string, modName string, tailSegs []string) bool {
	for _, file := range files {
		if r.fileDeclaresTail(t, file, modName, tailSegs) {
			return true
		}
	}
	return false
}

func (r *resolver) resolveStdlibReexports(t *targetTree, segs []string, depth int, seen map[string]bool) [][]string {
	if t == nil || t.crate == nil || depth > 16 {
		return nil
	}
	normSegs := normalizedSegments(segs)
	key := "s|" + t.crate.dir + "|" + t.rootFile + "::" + strings.Join(normSegs, "::")
	if seen[key] {
		return nil
	}
	seen[key] = true

	var out [][]string
	for prefixLen := len(normSegs); prefixLen >= 0; prefixLen-- {
		modName := strings.Join(normSegs[:prefixLen], "::")
		if len(t.modules[modName]) == 0 && !t.hasModScope(modName) && (prefixLen != 0 || t.rootFile == "") {
			continue
		}
		for rePrefix := len(normSegs) - 1; rePrefix >= prefixLen; rePrefix-- {
			reMod := strings.Join(normSegs[:rePrefix], "::")
			tailSegs := normSegs[rePrefix:]
			if len(tailSegs) == 0 {
				continue
			}
			nextIdent := tailSegs[0]
			if stdMap := t.stdlibReexports[reMod]; stdMap != nil {
				for _, base := range stdMap[nextIdent] {
					out = appendUniqueSegs(out, append(append([]string(nil), base...), tailSegs[1:]...))
				}
			}
			files := t.modules[modName]
			for _, wc := range t.stdlibWildcards[reMod] {
				if len(wc) == 1 && isKnownStdlibTopModule(wc[0], nextIdent) {
					out = appendUniqueSegs(out, append(append([]string(nil), wc...), tailSegs...))
				}
				if len(wc) >= 2 && (len(files) == 0 || !r.anyFileDeclaresTail(t, files, modName, normSegs[prefixLen:])) {
					out = appendUniqueSegs(out, append(append([]string(nil), wc...), tailSegs...))
				}
			}
			if reexports := t.reexports[reMod]; reexports != nil {
				for _, target := range reexports[nextIdent] {
					tail := append(append([]string(nil), target.segments...), tailSegs[1:]...)
					for _, res := range r.resolveStdlibReexports(target.target, tail, depth+1, seen) {
						out = appendUniqueSegs(out, res)
					}
				}
			}
			for _, wc := range t.wildcards[reMod] {
				tail := append(append([]string(nil), wc.segments...), tailSegs...)
				for _, res := range r.resolveStdlibReexports(wc.target, tail, depth+1, seen) {
					out = appendUniqueSegs(out, res)
				}
			}
		}
		break
	}
	return out
}

func (r *resolver) lookupDep(rel, rootIdent string) (depTarget, bool) {
	c := r.fileCrate[rel]
	if c == nil {
		return depTarget{}, false
	}
	rootIdent = stripRawIdent(rootIdent)
	if aliases := r.fileAliases[rel]; aliases != nil {
		if resolved, ok := aliases[rootIdent]; ok {
			rootIdent = resolved
		}
	}
	dep, ok := c.deps[rootIdent]
	return dep, ok
}

func (r *resolver) classifyAllForRaw(rel string, raw rawImport) []conformance.Import {
	c := r.fileCrate[rel]
	if c == nil {
		c = r.defaultCrate
	}
	ctxs := c.contextsForFile(rel)
	if len(ctxs) == 0 {
		ctxs = []fileModCtx{{target: nil, modPath: c.fileModule[rel]}}
	}

	if raw.kind == rawMod || raw.kind == rawExternCrate {
		return r.classifyInCtx(c, ctxs[0].target, ctxs[0].modPath, rel, raw)
	}

	var out []conformance.Import
	for _, ctx := range ctxs {
		modPath := ctx.modPath
		if (raw.kind == rawUse || raw.kind == rawQualified) && len(raw.inlineModPrefix) > 0 {
			modPath = joinModPath(modPath, strings.Join(normalizedSegments(raw.inlineModPrefix), "::"))
		}
		out = append(out, r.classifyInCtx(c, ctx.target, modPath, rel, raw)...)
	}
	return out
}

func (r *resolver) classifyInCtx(c *crateInfo, origin *targetTree, modPath, rel string, raw rawImport) []conformance.Import {
	switch raw.kind {
	case rawMod:
		targets := r.resolveModFiles(c, rel, raw)
		if len(targets) == 0 {
			return []conformance.Import{{
				Path:  raw.path,
				Line:  raw.line,
				Class: conformance.ImportInternal,
			}}
		}
		out := make([]conformance.Import, 0, len(targets))
		for _, target := range targets {
			out = append(out, internalImport(raw.path, raw.line, target, ""))
		}
		return out

	case rawExternCrate:
		root := normalizeCrateIdent(stripRawIdent(raw.path))
		if root == kwTest {
			if dep, ok := r.lookupDep(rel, root); ok {
				if dep.internalCrate != nil {
					return []conformance.Import{r.internalCrateImport(raw.path, raw.line, dep.internalCrate, nil)}
				}
				return []conformance.Import{{Path: dep.externalName, Line: raw.line, Class: conformance.ImportExternal}}
			}
		}
		if isStdlibRoot(root) {
			return []conformance.Import{{Path: root, Line: raw.line, Class: conformance.ImportStdlib}}
		}
		if dep, ok := r.lookupDep(rel, root); ok {
			if dep.internalCrate != nil {
				return []conformance.Import{r.internalCrateImport(raw.path, raw.line, dep.internalCrate, nil)}
			}
			return []conformance.Import{{Path: dep.externalName, Line: raw.line, Class: conformance.ImportExternal}}
		}
		return []conformance.Import{{Path: raw.path, Line: raw.line, Class: conformance.ImportUnknown}}

	case rawUse, rawQualified:
	}

	segs := normalizedSegments(raw.segments)
	if len(segs) == 0 {
		return nil
	}
	root := segs[0]
	if aliases := r.fileAliases[rel]; aliases != nil && !raw.leadingColonColon {
		if resolved, ok := aliases[root]; ok {
			root = resolved
		}
	}

	// 1. Crate-relative paths (`crate::`, `self::`, `super::`).
	switch root {
	case kwCrate:
		return r.resolveTargetWithStdlib(origin, segs[1:], c.dir, raw.path, raw.line)
	case kwSelf:
		return r.resolveTargetWithStdlib(origin, joinSplitSegments(modPath, segs[1:]), c.dir, raw.path, raw.line)
	case kwSuper:
		parts := splitModPath(modPath)
		rest := segs
		for len(rest) > 0 && rest[0] == kwSuper {
			if len(parts) == 0 {
				return []conformance.Import{{Path: raw.path, Line: raw.line, Class: conformance.ImportInternal}}
			}
			parts = parts[:len(parts)-1]
			rest = rest[1:]
		}
		return r.resolveTargetWithStdlib(origin, append(parts, rest...), c.dir, raw.path, raw.line)
	}

	// 2. Local child/sibling module inside non-root module before deps/stdlib.
	if (raw.kind == rawUse || raw.fromUseAlias) && !raw.leadingColonColon && origin != nil && modPath != "" {
		relSub := joinSplitSegments(modPath, segs)
		minLen := len(splitModPath(modPath)) + 1
		if hasModulePrefix(origin, relSub, minLen) {
			return r.resolveTargetWithStdlib(origin, relSub, c.dir, raw.path, raw.line)
		}
	}

	// 3. Explicit Cargo dep named `test` takes precedence over stdlib `test` root.
	if root == kwTest {
		if dep, ok := r.lookupDep(rel, root); ok {
			return r.resolveDepImport(raw, dep)
		}
	}

	// 4. Rust standard library (`std::`, `core::`, `alloc::`, `proc_macro::`, `test::`).
	if isStdlibRoot(root) {
		return []conformance.Import{{
			Path:  normalizeStdlibPath(root, segs[1:]),
			Line:  raw.line,
			Class: conformance.ImportStdlib,
		}}
	}

	// 5. Current crate referred to by its own library name (e.g. main.rs or tests/*.rs).
	if c.libIdent != "" && root == c.libIdent {
		if lib := c.libraryTarget(); lib != nil {
			return r.resolveTargetWithStdlib(lib, segs[1:], c.dir, raw.path, raw.line)
		}
	}

	// 6. Declared Cargo dependencies (path/workspace internal or registry external).
	if dep, ok := r.lookupDep(rel, root); ok {
		return r.resolveDepImport(raw, dep)
	}

	// 7. Crate-root module in 2018/2021 fixture without `crate::` prefix, or `::mod` in Rust 2015.
	if ((!raw.leadingColonColon && (raw.kind == rawUse || raw.fromUseAlias)) || (raw.leadingColonColon && c.isEdition2015())) && origin != nil {
		if hasModulePrefix(origin, segs, 1) {
			return r.resolveTargetWithStdlib(origin, segs, c.dir, raw.path, raw.line)
		}
	}

	// 8. Wildcard-bound qualified path in scope (`use crate::facade::*; impls::save()`).
	if raw.kind == rawQualified && !raw.leadingColonColon && len(raw.wcScopes) > 0 && origin != nil {
		if out := r.resolveWildcardQualified(c, origin, rel, raw, segs); len(out) > 0 {
			return out
		}
	}

	// 9. Unrecognized root: `use` and explicit `::root::...` are unknown imports;
	// unprefixed inline paths like `OrderStatus::Confirmed` or `Vec::new()` are
	// type/enum paths, not crate imports, so drop them.
	if raw.kind == rawUse || raw.leadingColonColon {
		return []conformance.Import{{
			Path:  raw.path,
			Line:  raw.line,
			Class: conformance.ImportUnknown,
		}}
	}
	return nil
}

func (r *resolver) resolveWildcardQualified(c *crateInfo, origin *targetTree, rel string, raw rawImport, segs []string) []conformance.Import {
	baseMod := ""
	for _, fc := range c.contextsForFile(rel) {
		if fc.target == origin {
			baseMod = fc.modPath
			break
		}
	}
	for _, wc := range raw.wcScopes {
		wcMod := joinModPath(baseMod, strings.Join(normalizedSegments(wc.inlineModPrefix), "::"))
		wcTarget, wcSegs, ok := r.resolveRelativeToTarget(origin, wcMod, rawImport{segments: wc.segments})
		if !ok || wcTarget == nil {
			continue
		}
		probeSegs := append(append([]string(nil), wcSegs...), segs...)
		var out []conformance.Import
		for _, target := range r.resolveModuleTargets(wcTarget, probeSegs, 0, map[string]bool{}, true) {
			out = append(out, internalImport(raw.path, raw.line, target, wcTarget.crate.dir))
		}
		out = appendStdlibReexportImports(out, raw.line, r.resolveStdlibReexports(wcTarget, probeSegs, 0, map[string]bool{}))
		if len(out) > 0 {
			return out
		}
	}
	return nil
}

func appendStdlibReexportImports(out []conformance.Import, line int, reexports [][]string) []conformance.Import {
	for _, stdSegs := range reexports {
		if len(stdSegs) > 0 {
			out = append(out, conformance.Import{
				Path:  normalizeStdlibPath(stdSegs[0], stdSegs[1:]),
				Line:  line,
				Class: conformance.ImportStdlib,
			})
		}
	}
	return out
}

func (r *resolver) resolveDepImport(raw rawImport, dep depTarget) []conformance.Import {
	if dep.internalCrate != nil {
		return r.resolveInternalCrateImports(raw.path, raw.line, dep.internalCrate, normalizedSegments(raw.segments)[1:])
	}
	return []conformance.Import{{
		Path:  dep.externalName,
		Line:  raw.line,
		Class: conformance.ImportExternal,
	}}
}

func (r *resolver) resolveTargetWithStdlib(origin *targetTree, segs []string, fallbackDir, writtenPath string, line int) []conformance.Import {
	targets := r.resolveModuleTargets(origin, segs, 0, map[string]bool{}, false)
	out := make([]conformance.Import, 0, len(targets)+1)
	for _, target := range targets {
		out = append(out, internalImport(writtenPath, line, target, fallbackDir))
	}
	if len(out) == 0 {
		out = append(out, internalImport(writtenPath, line, "", fallbackDir))
	}
	return appendStdlibReexportImports(out, line, r.resolveStdlibReexports(origin, segs, 0, map[string]bool{}))
}

func (r *resolver) resolveInternalCrateImports(writtenPath string, line int, targetCrate *crateInfo, segs []string) []conformance.Import {
	lib := targetCrate.libraryTarget()
	targets := r.resolveModuleTargets(lib, segs, 0, map[string]bool{}, false)
	if len(targets) == 0 {
		targets = []string{targetCrate.libRoot}
	}
	out := make([]conformance.Import, 0, len(targets)+1)
	for _, targetFile := range targets {
		out = append(out, internalImport(writtenPath, line, targetFile, targetCrate.dir))
	}
	return appendStdlibReexportImports(out, line, r.resolveStdlibReexports(lib, segs, 0, map[string]bool{}))
}

func (r *resolver) internalCrateImport(writtenPath string, line int, targetCrate *crateInfo, segs []string) conformance.Import {
	targets := r.resolveModuleTargets(targetCrate.libraryTarget(), segs, 0, map[string]bool{}, false)
	targetFile := ""
	if len(targets) > 0 {
		targetFile = targets[0]
	}
	if targetFile == "" {
		targetFile = targetCrate.libRoot
	}
	return internalImport(writtenPath, line, targetFile, targetCrate.dir)
}

func internalImport(writtenPath string, line int, targetFile, fallbackDir string) conformance.Import {
	targetDir := ""
	if targetFile != "" {
		targetDir = path.Dir(targetFile)
	} else if fallbackDir != "" {
		targetDir = fallbackDir
	}
	return conformance.Import{
		Path:       writtenPath,
		Line:       line,
		Class:      conformance.ImportInternal,
		TargetDir:  targetDir,
		TargetFile: targetFile,
	}
}

// normalizeStdlibPath retains the stdlib root and consecutive lowercase module
// segments so std::io::Error normalizes to std::io while std::fs::read_to_string
// retains std::fs::read_to_string (which matches both std::fs and exact checks).
func normalizeStdlibPath(root string, rest []string) string {
	parts := []string{root}
	for _, seg := range rest {
		if seg == "" {
			continue
		}
		runes := []rune(seg)
		if unicode.IsUpper(runes[0]) {
			break
		}
		parts = append(parts, seg)
	}
	return strings.Join(parts, "::")
}

func containsStr(items []string, target string) bool {
	for _, it := range items {
		if it == target {
			return true
		}
	}
	return false
}
