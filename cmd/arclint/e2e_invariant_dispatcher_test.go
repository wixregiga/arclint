package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

const dispatcherOrderDomain = `version: 1
project: shop
contexts:
  ordering:
    definition: Taking and fulfilling customer orders.
    aggregates:
      Order:
        definition: A customer's request to place an order.
        identity: OrderID
        invariants:
          items-valid: Every order item is valid.
          total-bounded: An order total stays within limit.
    value_objects:
      OrderID:
        definition: The stable identity of an Order.
`

func checkDispatcherJSON(t *testing.T, root string, wantExit int) ([]diagnosticDoc, map[string]string) {
	t.Helper()
	stdout, stderr, code := runBin(t, root, os.Environ(), "check", "--format", "json", ".")
	if code != wantExit {
		t.Fatalf("check: exit %d, want %d\nstdout:\n%s\nstderr:\n%s", code, wantExit, stdout, stderr)
	}
	var docs []struct {
		diagnosticDoc
		Contract *struct {
			Owner  string `json:"owner"`
			Key    string `json:"key"`
			Status string `json:"status"`
		} `json:"contract"`
	}
	if err := json.Unmarshal([]byte(stdout), &docs); err != nil {
		t.Fatalf("parse check json: %v\n%s", err, stdout)
	}
	var violations []diagnosticDoc
	statuses := map[string]string{}
	for _, d := range docs {
		if d.Kind == "violation" {
			violations = append(violations, d.diagnosticDoc)
		}
		if d.Contract != nil && d.Contract.Owner == "Order" {
			statuses[d.Contract.Key] = d.Contract.Status
		}
	}
	return violations, statuses
}

func assertOrderClean(t *testing.T, root string) {
	t.Helper()
	vs, statuses := checkDispatcherJSON(t, root, 0)
	if len(vs) != 0 {
		t.Fatalf("expected zero violations, got %+v", vs)
	}
	for _, key := range []string{"items-valid", "total-bounded"} {
		if statuses[key] != "structurally_checked" {
			t.Fatalf("contract %s status = %q, want structurally_checked (%+v)", key, statuses[key], statuses)
		}
	}
}

func TestInvariantDispatcherAcrossLanguagesE2E(t *testing.T) {
	t.Run("go", func(t *testing.T) {
		setup := func(t *testing.T, src string) string {
			t.Helper()
			root := t.TempDir()
			write(t, root, "rules.arclint.yaml", "runtime: [go]\nzones:\n  src:\n    paths: [\"src/**\"]\n")
			write(t, root, "domain.arclint.yaml", dispatcherOrderDomain)
			write(t, root, "go.mod", "module example.com/shop\n\ngo 1.22\n")
			write(t, root, "src/order/order.go", src)
			return root
		}

		goSeq := `package order

import "errors"

type OrderID string

type Order struct {
	id OrderID
}

func NewOrder(id OrderID) (*Order, error) {
	o := &Order{id: id}
	if err := o.ensureInvariants(); err != nil {
		return nil, err
	}
	return o, nil
}

func (o *Order) Place() error {
	return o.ensureInvariants()
}

func (o *Order) Cancel() error {
	return o.ensureInvariants()
}

func (o *Order) ensureInvariants() error {
	if err := o.EnsureItemsValid(); err != nil {
		return err
	}
	return o.EnsureTotalBounded()
}

func (o *Order) EnsureItemsValid() error {
	if o.id == "" {
		return errors.New("invalid items")
	}
	return nil
}

func (o *Order) EnsureTotalBounded() error {
	return nil
}
`
		assertOrderClean(t, setup(t, goSeq))

		goJoin := strings.Replace(goSeq,
			"\tif err := o.EnsureItemsValid(); err != nil {\n\t\treturn err\n\t}\n\treturn o.EnsureTotalBounded()",
			"\treturn errors.Join(o.EnsureItemsValid(), o.EnsureTotalBounded())",
			1,
		)
		assertOrderClean(t, setup(t, goJoin))

		goExported := strings.ReplaceAll(goSeq, "ensureInvariants", "EnsureInvariants")
		assertOrderClean(t, setup(t, goExported))

		goMissing := strings.Replace(goSeq, "\treturn o.EnsureTotalBounded()", "\treturn nil", 1)
		vs, _ := checkDispatcherJSON(t, setup(t, goMissing), 1)
		if len(vs) != 3 {
			t.Fatalf("go missing invariant: got %d violations %+v, want 3", len(vs), vs)
		}
		for _, v := range vs {
			if v.RuleID != "invariant/enforced-at-every-mutation" || !strings.Contains(v.Message, "calls ensureInvariants, which does not call EnsureTotalBounded") {
				t.Errorf("unexpected go missing-invariant diagnostic: %+v", v)
			}
		}

		goImpure := strings.Replace(goSeq,
			"func (o *Order) ensureInvariants() error {\n",
			"func (o *Order) ensureInvariants() error {\n\tif err := helperCheck(); err != nil {\n\t\treturn err\n\t}\n",
			1,
		) + "\nfunc helperCheck() error { return nil }\n"
		vs, _ = checkDispatcherJSON(t, setup(t, goImpure), 1)
		if len(vs) != 6 {
			t.Fatalf("go impure dispatcher: got %d violations %+v, want 6", len(vs), vs)
		}
		for _, v := range vs {
			if !strings.Contains(v.Message, "which is not a pure invariant dispatcher (calls helperCheck)") {
				t.Errorf("unexpected go impure diagnostic: %+v", v)
			}
		}

		goSpoof := strings.Replace(goSeq, "o.EnsureTotalBounded()", "(&Validator{}).EnsureTotalBounded()", 1) + `
type Validator struct{}
func (*Validator) EnsureTotalBounded() error { return nil }
`
		vs, _ = checkDispatcherJSON(t, setup(t, goSpoof), 1)
		if len(vs) == 0 || !strings.Contains(vs[0].Message, "not a pure invariant dispatcher") {
			t.Fatalf("go collaborator spoof: got %+v", vs)
		}
	})

	t.Run("typescript", func(t *testing.T) {
		setup := func(t *testing.T, src string) string {
			t.Helper()
			root := t.TempDir()
			write(t, root, "rules.arclint.yaml", "runtime: [ts]\nzones:\n  src:\n    paths: [\"src/**\"]\n")
			write(t, root, "domain.arclint.yaml", dispatcherOrderDomain)
			write(t, root, "src/order/order.ts", src)
			return root
		}

		tsPrivate := `export type OrderID = string;
export class OrderError extends Error {}

export class Order {
  readonly id: OrderID;

  constructor(id: OrderID) {
    this.id = id;
    this.ensureInvariants();
  }

  place(): OrderError | void {
    return this.ensureInvariants();
  }

  private ensureInvariants(): OrderError | void {
    return this.ensureItemsValid() ?? this.ensureTotalBounded();
  }

  ensureItemsValid(): OrderError | void { return undefined; }
  ensureTotalBounded(): OrderError | void { return undefined; }
}
`
		assertOrderClean(t, setup(t, tsPrivate))

		tsPublic := strings.Replace(tsPrivate, "private ensureInvariants()", "ensureInvariants()", 1)
		assertOrderClean(t, setup(t, tsPublic))

		tsHash := strings.ReplaceAll(strings.Replace(tsPrivate, "private ensureInvariants()", "#ensureInvariants()", 1), "this.ensureInvariants()", "this.#ensureInvariants()")
		assertOrderClean(t, setup(t, tsHash))

		tsMissing := strings.Replace(tsHash, " ?? this.ensureTotalBounded()", "", 1)
		vs, _ := checkDispatcherJSON(t, setup(t, tsMissing), 1)
		if len(vs) != 2 {
			t.Fatalf("ts missing invariant: got %d violations %+v, want 2", len(vs), vs)
		}
		for _, v := range vs {
			if !strings.Contains(v.Message, "calls #ensureInvariants, which does not call ensureTotalBounded") {
				t.Errorf("unexpected ts missing diagnostic: %+v", v)
			}
		}

		tsImpure := strings.Replace(tsPrivate,
			"private ensureInvariants(): OrderError | void {\n",
			"private ensureInvariants(): OrderError | void {\n    this.helper();\n",
			1,
		) + "\n// trailing\n"
		tsImpure = strings.Replace(tsImpure, "ensureTotalBounded(): OrderError | void { return undefined; }", "ensureTotalBounded(): OrderError | void { return undefined; }\n  private helper(): void {}", 1)
		vs, _ = checkDispatcherJSON(t, setup(t, tsImpure), 1)
		if len(vs) != 4 {
			t.Fatalf("ts impure dispatcher: got %d violations %+v, want 4", len(vs), vs)
		}
		for _, v := range vs {
			if !strings.Contains(v.Message, "which is not a pure invariant dispatcher (calls Order.helper)") {
				t.Errorf("unexpected ts impure diagnostic: %+v", v)
			}
		}

		tsSpoof := strings.Replace(tsPrivate, "this.ensureTotalBounded()", "new Validator().ensureTotalBounded()", 1) + `
export class Validator {
  ensureTotalBounded(): OrderError | void { return undefined; }
}
`
		vs, _ = checkDispatcherJSON(t, setup(t, tsSpoof), 1)
		if len(vs) == 0 || !strings.Contains(vs[0].Message, "not a pure invariant dispatcher") {
			t.Fatalf("ts collaborator spoof: got %+v", vs)
		}
	})

	t.Run("python", func(t *testing.T) {
		setup := func(t *testing.T, src string) string {
			t.Helper()
			root := t.TempDir()
			write(t, root, "rules.arclint.yaml", "runtime: [py]\nzones:\n  src:\n    paths: [\"src/**\"]\n")
			write(t, root, "domain.arclint.yaml", dispatcherOrderDomain)
			write(t, root, "src/order/order.py", src)
			return root
		}

		pyPrivate := `class OrderID:
    pass


class OrderError(Exception):
    pass


class Order:
    id: OrderID

    def __init__(self, id: OrderID) -> None:
        self.id = id
        self._ensure_invariants()

    def place(self) -> OrderError | None:
        return self._ensure_invariants()

    def _ensure_invariants(self) -> OrderError | None:
        err = self.ensure_items_valid()
        if err is not None:
            return err
        return self.ensure_total_bounded()

    def ensure_items_valid(self) -> OrderError | None:
        return None

    def ensure_total_bounded(self) -> OrderError | None:
        return None
`
		assertOrderClean(t, setup(t, pyPrivate))

		pyPublic := strings.ReplaceAll(pyPrivate, "_ensure_invariants", "ensure_invariants")
		assertOrderClean(t, setup(t, pyPublic))

		pyMissing := strings.Replace(pyPrivate, "        return self.ensure_total_bounded()\n", "        return None\n", 1)
		vs, _ := checkDispatcherJSON(t, setup(t, pyMissing), 1)
		if len(vs) != 2 {
			t.Fatalf("py missing invariant: got %d violations %+v, want 2", len(vs), vs)
		}
		for _, v := range vs {
			if !strings.Contains(v.Message, "calls _ensure_invariants, which does not call ensure_total_bounded") {
				t.Errorf("unexpected py missing diagnostic: %+v", v)
			}
		}

		pyImpure := strings.Replace(pyPrivate,
			"    def _ensure_invariants(self) -> OrderError | None:\n",
			"    def _ensure_invariants(self) -> OrderError | None:\n        self._helper()\n",
			1,
		) + "\n    def _helper(self) -> None:\n        return None\n"
		vs, _ = checkDispatcherJSON(t, setup(t, pyImpure), 1)
		if len(vs) != 4 {
			t.Fatalf("py impure dispatcher: got %d violations %+v, want 4", len(vs), vs)
		}
		for _, v := range vs {
			if !strings.Contains(v.Message, "which is not a pure invariant dispatcher (calls Order._helper)") {
				t.Errorf("unexpected py impure diagnostic: %+v", v)
			}
		}
	})

	t.Run("rust", func(t *testing.T) {
		setup := func(t *testing.T, src string) string {
			t.Helper()
			root := t.TempDir()
			write(t, root, "rules.arclint.yaml", "runtime: [rs]\nzones:\n  src:\n    paths: [\"src/**\"]\n")
			write(t, root, "domain.arclint.yaml", dispatcherOrderDomain)
			write(t, root, "Cargo.toml", "[package]\nname = \"shop\"\nversion = \"0.1.0\"\nedition = \"2021\"\n")
			write(t, root, "src/lib.rs", "pub mod order;\n")
			write(t, root, "src/order/mod.rs", "pub mod order;\n")
			write(t, root, "src/order/order.rs", src)
			return root
		}

		rsPrivate := `pub struct OrderID(pub String);
pub struct OrderError;

pub struct Order {
    id: OrderID,
}

impl Order {
    pub fn new(id: OrderID) -> Result<Self, OrderError> {
        let order = Self { id };
        order.ensure_invariants()?;
        Ok(order)
    }

    pub fn place(&mut self) -> Result<(), OrderError> {
        self.ensure_invariants()
    }

    fn ensure_invariants(&self) -> Result<(), OrderError> {
        self.ensure_items_valid()?;
        self.ensure_total_bounded()?;
        Ok(())
    }

    pub fn ensure_items_valid(&self) -> Result<(), OrderError> {
        Ok(())
    }

    pub fn ensure_total_bounded(&self) -> Result<(), OrderError> {
        Ok(())
    }
}
`
		assertOrderClean(t, setup(t, rsPrivate))

		rsPublic := strings.Replace(rsPrivate, "fn ensure_invariants", "pub fn ensure_invariants", 1)
		assertOrderClean(t, setup(t, rsPublic))

		rsMissing := strings.Replace(rsPrivate, "        self.ensure_total_bounded()?;\n", "", 1)
		vs, _ := checkDispatcherJSON(t, setup(t, rsMissing), 1)
		if len(vs) != 2 {
			t.Fatalf("rs missing invariant: got %d violations %+v, want 2", len(vs), vs)
		}
		for _, v := range vs {
			if !strings.Contains(v.Message, "calls ensure_invariants, which does not call ensure_total_bounded") {
				t.Errorf("unexpected rs missing diagnostic: %+v", v)
			}
		}

		rsImpure := strings.Replace(rsPrivate,
			"    fn ensure_invariants(&self) -> Result<(), OrderError> {\n",
			"    fn ensure_invariants(&self) -> Result<(), OrderError> {\n        self.helper();\n",
			1,
		)
		rsImpure = strings.Replace(rsImpure,
			"    pub fn ensure_total_bounded(&self) -> Result<(), OrderError> {\n        Ok(())\n    }\n",
			"    pub fn ensure_total_bounded(&self) -> Result<(), OrderError> {\n        Ok(())\n    }\n\n    fn helper(&self) {}\n",
			1,
		)
		vs, _ = checkDispatcherJSON(t, setup(t, rsImpure), 1)
		if len(vs) != 4 {
			t.Fatalf("rs impure dispatcher: got %d violations %+v, want 4", len(vs), vs)
		}
		for _, v := range vs {
			if !strings.Contains(v.Message, "which is not a pure invariant dispatcher (calls Order.helper)") {
				t.Errorf("unexpected rs impure diagnostic: %+v", v)
			}
		}
	})
}
