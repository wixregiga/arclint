package vocab

import (
	"errors"
	"fmt"
	"strings"
)

type EvidenceSource string

const (
	EvidenceCustomerQuote     EvidenceSource = "customer_quote"
	EvidenceOwnerAnswer       EvidenceSource = "owner_answer"
	EvidenceRecording         EvidenceSource = "recording"
	EvidenceCode              EvidenceSource = "code"
	EvidenceTest              EvidenceSource = "test"
	EvidenceDeveloperDecision EvidenceSource = "developer_decision"
)

var (
	ErrEvidenceSourceAssumption   = errors.New("UNSUPPORTED_BUSINESS_VALUE: source_kind=assumption is forbidden")
	ErrEvidenceSourceUnknown      = errors.New("evidence source: unknown source_kind")
	ErrEvidenceSourceIncompatible = errors.New("EVIDENCE_SOURCE_MISMATCH")
)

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

const (
	participantDomainExpert = "domain_expert"
	participantTeam         = "team"
	participantDeveloper    = "developer"
	spaceProblem            = "problem_space"
	spaceSolution           = "solution_space"
	audienceAll             = "all"
	audienceOwner           = "owner"
	intentDomain            = string(EvaluatorDomain)
	intentPresentation      = "presentation"
	intentTechnical         = "technical"
)

func EvidenceSources() []EvidenceSource {
	return []EvidenceSource{
		EvidenceCustomerQuote,
		EvidenceOwnerAnswer,
		EvidenceDeveloperDecision,
		EvidenceRecording,
		EvidenceCode,
		EvidenceTest,
	}
}

func Audiences() []string {
	return []string{audienceAll, audienceOwner, participantTeam, participantDeveloper}
}

func ParseAudience(raw string) (string, error) {
	a := strings.ToLower(strings.TrimSpace(raw))
	if a == "" {
		return "", nil
	}
	for _, allowed := range Audiences() {
		if a == allowed {
			return a, nil
		}
	}
	return "", fmt.Errorf("unknown audience %q (allowed: %s)", raw, strings.Join(Audiences(), ", "))
}

func AudienceAllows(audience, participant string) bool {
	if !dddSnapshot.HasParticipant(participant) {
		return false
	}
	switch audience {
	case "", audienceAll:
		return true
	case audienceOwner:
		return participant == participantDomainExpert
	case participantTeam:
		return participant == participantDomainExpert || participant == participantTeam
	case participantDeveloper:
		return participant == participantDeveloper
	default:
		return false
	}
}

func ClassificationIntents() []string {
	return []string{intentDomain, intentPresentation, intentTechnical}
}

func ParseClassificationIntent(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return intentDomain, nil
	}
	for _, allowed := range ClassificationIntents() {
		if s == allowed {
			return s, nil
		}
	}
	return "", fmt.Errorf("unknown intent %q (allowed: %s)", raw, strings.Join(ClassificationIntents(), ", "))
}

func (s EvidenceSource) AllowsPredicate(participant, space string) error {
	p := strings.ToLower(strings.TrimSpace(participant))
	sp := strings.ToLower(strings.TrimSpace(space))
	if !dddSnapshot.HasParticipant(p) || !dddSnapshot.HasSpace(sp) {
		return fmt.Errorf("%w: missing or unknown metamodel authority (participant=%q, space=%q) for source_kind=%q", ErrEvidenceSourceIncompatible, participant, space, s)
	}
	switch s {
	case EvidenceCustomerQuote, EvidenceOwnerAnswer:
		if sp == spaceProblem && p != participantDeveloper {
			return nil
		}
		return fmt.Errorf("%w: source_kind=%q cannot assert participant=%s space=%s predicate (use developer_decision, code, test, or recording)", ErrEvidenceSourceIncompatible, s, p, sp)
	case EvidenceDeveloperDecision:
		if sp == spaceSolution && p != participantDomainExpert {
			return nil
		}
		return fmt.Errorf("%w: source_kind=%q cannot assert participant=%s space=%s predicate (use owner_answer, customer_quote, code, test, or recording)", ErrEvidenceSourceIncompatible, s, p, sp)
	case EvidenceRecording, EvidenceCode, EvidenceTest:
		return nil
	default:
		return fmt.Errorf("%w: unrecognized source_kind=%q", ErrEvidenceSourceIncompatible, s)
	}
}
