package cmlvocab_test

import (
	"testing"

	"github.com/wixregiga/arclint/internal/domain/vocab"
	cmlvocab "github.com/wixregiga/arclint/internal/infrastructure/vocab/cml"
)

func TestRecordIfRevisionRejectsStaleRevision(t *testing.T) {
	root := t.TempDir()
	rec, err := vocab.NewDomainRecording("domain.arclint.cml")
	if err != nil {
		t.Fatal(err)
	}
	repo, err := cmlvocab.NewRepository(root, rec)
	if err != nil {
		t.Fatal(err)
	}
	base, err := vocab.NewUbiquitousLanguage("library", "", []vocab.BoundedContext{{
		Name:       "lending",
		Definition: "Book loans.",
	}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.Record(base); err != nil {
		t.Fatal(err)
	}
	baseRev := base.Revision()

	nextA, _, err := base.Define(vocab.ConceptValueObject, vocab.Locator{Context: "lending", Name: "CallNumber"}, vocab.Change{SetDefinition: true, Definition: "Shelf code."})
	if err != nil {
		t.Fatal(err)
	}
	nextB, _, err := base.Define(vocab.ConceptValueObject, vocab.Locator{Context: "lending", Name: "Fine"}, vocab.Change{SetDefinition: true, Definition: "Overdue fee."})
	if err != nil {
		t.Fatal(err)
	}

	curRev, matched, err := repo.RecordIfRevision(baseRev, nextA)
	if err != nil || !matched || curRev != nextA.Revision() {
		t.Fatalf("first RecordIfRevision expected match rev=%s, got matched=%v rev=%s err=%v", nextA.Revision(), matched, curRev, err)
	}
	curRev, matched, err = repo.RecordIfRevision(baseRev, nextB)
	if err != nil || matched || curRev != nextA.Revision() {
		t.Fatalf("stale RecordIfRevision must refuse with live rev=%s, got matched=%v rev=%s err=%v", nextA.Revision(), matched, curRev, err)
	}
}
