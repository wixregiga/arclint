//go:build linux

package clingo

import (
	"fmt"
	"runtime"
	"sync"

	"github.com/wixregiga/arclint/internal/application"
)

const warmPrelude = `
candidate(cand_0). val(yes; no).
#external ext_fact(cand_0, P, V) : pred(P), val(V).
#external focus_concept(cand_0, K) : concept(K, _, _, _, _).
direct_fact(cand_0, P, V, "direct") :- ext_fact(cand_0, P, V).
`

type warmSession struct {
	mu          sync.Mutex
	lib         *clingoLib
	ctrl, probe uintptr
	lits, plits map[string]int32
	closed      bool
}

func initWarmCtrl(lib *clingoLib, prog string, terms []string) (uintptr, map[string]int32, error) {
	ctrl, err := lib.newGroundedControl(prog)
	if err != nil {
		return 0, nil, err
	}
	var atoms uintptr
	if err := lib.setConfig(ctrl, [2]string{cfgModels, "0"}); err != nil || lib.controlSymbolicAtoms(ctrl, &atoms) == 0 {
		lib.controlFree(ctrl)
		if err != nil {
			return 0, nil, err
		}
		return 0, nil, lib.lastErr("symbolic_atoms")
	}
	lits := make(map[string]int32, len(terms))
	for _, term := range terms {
		var sym uint64
		var it uintptr
		var valid, ext uint8
		var lit int32
		if lib.parseTerm(term, 0, 0, 0, &sym) == 0 || lib.symbolicAtomsFind(atoms, sym, &it) == 0 ||
			lib.symbolicAtomsIsValid(atoms, it, &valid) == 0 || valid == 0 ||
			lib.symbolicAtomsIsExt(atoms, it, &ext) == 0 || ext == 0 ||
			lib.symbolicAtomsLiteral(atoms, it, &lit) == 0 {
			lib.controlFree(ctrl)
			return 0, nil, fmt.Errorf("lookup external %s failed", term)
		}
		lits[term] = lit
	}
	return ctrl, lits, nil
}

func openProbeSession(lib *clingoLib, progs embeddedPrograms, meta *metamodel) (*warmSession, error) {
	if lib == nil {
		return nil, fmt.Errorf("probe session: native libclingo unavailable")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	factTerms := make([]string, 0, len(meta.questions)*2)
	for p := range meta.questions {
		factTerms = append(factTerms, fmt.Sprintf("ext_fact(%s,%s,yes)", warmSlot, p), fmt.Sprintf("ext_fact(%s,%s,no)", warmSlot, p))
	}
	probe, plits, err := initWarmCtrl(lib, progs.runtimeModel+progs.engine+warmPrelude, factTerms)
	if err != nil {
		return nil, err
	}
	if err := lib.setConfig(probe, [2]string{cfgEnumMode, modeCautious}); err != nil {
		lib.controlFree(probe)
		return nil, err
	}
	return &warmSession{lib: lib, probe: probe, plits: plits}, nil
}

func openWarmSession(lib *clingoLib, progs embeddedPrograms, meta *metamodel) (*warmSession, error) {
	s, err := openProbeSession(lib, progs, meta)
	if err != nil {
		return nil, err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	allTerms := make([]string, 0, len(meta.questions)*2+len(meta.concepts))
	for p := range meta.questions {
		allTerms = append(allTerms, fmt.Sprintf("ext_fact(%s,%s,yes)", warmSlot, p), fmt.Sprintf("ext_fact(%s,%s,no)", warmSlot, p))
	}
	for k := range meta.concepts {
		allTerms = append(allTerms, fmt.Sprintf("focus_concept(%s,%s)", warmSlot, k))
	}
	ctrl, lits, err := initWarmCtrl(lib, progs.runtimeModel+progs.engine+progs.trace+warmPrelude, allTerms)
	if err != nil {
		_ = s.Close()
		return nil, err
	}
	s.ctrl, s.lits = ctrl, lits
	return s, nil
}

func (s *warmSession) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	for _, h := range []uintptr{s.ctrl, s.probe} {
		if h != 0 {
			s.lib.controlFree(h)
		}
	}
	s.ctrl, s.probe, s.closed = 0, 0, true
	return nil
}

func (s *warmSession) withAssigned(ctrl uintptr, lits map[string]int32, terms []string, fn func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return fmt.Errorf("warm session is closed")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	touched := make([]int32, 0, len(terms))
	defer func() {
		for _, lit := range touched {
			s.lib.controlAssignExternal(ctrl, lit, truthFalse)
		}
	}()
	for _, t := range terms {
		lit, ok := lits[t]
		if !ok || s.lib.controlAssignExternal(ctrl, lit, truthTrue) == 0 {
			return fmt.Errorf("assign external %s", t)
		}
		touched = append(touched, lit)
	}
	return fn()
}

func (s *warmSession) evalCandidate(facts []application.Evidence, focus []string) ([]string, []string, error) {
	terms := make([]string, 0, len(facts)+len(focus))
	for _, f := range facts {
		terms = append(terms, fmt.Sprintf("ext_fact(%s,%s,%s)", warmSlot, f.Predicate, boolYesNo(f.Value)))
	}
	for _, k := range focus {
		terms = append(terms, fmt.Sprintf("focus_concept(%s,%s)", warmSlot, k))
	}
	var ca, ba []string
	return ca, ba, s.withAssigned(s.ctrl, s.lits, terms, func() error {
		var err error
		if err = s.lib.setConfig(s.ctrl, [2]string{cfgEnumMode, modeCautious}); err == nil {
			ca, err = s.lib.runLastModel(s.ctrl, "warm cautious")
		}
		if err == nil {
			err = s.lib.setConfig(s.ctrl, [2]string{cfgEnumMode, modeBrave})
		}
		if err == nil {
			ba, err = s.lib.runLastModel(s.ctrl, "warm brave")
		}
		return err
	})
}

func (s *warmSession) probeWhatIf(baseFacts []application.Evidence, preds []string) (map[string][]string, error) {
	base, seen := make([]string, 0, len(baseFacts)), map[string]bool{}
	for _, f := range baseFacts {
		if t := fmt.Sprintf("ext_fact(%s,%s,%s)", warmSlot, f.Predicate, boolYesNo(f.Value)); !seen[t] {
			seen[t], base = true, append(base, t)
		}
	}
	out := make(map[string][]string, len(preds)*2)
	return out, s.withAssigned(s.probe, s.plits, base, func() error {
		for _, p := range preds {
			for _, v := range []string{valYes, valNo} {
				t := fmt.Sprintf("ext_fact(%s,%s,%s)", warmSlot, p, v)
				if !seen[t] {
					s.lib.controlAssignExternal(s.probe, s.plits[t], truthTrue)
				}
				atoms, err := s.lib.runLastModel(s.probe, "warm probe")
				if !seen[t] {
					s.lib.controlAssignExternal(s.probe, s.plits[t], truthFalse)
				}
				if err != nil {
					return err
				}
				out[p+"="+v] = atoms
			}
		}
		return nil
	})
}
