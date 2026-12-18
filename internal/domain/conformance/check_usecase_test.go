package conformance_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/wixregiga/arclint/internal/domain/conformance"
	"github.com/wixregiga/arclint/internal/domain/rule"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

const (
	ucOrderGo     = "internal/ordering/order.go"
	ucOrderRepoGo = "internal/ordering/order_repository.go"
	ucCartGo      = "internal/ordering/cart.go"
	ucCartRepoGo  = "internal/ordering/cart_repository.go"
	ucPricingGo   = "internal/ordering/pricing.go"
	ucAppGo       = "internal/app/ordering.go"
)

func orderingWithUseCases(t *testing.T, useCases ...vocab.UseCase) vocab.UbiquitousLanguage {
	t.Helper()
	knowledge, err := newRecordedLanguage("p", "", []vocab.BoundedContext{
		{
			Name: "ordering", Definition: "d", Line: 1,
			Aggregates: []vocab.Aggregate{
				{Name: "Order", Definition: "d", Identity: "OrderID", Repository: "OrderRepository", Line: 2},
				{Name: "Cart", Definition: "d", Identity: "CartID", Repository: "CartRepository", Line: 4},
				{Name: "Catalog", Definition: "d", Identity: "CatalogID", Line: 6},
			},
			Services: []vocab.DomainService{{Name: "Pricing", Definition: "d", Line: 8}},
			UseCases: useCases,
		},
		{Name: "billing", Definition: "d", Line: 30},
	}, nil)
	if err != nil {
		t.Fatalf("newRecordedLanguage: %v", err)
	}
	return knowledge
}

func orderingModel() map[string]conformance.LanguageFacts {
	return map[string]conformance.LanguageFacts{
		ucOrderGo: resolvedGo("ordering", []conformance.Declaration{
			{Kind: "struct", Name: "Order", Exported: true, StartLine: 3},
			{Kind: "struct", Name: "Catalog", Exported: true, StartLine: 9},
		}),
		ucOrderRepoGo: resolvedGo("ordering", []conformance.Declaration{
			{Kind: "interface", Name: "OrderRepository", Exported: true, StartLine: 3},
			{Kind: "method", Name: "Add", Owner: "OrderRepository", Exported: true, StartLine: 4},
		}),
		ucCartGo: resolvedGo("ordering", []conformance.Declaration{
			{Kind: "struct", Name: "Cart", Exported: true, StartLine: 3},
			{Kind: "method", Name: "PlaceOrder", Owner: "Cart", Exported: true, StartLine: 6, Results: []string{"error"}},
		}),
		ucCartRepoGo: resolvedGo("ordering", []conformance.Declaration{
			{Kind: "interface", Name: "CartRepository", Exported: true, StartLine: 3},
			{Kind: "method", Name: "ByID", Owner: "CartRepository", Exported: true, StartLine: 4},
		}),
		ucPricingGo: resolvedGo("ordering", []conformance.Declaration{
			{Kind: "struct", Name: "Pricing", Exported: true, StartLine: 3},
			{Kind: "method", Name: "Price", Owner: "Pricing", Exported: true, StartLine: 5},
		}),
	}
}

func withApp(decls []conformance.Declaration, calls ...conformance.Call) (map[string]conformance.LanguageFacts, []conformance.ObservedFile) {
	facts := orderingModel()
	facts[ucAppGo] = resolvedGo("app", decls, calls...)
	return facts, observed(ucOrderGo, ucOrderRepoGo, ucCartGo, ucCartRepoGo, ucPricingGo, ucAppGo)
}

func placeOrder() vocab.UseCase {
	return vocab.UseCase{Name: "PlaceOrder", Definition: "d", DecidedBy: "Pricing", Changes: []string{"Order"}, Reads: []string{"Cart"}, Line: 12}
}

func call(enclosing, owner, callee, file, target string, line int) conformance.Call {
	return conformance.Call{
		Callee: callee, Line: line, Enclosing: enclosing, EnclosingOwner: owner,
		Target: declared(file, target, callee), Receiver: declared(file, "", target),
	}
}

func TestUseCaseDeclaredAsAFunctionMethodOrType(t *testing.T) {
	const id = "usecase/declared"
	r := builtInRule(t, id)
	knowledge := orderingWithUseCases(t, placeOrder())
	for name, decls := range map[string][]conformance.Declaration{
		"a function": {{Kind: "func", Name: "PlaceOrder", Exported: true, StartLine: 5}},
		"a method of an application service type": {
			{Kind: "struct", Name: "OrderingService", Exported: true, StartLine: 3},
			{Kind: "method", Name: "PlaceOrder", Owner: "OrderingService", Exported: true, StartLine: 7},
		},
		"a type whose methods run it": {
			{Kind: "struct", Name: "PlaceOrder", Exported: true, StartLine: 3},
			{Kind: "method", Name: "Execute", Owner: "PlaceOrder", Exported: true, StartLine: 7},
		},
	} {
		t.Run(name, func(t *testing.T) {
			facts, files := withApp(decls)
			zones := []rule.Zone{mustZone(t, "ordering", "internal/ordering/**")}
			e := evaluationOf(t, runOne(t, r, zones, files, facts, knowledge), id, "ordering")
			if e.Outcome() != conformance.OutcomeConforms {
				t.Fatalf("outcome %s; PlaceOrder is declared outside the context's Zone and Cart.PlaceOrder is the model's", e.Outcome())
			}
		})
	}
	t.Run("no code spells it", func(t *testing.T) {
		facts, files := withApp(nil)
		a := runOne(t, r, nil, files, facts, knowledge)
		if got := anchorsOf(a)[id]; strings.Join(got, ",") != testRecording+":12" {
			t.Fatalf("violations at %v, want PlaceOrder's recording", got)
		}
	})
}

func TestUseCaseChangesOneAggregateIsAWarning(t *testing.T) {
	const id = "usecase/changes-one-aggregate"
	r := builtInRule(t, id)
	if r.Severity() != rule.SeverityWarning {
		t.Fatalf("severity %s, want %s", r.Severity(), rule.SeverityWarning)
	}
	merge := vocab.UseCase{Name: "MergeCarts", Definition: "d", Changes: []string{"Cart", "Order"}, Line: 14}
	a := runOne(t, r, nil, nil, map[string]conformance.LanguageFacts{}, orderingWithUseCases(t, placeOrder(), merge))
	vs := a.Violations()
	if len(vs) != 1 || fmt.Sprintf("%s:%d", vs[0].Path(), vs[0].Line()) != testRecording+":14" {
		t.Fatalf("violations at %v, want MergeCarts's recording", anchorsOf(a)[id])
	}
	if vs[0].FailsGate() {
		t.Error("a warning fails the gate")
	}
}

func TestUseCaseLoadedAggregatesHaveRepositories(t *testing.T) {
	const id = "usecase/loaded-aggregates-have-repositories"
	show := vocab.UseCase{Name: "ShowCatalog", Definition: "d", Reads: []string{"Catalog"}, Line: 16}
	a := runOne(t, builtInRule(t, id), nil, nil, map[string]conformance.LanguageFacts{}, orderingWithUseCases(t, placeOrder(), show))
	vs := a.Violations()
	if len(vs) != 1 || fmt.Sprintf("%s:%d", vs[0].Path(), vs[0].Line()) != testRecording+":16" {
		t.Fatalf("violations at %v, want ShowCatalog's recording", anchorsOf(a)[id])
	}
	if want := "use case ShowCatalog of context ordering reads Catalog, which records no repository"; vs[0].Message() != want {
		t.Errorf("message:\n got %q\nwant %q", vs[0].Message(), want)
	}
}

func TestUseCaseHoldsOnlyItsRecordedRepositories(t *testing.T) {
	const id = "usecase/lists-every-aggregate-it-uses"
	r := builtInRule(t, id)
	onlyOrder := placeOrder()
	onlyOrder.Reads = nil
	t.Run("a type holding an unlisted repository", func(t *testing.T) {
		facts, files := withApp([]conformance.Declaration{
			{Kind: "struct", Name: "PlaceOrder", Exported: true, StartLine: 3},
			{Kind: "field", Name: "orders", Owner: "PlaceOrder", StartLine: 4, Holds: []conformance.Reference{declared(ucOrderRepoGo, "", "OrderRepository")}, Type: declared(ucOrderRepoGo, "", "OrderRepository")},
			{Kind: "field", Name: "carts", Owner: "PlaceOrder", StartLine: 5, Holds: []conformance.Reference{declared(ucCartRepoGo, "", "CartRepository")}, Type: declared(ucCartRepoGo, "", "CartRepository")},
			{Kind: "method", Name: "Execute", Owner: "PlaceOrder", Exported: true, StartLine: 8},
		})
		if e := evaluationOf(t, runOne(t, r, nil, files, facts, orderingWithUseCases(t, placeOrder())), id, "ordering"); e.Outcome() != conformance.OutcomeConforms {
			t.Fatalf("PlaceOrder lists Order and Cart; outcome %s %v", e.Outcome(), e.Unresolved())
		}
		a := runOne(t, r, nil, files, facts, orderingWithUseCases(t, onlyOrder))
		if got := anchorsOf(a)[id]; strings.Join(got, ",") != ucAppGo+":5" {
			t.Fatalf("violations at %v, want the carts field", got)
		}
	})
	t.Run("a method calling an unlisted repository", func(t *testing.T) {
		facts, files := withApp([]conformance.Declaration{
			{Kind: "struct", Name: "OrderingService", Exported: true, StartLine: 3},
			{Kind: "method", Name: "PlaceOrder", Owner: "OrderingService", Exported: true, StartLine: 7},
		},
			call("PlaceOrder", "OrderingService", "ByID", ucCartRepoGo, "CartRepository", 9),
			call("PlaceOrder", "OrderingService", "Add", ucOrderRepoGo, "OrderRepository", 11),
		)
		a := runOne(t, r, nil, files, facts, orderingWithUseCases(t, onlyOrder))
		if got := anchorsOf(a)[id]; strings.Join(got, ",") != ucAppGo+":9" {
			t.Fatalf("violations at %v, want the call to CartRepository", got)
		}
		const remedy = "arclint domain define usecase PlaceOrder --reads Cart --context ordering"
		if got := a.Violations()[0].Remediation(); !strings.Contains(got, remedy) {
			t.Errorf("remediation %q lacks the command %q, which the define command accepts", got, remedy)
		}
	})
	t.Run("one field holding two repositories", func(t *testing.T) {
		facts, files := withApp([]conformance.Declaration{
			{Kind: "struct", Name: "PlaceOrder", Exported: true, StartLine: 3},
			{Kind: "field", Name: "repos", Owner: "PlaceOrder", StartLine: 4, Holds: []conformance.Reference{
				declared(ucOrderRepoGo, "", "OrderRepository"), declared(ucCartRepoGo, "", "CartRepository"),
			}, Type: declared(ucOrderRepoGo, "", "OrderRepository")},
			{Kind: "method", Name: "Execute", Owner: "PlaceOrder", Exported: true, StartLine: 8},
		})
		a := runOne(t, r, nil, files, facts, orderingWithUseCases(t, onlyOrder))
		if got := anchorsOf(a)[id]; strings.Join(got, ",") != ucAppGo+":4" {
			t.Fatalf("violations at %v, want the repos field for CartRepository", got)
		}
		if got := a.Violations()[0].Message(); !strings.Contains(got, "CartRepository, the repository of Cart") {
			t.Errorf("message %q does not name the unlisted repository", got)
		}
	})
	t.Run("a repository two aggregates share", func(t *testing.T) {
		shared := func(u vocab.UseCase) vocab.UbiquitousLanguage {
			knowledge, err := newRecordedLanguage("p", "", []vocab.BoundedContext{{
				Name: "ordering", Definition: "d", Line: 1,
				Aggregates: []vocab.Aggregate{
					{Name: "Order", Definition: "d", Identity: "OrderID", Repository: "OrderRepository", Line: 2},
					{Name: "Cart", Definition: "d", Identity: "CartID", Repository: "OrderRepository", Line: 4},
				},
				Services: []vocab.DomainService{{Name: "Pricing", Definition: "d", Line: 8}},
				UseCases: []vocab.UseCase{u},
			}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			return knowledge
		}
		facts, files := withApp([]conformance.Declaration{
			{Kind: "struct", Name: "OrderingService", Exported: true, StartLine: 3},
			{Kind: "method", Name: "PlaceOrder", Owner: "OrderingService", Exported: true, StartLine: 7},
		}, call("PlaceOrder", "OrderingService", "Add", ucOrderRepoGo, "OrderRepository", 11))
		both := onlyOrder
		both.Reads = []string{"Cart"}
		if e := evaluationOf(t, runOne(t, r, nil, files, facts, shared(both)), id, "ordering"); e.Outcome() != conformance.OutcomeConforms {
			t.Fatalf("PlaceOrder lists both aggregates OrderRepository serves; outcome %s", e.Outcome())
		}
		a := runOne(t, r, nil, files, facts, shared(onlyOrder))
		if got := anchorsOf(a)[id]; strings.Join(got, ",") != ucAppGo+":11" {
			t.Fatalf("violations at %v, want the call to OrderRepository, which also serves Cart", got)
		}
		if got := a.Violations()[0].Message(); !strings.Contains(got, "the repository of Cart") {
			t.Errorf("message %q does not name Cart", got)
		}
	})
}

func TestUseCaseCallsItsDecision(t *testing.T) {
	const id = "usecase/calls-its-domain-service"
	r := builtInRule(t, id)
	knowledge := orderingWithUseCases(t, placeOrder())
	method := []conformance.Declaration{
		{Kind: "struct", Name: "OrderingService", Exported: true, StartLine: 3},
		{Kind: "method", Name: "PlaceOrder", Owner: "OrderingService", Exported: true, StartLine: 7},
	}
	facts, files := withApp(method, call("PlaceOrder", "OrderingService", "Price", ucPricingGo, "Pricing", 9))
	if e := evaluationOf(t, runOne(t, r, nil, files, facts, knowledge), id, "ordering"); e.Outcome() != conformance.OutcomeConforms {
		t.Fatalf("PlaceOrder calls Pricing.Price; outcome %s %v", e.Outcome(), e.Unresolved())
	}
	facts, files = withApp(method)
	if got := anchorsOf(runOne(t, r, nil, files, facts, knowledge))[id]; strings.Join(got, ",") != ucAppGo+":7" {
		t.Fatalf("violations at %v, want PlaceOrder's declaration", got)
	}
	facts, files = withApp(method, conformance.Call{
		Callee: "Do", Line: 9, Enclosing: "PlaceOrder", EnclosingOwner: "OrderingService",
		Target: undetermined("the package failed to load"), Receiver: undetermined("the package failed to load"),
	})
	if e := evaluationOf(t, runOne(t, r, nil, files, facts, knowledge), id, "ordering"); e.Outcome() != conformance.OutcomeUndetermined {
		t.Fatalf("an unresolved call may reach Pricing; outcome %s", e.Outcome())
	}
}

func TestModelImportsNoUseCase(t *testing.T) {
	const id = "domain_isolation/model-imports-no-usecase"
	const songGo, addSongGo = "internal/song/domain/song.go", "internal/song/application/add_song.go"
	knowledge, err := newRecordedLanguage("p", "", []vocab.BoundedContext{{
		Name: "song", Definition: "d", Line: 1,
		Aggregates: []vocab.Aggregate{{Name: "Song", Definition: "d", Identity: "SongID", Repository: "SongRepository", Line: 2}},
		UseCases:   []vocab.UseCase{{Name: "AddSong", Definition: "d", Changes: []string{"Song"}, Line: 5}},
	}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	model := func(imports ...conformance.Import) conformance.LanguageFacts {
		f := resolvedGo("domain", []conformance.Declaration{
			{Kind: "struct", Name: "Song", Exported: true, StartLine: 6},
			{Kind: "interface", Name: "SongRepository", Exported: true, StartLine: 9},
		})
		f.ImportsAvailable, f.Imports = true, imports
		return f
	}
	app := resolvedGo("application", []conformance.Declaration{
		{Kind: "struct", Name: "AddSong", Exported: true, StartLine: 3},
		{Kind: "method", Name: "Execute", Owner: "AddSong", Exported: true, StartLine: 7},
	})
	app.ImportsAvailable = true
	zones := []rule.Zone{mustZone(t, "song", "internal/song/**")}
	files := observed(songGo, addSongGo)
	r := builtInRule(t, id)

	clean := map[string]conformance.LanguageFacts{songGo: model(), addSongGo: app}
	if e := evaluationOf(t, runOne(t, r, zones, files, clean, knowledge), id, "song"); e.Outcome() != conformance.OutcomeConforms {
		t.Fatalf("the model imports nothing; outcome %s", e.Outcome())
	}
	importing := map[string]conformance.LanguageFacts{
		songGo:    model(conformance.Import{Path: "example.com/mod/internal/song/application", Line: 3, Class: conformance.ImportInternal, TargetDir: "internal/song/application"}),
		addSongGo: app,
	}
	if got := anchorsOf(runOne(t, r, zones, files, importing, knowledge))[id]; strings.Join(got, ",") != songGo+":3" {
		t.Fatalf("violations at %v, want the model's import of the use case's package", got)
	}
}

func TestModelImportsNoUseCaseFileInTheSameFolder(t *testing.T) {
	const id = "domain_isolation/model-imports-no-usecase"
	const songTS, addSongTS = "src/song/song.ts", "src/song/add-song.ts"
	knowledge, err := newRecordedLanguage("p", "", []vocab.BoundedContext{{
		Name: "song", Definition: "d", Line: 1,
		Aggregates: []vocab.Aggregate{{Name: "Song", Definition: "d", Identity: "SongId", Repository: "SongRepository", Line: 2}},
		UseCases:   []vocab.UseCase{{Name: "AddSong", Definition: "d", Changes: []string{"Song"}, Line: 5}},
	}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ts := func(decls []conformance.Declaration, imports ...conformance.Import) conformance.LanguageFacts {
		return conformance.LanguageFacts{Language: rule.LanguageTypeScript, DeclarationsAvailable: true, ImportsAvailable: true, Declarations: decls, Imports: imports}
	}
	model := []conformance.Declaration{
		{Kind: "class", Name: "Song", Exported: true, StartLine: 5},
		{Kind: "interface", Name: "SongRepository", Exported: true, StartLine: 10},
	}
	addSong := ts([]conformance.Declaration{{Kind: "func", Name: "addSong", Exported: true, StartLine: 3}},
		conformance.Import{Path: "./song", Line: 1, Class: conformance.ImportInternal, TargetFile: songTS})
	zones := []rule.Zone{mustZone(t, "song", "src/song/**")}
	files := observed(songTS, addSongTS)
	r := builtInRule(t, id)

	clean := map[string]conformance.LanguageFacts{songTS: ts(model), addSongTS: addSong}
	if e := evaluationOf(t, runOne(t, r, zones, files, clean, knowledge), id, "song"); e.Outcome() != conformance.OutcomeConforms {
		t.Fatalf("only the use case imports the model; outcome %s", e.Outcome())
	}
	importing := map[string]conformance.LanguageFacts{
		songTS:    ts(model, conformance.Import{Path: "./add-song", Line: 1, Class: conformance.ImportInternal, TargetFile: addSongTS}),
		addSongTS: addSong,
	}
	if got := anchorsOf(runOne(t, r, zones, files, importing, knowledge))[id]; strings.Join(got, ",") != songTS+":1" {
		t.Fatalf("violations at %v, want the model's import of the use case's file", got)
	}
}
