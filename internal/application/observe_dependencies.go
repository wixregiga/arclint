package application

import (
	"fmt"
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/wixregiga/arclint/internal/domain/conformance"
	"github.com/wixregiga/arclint/internal/domain/rule"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

// ObservedDependencies projects native import facts, not declared permissions or
// Rule outcomes. Directory targets preserve package-granular language resolution.
type ObservedDependencies struct {
	Files       []DependencyFile       `json:"files"`
	Edges       []DependencyImport     `json:"edges"`
	Coverage    DependencyCoverage     `json:"coverage"`
	Diagnostics []DependencyDiagnostic `json:"diagnostics"`
	Limitations []string               `json:"limitations"`
	Terrain     []RuntimeTerrain       `json:"terrain,omitempty"`
}

// RuntimeTerrain summarizes the observed context footprints and zone
// consumers within a single configured source runtime.
type RuntimeTerrain struct {
	Runtime          string              `json:"runtime"`
	SourceFiles      int                 `json:"sourceFiles"`
	FilesWithImports int                 `json:"filesWithImports"`
	Complete         bool                `json:"complete"`
	Contexts         []ContextFootprint  `json:"contexts"`
	Unattributed     UnattributedTerrain `json:"unattributed"`
	ZoneConsumers    []ZoneConsumers     `json:"zoneConsumers"`
}

// ContextFootprint records the active zones and distinct directory roots
// occupied by files affiliated with one bounded context in a runtime.
type ContextFootprint struct {
	Context        string   `json:"context"`
	Zones          []string `json:"zones"`
	DirectoryRoots []string `json:"directoryRoots"`
	FileCount      int      `json:"fileCount"`
}

// UnattributedTerrain records active zones without context affiliation
// and observed source files belonging to no context-affiliated zone.
type UnattributedTerrain struct {
	Zones          []string `json:"zones"`
	DirectoryRoots []string `json:"directoryRoots"`
	FileCount      int      `json:"fileCount"`
}

// ZoneConsumers lists the distinct zones observed importing a zone in
// one runtime as a neutral factual set.
type ZoneConsumers struct {
	Zone      string   `json:"zone"`
	Context   string   `json:"context,omitempty"`
	Consumers []string `json:"consumers"`
}

// DependencyFile describes one observed file and every declared Zone containing it.
type DependencyFile struct {
	Path             string   `json:"path"`
	Zones            []string `json:"zones"`
	Language         string   `json:"language"`
	ImportsAvailable bool     `json:"importsAvailable"`
}

// DependencyImport describes one parsed import with the native resolver’s target precision.
type DependencyImport struct {
	SourcePath     string                  `json:"sourcePath"`
	TargetPath     string                  `json:"targetPath"`
	TargetKind     string                  `json:"targetKind"`
	Specifier      string                  `json:"specifier"`
	Line           int                     `json:"line"`
	Classification conformance.ImportClass `json:"classification"`
	SourceZones    []string                `json:"sourceZones"`
	TargetZones    []string                `json:"targetZones"`
	TargetObserved bool                    `json:"targetObserved"`
}

// DependencyCoverage describes the availability of import facts within the configured scan.
type DependencyCoverage struct {
	Scope         string   `json:"scope"`
	Languages     []string `json:"languages"`
	FilesObserved int      `json:"filesObserved"`
	SourceFiles   int      `json:"sourceFiles"`
	// FilesWithImports counts available import fact sets, including genuine zero-import files.
	FilesWithImports int  `json:"filesWithImports"`
	Complete         bool `json:"complete"`
}

// DependencyDiagnostic describes an observation gap that prevents complete import coverage.
type DependencyDiagnostic struct {
	Path    string `json:"path,omitempty"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func dependenciesOf(facts conformance.Facts, cfg rule.Configured, lang vocab.UbiquitousLanguage) *ObservedDependencies {
	d := &ObservedDependencies{
		Files: []DependencyFile{}, Edges: []DependencyImport{}, Diagnostics: []DependencyDiagnostic{},
		Coverage: DependencyCoverage{Scope: "repository", Languages: []string{}, Complete: true},
		Limitations: []string{
			"Parsed import statements only; not runtime, reflective, or transitive dependencies and not a conformance assessment.",
			"Coverage is limited to configured languages and the repository scan policy; excluded files and directories are not observed.",
			"Directory targets are package resolutions; their Zones are the union of observed files directly in that directory, not exact target-file dependencies.",
		},
	}
	diagnostic := func(file, code, message string) {
		d.Coverage.Complete = false
		d.Diagnostics = append(d.Diagnostics, DependencyDiagnostic{Path: file, Code: code, Message: message})
	}
	enabled := map[rule.Language]bool{}
	for _, language := range cfg.Languages {
		enabled[language] = true
		d.Coverage.Languages = append(d.Coverage.Languages, string(language))
	}
	if len(enabled) == 0 {
		diagnostic("", "NO_LANGUAGES", "No source languages are configured for import observation.")
	}
	if !cfg.Scan.IncludeTestdata {
		d.Limitations = append(d.Limitations, "The scan excludes testdata directories.")
	}
	for _, excluded := range cfg.Scan.Exclude {
		d.Limitations = append(d.Limitations, "Scan exclusion: "+excluded.String())
	}
	files := facts.Files()
	d.Coverage.FilesObserved = len(files)
	for _, file := range files {
		language := rule.LanguageOf(file.Path)
		observed, found := facts.FactsFor(file.Path)
		available := enabled[language] && found && observed.Supports(rule.FactImports)
		d.Files = append(d.Files, DependencyFile{Path: file.Path, Zones: dependencyZoneNames(facts.ZoneOf(file.Path)), Language: string(language), ImportsAvailable: available})
		if !enabled[language] {
			continue
		}
		d.Coverage.SourceFiles++
		if !available {
			message := "The configured language supplied no usable import facts."
			if observed.ParseFailure != "" {
				message = observed.ParseFailure
			}
			diagnostic(file.Path, "IMPORTS_UNAVAILABLE", message)
			continue
		}
		d.Coverage.FilesWithImports++
		for _, imp := range facts.ImportsFor(file.Path) {
			kind, target := imp.Target()
			edge := DependencyImport{
				SourcePath: imp.SourcePath, Specifier: imp.Path, Line: imp.Line,
				Classification: imp.Class, SourceZones: dependencyZoneNames(imp.SourceZones),
				TargetZones: dependencyZoneNames(imp.TargetZones), TargetKind: kind, TargetPath: target, TargetObserved: imp.TargetObserved,
			}
			switch imp.Class {
			case conformance.ImportInternal:
				if target == "" {
					diagnostic(file.Path, "TARGET_UNRESOLVED", "Internal import has no resolved repository target: "+imp.Path)
				} else if !imp.TargetObserved {
					diagnostic(file.Path, "TARGET_NOT_OBSERVED", fmt.Sprintf("Resolved import %s was not observed: %s", kind, target))
				}
			case conformance.ImportUnknown:
				diagnostic(file.Path, "IMPORT_UNKNOWN", "Import classification is unknown: "+imp.Path)
			case conformance.ImportStdlib, conformance.ImportExternal, conformance.ImportCgo:
				// These imports do not have repository targets to observe.
			}
			d.Edges = append(d.Edges, edge)
		}
	}
	d.Terrain = terrainOf(d, cfg, lang)
	return d
}

// terrainOf computes per-runtime context footprints and neutral observed
// zone consumers from declared zones and observed files/edges.
func terrainOf(d *ObservedDependencies, cfg rule.Configured, lang vocab.UbiquitousLanguage) []RuntimeTerrain {
	if len(cfg.Languages) == 0 {
		return nil
	}
	zoneCtx := effectiveZoneContexts(cfg.Zones, lang)
	out := make([]RuntimeTerrain, 0, len(cfg.Languages))
	for _, rt := range cfg.Languages {
		out = append(out, runtimeTerrainOf(d, string(rt), zoneCtx))
	}
	return out
}

func effectiveZoneContexts(zones []rule.Zone, lang vocab.UbiquitousLanguage) map[string]string {
	out := make(map[string]string, len(zones))
	zoneExists := make(map[string]bool, len(zones))
	for _, z := range zones {
		name := string(z.Name())
		zoneExists[name] = true
		if z.Context() != "" {
			out[name] = z.Context()
		}
	}

	exactResolved := make(map[string]bool, len(lang.Contexts))
	for _, ctx := range lang.Contexts {
		if zoneExists[ctx.Name] {
			exactResolved[ctx.Name] = true
			if out[ctx.Name] == "" {
				out[ctx.Name] = ctx.Name
			}
		}
	}

	var unattributed []rule.ZoneName
	for _, z := range zones {
		if out[string(z.Name())] == "" {
			unattributed = append(unattributed, z.Name())
		}
	}

	flatClaims := map[string][]string{}
	for _, ctx := range lang.Contexts {
		if exactResolved[ctx.Name] {
			continue
		}
		matched := conformance.ZonesNamedFor(ctx.Name, unattributed)
		if len(matched) == 1 {
			z := string(matched[0])
			flatClaims[z] = append(flatClaims[z], ctx.Name)
		}
	}
	for z, claims := range flatClaims {
		if len(claims) == 1 {
			out[z] = claims[0]
		}
	}
	return out
}

func runtimeTerrainOf(d *ObservedDependencies, runtime string, zoneCtx map[string]string) RuntimeTerrain {
	rt := RuntimeTerrain{
		Runtime:       runtime,
		Complete:      true,
		Contexts:      []ContextFootprint{},
		ZoneConsumers: []ZoneConsumers{},
	}
	fileSet := map[string]bool{}
	activeZones := map[string]bool{}
	ctxZones := map[string]map[string]bool{}
	ctxFiles := map[string]map[string]bool{}
	unattrZones := map[string]bool{}
	unattrFiles := map[string]bool{}

	for _, f := range d.Files {
		if f.Language != runtime {
			continue
		}
		rt.SourceFiles++
		fileSet[f.Path] = true
		if f.ImportsAvailable {
			rt.FilesWithImports++
		} else {
			rt.Complete = false
		}
		affiliated := false
		for _, z := range f.Zones {
			activeZones[z] = true
			ctx := zoneCtx[z]
			if ctx == "" {
				unattrZones[z] = true
				continue
			}
			affiliated = true
			if ctxZones[ctx] == nil {
				ctxZones[ctx] = map[string]bool{}
				ctxFiles[ctx] = map[string]bool{}
			}
			ctxZones[ctx][z] = true
			ctxFiles[ctx][f.Path] = true
		}
		if !affiliated {
			unattrFiles[f.Path] = true
		}
	}
	for _, diag := range d.Diagnostics {
		if diag.Code == "NO_LANGUAGES" || (diag.Path != "" && fileSet[diag.Path]) {
			rt.Complete = false
			break
		}
	}

	ctxNames := sortedKeys(ctxZones)
	for _, ctx := range ctxNames {
		files := sortedKeys(ctxFiles[ctx])
		rt.Contexts = append(rt.Contexts, ContextFootprint{
			Context:        ctx,
			Zones:          sortedKeys(ctxZones[ctx]),
			DirectoryRoots: directoryRoots(files),
			FileCount:      len(files),
		})
	}
	unattrFileList := sortedKeys(unattrFiles)
	rt.Unattributed = UnattributedTerrain{
		Zones:          sortedKeys(unattrZones),
		DirectoryRoots: directoryRoots(unattrFileList),
		FileCount:      len(unattrFileList),
	}

	consumers := collectZoneConsumers(d.Edges, fileSet, activeZones)
	for _, z := range sortedKeys(activeZones) {
		rt.ZoneConsumers = append(rt.ZoneConsumers, ZoneConsumers{
			Zone:      z,
			Context:   zoneCtx[z],
			Consumers: sortedKeys(consumers[z]),
		})
	}
	return rt
}

func collectZoneConsumers(edges []DependencyImport, fileSet, activeZones map[string]bool) map[string]map[string]bool {
	consumers := map[string]map[string]bool{}
	for _, e := range edges {
		if !fileSet[e.SourcePath] || e.Classification != conformance.ImportInternal || !e.TargetObserved {
			continue
		}
		for _, tz := range e.TargetZones {
			if !activeZones[tz] || slices.Contains(e.SourceZones, tz) {
				continue
			}
			for _, sz := range e.SourceZones {
				if sz == tz || slices.Contains(e.TargetZones, sz) {
					continue
				}
				if consumers[tz] == nil {
					consumers[tz] = map[string]bool{}
				}
				consumers[tz][sz] = true
			}
		}
	}
	return consumers
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func directoryRoots(paths []string) []string {
	if len(paths) == 0 {
		return []string{}
	}
	dirs := map[string]bool{}
	for _, p := range paths {
		dirs[path.Dir(p)] = true
	}
	sorted := sortedKeys(dirs)
	out := make([]string, 0, len(sorted))
	for _, d := range sorted {
		covered := false
		for _, parent := range out {
			if parent != "." && strings.HasPrefix(d, parent+"/") {
				covered = true
				break
			}
		}
		if !covered {
			out = append(out, d)
		}
	}
	return out
}

// This is a wire conversion only; membership is resolved by conformance.Facts.
func dependencyZoneNames(names []rule.ZoneName) []string {
	out := make([]string, len(names))
	for i, name := range names {
		out[i] = string(name)
	}
	return out
}
