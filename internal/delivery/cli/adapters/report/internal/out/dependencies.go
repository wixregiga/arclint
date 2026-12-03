package out

import (
	"fmt"
	"strings"

	"github.com/wixregiga/arclint/internal/application"
)

const noneLabel = "none"

// ObservedDependencies prints observed imports, per-runtime context
// terrain, coverage diagnostics, and analysis limitations.
func ObservedDependencies(p *Printer, d *application.ObservedDependencies) {
	p.Printf("\nobserved dependencies: %d imports; %d/%d configured source files analyzed; complete within scan: %t\n",
		len(d.Edges), d.Coverage.FilesWithImports, d.Coverage.SourceFiles, d.Coverage.Complete)
	for _, edge := range d.Edges {
		target := edge.TargetPath
		if target == "" {
			target = edge.Specifier
		}
		p.Printf("  %s:%d → %s [%s; %s]\n", edge.SourcePath, edge.Line, target, edge.Classification, edge.TargetKind)
	}
	for _, rt := range d.Terrain {
		writeRuntimeTerrain(p, rt)
	}
	for _, diagnostic := range d.Diagnostics {
		p.Printf("  %s %s: %s\n", diagnostic.Code, diagnostic.Path, diagnostic.Message)
	}
	for _, limit := range d.Limitations {
		p.Printf("  limit: %s\n", limit)
	}
}

func writeRuntimeTerrain(p *Printer, rt application.RuntimeTerrain) {
	p.Printf("  terrain (%s; %d/%d source files analyzed; complete within scan: %t):\n",
		rt.Runtime, rt.FilesWithImports, rt.SourceFiles, rt.Complete)
	if len(rt.Contexts) == 0 && len(rt.Unattributed.Zones) == 0 && rt.Unattributed.FileCount == 0 {
		p.Println("    context footprints: none")
	} else {
		p.Println("    context footprints:")
		for _, fp := range rt.Contexts {
			p.Printf("      %s: zones %s; roots %s (%s)\n",
				fp.Context, joinOrNone(fp.Zones), joinOrNone(fp.DirectoryRoots), fileCountLabel(fp.FileCount))
		}
		if len(rt.Unattributed.Zones) > 0 || rt.Unattributed.FileCount > 0 {
			p.Printf("      unattributed: zones %s; roots %s (%s)\n",
				joinOrNone(rt.Unattributed.Zones), joinOrNone(rt.Unattributed.DirectoryRoots), fileCountLabel(rt.Unattributed.FileCount))
		}
	}
	if len(rt.ZoneConsumers) == 0 {
		p.Println("    observed internal consumers: none")
		return
	}
	p.Println("    observed internal consumers:")
	for _, zc := range rt.ZoneConsumers {
		p.Printf("      %s: %s\n", zc.Zone, joinOrNone(zc.Consumers))
	}
}

func joinOrNone(items []string) string {
	if len(items) == 0 {
		return noneLabel
	}
	return strings.Join(items, ", ")
}

func fileCountLabel(n int) string {
	if n == 1 {
		return "1 file"
	}
	return fmt.Sprintf("%d files", n)
}
