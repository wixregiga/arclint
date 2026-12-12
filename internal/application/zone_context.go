package application

import (
	"github.com/wixregiga/arclint/internal/domain/conformance"
	"github.com/wixregiga/arclint/internal/domain/rule"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

func zoneNamesContext(zone rule.ZoneName, context string) bool {
	want, err := rule.CaseTerm(context, "flatcase")
	if err != nil {
		return false
	}
	got, err := rule.CaseTerm(string(zone), "flatcase")
	return err == nil && got == want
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
