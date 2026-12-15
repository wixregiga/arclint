package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDomainDefineUseCaseLists(t *testing.T) {
	root := domainFixture(t)
	mustRunDomain(t, root, "domain", "define", "bounded_context", "ordering", "--definition", "Taking and fulfilling customer orders.")
	mustRunDomain(t, root, "domain", "define", "aggregate", "Order", "--identity", "OrderID", "--repository", "OrderRepository", "--definition", "A customer's request to purchase products.")
	mustRunDomain(t, root, "domain", "define", "aggregate", "Cart", "--identity", "CartID", "--repository", "CartRepository", "--definition", "The products a customer holds before ordering.")
	out := mustRunDomain(t, root, "domain", "define", "usecase", "PlaceOrder", "--definition", "The customer turns a cart into an order.",
		"--started-by", "customer", "--changes", "Order", "--reads", "Cart")
	if !strings.Contains(out, "use case PlaceOrder") {
		t.Errorf("define report does not name a use case:\n%s", out)
	}
	read := func() string {
		data, err := os.ReadFile(filepath.Join(root, "domain.arclint.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	want := "    usecases:\n      PlaceOrder:\n        definition: The customer turns a cart into an order.\n        started_by: customer\n        changes: [Order]\n        reads: [Cart]\n"
	if got := read(); !strings.Contains(got, want) {
		t.Fatalf("file lacks:\n%s\nfile:\n%s", want, got)
	}
	mustRunDomain(t, root, "domain", "define", "usecase", "PlaceOrder", "--clear-reads")
	if got := read(); strings.Contains(got, "reads:") {
		t.Fatalf("--clear-reads left the list:\n%s", got)
	}
	_, _, code := runBin(t, root, os.Environ(), "domain", "define", "usecase", "PlaceOrder", "--reads", "Cart", "--clear-reads")
	if code == 0 {
		t.Fatal("--reads and --clear-reads together were accepted")
	}
	before := read()
	_, stderr, code := runBin(t, root, os.Environ(), "domain", "remove", "aggregate", "Order", "--context", "ordering")
	if code == 0 || !strings.Contains(stderr, `use case "PlaceOrder" lists "Order" under changes`) {
		t.Fatalf("removing an aggregate a use case lists: exit %d, stderr %s", code, stderr)
	}
	if read() != before {
		t.Fatal("a refused removal changed the domain file")
	}
}

func TestDomainGuidedDefinesAUseCase(t *testing.T) {
	root := domainFixture(t)
	mustRunDomain(t, root, "domain", "define", "bounded_context", "ordering", "--definition", "Taking and fulfilling customer orders.")
	mustRunDomain(t, root, "domain", "define", "aggregate", "Order", "--identity", "OrderID", "--repository", "OrderRepository", "--definition", "A customer's request to purchase products.")
	stdin := strings.Join([]string{
		"Use Case",
		"ordering",
		"PlaceOrder",
		"The customer turns a cart into an order.",
		"customer",
		"",
		"Order",
		"",
		"y",
		"",
	}, "\n")
	stdout, stderr, code := runBinStdin(t, root, os.Environ(), stdin, "domain", "define", "--guided")
	if code != 0 {
		t.Fatalf("guided use case: exit %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	for _, want := range []string{
		"Proposed definition:\n  Use Case: PlaceOrder\n  Definition: The customer turns a cart into an order.\n  Started by: customer\n  Changes: Order\n",
	} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("guided stdout missing %q:\n%s", want, stdout)
		}
	}
	data, err := os.ReadFile(filepath.Join(root, "domain.arclint.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "      PlaceOrder:\n        definition: The customer turns a cart into an order.\n        started_by: customer\n        changes: [Order]\n") {
		t.Fatalf("guided file content:\n%s", data)
	}
}
