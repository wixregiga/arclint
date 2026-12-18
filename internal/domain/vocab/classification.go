package vocab

import (
	"errors"
	"fmt"
	"strings"
)

type VerdictStatus string

const (
	VerdictSupported    VerdictStatus = "Supported"
	VerdictPlausible    VerdictStatus = "Plausible"
	VerdictDeferred     VerdictStatus = "Deferred"
	VerdictOpen         VerdictStatus = "Open"
	VerdictContradicted VerdictStatus = "Contradicted"
	VerdictConflict     VerdictStatus = "Conflict"

	contextRelationKey = "context_relation"
)

var (
	ErrClassificationConcept = errors.New("classification: concept key is empty")
	ErrClassificationStatus  = errors.New("classification: unknown verdict status")
	ErrClassificationRefused = errors.New("classification: recording refused")
)

func ParseVerdictStatus(raw string) (VerdictStatus, error) {
	switch s := VerdictStatus(strings.TrimSpace(raw)); s {
	case VerdictSupported, VerdictPlausible, VerdictDeferred, VerdictOpen, VerdictContradicted, VerdictConflict:
		return s, nil
	default:
		return "", fmt.Errorf("%w %q", ErrClassificationStatus, raw)
	}
}

func RecordableConcept(key string) (Concept, bool) {
	if c, err := ParseConcept(strings.TrimSpace(key)); err == nil && c != ConceptBusinessRule && c != ConceptQuestion {
		return c, true
	}
	return "", false
}

func IsRecordableKey(key string) bool {
	return dddSnapshot.RecordingKind(key) != RecordingKindNotRecorded
}

type Classification struct {
	conceptKey string
	status     VerdictStatus
}

func NewClassification(conceptKey string, status VerdictStatus) (Classification, error) {
	key := strings.TrimSpace(conceptKey)
	if key == "" {
		return Classification{}, ErrClassificationConcept
	}
	parsed, err := ParseVerdictStatus(string(status))
	if err != nil {
		return Classification{}, err
	}
	return Classification{key, parsed}, nil
}

func (c Classification) ConceptKey() string { return c.conceptKey }

func (c Classification) Status() VerdictStatus { return c.status }

func (c Classification) CanRecord() error {
	if c.status != VerdictSupported {
		return fmt.Errorf("%w: concept %q has status %s (requires %s)", ErrClassificationRefused, c.conceptKey, c.status, VerdictSupported)
	}
	if !IsRecordableKey(c.conceptKey) {
		return fmt.Errorf("%w: concept %q is not a recordable domain concept", ErrClassificationRefused, c.conceptKey)
	}
	return nil
}

func (c Classification) RequiresSpecialization() bool {
	return c.conceptKey == contextRelationKey
}

func (c Classification) CanCreateAggregate() error {
	if err := c.CanRecord(); err != nil {
		return err
	}
	if c.conceptKey != string(ConceptAggregate) {
		return fmt.Errorf("%w: %q cannot create a new aggregate without Supported aggregate evidence", ErrClassificationRefused, c.conceptKey)
	}
	return nil
}

func (c Classification) MutatesAggregate() bool {
	return c.conceptKey == string(ConceptAggregate) || c.conceptKey == string(ConceptAggregateRoot)
}

func (c Classification) CanMutateAggregateProperty(propKind string, independentlySupported bool) error {
	if err := c.CanRecord(); err != nil {
		return err
	}
	if !c.MutatesAggregate() {
		return fmt.Errorf("%w: %q cannot mutate aggregate %s", ErrClassificationRefused, c.conceptKey, propKind)
	}
	if !independentlySupported {
		return fmt.Errorf("%w: setting %s on an aggregate via %q requires an independent Supported %s classification", ErrClassificationRefused, propKind, c.conceptKey, propKind)
	}
	return nil
}
