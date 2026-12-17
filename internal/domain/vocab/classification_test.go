package vocab

import (
	"errors"
	"testing"
)

func TestClassificationAuthorizesSupportedRecordableConcepts(t *testing.T) {
	t.Parallel()
	direct := []string{
		"bounded_context", "aggregate", "aggregate_root", "entity", "value_object",
		"invariant", "assertion", "specification", "domain_event", "domain_service",
	}
	for _, key := range direct {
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

	// Repository, factory, and relation kinds are recordable keys via IsRecordableKey.
	indirect := []string{
		"repository", "factory", "conformist", "anticorruption_layer",
		"customer_supplier", "open_host_service", "published_language",
		"shared_kernel", "partnership", "separate_ways",
	}
	for _, key := range indirect {
		if _, ok := RecordableConcept(key); ok {
			t.Fatalf("RecordableConcept(%q) = true, want false (indirect)", key)
		}
		if !IsRecordableKey(key) {
			t.Fatalf("IsRecordableKey(%q) = false, want true", key)
		}
		cls, err := NewClassification(key, VerdictSupported)
		if err != nil || cls.CanRecord() != nil {
			t.Fatalf("CanRecord(%q, Supported) failed: cls=%v err=%v", key, cls, err)
		}
	}
}

func TestClassificationRefusesUnsupportedAndNonRecordableConcepts(t *testing.T) {
	t.Parallel()
	for _, status := range []VerdictStatus{VerdictPlausible, VerdictDeferred, VerdictOpen, VerdictContradicted, VerdictConflict} {
		cls, err := NewClassification("entity", status)
		if err != nil {
			t.Fatalf("NewClassification(entity, %s): %v", status, err)
		}
		if err := cls.CanRecord(); !errors.Is(err, ErrClassificationRefused) {
			t.Fatalf("CanRecord(entity, %s) = %v, want ErrClassificationRefused", status, err)
		}
	}

	for _, key := range []string{"application_service", "use_case", "command", "query", "business_rule", "question", "domain", "module"} {
		if IsRecordableKey(key) {
			t.Fatalf("IsRecordableKey(%q) = true, want false", key)
		}
		cls, err := NewClassification(key, VerdictSupported)
		if err != nil {
			t.Fatalf("NewClassification(%q, Supported): %v", key, err)
		}
		if err := cls.CanRecord(); !errors.Is(err, ErrClassificationRefused) {
			t.Fatalf("CanRecord(%q, Supported) = %v, want ErrClassificationRefused", key, err)
		}
	}

	// P0 #4: creating a new aggregate requires Supported aggregate (not aggregate_root).
	aggCls, _ := NewClassification("aggregate", VerdictSupported)
	if err := aggCls.CanCreateAggregate(); err != nil {
		t.Fatalf("CanCreateAggregate(aggregate, Supported) = %v, want nil", err)
	}
	rootCls, _ := NewClassification("aggregate_root", VerdictSupported)
	if err := rootCls.CanCreateAggregate(); !errors.Is(err, ErrClassificationRefused) {
		t.Fatalf("CanCreateAggregate(aggregate_root, Supported) = %v, want ErrClassificationRefused", err)
	}
	openAgg, _ := NewClassification("aggregate", VerdictOpen)
	if err := openAgg.CanCreateAggregate(); !errors.Is(err, ErrClassificationRefused) {
		t.Fatalf("CanCreateAggregate(aggregate, Open) = %v, want ErrClassificationRefused", err)
	}

	// P0 #1: aggregate property mutation requires independent Supported classification
	// on BOTH aggregate and aggregate_root classifications.
	entCls, _ := NewClassification("entity", VerdictSupported)
	if !aggCls.MutatesAggregate() || !rootCls.MutatesAggregate() || entCls.MutatesAggregate() {
		t.Fatalf("MutatesAggregate mismatch: agg=%v root=%v ent=%v", aggCls.MutatesAggregate(), rootCls.MutatesAggregate(), entCls.MutatesAggregate())
	}
	for _, cls := range []Classification{aggCls, rootCls} {
		for _, prop := range []string{"repository", "factory"} {
			if err := cls.CanMutateAggregateProperty(prop, false); !errors.Is(err, ErrClassificationRefused) {
				t.Fatalf("CanMutateAggregateProperty(%s, %s, false) = %v, want ErrClassificationRefused", cls.ConceptKey(), prop, err)
			}
			if err := cls.CanMutateAggregateProperty(prop, true); err != nil {
				t.Fatalf("CanMutateAggregateProperty(%s, %s, true) = %v, want nil", cls.ConceptKey(), prop, err)
			}
		}
	}
	if err := entCls.CanMutateAggregateProperty("repository", true); !errors.Is(err, ErrClassificationRefused) {
		t.Fatalf("CanMutateAggregateProperty(entity, repository, true) = %v, want ErrClassificationRefused", err)
	}

	if _, err := NewClassification("", VerdictSupported); !errors.Is(err, ErrClassificationConcept) {
		t.Fatalf("empty concept key error = %v, want ErrClassificationConcept", err)
	}
	if _, err := NewClassification("entity", VerdictStatus("Maybe")); !errors.Is(err, ErrClassificationStatus) {
		t.Fatalf("unknown status error = %v, want ErrClassificationStatus", err)
	}
}

func TestClassificationUmbrellaRequiresSpecialization(t *testing.T) {
	t.Parallel()
	rel, err := NewClassification("context_relation", VerdictSupported)
	if err != nil {
		t.Fatal(err)
	}
	if !rel.RequiresSpecialization() {
		t.Fatalf("expected context_relation to require specialization")
	}
	conf, err := NewClassification("conformist", VerdictSupported)
	if err != nil {
		t.Fatal(err)
	}
	if conf.RequiresSpecialization() {
		t.Fatalf("expected concrete relation kind conformist not to require specialization")
	}
	appSvc, err := NewClassification("application_service", VerdictSupported)
	if err != nil {
		t.Fatal(err)
	}
	if appSvc.RequiresSpecialization() {
		t.Fatalf("expected non-domain application_service not to require specialization")
	}
}
