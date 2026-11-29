package rust

import (
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"github.com/BurntSushi/toml"

	"github.com/wixregiga/arclint/internal/domain/conformance"
	"github.com/wixregiga/arclint/internal/domain/rule"
)

type rawDep struct {
	pkg       string
	depPath   string
	workspace bool
}

type workspaceInfo struct {
	dir     string
	members []rule.Glob
	exclude []rule.Glob
	deps    map[string]rawDep
}

type depTarget struct {
	internalCrate *crateInfo
	externalName  string
}

type reexportTarget struct {
	target   *targetTree
	segments []string
	wildcard bool
}

type targetTree struct {
	crate         *crateInfo
	rootFile      string
	modules       map[string]string
	reexports     map[string]map[string]reexportTarget
	anonReexports map[string][]reexportTarget
	wildcards     map[string][]reexportTarget
}

func (t *targetTree) hasModScope(modName string) bool {
	if t == nil {
		return false
	}
	if _, ok := t.modules[modName]; ok {
		return true
	}
	return len(t.reexports[modName]) > 0 || len(t.anonReexports[modName]) > 0 || len(t.wildcards[modName]) > 0
}

func newTargetTree(c *crateInfo, rootFile string) *targetTree {
	return &targetTree{
		crate:         c,
		rootFile:      rootFile,
		modules:       map[string]string{},
		reexports:     map[string]map[string]reexportTarget{},
		anonReexports: map[string][]reexportTarget{},
		wildcards:     map[string][]reexportTarget{},
	}
}

type crateInfo struct {
	dir         string
	packageName string
	libIdent    string
	libRoot     string
	binRoots    []string
	deps        map[string]depTarget

	// Separate module trees for the library target (if any) and each binary target
	// so crate-relative lookups resolve within the originating target's tree.
	libTarget  *targetTree
	binTargets []*targetTree
	fileModule map[string]string
	fileTarget map[string]*targetTree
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

type resolver struct {
	files        map[string]bool
	parsed       map[string]parsedFile
	cratesByDir  map[string]*crateInfo
	crates       []*crateInfo
	fileCrate    map[string]*crateInfo
	fileAliases  map[string]map[string]string
	defaultCrate *crateInfo
}

func normalizeCrateIdent(name string) string {
	return strings.ReplaceAll(strings.TrimSpace(name), "-", "_")
}

func newResolver(root string, files []conformance.ObservedFile, parsed map[string]parsedFile) *resolver {
	r := &resolver{
		files:       make(map[string]bool, len(files)),
		parsed:      parsed,
		cratesByDir: map[string]*crateInfo{},
		fileCrate:   map[string]*crateInfo{},
		fileAliases: map[string]map[string]string{},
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
	type pendingCrate struct {
		crate   *crateInfo
		rawDeps map[string]rawDep
	}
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
				dir:     dir,
				members: compileGlobs(doc.wsMembers),
				exclude: compileGlobs(doc.wsExclude),
				deps:    doc.wsDeps,
			})
		}
		if doc.packageName != "" {
			libIdent := normalizeCrateIdent(doc.packageName)
			if doc.libName != "" {
				libIdent = normalizeCrateIdent(doc.libName)
			}
			crate := &crateInfo{
				dir:         dir,
				packageName: doc.packageName,
				libIdent:    libIdent,
				deps:        map[string]depTarget{},
				fileModule:  map[string]string{},
				fileTarget:  map[string]*targetTree{},
			}
			crate.libRoot = r.findLibRoot(dir, doc.libPath)
			crate.binRoots = r.findBinRoots(dir, doc.binPaths)
			r.cratesByDir[dir] = crate
			r.crates = append(r.crates, crate)
			pending = append(pending, &pendingCrate{crate: crate, rawDeps: doc.deps})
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

	// Resolve crate dependencies (path deps, workspace inheritance, external crates).
	for _, pc := range pending {
		ws := enclosingWorkspace(pc.crate.dir, workspaces)
		for localAlias, rd := range pc.rawDeps {
			pc.crate.deps[localAlias] = r.resolveDepTarget(pc.crate.dir, localAlias, rd, ws)
		}
	}

	// Synthesize an implicit fallback crate if no Cargo.toml exists.
	r.defaultCrate = &crateInfo{
		dir:        "",
		libIdent:   "",
		deps:       map[string]depTarget{},
		fileModule: map[string]string{},
		fileTarget: map[string]*targetTree{},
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
		r.buildModuleTree(c)
	}
	r.buildModuleTree(r.defaultCrate)
	for _, c := range r.crates {
		r.collectReexports(c)
	}
	r.collectReexports(r.defaultCrate)
	return r
}

type parsedCargo struct {
	hasWorkspace bool
	wsMembers    []string
	wsExclude    []string
	wsDeps       map[string]rawDep
	packageName  string
	libName      string
	libPath      string
	binPaths     []string
	deps         map[string]rawDep
}

func parseCargoTOML(data []byte) (parsedCargo, bool) {
	var raw map[string]any
	if err := toml.Unmarshal(data, &raw); err != nil {
		return parsedCargo{}, false
	}
	var out parsedCargo
	out.deps = map[string]rawDep{}
	out.wsDeps = map[string]rawDep{}

	if pkg, ok := raw["package"].(map[string]any); ok {
		if name, ok := pkg["name"].(string); ok {
			out.packageName = strings.TrimSpace(name)
		}
	}
	if lib, ok := raw["lib"].(map[string]any); ok {
		if name, ok := lib["name"].(string); ok {
			out.libName = strings.TrimSpace(name)
		}
		if p, ok := lib["path"].(string); ok {
			out.libPath = strings.TrimSpace(p)
		}
	}
	if bins, ok := raw["bin"].([]map[string]any); ok {
		for _, b := range bins {
			if p, ok := b["path"].(string); ok && strings.TrimSpace(p) != "" {
				out.binPaths = append(out.binPaths, strings.TrimSpace(p))
			}
		}
	}
	if binsAny, ok := raw["bin"].([]any); ok {
		for _, item := range binsAny {
			if b, ok := item.(map[string]any); ok {
				if p, ok := b["path"].(string); ok && strings.TrimSpace(p) != "" {
					out.binPaths = append(out.binPaths, strings.TrimSpace(p))
				}
			}
		}
	}

	if ws, ok := raw["workspace"].(map[string]any); ok {
		out.hasWorkspace = true
		out.wsMembers = stringSliceField(ws["members"])
		out.wsExclude = stringSliceField(ws["exclude"])
		if depsMap, ok := ws["dependencies"].(map[string]any); ok {
			readDepTable(depsMap, out.wsDeps)
		}
	}

	for _, key := range []string{"dependencies", "dev-dependencies", "build-dependencies"} {
		if tbl, ok := raw[key].(map[string]any); ok {
			readDepTable(tbl, out.deps)
		}
	}
	if targets, ok := raw["target"].(map[string]any); ok {
		for _, tVal := range targets {
			tMap, ok := tVal.(map[string]any)
			if !ok {
				continue
			}
			for _, key := range []string{"dependencies", "dev-dependencies", "build-dependencies"} {
				if tbl, ok := tMap[key].(map[string]any); ok {
					readDepTable(tbl, out.deps)
				}
			}
		}
	}
	return out, true
}

func stringSliceField(v any) []string {
	items, ok := v.([]any)
	if !ok {
		if strs, ok := v.([]string); ok {
			return strs
		}
		return nil
	}
	out := make([]string, 0, len(items))
	for _, it := range items {
		if s, ok := it.(string); ok && strings.TrimSpace(s) != "" {
			out = append(out, strings.TrimSpace(s))
		}
	}
	return out
}

func readDepTable(tbl map[string]any, dst map[string]rawDep) {
	for key, val := range tbl {
		ident := normalizeCrateIdent(key)
		if ident == "" {
			continue
		}
		rd := rawDep{}
		if m, ok := val.(map[string]any); ok {
			if p, ok := m["package"].(string); ok {
				rd.pkg = strings.TrimSpace(p)
			}
			if p, ok := m["path"].(string); ok {
				rd.depPath = filepath.ToSlash(strings.TrimSpace(p))
			}
			if ws, ok := m["workspace"].(bool); ok {
				rd.workspace = ws
			}
		}
		// Keep a path-based entry if we encounter the same crate in multiple tables.
		if existing, exists := dst[ident]; exists && existing.depPath != "" && rd.depPath == "" {
			continue
		}
		dst[ident] = rd
	}
}

func compileGlobs(patterns []string) []rule.Glob {
	var out []rule.Glob
	for _, p := range patterns {
		p = strings.TrimSuffix(filepath.ToSlash(strings.TrimSpace(p)), "/")
		if p == "" {
			continue
		}
		g, err := rule.NewGlob(p)
		if err == nil {
			out = append(out, g)
		}
	}
	return out
}

func enclosingWorkspace(crateDir string, workspaces []*workspaceInfo) *workspaceInfo {
	var best *workspaceInfo
	for _, ws := range workspaces {
		rel := crateDir
		if ws.dir != "" {
			if crateDir != ws.dir && !strings.HasPrefix(crateDir, ws.dir+"/") {
				continue
			}
			rel = strings.TrimPrefix(crateDir, ws.dir+"/")
			if crateDir == ws.dir {
				rel = "."
			}
		}
		if rel == "." || workspaceMatches(rel, ws.members, ws.exclude) {
			if best == nil || len(ws.dir) > len(best.dir) {
				best = ws
			}
		}
	}
	return best
}

func workspaceMatches(rel string, members, exclude []rule.Glob) bool {
	for _, ex := range exclude {
		if ex.Match(rel) {
			return false
		}
	}
	for _, m := range members {
		if m.Match(rel) {
			return true
		}
	}
	return false
}

func (r *resolver) resolveDepTarget(crateDir, localAlias string, rd rawDep, ws *workspaceInfo) depTarget {
	baseDir := crateDir
	effective := rd
	if rd.workspace && ws != nil {
		if wsDep, ok := ws.deps[localAlias]; ok {
			baseDir = ws.dir
			effective = wsDep
			if rd.pkg != "" {
				effective.pkg = rd.pkg
			}
		}
	}
	if effective.depPath != "" {
		joined := path.Clean(path.Join(baseDir, effective.depPath))
		if joined == "." {
			joined = ""
		}
		if target, ok := r.cratesByDir[joined]; ok {
			return depTarget{internalCrate: target}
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
					return depTarget{internalCrate: c}
				}
			}
		}
	}
	return depTarget{externalName: normPkg}
}

func joinRepoRel(dir, rel string) string {
	rel = filepath.ToSlash(strings.TrimPrefix(rel, "./"))
	if dir == "" {
		return path.Clean(rel)
	}
	return path.Clean(path.Join(dir, rel))
}

func (r *resolver) findLibRoot(dir, explicit string) string {
	if explicit != "" {
		p := joinRepoRel(dir, explicit)
		if r.files[p] {
			return p
		}
	}
	p := joinRepoRel(dir, "src/lib.rs")
	if r.files[p] {
		return p
	}
	return ""
}

func (r *resolver) findBinRoots(dir string, explicit []string) []string {
	seen := map[string]bool{}
	var roots []string
	add := func(p string) {
		if p != "" && r.files[p] && !seen[p] {
			seen[p] = true
			roots = append(roots, p)
		}
	}
	for _, e := range explicit {
		add(joinRepoRel(dir, e))
	}
	add(joinRepoRel(dir, "src/main.rs"))
	binPrefix := joinRepoRel(dir, "src/bin") + "/"
	for f := range r.files {
		if strings.HasPrefix(f, binPrefix) && strings.HasSuffix(f, ".rs") {
			rest := strings.TrimPrefix(f, binPrefix)
			if !strings.Contains(rest, "/") || strings.HasSuffix(rest, "/main.rs") {
				add(f)
			}
		}
	}
	sort.Strings(roots)
	return roots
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
		name := normalizeCrateIdent(ex.path)
		if ex.alias != "" {
			aliases[ex.alias] = name
		}
	}
	if len(aliases) > 0 {
		r.fileAliases[rel] = aliases
	}
}

func (r *resolver) buildModuleTree(c *crateInfo) {
	if c.libRoot != "" {
		c.libTarget = newTargetTree(c, c.libRoot)
		r.walkModTree(c.libTarget, c.libRoot, "", map[string]bool{})
	}
	for _, binRoot := range c.binRoots {
		bt := newTargetTree(c, binRoot)
		c.binTargets = append(c.binTargets, bt)
		r.walkModTree(bt, binRoot, "", map[string]bool{})
	}
	// Directory-based fallback for files not reached from lib/bin roots
	// (e.g., partial fixtures without lib.rs or standalone files).
	srcPrefix := joinRepoRel(c.dir, "src")
	var fallback *targetTree
	for f, fc := range r.fileCrate {
		if fc != c {
			continue
		}
		if _, seen := c.fileModule[f]; seen {
			continue
		}
		if fallback == nil {
			fallback = c.selectFallbackTarget()
		}
		modPath := fallbackModulePath(c.dir, srcPrefix, f)
		if modPath != "" {
			if _, exists := fallback.modules[modPath]; !exists {
				fallback.modules[modPath] = f
			}
		}
		c.fileModule[f] = modPath
		c.fileTarget[f] = fallback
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

func (r *resolver) walkModTree(t *targetTree, file, modPath string, visited map[string]bool) {
	if visited[file] {
		return
	}
	visited[file] = true
	if _, exists := t.modules[modPath]; !exists {
		t.modules[modPath] = file
	}
	if _, exists := t.crate.fileModule[file]; !exists {
		t.crate.fileModule[file] = modPath
	}
	if _, exists := t.crate.fileTarget[file]; !exists {
		t.crate.fileTarget[file] = t
	}

	pf := r.parsed[file]
	for _, m := range pf.mods {
		childPath := r.resolveModFile(t.crate, file, m)
		if childPath == "" {
			continue
		}
		childMod := joinModSegments(modPath, m.inlineModPrefix, m.path)
		r.walkModTree(t, childPath, childMod, visited)
	}
}

func joinModSegments(base string, inlinePrefix []string, name string) string {
	var parts []string
	if base != "" {
		parts = append(parts, base)
	}
	parts = append(parts, inlinePrefix...)
	parts = append(parts, name)
	return strings.Join(parts, "::")
}

func (r *resolver) resolveModFile(c *crateInfo, parentFile string, m rawImport) string {
	parentDir := path.Dir(parentFile)
	if parentDir == "." {
		parentDir = ""
	}
	inlineSub := strings.Join(m.inlineModPrefix, "/")
	if m.attrPath != "" {
		base := parentDir
		if inlineSub != "" {
			base = joinRepoRel(base, inlineSub)
		}
		cand := joinRepoRel(base, m.attrPath)
		if r.files[cand] {
			return cand
		}
		return ""
	}

	var searchDir string
	baseName := path.Base(parentFile)
	isRoot := parentFile == c.libRoot || containsStr(c.binRoots, parentFile)
	if isRoot || baseName == "mod.rs" {
		searchDir = parentDir
	} else {
		stem := strings.TrimSuffix(baseName, ".rs")
		searchDir = joinRepoRel(parentDir, stem)
	}
	if inlineSub != "" {
		searchDir = joinRepoRel(searchDir, inlineSub)
	}
	direct := joinRepoRel(searchDir, m.path+".rs")
	if r.files[direct] {
		return direct
	}
	modRs := joinRepoRel(searchDir, m.path+"/mod.rs")
	if r.files[modRs] {
		return modRs
	}
	return ""
}

func (r *resolver) collectReexports(c *crateInfo) {
	for file, pf := range r.parsed {
		if r.fileCrate[file] != c {
			continue
		}
		modPath, ok := c.fileModule[file]
		if !ok {
			continue
		}
		origin := c.targetForFile(file)
		if origin == nil {
			continue
		}
		for _, u := range pf.uses {
			if !u.exported || u.blockLocal || len(u.segments) == 0 {
				continue
			}
			useMod := joinModPath(modPath, strings.Join(u.inlineModPrefix, "::"))
			target, resolvedSegs, ok := r.resolveRelativeToTarget(origin, useMod, u)
			if !ok {
				continue
			}
			if u.wildcard {
				origin.wildcards[useMod] = append(origin.wildcards[useMod], reexportTarget{
					target:   target,
					segments: resolvedSegs,
					wildcard: true,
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
			bindName := u.alias
			if bindName == "" {
				bindName = u.segments[len(u.segments)-1]
			}
			if origin.reexports[useMod] == nil {
				origin.reexports[useMod] = map[string]reexportTarget{}
			}
			origin.reexports[useMod][bindName] = reexportTarget{
				target:   target,
				segments: resolvedSegs,
			}
		}
	}
}

// resolveRelativeToTarget translates a path inside `modPath` of `origin`
// into `(targetTree, segmentsFromTargetRoot)`.
func (r *resolver) resolveRelativeToTarget(origin *targetTree, modPath string, u rawImport) (*targetTree, []string, bool) {
	if origin == nil || origin.crate == nil || len(u.segments) == 0 {
		return nil, nil, false
	}
	c := origin.crate
	segs := u.segments
	root := segs[0]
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
		if dep, ok := c.deps[root]; ok && dep.internalCrate != nil {
			lib := dep.internalCrate.libraryTarget()
			return lib, segs[1:], lib != nil
		}
		// Unprefixed module path inside the same target (e.g. `pub use domain::Order;`
		// in Rust 2018+ or `mod domain;` submodule).
		if modPath != "" {
			sub := joinSplitSegments(modPath, segs)
			minLen := len(splitModPath(modPath)) + 1
			if hasModulePrefix(origin, sub, minLen) {
				return origin, sub, true
			}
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
	out = append(out, tail...)
	return out
}

// resolveModuleTarget finds the declaring file inside `t` for module-relative
// path segments, following pub use re-exports up to a fixed depth.
func (r *resolver) resolveModuleTarget(t *targetTree, segs []string, depth int, seen map[string]bool) string {
	if t == nil || t.crate == nil || depth > 16 {
		return ""
	}
	key := t.crate.dir + "|" + t.rootFile + "::" + strings.Join(segs, "::")
	if seen[key] {
		return ""
	}
	seen[key] = true

	// Longest module prefix match.
	for prefixLen := len(segs); prefixLen >= 0; prefixLen-- {
		modName := strings.Join(segs[:prefixLen], "::")
		file, hasMod := t.modules[modName]
		if !hasMod && prefixLen == 0 && t.rootFile != "" {
			file = t.rootFile
			hasMod = true
		}
		if !hasMod {
			continue
		}
		if prefixLen == len(segs) {
			return file
		}
		for rePrefix := len(segs) - 1; rePrefix >= prefixLen; rePrefix-- {
			reMod := strings.Join(segs[:rePrefix], "::")
			if resolved := r.followModuleReexport(t, reMod, segs[rePrefix:], depth, seen); resolved != "" {
				return resolved
			}
		}
		return file
	}
	return ""
}

func (r *resolver) followModuleReexport(t *targetTree, modName string, tailSegs []string, depth int, seen map[string]bool) string {
	if len(tailSegs) == 0 {
		return ""
	}
	nextIdent := tailSegs[0]
	if reexports := t.reexports[modName]; reexports != nil {
		if target, ok := reexports[nextIdent]; ok {
			tail := append(append([]string(nil), target.segments...), tailSegs[1:]...)
			if resolved := r.resolveModuleTarget(target.target, tail, depth+1, seen); resolved != "" {
				return resolved
			}
		}
	}
	for _, wc := range t.wildcards[modName] {
		tail := append(append([]string(nil), wc.segments...), tailSegs...)
		if resolved := r.resolveModuleTarget(wc.target, tail, depth+1, seen); resolved != "" {
			return resolved
		}
	}
	return ""
}

func (r *resolver) lookupDep(rel, rootIdent string) (depTarget, bool) {
	c := r.fileCrate[rel]
	if c == nil {
		return depTarget{}, false
	}
	if aliases := r.fileAliases[rel]; aliases != nil {
		if resolved, ok := aliases[rootIdent]; ok {
			rootIdent = resolved
		}
	}
	dep, ok := c.deps[rootIdent]
	return dep, ok
}

func (r *resolver) classify(rel string, raw rawImport) (conformance.Import, bool) {
	c := r.fileCrate[rel]
	if c == nil {
		c = r.defaultCrate
	}
	origin := c.targetForFile(rel)
	modPath := c.fileModule[rel]
	if (raw.kind == rawUse || raw.kind == rawQualified) && len(raw.inlineModPrefix) > 0 {
		modPath = joinModPath(modPath, strings.Join(raw.inlineModPrefix, "::"))
	}

	switch raw.kind {
	case rawMod:
		target := r.resolveModFile(c, rel, raw)
		imp := conformance.Import{
			Path:       raw.path,
			Line:       raw.line,
			Class:      conformance.ImportInternal,
			TargetFile: target,
		}
		if target != "" {
			imp.TargetDir = path.Dir(target)
		}
		return imp, true

	case rawExternCrate:
		root := normalizeCrateIdent(raw.path)
		if isStdlibRoot(root) {
			return conformance.Import{Path: root, Line: raw.line, Class: conformance.ImportStdlib}, true
		}
		if dep, ok := c.deps[root]; ok {
			if dep.internalCrate != nil {
				return r.internalCrateImport(raw.path, raw.line, dep.internalCrate, nil), true
			}
			return conformance.Import{Path: dep.externalName, Line: raw.line, Class: conformance.ImportExternal}, true
		}
		return conformance.Import{Path: raw.path, Line: raw.line, Class: conformance.ImportUnknown}, true

	case rawUse, rawQualified:
		// Shared path resolution continues below.
	}

	segs := raw.segments
	if len(segs) == 0 {
		return conformance.Import{}, false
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
		target := r.resolveModuleTarget(origin, segs[1:], 0, map[string]bool{})
		return internalImport(raw.path, raw.line, target, c.dir), true
	case kwSelf:
		target := r.resolveModuleTarget(origin, joinSplitSegments(modPath, segs[1:]), 0, map[string]bool{})
		return internalImport(raw.path, raw.line, target, c.dir), true
	case kwSuper:
		parts := splitModPath(modPath)
		rest := segs
		for len(rest) > 0 && rest[0] == kwSuper {
			if len(parts) == 0 {
				return conformance.Import{Path: raw.path, Line: raw.line, Class: conformance.ImportInternal}, true
			}
			parts = parts[:len(parts)-1]
			rest = rest[1:]
		}
		target := r.resolveModuleTarget(origin, append(parts, rest...), 0, map[string]bool{})
		return internalImport(raw.path, raw.line, target, c.dir), true
	}

	// 2. Rust standard library (`std::`, `core::`, `alloc::`, `proc_macro::`, `test::`).
	if isStdlibRoot(root) {
		return conformance.Import{
			Path:  normalizeStdlibPath(root, segs[1:]),
			Line:  raw.line,
			Class: conformance.ImportStdlib,
		}, true
	}

	// 3. Current crate referred to by its own library name (e.g. main.rs or tests/*.rs).
	if c.libIdent != "" && root == c.libIdent {
		if lib := c.libraryTarget(); lib != nil {
			target := r.resolveModuleTarget(lib, segs[1:], 0, map[string]bool{})
			return internalImport(raw.path, raw.line, target, c.dir), true
		}
	}

	// 4. Declared Cargo dependencies (path/workspace internal or registry external).
	if dep, ok := r.lookupDep(rel, root); ok {
		if dep.internalCrate != nil {
			return r.internalCrateImport(raw.path, raw.line, dep.internalCrate, segs[1:]), true
		}
		return conformance.Import{
			Path:  dep.externalName,
			Line:  raw.line,
			Class: conformance.ImportExternal,
		}, true
	}

	// 5. In Rust `use foo::bar` in a non-root module can refer to a sibling/child
	// module path (e.g. `use crate_mod::item` or 2015-style submodule use).
	if raw.kind == rawUse && !raw.leadingColonColon && origin != nil {
		if modPath != "" {
			relSub := joinSplitSegments(modPath, segs)
			minLen := len(splitModPath(modPath)) + 1
			if hasModulePrefix(origin, relSub, minLen) {
				target := r.resolveModuleTarget(origin, relSub, 0, map[string]bool{})
				return internalImport(raw.path, raw.line, target, c.dir), true
			}
		}
		// Or crate-root module in 2018/2021 fixture without `crate::` prefix.
		if hasModulePrefix(origin, segs, 1) {
			target := r.resolveModuleTarget(origin, segs, 0, map[string]bool{})
			return internalImport(raw.path, raw.line, target, c.dir), true
		}
	}

	// 6. Unrecognized root: `use` and explicit `::root::...` are unknown imports;
	// unprefixed inline paths like `OrderStatus::Confirmed` or `Vec::new()` are
	// type/enum paths, not crate imports, so drop them.
	if raw.kind == rawUse || raw.leadingColonColon {
		return conformance.Import{
			Path:  raw.path,
			Line:  raw.line,
			Class: conformance.ImportUnknown,
		}, true
	}
	return conformance.Import{}, false
}

func (r *resolver) internalCrateImport(writtenPath string, line int, targetCrate *crateInfo, segs []string) conformance.Import {
	targetFile := r.resolveModuleTarget(targetCrate.libraryTarget(), segs, 0, map[string]bool{})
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

func containsStr(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}
