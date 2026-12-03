package rule

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/wixregiga/arclint/internal/domain/vocab"
)

var contextNamePattern = regexp.MustCompile(vocab.ContextNamePattern)

// ZoneName is the non-empty repository-local name of a Zone.
type ZoneName string

// NewZoneName validates a Zone name.
func NewZoneName(s string) (ZoneName, error) {
	m := ZoneName(s)
	if err := m.validate(); err != nil {
		return "", err
	}
	return m, nil
}

func (m ZoneName) validate() error {
	if m == "" {
		return errors.New("zone name: empty")
	}
	for _, r := range string(m) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '_', r == '-':
		default:
			return fmt.Errorf("zone name %q: contains %q (allowed: a-z 0-9 _ -)", string(m), r)
		}
	}
	return nil
}

func (m ZoneName) String() string { return string(m) }

// Zone is a named logical grouping of Files and Folders, defined by
// the Pattern Consumer through membership globs. Zones may overlap;
// membership does not imply exclusive ownership.
type Zone struct {
	name        ZoneName
	description string
	paths       []Glob
	context     string
}

// NewZone requires a valid name and at least one membership selector.
func NewZone(name ZoneName, description string, paths []Glob) (Zone, error) {
	if err := name.validate(); err != nil {
		return Zone{}, err
	}
	if len(paths) == 0 {
		return Zone{}, fmt.Errorf("zone %q: no membership selector", name)
	}
	for _, g := range paths {
		if g.IsZero() {
			return Zone{}, fmt.Errorf("zone %q: unconstructed membership glob", name)
		}
	}
	return Zone{
		name: name, description: description,
		paths: append([]Glob(nil), paths...),
	}, nil
}

// Name returns the repository-local Zone name.
func (m Zone) Name() ZoneName { return m.name }

// Description returns the authoring description, possibly empty.
func (m Zone) Description() string { return m.description }

// Paths returns the membership selectors.
func (m Zone) Paths() []Glob { return append([]Glob(nil), m.paths...) }

// Context returns the affiliated bounded context id, or empty when none.
func (m Zone) Context() string { return m.context }

// WithContext affiliates this Zone with one bounded context id.
func (m Zone) WithContext(context string) (Zone, error) {
	if context == "" {
		return Zone{}, fmt.Errorf("zone %q: context name is empty", m.name)
	}
	if !contextNamePattern.MatchString(context) {
		return Zone{}, fmt.Errorf("zone %q: context %q must be lowercase, starting with a letter, then letters, digits, _ or -", m.name, context)
	}
	m.context = context
	return m, nil
}

// ValidateContext checks that an affiliated context matches a recorded
// bounded context and does not contradict a ZoneName named for another
// bounded context when a domain recording is present.
func (m Zone) ValidateContext(lang vocab.UbiquitousLanguage) error {
	if m.context == "" || (lang.Project == "" && lang.Empty()) {
		return nil
	}
	if _, ok := lang.Context(m.context); !ok {
		recorded := lang.ContextNames()
		if len(recorded) == 0 {
			return fmt.Errorf("zone %q: context %q is not a recorded bounded context (none recorded yet)", m.name, m.context)
		}
		return fmt.Errorf("zone %q: context %q is not a recorded bounded context (recorded: %s)", m.name, m.context, strings.Join(recorded, ", "))
	}
	if _, exact := lang.Context(string(m.name)); exact {
		if string(m.name) != m.context {
			return fmt.Errorf("zone %q: zone name matches bounded context %q and cannot declare context %q", m.name, m.name, m.context)
		}
		return nil
	}
	if zoneFlat, err := CaseTerm(string(m.name), "flatcase"); err == nil {
		for _, ctx := range lang.Contexts {
			if ctx.Name == m.context {
				continue
			}
			ctxFlat, err := CaseTerm(ctx.Name, "flatcase")
			if err == nil && ctxFlat == zoneFlat {
				return fmt.Errorf("zone %q: zone name spells bounded context %q and cannot declare context %q", m.name, ctx.Name, m.context)
			}
		}
	}
	return nil
}

// Contains determines membership of a repo-relative file path: a
// selector matches the path directly, or names a directory whose whole
// subtree belongs to the Zone.
func (m Zone) Contains(path string) bool {
	for _, g := range m.paths {
		if g.MatchesSubtree(path) {
			return true
		}
	}
	return false
}
