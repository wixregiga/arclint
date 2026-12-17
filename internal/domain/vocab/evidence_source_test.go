package vocab_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/wixregiga/arclint/internal/domain/vocab"
)

func TestParseEvidenceSourceRejectsAssumptionAndUnknown(t *testing.T) {
	t.Parallel()
	valid := []string{
		"customer_quote",
		"owner_answer",
		"recording",
		"code",
		"test",
		"developer_decision",
	}
	for _, raw := range valid {
		src, err := vocab.ParseEvidenceSource(raw)
		if err != nil {
			t.Fatalf("ParseEvidenceSource(%q) unexpected error: %v", raw, err)
		}
		if string(src) != raw {
			t.Fatalf("ParseEvidenceSource(%q) = %q, want %q", raw, src, raw)
		}
	}
	if _, err := vocab.ParseEvidenceSource("assumption"); err == nil || !errors.Is(err, vocab.ErrEvidenceSourceAssumption) || !strings.Contains(err.Error(), "UNSUPPORTED_BUSINESS_VALUE") {
		t.Fatalf("expected UNSUPPORTED_BUSINESS_VALUE for assumption, got %v", err)
	}
	for _, bad := range []string{"", " ", "rumor", "inference"} {
		if _, err := vocab.ParseEvidenceSource(bad); err == nil || !errors.Is(err, vocab.ErrEvidenceSourceUnknown) {
			t.Fatalf("ParseEvidenceSource(%q) = %v, want ErrEvidenceSourceUnknown", bad, err)
		}
	}
}

func TestEvidenceSourceCompatibilityMatrix(t *testing.T) {
	t.Parallel()
	type bucket struct {
		participant string
		space       string
	}
	expertProblem := bucket{"domain_expert", "problem_space"}
	teamProblem := bucket{"team", "problem_space"}
	teamSolution := bucket{"team", "solution_space"}
	devSolution := bucket{"developer", "solution_space"}
	unknownBucket := bucket{"", ""}

	cases := []struct {
		source vocab.EvidenceSource
		b      bucket
		allow  bool
	}{
		{vocab.EvidenceOwnerAnswer, expertProblem, true},
		{vocab.EvidenceOwnerAnswer, teamProblem, true},
		{vocab.EvidenceOwnerAnswer, teamSolution, false},
		{vocab.EvidenceOwnerAnswer, devSolution, false},
		{vocab.EvidenceOwnerAnswer, unknownBucket, false},

		{vocab.EvidenceCustomerQuote, expertProblem, true},
		{vocab.EvidenceCustomerQuote, teamProblem, true},
		{vocab.EvidenceCustomerQuote, teamSolution, false},
		{vocab.EvidenceCustomerQuote, devSolution, false},
		{vocab.EvidenceCustomerQuote, unknownBucket, false},

		{vocab.EvidenceDeveloperDecision, expertProblem, false},
		{vocab.EvidenceDeveloperDecision, teamProblem, false},
		{vocab.EvidenceDeveloperDecision, teamSolution, true},
		{vocab.EvidenceDeveloperDecision, devSolution, true},
		{vocab.EvidenceDeveloperDecision, unknownBucket, false},

		{vocab.EvidenceRecording, expertProblem, true},
		{vocab.EvidenceRecording, teamProblem, true},
		{vocab.EvidenceRecording, teamSolution, true},
		{vocab.EvidenceRecording, devSolution, true},
		{vocab.EvidenceRecording, unknownBucket, false},

		{vocab.EvidenceCode, expertProblem, true},
		{vocab.EvidenceCode, teamProblem, true},
		{vocab.EvidenceCode, teamSolution, true},
		{vocab.EvidenceCode, devSolution, true},
		{vocab.EvidenceCode, unknownBucket, false},

		{vocab.EvidenceTest, expertProblem, true},
		{vocab.EvidenceTest, teamProblem, true},
		{vocab.EvidenceTest, teamSolution, true},
		{vocab.EvidenceTest, devSolution, true},
		{vocab.EvidenceTest, unknownBucket, false},
	}

	for _, tc := range cases {
		err := tc.source.AllowsPredicate(tc.b.participant, tc.b.space)
		if tc.allow && err != nil {
			t.Errorf("%s + (%s, %s): expected allow, got %v", tc.source, tc.b.participant, tc.b.space, err)
		}
		if !tc.allow && (err == nil || !errors.Is(err, vocab.ErrEvidenceSourceIncompatible)) {
			t.Errorf("%s + (%s, %s): expected ErrEvidenceSourceIncompatible, got %v", tc.source, tc.b.participant, tc.b.space, err)
		}
	}
}

func TestEvidenceSourceAuthorityMatchesMetaModel(t *testing.T) {
	t.Parallel()
	m := vocab.DDD()
	if len(m.Participants) == 0 || len(m.Spaces) == 0 || len(m.Predicates) == 0 {
		t.Fatalf("expected canonical participants, spaces, and predicates from DDD()")
	}
	for _, p := range m.Predicates {
		if err := vocab.EvidenceRecording.AllowsPredicate(p.Participant, p.Space); err != nil {
			t.Errorf("canonical predicate %s (%s, %s) rejected for recording evidence: %v", p.Key, p.Participant, p.Space, err)
		}
	}
	if err := vocab.EvidenceRecording.AllowsPredicate("unlisted_participant", m.Spaces[0]); err == nil || !errors.Is(err, vocab.ErrEvidenceSourceIncompatible) {
		t.Fatalf("expected unlisted participant rejection, got %v", err)
	}
	if err := vocab.EvidenceRecording.AllowsPredicate(m.Participants[0], "unlisted_space"); err == nil || !errors.Is(err, vocab.ErrEvidenceSourceIncompatible) {
		t.Fatalf("expected unlisted space rejection, got %v", err)
	}
}
