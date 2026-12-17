package application

import (
	"fmt"
	"strings"

	"github.com/wixregiga/arclint/internal/domain/vocab"
)

// DomainRemoveResult reports one removal: the concept removed, where
// it was, and what else the removal carried away or altered, one
// sentence each (an aggregate's members and rules go with it, an event
// it raised no longer names it, a value object named as an identity
// stays implied, a context's relations go with it).
type DomainRemoveResult struct {
	Concept vocab.Concept
	Context string
	Owner   string
	Name    string
	Also    []string
	Target  string
}

// RemoveDomainDefinition takes one recorded entry out of the project's
// Ubiquitous Language.
type RemoveDomainDefinition struct {
	knowledge vocab.Repository
}

// NewRemoveDomainDefinition requires the Ubiquitous Language repository
// port.
func NewRemoveDomainDefinition(knowledge vocab.Repository) (RemoveDomainDefinition, error) {
	if knowledge == nil {
		return RemoveDomainDefinition{}, fmt.Errorf("remove domain definition: missing knowledge repository")
	}
	return RemoveDomainDefinition{knowledge: knowledge}, nil
}

// Execute removes the entry the concept, context, owner, and name
// locate, the way `arclint domain show` locates it. An unknown concept
// or an entry the request cannot pin down wraps ErrDomainUsage; a
// missing file or entry wraps vocab.ErrDefinitionNotFound and never
// saves.
func (uc RemoveDomainDefinition) Execute(concept, context, owner, name string) (DomainRemoveResult, error) {
	c, err := vocab.ParseConcept(strings.TrimSpace(concept))
	if err != nil {
		return DomainRemoveResult{}, fmt.Errorf("%w: %v", ErrDomainUsage, err)
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return DomainRemoveResult{}, fmt.Errorf("%w: %s: a name is required", ErrDomainUsage, c)
	}
	lang, found, err := uc.knowledge.RecordedLanguage()
	if err != nil {
		return DomainRemoveResult{}, fmt.Errorf("load domain model: %w", err)
	}
	if !found {
		return DomainRemoveResult{}, fmt.Errorf("no %s named %q is recorded: %s is missing: %w",
			c, name, uc.knowledge.Recording().Path(), vocab.ErrDefinitionNotFound)
	}
	entry, err := locateEntry(lang, c, context, owner, name)
	if err != nil {
		return DomainRemoveResult{}, err
	}
	at := vocab.Locator{Context: entry.Context, Owner: entry.Owner, Name: entry.Name}
	if entry.Concept == vocab.ConceptBoundedContext {
		at = vocab.Locator{Name: entry.Name}
	}
	next, res, err := lang.Remove(entry.Concept, at)
	if err != nil {
		return DomainRemoveResult{}, domainRequestError(err)
	}
	if err := uc.knowledge.Record(next); err != nil {
		return DomainRemoveResult{}, fmt.Errorf("save domain model: %w", err)
	}
	return DomainRemoveResult{
		Concept: res.Concept,
		Context: entry.Context,
		Owner:   res.Owner,
		Name:    entry.Name,
		Also:    res.Also,
	}, nil
}

// GuardedRemoveRequest removes one entry or relation when ExpectedRevision matches.
type GuardedRemoveRequest struct {
	ExpectedRevision string `json:"expected_revision"`
	Concept          string `json:"concept"`
	Context          string `json:"context,omitempty"`
	Owner            string `json:"owner,omitempty"`
	Name             string `json:"name,omitempty"`
	From             string `json:"from,omitempty"`
	To               string `json:"to,omitempty"`
}

// GuardedRemoveResult reports the outcome of a revision-guarded removal.
type GuardedRemoveResult struct {
	Source   string              `json:"source"`
	Status   string              `json:"status"`
	Removed  bool                `json:"removed"`
	Revision string              `json:"revision"`
	Diff     *vocab.LanguageDiff `json:"diff,omitempty"`
	Also     []string            `json:"also,omitempty"`
	Errors   []string            `json:"errors,omitempty"`
}

// ExecuteGuarded verifies ExpectedRevision before removing one domain entry or relation.
func (uc RemoveDomainDefinition) ExecuteGuarded(req GuardedRemoveRequest) (GuardedRemoveResult, error) {
	exp := strings.TrimSpace(req.ExpectedRevision)
	if exp == "" {
		return GuardedRemoveResult{}, fmt.Errorf("remove domain: expected_revision is required")
	}
	before, found, err := uc.knowledge.RecordedLanguage()
	if err != nil {
		return GuardedRemoveResult{}, fmt.Errorf("load domain model: %w", err)
	}
	liveRev := before.Revision()
	res := GuardedRemoveResult{
		Source:   uc.knowledge.Recording().Path(),
		Revision: liveRev,
	}
	if exp != liveRev {
		res.Status = evalStatusStaleRevision
		res.Errors = []string{fmt.Sprintf("stale revision: expected %s, live recording is %s", exp, liveRev)}
		return res, nil
	}
	staged := &stagedRepo{rec: uc.knowledge.Recording(), lang: before, found: found}
	stager, err := NewRemoveDomainDefinition(staged)
	if err != nil {
		return GuardedRemoveResult{}, fmt.Errorf("remove domain: %w", err)
	}
	concept := strings.ToLower(strings.TrimSpace(req.Concept))
	var out DomainRemoveResult
	if concept == domainRelation || concept == conceptContextRelation {
		out, err = stager.ExecuteRelation(req.From, req.To)
	} else {
		out, err = stager.Execute(concept, req.Context, req.Owner, req.Name)
	}
	if err != nil {
		return GuardedRemoveResult{}, err
	}
	curRev, matched, err := recordIfRevision(uc.knowledge, liveRev, staged.lang)
	if err != nil {
		return GuardedRemoveResult{}, err
	}
	if !matched {
		res.Status = evalStatusStaleRevision
		res.Revision = curRev
		res.Errors = []string{fmt.Sprintf("stale revision: expected %s, live recording is %s", exp, curRev)}
		return res, nil
	}
	diff := before.SummaryDiff(staged.lang)
	res.Status = "removed"
	res.Removed = true
	res.Revision = curRev
	res.Diff = &diff
	res.Also = out.Also
	return res, nil
}
