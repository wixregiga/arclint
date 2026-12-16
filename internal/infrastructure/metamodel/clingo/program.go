// Package clingo implements application.ConceptClassifier using the embedded
// canonical ASP logic programs executed by libclingo.so.4 (via purego) with a
// clingo subprocess fallback.
package clingo

import (
	"fmt"
	"io/fs"
	"strings"

	clingoprogram "github.com/wixregiga/arclint/metamodel/clingo"
)

const (
	valYes, valNo           = "yes", "no"
	dirProve, dirRefute     = "prove", "refute"
	modeCautious, modeBrave = "cautious", "brave"
	warmSlot                = "cand_0"
	cfgEnumMode             = "solve.enum_mode"
	cfgModels               = "solve.models"
	cfgOptStrategy          = "solver.opt_strategy"
	atomSupported           = "supported_in_world"
	atomContradicted        = "contradicted_in_world"
	atomDeferred            = "deferred"
	atomConceptConflict     = "concept_conflict"
	atomPinnedHard          = "pinned_hard"
	linkHomonymSplits       = "homonym_splits"
	linkRootCandidate       = "root_candidate_of"
)

type embeddedPrograms struct{ runtimeModel, engine, trace, abduction, projection string }

func loadEmbeddedPrograms() (embeddedPrograms, error) {
	// Deterministic explicit order: never include ownership.lp or audit.lp.
	groups := [][]string{
		{"canonical/metamodel.lp", "canonical/relations.lp", "conventions/bridges.lp", "conventions/guidance.lp", "conventions/interview.lp", "conventions/policy.lp", "conventions/questions.lp", "conventions/verdicts.lp", "engine/reasoning.lp"},
		{"engine/engine.lp"},
		{"engine/trace.lp"},
		{"engine/abduction.lp"},
		{"canonical/sources.lp", "canonical/provenance.lp", "engine/projection.lp"},
	}
	parts := make([]string, len(groups))
	for i, files := range groups {
		var b strings.Builder
		for _, p := range files {
			data, err := fs.ReadFile(clingoprogram.Files, p)
			if err != nil {
				return embeddedPrograms{}, fmt.Errorf("read embedded %s: %w", p, err)
			}
			b.Write(data)
			b.WriteByte('\n')
		}
		parts[i] = b.String()
	}
	return embeddedPrograms{parts[0], parts[1], parts[2], parts[3], parts[0] + parts[4]}, nil
}

func aspQuote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\r", " ", "\n", " ").Replace(s) + `"`
}

func parseAtom(atom string) (string, []string) {
	idx := strings.IndexByte(atom, '(')
	if idx < 0 || !strings.HasSuffix(atom, ")") {
		return atom, nil
	}
	body := atom[idx+1 : len(atom)-1]
	var args []string
	var buf strings.Builder
	depth, inStr, esc := 0, false, false
	flush := func() {
		s := strings.TrimSpace(buf.String())
		if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
			s = strings.NewReplacer(`\"`, `"`, `\\`, `\`).Replace(s[1 : len(s)-1])
		}
		args = append(args, s)
		buf.Reset()
	}
	for i := range len(body) {
		ch := body[i]
		if inStr {
			buf.WriteByte(ch)
			esc, inStr = !esc && ch == '\\', esc || ch != '"'
			continue
		}
		if ch == ',' && depth == 0 {
			flush()
			continue
		}
		switch ch {
		case '"':
			inStr = true
		case '(':
			depth++
		case ')':
			depth--
		}
		buf.WriteByte(ch)
	}
	if buf.Len() > 0 {
		flush()
	}
	return atom[:idx], args
}
