package vocab

import (
	"fmt"
	"slices"
)

// UseCase is one recorded use case of a context: an application
// service seen from the request that starts it. It names terms the
// context already records, the aggregates it changes and reads and the
// one domain service that decides for it, and carries no rule of its
// own; its decisions belong to those aggregates and that service. A use
// case is not a term of the model, so its name is never looked for in
// the context's model code.
type UseCase struct {
	Name       string
	Definition string
	StartedBy  string
	DecidedBy  string
	Changes    []string
	Reads      []string
	Line       int
}

// Uses lists every aggregate the use case changes or reads, changes
// first, each once.
func (u UseCase) Uses() []string {
	out := make([]string, 0, len(u.Changes)+len(u.Reads))
	for _, name := range slices.Concat(u.Changes, u.Reads) {
		if !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}

// validate applies the application service block's loader invariants:
// a definition, and references only to recorded aggregates and one
// recorded domain service of the same context.
func (u UseCase) validate(c BoundedContext) error {
	if err := requireDefinition(u.Line, "use case", u.Name, u.Definition); err != nil {
		return err
	}
	const id = "application_service/names-recorded-terms"
	seen := map[string]string{}
	check := func(list, name string) error {
		if err := requireName(u.Line, "aggregate under "+list+" of use case "+u.Name, name); err != nil {
			return err
		}
		if prev, dup := seen[name]; dup {
			return fmt.Errorf("%s: %scontext %q: use case %q lists aggregate %q under %s and again under %s",
				id, at(u.Line), c.Name, u.Name, name, prev, list)
		}
		seen[name] = list
		if _, ok := c.Aggregate(name); ok {
			return nil
		}
		if t, ok := c.Term(name); ok {
			return fmt.Errorf("%s: %scontext %q: use case %q lists %q under %s, which is recorded as %s; a use case names aggregates only",
				id, at(u.Line), c.Name, u.Name, name, list, describe(t))
		}
		return fmt.Errorf("%s: %scontext %q: use case %q lists %q under %s, which is not an aggregate of the context",
			id, at(u.Line), c.Name, u.Name, name, list)
	}
	for _, name := range u.Changes {
		if err := check(propChanges, name); err != nil {
			return err
		}
	}
	for _, name := range u.Reads {
		if err := check(propReads, name); err != nil {
			return err
		}
	}
	if u.DecidedBy == "" {
		return nil
	}
	if _, ok := c.Service(u.DecidedBy); !ok {
		return fmt.Errorf("%s: %scontext %q: use case %q is decided by %q, which is not a domain service of the context",
			id, at(u.Line), c.Name, u.Name, u.DecidedBy)
	}
	return nil
}

func (u UseCase) clone() UseCase {
	out := u
	out.Changes = cloneSlice(u.Changes)
	out.Reads = cloneSlice(u.Reads)
	return out
}
