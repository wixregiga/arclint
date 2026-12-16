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

// RecordableConcept maps a meta-model concept key to the domain Concept it
// authorizes recording, refusing non-domain concepts and unresolved rules.
func RecordableConcept(conceptKey string) (Concept, bool) {
	c, err := ParseConcept(strings.TrimSpace(conceptKey))
	if err != nil || c == ConceptBusinessRule || c == ConceptQuestion {
		return "", false
	}
	return c, true
}

// Classification pairs a meta-model concept key with its verdict status to
// decide whether recording that concept in the domain file is authorized.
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
	return Classification{conceptKey: key, status: parsed}, nil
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
	if _, ok := RecordableConcept(c.conceptKey); !ok {
		return fmt.Errorf("%w: concept %q is not a recordable domain concept", ErrClassificationRefused, c.conceptKey)
	}
	return nil
}
