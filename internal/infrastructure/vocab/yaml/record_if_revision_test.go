package yamlvocab_test

import (
	"sync"
	"testing"

	"github.com/wixregiga/arclint/internal/domain/vocab"
	yamlvocab "github.com/wixregiga/arclint/internal/infrastructure/vocab/yaml"
)

func TestRecordIfRevisionSerializesConcurrentWriters(t *testing.T) {
	root := t.TempDir()
	rec, err := vocab.NewDomainRecording(vocab.DefaultDomainRecordingPath)
	if err != nil {
		t.Fatal(err)
	}
	repo, err := yamlvocab.NewRepository(root, rec)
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

	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		applied int
		stale   int
	)
	for _, target := range []vocab.UbiquitousLanguage{nextA, nextB} {
		wg.Add(1)
		go func(lang vocab.UbiquitousLanguage) {
			defer wg.Done()
			_, matched, err := repo.RecordIfRevision(baseRev, lang)
			if err != nil {
				t.Errorf("RecordIfRevision failed: %v", err)
				return
			}
			mu.Lock()
			defer mu.Unlock()
			if matched {
				applied++
			} else {
				stale++
			}
		}(target)
	}
	wg.Wait()
	if applied != 1 || stale != 1 {
		t.Fatalf("expected exactly 1 applied and 1 stale_revision, got applied=%d stale=%d", applied, stale)
	}
}
