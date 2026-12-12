package conformance

import "testing"

func TestParseOutcome(t *testing.T) {
	for _, want := range []Outcome{
		OutcomeConforms,
		OutcomeViolates,
		OutcomeSuspectedViolation,
		OutcomeUndetermined,
		OutcomeUnsupported,
		OutcomeNotApplicable,
		OutcomeFailed,
	} {
		got, err := ParseOutcome(string(want))
		if err != nil {
			t.Fatalf("ParseOutcome(%q): %v", want, err)
		}
		if got != want {
			t.Fatalf("ParseOutcome(%q) = %q, want %q", want, got, want)
		}
	}
	if _, err := ParseOutcome("bogus"); err == nil {
		t.Fatal("ParseOutcome(\"bogus\") succeeded, want error")
	}
}
