package clingo

import (
	"fmt"
	"io/fs"
	"sort"
	"strings"

	clingoprogram "github.com/wixregiga/arclint/metamodel/clingo"
)

const (
	valYes, valNo, warmSlot                = "yes", "no", "cand_0"
	modeCautious, modeBrave                = "cautious", "brave"
	dirProve, dirRefute                    = "prove", "refute"
	cfgEnumMode, cfgModels, cfgOptStrategy = "solve.enum_mode", "solve.models", "solver.opt_strategy"
	optStrategyUSC                         = "usc"
	linkHomonymSplits                      = "homonym_splits"
	atomSupported                          = "supported_in_world"
	atomContradicted                       = "contradicted_in_world"
	atomDeferred                           = "deferred"
	warmPrelude                            = `candidate(cand_0). val(yes; no).
#external ext_fact(cand_0, P, V) : pred(P), val(V).
#external focus_concept(cand_0, K) : concept(K, _, _, _, _).
direct_fact(cand_0, P, V, "direct") :- ext_fact(cand_0, P, V).`
)

type embeddedPrograms struct{ model, engine, probeEngine, trace, abduction, projection string }

func loadEmbeddedPrograms() (embeddedPrograms, error) {
	read := func(paths ...string) (string, error) {
		var b strings.Builder
		for _, p := range paths {
			data, err := fs.ReadFile(clingoprogram.Files, p)
			if err != nil {
				return "", fmt.Errorf("read embedded %s: %w", p, err)
			}
			b.Write(data)
			b.WriteByte('\n')
		}
		return b.String(), nil
	}
	var mp []string
	for _, pat := range []string{"canonical/*.lp", "conventions/*.lp"} {
		m, err := fs.Glob(clingoprogram.Files, pat)
		if err != nil {
			return embeddedPrograms{}, fmt.Errorf("glob %s: %w", pat, err)
		}
		sort.Strings(m)
		mp = append(mp, m...)
	}
	model, err := read(append(mp, "engine/reasoning.lp")...)
	if err != nil {
		return embeddedPrograms{}, err
	}
	var p [4]string
	for i, name := range []string{"engine/engine.lp", "engine/trace.lp", "engine/abduction.lp", "engine/projection.lp"} {
		if p[i], err = read(name); err != nil {
			return embeddedPrograms{}, err
		}
	}
	var pb strings.Builder
	for _, line := range strings.Split(p[0], "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "#show ") {
			pb.WriteString(line + "\n")
		}
	}
	pb.WriteString("#show supported_in_world/2.\n#show contradicted_in_world/2.\n#show deferred/3.\n#show conflict/2.\n")
	return embeddedPrograms{model, p[0], pb.String(), p[1], p[2], model + p[3]}, nil
}

func normalizeSource(s string) string {
	return strings.NewReplacer("\r", " ", "\n", " ").Replace(s)
}

func aspQuote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(normalizeSource(s)) + `"`
}

func parseAtom(atom string) (string, []string) {
	idx := strings.IndexByte(atom, '(')
	if idx < 0 || !strings.HasSuffix(atom, ")") {
		return atom, nil
	}
	body, args, depth, inStr, esc, start := atom[idx+1:len(atom)-1], []string(nil), 0, false, false, 0
	emit := func(end int) {
		s := strings.TrimSpace(body[start:end])
		if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
			s = strings.NewReplacer(`\"`, `"`, `\\`, `\`).Replace(s[1 : len(s)-1])
		}
		args, start = append(args, s), end+1
	}
	for i := range len(body) {
		switch ch := body[i]; {
		case inStr:
			esc, inStr = !esc && ch == '\\', esc || ch != '"'
		case ch == ',' && depth == 0:
			emit(i)
		case ch == '"':
			inStr = true
		case ch == '(':
			depth++
		case ch == ')':
			depth--
		}
	}
	if start < len(body) {
		emit(len(body))
	}
	return atom[:idx], args
}
