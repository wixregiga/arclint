package vocab

import (
	"errors"
	"testing"
)

func TestClassificationAuthorizesSupportedRecordableConcepts(t *testing.T) {
	t.Parallel()
	recordable := []string{
		"bounded_context",
		"aggregate",
		"aggregate_root",
		"entity",
		"value_object",
		"invariant",
		"assertion",
		"specification",
		"domain_event",
		"domain_service",
	}
	for _, key := range recordable {
		gotConcept, ok := RecordableConcept(key)
		if !ok || string(gotConcept) != key {
			t.Fatalf("RecordableConcept(%q) = (%q, %v), want (%q, true)", key, gotConcept, ok, key)
		}
		cls, err := NewClassification(key, VerdictSupported)
		if err != nil {
			t.Fatalf("NewClassification(%q, Supported): %v", key, err)
		}
		if cls.ConceptKey() != key || cls.Status() != VerdictSupported {
			t.Fatalf("accessors mismatch: got (%q, %q)", cls.ConceptKey(), cls.Status())
		}
		if err := cls.CanRecord(); err != nil {
			t.Fatalf("CanRecord(%q, Supported) unexpected error: %v", key, err)
		}
	}
}

func TestClassificationRefusesUnsupportedAndNonRecordableConcepts(t *testing.T) {
	t.Parallel()
	nonSupported := []VerdictStatus{
		VerdictPlausible,
		VerdictDeferred,
		VerdictOpen,
		VerdictContradicted,
		VerdictConflict,
	}
	for _, status := range nonSupported {
		cls, err := NewClassification("entity", status)
		if err != nil {
			t.Fatalf("NewClassification(entity, %s): %v", status, err)
		}
		if err := cls.CanRecord(); !errors.Is(err, ErrClassificationRefused) {
			t.Fatalf("CanRecord(entity, %s) = %v, want ErrClassificationRefused", status, err)
		}
	}

	nonRecordable := []string{
		"application_service",
		"use_case",
		"command",
		"query",
		"business_rule",
		"question",
		"repository",
		"factory",
		"anticorruption_layer",
		"domain",
		"module",
	}
	for _, key := range nonRecordable {
		if _, ok := RecordableConcept(key); ok {
			t.Fatalf("RecordableConcept(%q) = true, want false", key)
		}
		cls, err := NewClassification(key, VerdictSupported)
		if err != nil {
			t.Fatalf("NewClassification(%q, Supported): %v", key, err)
		}
		if err := cls.CanRecord(); !errors.Is(err, ErrClassificationRefused) {
			t.Fatalf("CanRecord(%q, Supported) = %v, want ErrClassificationRefused", key, err)
		}
	}

	if _, err := NewClassification("", VerdictSupported); !errors.Is(err, ErrClassificationConcept) {
		t.Fatalf("empty concept key error = %v, want ErrClassificationConcept", err)
	}
	if _, err := NewClassification("entity", VerdictStatus("Maybe")); !errors.Is(err, ErrClassificationStatus) {
		t.Fatalf("unknown status error = %v, want ErrClassificationStatus", err)
	}
}
