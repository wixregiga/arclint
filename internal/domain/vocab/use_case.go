package vocab

import (
	"fmt"
	"slices"
	"strings"
)

type UseCase struct {
	Name       string
	Definition string
	StartedBy  string
	DecidedBy  string
	Changes    []string
	Reads      []string
	Line       int
}

func (u UseCase) Uses() []string {
	out := make([]string, 0, len(u.Changes)+len(u.Reads))
	for _, name := range slices.Concat(u.Changes, u.Reads) {
		if !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}

const (
	invariantUseCaseOwnAggregates = "usecase/changes-and-reads-its-own-aggregates"
	invariantUseCaseOwnService    = "usecase/decided-by-its-own-service"
)

func (u UseCase) validate(c BoundedContext) error {
	if err := requireDefinition(u.Line, "use case", u.Name, u.Definition); err != nil {
		return err
	}
	if err := u.ensureChangesAndReadsItsOwnAggregates(c); err != nil {
		return err
	}
	return u.ensureDecidedByItsOwnService(c)
}

func (u UseCase) ensureChangesAndReadsItsOwnAggregates(c BoundedContext) error {
	listed := map[string]string{}
	for _, l := range []struct {
		prop  string
		names []string
	}{{propChanges, u.Changes}, {propReads, u.Reads}} {
		for _, name := range l.names {
			if err := requireName(u.Line, "aggregate under "+l.prop+" of use case "+u.Name, name); err != nil {
				return err
			}
			if prev, twice := listed[name]; twice {
				return fmt.Errorf("%s: %scontext %q: use case %q lists %q under %s and again under %s",
					invariantUseCaseOwnAggregates, at(u.Line), c.Name, u.Name, name, prev, l.prop)
			}
			listed[name] = l.prop
			if _, ok := c.Aggregate(name); ok {
				continue
			}
			if t, ok := c.Term(name); ok {
				return fmt.Errorf("%s: %scontext %q: use case %q lists %q under %s, which is recorded as %s",
					invariantUseCaseOwnAggregates, at(u.Line), c.Name, u.Name, name, l.prop, spokenConcept(t))
			}
			return fmt.Errorf("%s: %suse case %q lists %q under %s, which is not an aggregate of context %q",
				invariantUseCaseOwnAggregates, at(u.Line), u.Name, name, l.prop, c.Name)
		}
	}
	return nil
}

func (u UseCase) ensureDecidedByItsOwnService(c BoundedContext) error {
	if u.DecidedBy == "" {
		return nil
	}
	if _, ok := c.Service(u.DecidedBy); ok {
		return nil
	}
	return fmt.Errorf("%s: %suse case %q is decided by %q, which is not a domain service of context %q",
		invariantUseCaseOwnService, at(u.Line), u.Name, u.DecidedBy, c.Name)
}

func spokenConcept(t Term) string {
	if t.Concept == ConceptEntity {
		return "an entity of " + t.Aggregate
	}
	words := strings.ReplaceAll(string(t.Concept), "_", " ")
	return article(words) + " " + words
}

func (u UseCase) clone() UseCase {
	out := u
	out.Changes = cloneStrings(u.Changes)
	out.Reads = cloneStrings(u.Reads)
	return out
}
