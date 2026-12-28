import { readFileSync } from "node:fs";
import path from "node:path";
import { describe, expect, it } from "vitest";
import {
  CONCEPTS,
  CONTEXT_CONCEPTS,
  MEMBER_CONCEPTS,
  OWNER_CONCEPTS,
  entriesOfContext,
  propertiesOf,
  type Concept,
} from "../../src/entities/language/index.ts";
import { countsLine } from "../../src/pages/studio/ui/ProjectPanel.tsx";
import type { ChangeRequest, ContextDocument, CountsDocument } from "../../src/shared/transport/index.ts";

interface ContractChangeProperty {
  domain: string;
  wire: string;
  kind: "scalar" | "list";
}

interface ContractConceptProperty {
  wire: string;
  required: boolean;
  kind: "scalar" | "list";
}

interface StudioContract {
  concepts: string[];
  contextConcepts: string[];
  ownerConcepts: Record<string, string[]>;
  memberConcepts: Record<string, string[]>;
  countsFields: string[];
  contextFields: string[];
  changeProperties: ContractChangeProperty[];
  conceptProperties: Record<string, ContractConceptProperty[]>;
}

const contractPath = path.resolve(import.meta.dirname, "metamodel-contract.json");
const contract: StudioContract = JSON.parse(readFileSync(contractPath, "utf8"));

const PENDING_STUDIO_ISSUE_230 = {
  concepts: new Set<string>(["use_case"]),
  countsFields: new Set<string>(["useCases"]),
  contextFields: new Set<string>(["useCases"]),
  changeProperties: new Set<string>(["startedBy", "decidedBy", "changes", "reads"]),
};

function assertParityWithBidirectionalWaiver(label: string, actual: readonly string[], expected: readonly string[], waived: ReadonlySet<string>) {
  const actualSet = new Set(actual);
  const expectedSet = new Set(expected);

  for (const item of expected) {
    if (waived.has(item)) {
      expect(actualSet.has(item), `${label}: waived item "${item}" is now implemented; remove it from PENDING_STUDIO_ISSUE_230`).toBe(false);
    } else {
      expect(actualSet.has(item), `${label}: missing "${item}" from metamodel-contract.json`).toBe(true);
    }
  }
  for (const item of actual) {
    expect(expectedSet.has(item), `${label}: unexpected item "${item}" absent from metamodel-contract.json`).toBe(true);
  }
  for (const item of waived) {
    expect(expectedSet.has(item), `${label}: stale waiver "${item}" absent from metamodel-contract.json`).toBe(true);
  }
}

const COUNTS_DOCUMENT_KEYS = {
  contexts: true,
  aggregates: true,
  entities: true,
  valueObjects: true,
  invariants: true,
  assertions: true,
  specifications: true,
  events: true,
  services: true,
  questions: true,
  relations: true,
} satisfies Record<keyof CountsDocument, true>;

const CONTEXT_DOCUMENT_KEYS = {
  name: true,
  definition: true,
  aggregates: true,
  valueObjects: true,
  events: true,
  services: true,
  specifications: true,
  questions: true,
} satisfies Record<keyof ContextDocument, true>;

const CHANGE_REQUEST_KEYS = {
  definition: true,
  statement: true,
  on: true,
  verifiedBy: true,
  text: true,
  identity: true,
  aliases: true,
  repository: true,
  factory: true,
  raisedBy: true,
} satisfies Record<keyof ChangeRequest, true>;

describe("Studio metamodel contract parity", () => {
  it("keeps CONCEPTS and CONTEXT_CONCEPTS aligned with metamodel-contract.json modulo #230", () => {
    assertParityWithBidirectionalWaiver("CONCEPTS", CONCEPTS, contract.concepts, PENDING_STUDIO_ISSUE_230.concepts);
    assertParityWithBidirectionalWaiver("CONTEXT_CONCEPTS", CONTEXT_CONCEPTS, contract.contextConcepts, PENDING_STUDIO_ISSUE_230.concepts);
  });

  it("keeps owner and member nesting aligned with metamodel-contract.json", () => {
    expect(OWNER_CONCEPTS).toEqual(contract.ownerConcepts);
    expect(MEMBER_CONCEPTS).toEqual(contract.memberConcepts);
  });

  it("keeps propertiesOf aligned in wire name, requiredness, and scalar/list shape", () => {
    for (const concept of CONCEPTS) {
      const actual = propertiesOf(concept).map((p) => ({
        wire: p.name,
        required: p.required,
        kind: p.shape === "list" ? "list" : "scalar",
      }));
      expect(actual, `propertiesOf(${concept})`).toEqual(contract.conceptProperties[concept]);
    }
  });

  it("keeps transport DTO keys aligned with metamodel-contract.json modulo #230", () => {
    assertParityWithBidirectionalWaiver("CountsDocument", Object.keys(COUNTS_DOCUMENT_KEYS), contract.countsFields, PENDING_STUDIO_ISSUE_230.countsFields);
    assertParityWithBidirectionalWaiver("ContextDocument", Object.keys(CONTEXT_DOCUMENT_KEYS), contract.contextFields, PENDING_STUDIO_ISSUE_230.contextFields);
    assertParityWithBidirectionalWaiver(
      "ChangeRequest",
      Object.keys(CHANGE_REQUEST_KEYS),
      contract.changeProperties.map((p) => p.wire),
      PENDING_STUDIO_ISSUE_230.changeProperties,
    );
  });

  it("flattens every unwaived context concept in entriesOfContext and formats counts in countsLine", () => {
    const entries = entriesOfContext({
      name: "sales",
      definition: "Selling.",
      aggregates: [{ name: "Order", definition: "An order.", identity: "OrderID" }],
      valueObjects: [{ name: "Money", definition: "Amount." }],
      events: [{ name: "OrderPlaced", definition: "Placed." }],
      services: [{ name: "Pricing", definition: "Prices." }],
      specifications: [{ name: "Overdue", definition: "Past due." }],
      questions: [{ key: "refund", text: "When?" }],
    });
    const seen = new Set<Concept>(entries.map((e) => e.concept));
    for (const concept of CONTEXT_CONCEPTS) {
      expect(seen.has(concept), `entriesOfContext dropped ${concept}`).toBe(true);
    }

    const line = countsLine({
      contexts: 1,
      aggregates: 1,
      entities: 1,
      valueObjects: 1,
      invariants: 1,
      assertions: 1,
      specifications: 1,
      events: 1,
      services: 1,
      questions: 1,
      relations: 1,
    });
    for (const expected of ["1 context", "1 aggregate", "1 entity", "1 value object", "1 invariant", "1 assertion", "1 specification", "1 event", "1 service", "1 question", "1 relation"]) {
      expect(line).toContain(expected);
    }
  });
});
