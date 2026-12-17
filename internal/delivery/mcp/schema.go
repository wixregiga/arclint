package mcp

import "encoding/json"

var (
	discoverInputSchema = json.RawMessage(`{
  "type": "object",
  "additionalProperties": false,
  "properties": {
    "terms": {"type": "array", "items": {"type": "string"}},
    "claims": {"type": "array", "items": {"type": "string"}},
    "context": {"type": "string"},
    "level": {"type": "integer", "minimum": 1, "maximum": 4}
  }
}`)

	evaluateInputSchema = json.RawMessage(`{
  "type": "object",
  "additionalProperties": false,
  "properties": {
    "intent": {"type": "string", "enum": ["domain", "presentation", "technical"]},
    "audience": {"type": "string", "enum": ["all", "owner", "team", "developer"]},
    "expected_revision": {"type": "string"},
    "project": {"$ref": "#/$defs/project"},
    "items": {"type": "array", "items": {"$ref": "#/$defs/item"}},
    "links": {"type": "array", "items": {"$ref": "#/$defs/link"}}
  },
  "$defs": {
    "project": {
      "type": "object",
      "additionalProperties": false,
      "properties": {"name": {"type": "string"}, "description": {"type": "string"}}
    },
    "link": {
      "type": "object",
      "additionalProperties": false,
      "required": ["from", "kind", "to"],
      "properties": {"from": {"type": "string"}, "kind": {"type": "string"}, "to": {"type": "string"}}
    },
    "evidence": {
      "type": "object",
      "additionalProperties": false,
      "required": ["source_kind", "source", "quote"],
      "properties": {
        "source_kind": {"type": "string", "enum": ["customer_quote", "owner_answer", "developer_decision", "recording", "code", "test"]},
        "source": {"type": "string"},
        "quote": {"type": "string"},
        "yes": {"type": "array", "items": {"type": "string"}},
        "no": {"type": "array", "items": {"type": "string"}},
        "links": {
          "type": "array",
          "items": {
            "type": "object",
            "additionalProperties": false,
            "required": ["kind", "to"],
            "properties": {"kind": {"type": "string"}, "to": {"type": "string"}}
          }
        }
      }
    },
    "item": {
      "type": "object",
      "additionalProperties": false,
      "properties": {
        "id": {"type": "string"},
        "label": {"type": "string"},
        "context": {"type": "string"},
        "owner": {"type": "string"},
        "name": {"type": "string"},
        "evidence": {"type": "array", "items": {"$ref": "#/$defs/evidence"}},
        "claim": {"type": "string"},
        "check": {"type": "array", "items": {"type": "string"}},
        "definition": {"type": "string"},
        "statement": {"type": "string"},
        "on": {"type": "string"},
        "text": {"type": "string"},
        "identity": {"type": "string"},
        "aliases": {"type": "array", "items": {"type": "string"}},
        "repository": {"type": "string"},
        "factory": {"type": "string"},
        "raised_by": {"type": "string"},
        "verified_by": {"type": "array", "items": {"type": "string"}},
        "from": {"type": "string"},
        "to": {"type": "string"}
      }
    }
  }
}`)

	defineInputSchema = json.RawMessage(`{
  "type": "object",
  "additionalProperties": false,
  "required": ["expected_revision", "digest"],
  "properties": {
    "expected_revision": {"type": "string"},
    "digest": {"type": "string"},
    "project": {"$ref": "#/$defs/project"},
    "items": {"type": "array", "items": {"$ref": "#/$defs/item"}},
    "links": {"type": "array", "items": {"$ref": "#/$defs/link"}}
  },
  "$defs": {
    "project": {
      "type": "object",
      "additionalProperties": false,
      "properties": {"name": {"type": "string"}, "description": {"type": "string"}}
    },
    "link": {
      "type": "object",
      "additionalProperties": false,
      "required": ["from", "kind", "to"],
      "properties": {"from": {"type": "string"}, "kind": {"type": "string"}, "to": {"type": "string"}}
    },
    "evidence": {
      "type": "object",
      "additionalProperties": false,
      "required": ["source_kind", "source", "quote"],
      "properties": {
        "source_kind": {"type": "string", "enum": ["customer_quote", "owner_answer", "developer_decision", "recording", "code", "test"]},
        "source": {"type": "string"},
        "quote": {"type": "string"},
        "yes": {"type": "array", "items": {"type": "string"}},
        "no": {"type": "array", "items": {"type": "string"}},
        "links": {
          "type": "array",
          "items": {
            "type": "object",
            "additionalProperties": false,
            "required": ["kind", "to"],
            "properties": {"kind": {"type": "string"}, "to": {"type": "string"}}
          }
        }
      }
    },
    "item": {
      "type": "object",
      "additionalProperties": false,
      "properties": {
        "id": {"type": "string"},
        "label": {"type": "string"},
        "context": {"type": "string"},
        "owner": {"type": "string"},
        "name": {"type": "string"},
        "evidence": {"type": "array", "items": {"$ref": "#/$defs/evidence"}},
        "claim": {"type": "string"},
        "check": {"type": "array", "items": {"type": "string"}},
        "definition": {"type": "string"},
        "statement": {"type": "string"},
        "on": {"type": "string"},
        "text": {"type": "string"},
        "identity": {"type": "string"},
        "aliases": {"type": "array", "items": {"type": "string"}},
        "repository": {"type": "string"},
        "factory": {"type": "string"},
        "raised_by": {"type": "string"},
        "verified_by": {"type": "array", "items": {"type": "string"}},
        "from": {"type": "string"},
        "to": {"type": "string"}
      }
    }
  }
}`)

	removeInputSchema = json.RawMessage(`{
  "type": "object",
  "additionalProperties": false,
  "required": ["expected_revision", "concept"],
  "properties": {
    "expected_revision": {"type": "string"},
    "concept": {"type": "string"},
    "context": {"type": "string"},
    "owner": {"type": "string"},
    "name": {"type": "string"},
    "from": {"type": "string"},
    "to": {"type": "string"}
  }
}`)
)
