package vocab

import (
	"errors"
	"fmt"
	"strings"
)

// EvidenceSource identifies the provenance kind of an evidence passage.
type EvidenceSource string

// Published evidence source kinds accepted by domain evaluation and definition.
const (
	EvidenceCustomerQuote     EvidenceSource = "customer_quote"
	EvidenceOwnerAnswer       EvidenceSource = "owner_answer"
	EvidenceRecording         EvidenceSource = "recording"
	EvidenceCode              EvidenceSource = "code"
	EvidenceTest              EvidenceSource = "test"
	EvidenceDeveloperDecision EvidenceSource = "developer_decision"
)

// Domain errors naming their evidence source subject.
var (
	ErrEvidenceSourceAssumption   = errors.New("UNSUPPORTED_BUSINESS_VALUE: source_kind=assumption is forbidden")
	ErrEvidenceSourceUnknown      = errors.New("evidence source: unknown source_kind")
	ErrEvidenceSourceIncompatible = errors.New("EVIDENCE_SOURCE_MISMATCH")
)

// ParseEvidenceSource validates and constructs an EvidenceSource value.
func ParseEvidenceSource(raw string) (EvidenceSource, error) {
	switch s := EvidenceSource(strings.ToLower(strings.TrimSpace(raw))); s {
	case EvidenceCustomerQuote, EvidenceOwnerAnswer, EvidenceRecording, EvidenceCode, EvidenceTest, EvidenceDeveloperDecision:
		return s, nil
	case "assumption":
		return "", fmt.Errorf("%w; cite customer_quote, owner_answer, developer_decision, recording, code, or test", ErrEvidenceSourceAssumption)
	default:
		return "", fmt.Errorf("%w %q (allowed: customer_quote, owner_answer, developer_decision, recording, code, test)", ErrEvidenceSourceUnknown, raw)
	}
}

// AllowsPredicate enforces source-matches-participant-space against metamodel predicate metadata.
func (s EvidenceSource) AllowsPredicate(participant, space string) error {
	p := strings.ToLower(strings.TrimSpace(participant))
	sp := strings.ToLower(strings.TrimSpace(space))
	if !isCanonicalParticipant(p) || !isCanonicalSpace(sp) {
		return fmt.Errorf("%w: missing or unknown metamodel authority (participant=%q, space=%q) for source_kind=%q", ErrEvidenceSourceIncompatible, participant, space, s)
	}
	switch s {
	case EvidenceCustomerQuote, EvidenceOwnerAnswer:
		if sp == "problem_space" && p != "developer" {
			return nil
		}
		return fmt.Errorf("%w: source_kind=%q cannot assert participant=%s space=%s predicate (use developer_decision, code, test, or recording)", ErrEvidenceSourceIncompatible, s, p, sp)
	case EvidenceDeveloperDecision:
		if sp == "solution_space" && p != "domain_expert" {
			return nil
		}
		return fmt.Errorf("%w: source_kind=%q cannot assert participant=%s space=%s predicate (use owner_answer, customer_quote, code, test, or recording)", ErrEvidenceSourceIncompatible, s, p, sp)
	case EvidenceRecording, EvidenceCode, EvidenceTest:
		return nil
	default:
		return fmt.Errorf("%w: unrecognized source_kind=%q", ErrEvidenceSourceIncompatible, s)
	}
}

func isCanonicalParticipant(p string) bool {
	return p == "domain_expert" || p == "team" || p == "developer"
}

func isCanonicalSpace(sp string) bool {
	return sp == "problem_space" || sp == "solution_space"
}
