package adoption

import (
	"fmt"
	"sort"
	"strings"

	"github.com/wixregiga/arclint/internal/domain/rule"
)

// Binding gives one PatternZone its paths in an adopting repository.
type Binding struct {
	zone  rule.ZoneName
	paths []rule.Glob
}

// NewBinding requires a valid Zone name and at least one path.
func NewBinding(zone rule.ZoneName, paths []rule.Glob) (Binding, error) {
	if _, err := rule.NewZoneName(string(zone)); err != nil {
		return Binding{}, fmt.Errorf("binding: %w", err)
	}
	if len(paths) == 0 {
		return Binding{}, fmt.Errorf("binding %s: at least one path required", zone)
	}
	for _, g := range paths {
		if g.IsZero() {
			return Binding{}, fmt.Errorf("binding %s: unconstructed path", zone)
		}
	}
	return Binding{zone: zone, paths: append([]rule.Glob(nil), paths...)}, nil
}

// Zone is the bound PatternZone's name.
func (b Binding) Zone() rule.ZoneName { return b.zone }

// Paths are the globs the repository gives the Zone.
func (b Binding) Paths() []rule.Glob { return append([]rule.Glob(nil), b.paths...) }

// Bind gives every Zone the Pattern lists its repository paths. Every
// listed Zone must be bound and no Binding may name a Zone the
// Pattern does not list; the result is the concrete Zones, in the
// Pattern's declared order, each carrying the Pattern's description.
func Bind(p rule.Pattern, bindings []Binding) ([]rule.Zone, error) {
	ref := p.Reference()
	if ref.IsZero() {
		return nil, fmt.Errorf("bind: unconstructed pattern")
	}
	byName := map[rule.ZoneName]Binding{}
	for _, b := range bindings {
		if _, dup := byName[b.zone]; dup {
			return nil, fmt.Errorf("pattern %s: zone %q bound twice", ref, b.zone)
		}
		byName[b.zone] = b
	}
	zones := p.Zones()
	declared := map[rule.ZoneName]bool{}
	out := make([]rule.Zone, 0, len(zones))
	var unbound []string
	for _, m := range zones {
		declared[m.Name()] = true
		b, ok := byName[m.Name()]
		if !ok {
			unbound = append(unbound, string(m.Name()))
			continue
		}
		mod, err := rule.NewZone(m.Name(), m.Description(), b.paths)
		if err != nil {
			return nil, fmt.Errorf("pattern %s: %v", ref, err)
		}
		out = append(out, mod)
	}
	if len(unbound) > 0 {
		return nil, fmt.Errorf("pattern %s: unbound zones %s; bind each under extends[].bind", ref, strings.Join(unbound, ", "))
	}
	var unknown []string
	for name := range byName {
		if !declared[name] {
			unknown = append(unknown, string(name))
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return nil, fmt.Errorf("pattern %s: bind names zones the pattern does not list: %s", ref, strings.Join(unknown, ", "))
	}
	return out, nil
}
