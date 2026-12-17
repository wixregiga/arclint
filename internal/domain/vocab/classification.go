package vocab

import (
	"errors"
	"fmt"
	"strings"
)

// VerdictStatus is the canonical status assigned to one concept for a candidate.
type VerdictStatus string

// Published verdict statuses in strict precedence order.
const (
	VerdictSupported    VerdictStatus = "Supported"
	VerdictPlausible    VerdictStatus = "Plausible"
	VerdictDeferred     VerdictStatus = "Deferred"
	VerdictOpen         VerdictStatus = "Open"
	VerdictContradicted VerdictStatus = "Contradicted"
	VerdictConflict     VerdictStatus = "Conflict"

	contextRelationKey = "context_relation"
)

// Domain errors naming their classification subject.
var (
	ErrClassificationConcept = errors.New("classification: concept key is empty")
	ErrClassificationStatus  = errors.New("classification: unknown verdict status")
	ErrClassificationRefused = errors.New("classification: recording refused")
)

// ParseVerdictStatus parses one published verdict status.
func ParseVerdictStatus(raw string) (VerdictStatus, error) {
	switch s := VerdictStatus(strings.TrimSpace(raw)); s {
	case VerdictSupported, VerdictPlausible, VerdictDeferred, VerdictOpen, VerdictContradicted, VerdictConflict:
		return s, nil
	default:
		return "", fmt.Errorf("%w %q", ErrClassificationStatus, raw)
	}
}

// RecordableConcept maps a concept key to its direct domain Concept.
func RecordableConcept(key string) (Concept, bool) {
	if c, err := ParseConcept(strings.TrimSpace(key)); err == nil && c != ConceptBusinessRule && c != ConceptQuestion {
		return c, true
	}
	return "", false
}

// IsRecordableKey reports whether key names a recordable concept, repository/factory, or relation.
func IsRecordableKey(key string) bool {
	return dddSnapshot.RecordingKind(key) != RecordingKindNotRecorded
}

// Classification pairs a concept key with its verdict status to gate recording.
type Classification struct {
	conceptKey string
	status     VerdictStatus
}

// NewClassification validates and constructs a Classification value.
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

// ConceptKey returns the meta-model concept key.
func (c Classification) ConceptKey() string { return c.conceptKey }

// Status returns the verdict status.
func (c Classification) Status() VerdictStatus { return c.status }

// CanRecord enforces only-supported-recordable-concepts.
func (c Classification) CanRecord() error {
	if c.status != VerdictSupported {
		return fmt.Errorf("%w: concept %q has status %s (requires %s)", ErrClassificationRefused, c.conceptKey, c.status, VerdictSupported)
	}
	if !IsRecordableKey(c.conceptKey) {
		return fmt.Errorf("%w: concept %q is not a recordable domain concept", ErrClassificationRefused, c.conceptKey)
	}
	return nil
}

// RequiresSpecialization reports whether this classification targets an umbrella
// concept that must resolve to a concrete recordable specialization before it
// can be treated as settled or excluded.
func (c Classification) RequiresSpecialization() bool {
	return c.conceptKey == contextRelationKey
}

// CanCreateAggregate enforces that creating a new aggregate requires Supported aggregate evidence.
func (c Classification) CanCreateAggregate() error {
	if err := c.CanRecord(); err != nil {
		return err
	}
	if c.conceptKey != string(ConceptAggregate) {
		return fmt.Errorf("%w: %q cannot create a new aggregate without Supported aggregate evidence", ErrClassificationRefused, c.conceptKey)
	}
	return nil
}

// MutatesAggregate reports whether this classification targets an aggregate entry.
func (c Classification) MutatesAggregate() bool {
	return c.conceptKey == string(ConceptAggregate) || c.conceptKey == string(ConceptAggregateRoot)
}

// CanMutateAggregateProperty enforces that introducing or changing an aggregate's
// repository or factory requires an independent Supported classification for that property.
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
