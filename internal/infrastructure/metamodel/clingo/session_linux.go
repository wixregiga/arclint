//go:build linux

package clingo

import (
	"fmt"
	"runtime"
	"sync"

	"github.com/wixregiga/arclint/internal/application"
)

type (
	warmCtrl struct {
		lib      *clingoLib
		ctrl     uintptr
		lits     map[string]int32
		poisoned bool
	}
	ctrlPool struct {
		lib    *clingoLib
		prog   string
		terms  []string
		opts   [][2]string
		mu     sync.Mutex
		idle   []*warmCtrl
		closed bool
	}
)

func newCtrlPool(lib *clingoLib, prog string, terms []string, opts ...[2]string) *ctrlPool {
	return &ctrlPool{lib: lib, prog: prog, terms: terms, opts: opts}
}

func newWarmCtrl(lib *clingoLib, prog string, terms []string, opts ...[2]string) (*warmCtrl, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ctrl, err := lib.newGroundedControl(prog)
	if err != nil {
		return nil, err
	}
	var atoms uintptr
	if err := lib.setConfig(ctrl, append([][2]string{{cfgModels, "0"}}, opts...)...); err != nil || lib.controlSymbolicAtoms(ctrl, &atoms) == 0 {
		lib.controlFree(ctrl)
		if err != nil {
			return nil, err
		}
		return nil, lib.lastErr("symbolic_atoms")
	}
	lits := make(map[string]int32, len(terms))
	for _, term := range terms {
		var sym, it uint64
		var valid, ext uint8
		var lit int32
		if lib.parseTerm(term, 0, 0, 0, &sym) == 0 || lib.symbolicAtomsFind(atoms, sym, &it) == 0 ||
			lib.symbolicAtomsIsValid(atoms, it, &valid) == 0 || valid == 0 ||
			lib.symbolicAtomsIsExt(atoms, it, &ext) == 0 || ext == 0 ||
			lib.symbolicAtomsLiteral(atoms, it, &lit) == 0 {
			lib.controlFree(ctrl)
			return nil, fmt.Errorf("lookup external %s failed", term)
		}
		lits[term] = lit
	}
	return &warmCtrl{lib: lib, ctrl: ctrl, lits: lits}, nil
}

// invalidate poisons and frees the native control at most once.
// Caller must hold runtime.LockOSThread().
func (w *warmCtrl) invalidate() {
	w.poisoned = true
	if w.ctrl != 0 {
		w.lib.controlFree(w.ctrl)
		w.ctrl = 0
	}
}

func (w *warmCtrl) assignLit(lit, truth int32, label string) error {
	if w.poisoned || w.ctrl == 0 {
		return fmt.Errorf("%s: warm control is invalidated", label)
	}
	if w.lib.controlAssignExternal(w.ctrl, lit, truth) == 0 {
		err := w.lib.lastErr(label)
		w.invalidate()
		return err
	}
	return nil
}

func (w *warmCtrl) withAssigned(terms []string, fn func() error) (retErr error) {
	if w.poisoned || w.ctrl == 0 {
		return fmt.Errorf("warm control is invalidated")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	touched, seen := make([]int32, 0, len(terms)), make(map[int32]bool, len(terms))
	defer func() {
		for _, lit := range touched {
			if w.poisoned || w.ctrl == 0 {
				return
			}
			if err := w.assignLit(lit, truthFalse, "reset external"); err != nil {
				if retErr == nil {
					retErr = err
				}
				return
			}
		}
	}()
	for _, t := range terms {
		lit, ok := w.lits[t]
		if !ok {
			w.invalidate()
			return fmt.Errorf("unknown external %s", t)
		}
		if !seen[lit] {
			if err := w.assignLit(lit, truthTrue, "assign external "+t); err != nil {
				return err
			}
			seen[lit], touched = true, append(touched, lit)
		}
	}
	return fn()
}

func (p *ctrlPool) withCtrl(fn func(*warmCtrl) error) error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return fmt.Errorf("control pool is closed")
	}
	var c *warmCtrl
	if n := len(p.idle); n > 0 {
		c, p.idle = p.idle[n-1], p.idle[:n-1]
	}
	p.mu.Unlock()
	if c == nil {
		var err error
		if c, err = newWarmCtrl(p.lib, p.prog, p.terms, p.opts...); err != nil {
			return err
		}
	}
	err := fn(c)
	p.mu.Lock()
	if p.closed || err != nil || c.poisoned || c.ctrl == 0 {
		p.mu.Unlock()
		if c.ctrl != 0 {
			runtime.LockOSThread()
			c.invalidate()
			runtime.UnlockOSThread()
		}
		return err
	}
	p.idle = append(p.idle, c)
	p.mu.Unlock()
	return nil
}

func (p *ctrlPool) warm() error { return p.withCtrl(func(*warmCtrl) error { return nil }) }

func extFactTerm(pred, val string) string {
	return fmt.Sprintf("ext_fact(%s,%s,%s)", warmSlot, pred, val)
}

func (p *ctrlPool) evalCandidate(facts []application.Evidence, focus []string) (ca, ba []string, err error) {
	terms := make([]string, 0, len(facts)+len(focus))
	for _, f := range facts {
		terms = append(terms, extFactTerm(f.Predicate, boolYesNo(f.Value)))
	}
	for _, k := range focus {
		terms = append(terms, fmt.Sprintf("focus_concept(%s,%s)", warmSlot, k))
	}
	return ca, ba, p.withCtrl(func(w *warmCtrl) error {
		return w.withAssigned(terms, func() error {
			if err = w.lib.setConfig(w.ctrl, [2]string{cfgEnumMode, modeCautious}); err == nil {
				ca, err = w.lib.runLastModel(w.ctrl, "warm cautious")
			}
			if err == nil {
				if err = w.lib.setConfig(w.ctrl, [2]string{cfgEnumMode, modeBrave}); err == nil {
					ba, err = w.lib.runLastModel(w.ctrl, "warm brave")
				}
			}
			return err
		})
	})
}

func (p *ctrlPool) probeWhatIf(baseFacts []application.Evidence, preds []string) (map[string][]string, error) {
	base, seen := make([]string, 0, len(baseFacts)), make(map[string]bool, len(baseFacts))
	for _, f := range baseFacts {
		if t := extFactTerm(f.Predicate, boolYesNo(f.Value)); !seen[t] {
			seen[t], base = true, append(base, t)
		}
	}
	out := make(map[string][]string, len(preds)*2)
	return out, p.withCtrl(func(w *warmCtrl) error {
		return w.withAssigned(base, func() error {
			for _, pred := range preds {
				for _, v := range []string{valYes, valNo} {
					t := extFactTerm(pred, v)
					lit, ok := w.lits[t]
					if !ok {
						w.invalidate()
						return fmt.Errorf("unknown probe external %s", t)
					}
					if !seen[t] {
						if err := w.assignLit(lit, truthTrue, "assign probe external "+t); err != nil {
							return err
						}
					}
					atoms, err := w.lib.runLastModel(w.ctrl, "warm probe")
					if err != nil {
						w.invalidate()
						return err
					}
					if !seen[t] {
						if rerr := w.assignLit(lit, truthFalse, "reset probe external "+t); rerr != nil {
							return rerr
						}
					}
					out[pred+"="+v] = atoms
				}
			}
			return nil
		})
	})
}

func (p *ctrlPool) Close() error {
	p.mu.Lock()
	idle := p.idle
	p.closed, p.idle = true, nil
	p.mu.Unlock()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	for _, c := range idle {
		c.invalidate()
	}
	return nil
}
