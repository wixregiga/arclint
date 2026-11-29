package rust

import (
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/wixregiga/arclint/internal/domain/rule"
)

type rawDep struct {
	pkg       string
	depPath   string
	workspace bool
}

type workspaceInfo struct {
	dir             string
	members         []rule.Glob
	exclude         []rule.Glob
	deps            map[string]rawDep
	pkgEdition      string
	implicitMembers map[string]bool
}

type parsedCargo struct {
	hasWorkspace bool
	wsMembers    []string
	wsExclude    []string
	wsDeps       map[string]rawDep
	wsPkgEdition string
	packageName  string
	edition      string
	wsEdition    bool
	libName      string
	libPath      string
	targetPaths  []string
	deps         map[string]rawDep
}

type pendingCrate struct {
	crate     *crateInfo
	rawDeps   map[string]rawDep
	wsEdition bool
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
		switch ed := pkg["edition"].(type) {
		case string:
			out.edition = strings.TrimSpace(ed)
		case map[string]any:
			if ws, ok := ed["workspace"].(bool); ok && ws {
				out.wsEdition = true
			}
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
	for _, key := range []string{"bin", "example", "test", "bench"} {
		out.targetPaths = append(out.targetPaths, targetTablePaths(raw[key])...)
	}

	if ws, ok := raw["workspace"].(map[string]any); ok {
		out.hasWorkspace = true
		out.wsMembers = stringSliceField(ws["members"])
		out.wsExclude = stringSliceField(ws["exclude"])
		if depsMap, ok := ws["dependencies"].(map[string]any); ok {
			readDepTable(depsMap, out.wsDeps)
		}
		if wp, ok := ws["package"].(map[string]any); ok {
			if ed, ok := wp["edition"].(string); ok {
				out.wsPkgEdition = strings.TrimSpace(ed)
			}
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

func targetTablePaths(v any) []string {
	var paths []string
	switch items := v.(type) {
	case []map[string]any:
		for _, item := range items {
			if p, ok := item["path"].(string); ok && strings.TrimSpace(p) != "" {
				paths = append(paths, strings.TrimSpace(p))
			}
		}
	case []any:
		for _, raw := range items {
			if item, ok := raw.(map[string]any); ok {
				if p, ok := item["path"].(string); ok && strings.TrimSpace(p) != "" {
					paths = append(paths, strings.TrimSpace(p))
				}
			}
		}
	}
	return paths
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
		if g, err := rule.NewGlob(p); err == nil {
			out = append(out, g)
		}
	}
	return out
}

func relWithinDir(wsDir, crateDir string) (string, bool) {
	if wsDir == "" {
		if crateDir == "" {
			return ".", true
		}
		return crateDir, true
	}
	if crateDir == wsDir {
		return ".", true
	}
	if strings.HasPrefix(crateDir, wsDir+"/") {
		return strings.TrimPrefix(crateDir, wsDir+"/"), true
	}
	return "", false
}

func isExcludedFromWorkspace(rel string, exclude []rule.Glob) bool {
	for _, ex := range exclude {
		if ex.Match(rel) {
			return true
		}
	}
	return false
}

func workspaceMatches(rel string, members, exclude []rule.Glob) bool {
	if isExcludedFromWorkspace(rel, exclude) {
		return false
	}
	for _, m := range members {
		if m.Match(rel) {
			return true
		}
	}
	return false
}

func populateImplicitWorkspaceMembers(workspaces []*workspaceInfo, cratesByDir map[string]*crateInfo, pending []*pendingCrate) {
	depsByDir := make(map[string]map[string]rawDep, len(pending))
	for _, pc := range pending {
		depsByDir[pc.crate.dir] = pc.rawDeps
	}
	for _, ws := range workspaces {
		ws.implicitMembers = map[string]bool{}
		var queue []string
		seen := map[string]bool{}
		for _, pc := range pending {
			rel, inside := relWithinDir(ws.dir, pc.crate.dir)
			if !inside {
				continue
			}
			if rel == "." || workspaceMatches(rel, ws.members, ws.exclude) {
				seen[pc.crate.dir] = true
				queue = append(queue, pc.crate.dir)
			}
		}
		for len(queue) > 0 {
			curDir := queue[0]
			queue = queue[1:]
			for localAlias, rd := range depsByDir[curDir] {
				baseDir := curDir
				depPath := rd.depPath
				if rd.workspace {
					lookupKey := localAlias
					if rd.pkg != "" {
						lookupKey = normalizeCrateIdent(rd.pkg)
					}
					if wsDep, ok := ws.deps[lookupKey]; ok && wsDep.depPath != "" {
						baseDir = ws.dir
						depPath = wsDep.depPath
					}
				}
				if depPath == "" {
					continue
				}
				joined := path.Clean(path.Join(baseDir, depPath))
				if joined == "." {
					joined = ""
				}
				if _, exists := cratesByDir[joined]; !exists || seen[joined] {
					continue
				}
				rel, inside := relWithinDir(ws.dir, joined)
				if !inside || (rel != "." && isExcludedFromWorkspace(rel, ws.exclude)) {
					continue
				}
				seen[joined] = true
				ws.implicitMembers[joined] = true
				queue = append(queue, joined)
			}
		}
	}
}

func enclosingWorkspace(crateDir string, workspaces []*workspaceInfo) *workspaceInfo {
	var best *workspaceInfo
	for _, ws := range workspaces {
		rel, inside := relWithinDir(ws.dir, crateDir)
		if !inside {
			continue
		}
		if rel == "." || ws.implicitMembers[crateDir] || workspaceMatches(rel, ws.members, ws.exclude) {
			if best == nil || len(ws.dir) > len(best.dir) {
				best = ws
			}
		}
	}
	return best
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
	for _, subdir := range []string{"src/bin", "examples", "tests", "benches"} {
		prefix := joinRepoRel(dir, subdir) + "/"
		for f := range r.files {
			if strings.HasPrefix(f, prefix) && strings.HasSuffix(f, ".rs") {
				rest := strings.TrimPrefix(f, prefix)
				if !strings.Contains(rest, "/") || strings.HasSuffix(rest, "/main.rs") {
					add(f)
				}
			}
		}
	}
	sort.Strings(roots)
	return roots
}
