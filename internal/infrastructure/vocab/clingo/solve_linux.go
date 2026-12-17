//go:build linux

package clingo

import (
	"fmt"
	"runtime"
	"sort"
	"strconv"
	"strings"
)

func (l *clingoLib) withControl(program string, singleShot bool, fn func(uintptr) error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var args []string
	if singleShot {
		args = []string{"--single-shot"}
	}
	ctrl, err := l.newGroundedControl(program, args...)
	if err != nil {
		return err
	}
	defer l.controlFree(ctrl)
	return fn(ctrl)
}

func (l *clingoLib) solve(program string, opts ...[2]string) (atoms []string, err error) {
	return atoms, l.withControl(program, true, func(ctrl uintptr) error {
		if err = l.setConfig(ctrl, opts...); err == nil {
			atoms, err = l.runLastModel(ctrl, "solve")
		}
		return err
	})
}

func (l *clingoLib) solveCautiousBrave(program string) (ca, ba []string, err error) {
	return ca, ba, l.withControl(program, false, func(ctrl uintptr) error {
		if err = l.setConfig(ctrl, [2]string{cfgModels, "0"}, [2]string{cfgEnumMode, modeCautious}); err == nil {
			ca, err = l.runLastModel(ctrl, modeCautious)
		}
		if err == nil {
			if err = l.setConfig(ctrl, [2]string{cfgEnumMode, modeBrave}); err == nil {
				ba, err = l.runLastModel(ctrl, modeBrave)
			}
		}
		return err
	})
}

func (l *clingoLib) solveOptN(program string, maxModels int) ([][]string, error) {
	var out [][]string
	seen := map[string]bool{}
	err := l.withControl(program, true, func(ctrl uintptr) error {
		if err := l.setConfig(ctrl,
			[2]string{"solve.opt_mode", "optN"}, [2]string{"solve.project", "auto,3"},
			[2]string{cfgModels, strconv.Itoa(maxModels)}, [2]string{"solver.opt_strategy", "usc"},
		); err != nil {
			return err
		}
		var syms []uint64
		res, err := l.runSolve(ctrl, "optN", func(model uintptr) error {
			var proven uint8
			if l.modelOptimalityProven(model, &proven) == 0 {
				return l.lastErr("optimality_proven")
			}
			if proven == 0 {
				return nil
			}
			if err := l.readModelSymbols(model, &syms); err != nil {
				return err
			}
			atoms, err := l.symbolsToStrings(syms)
			if err != nil {
				return err
			}
			sort.Strings(atoms)
			if key := strings.Join(atoms, "\x00"); !seen[key] {
				seen[key], out = true, append(out, atoms)
			}
			return nil
		})
		if err == nil && (res&solveUNSAT != 0 || res&solveSAT == 0) {
			out = nil
		}
		return err
	})
	return out, err
}

func (l *clingoLib) runLastModel(ctrl uintptr, op string) ([]string, error) {
	var syms []uint64
	res, err := l.runSolve(ctrl, op, func(model uintptr) error { return l.readModelSymbols(model, &syms) })
	if err != nil {
		return nil, err
	}
	if res&solveUNSAT != 0 || res&solveSAT == 0 {
		return nil, fmt.Errorf("clingo %s: unsatisfiable", op)
	}
	return l.symbolsToStrings(syms)
}

func (l *clingoLib) runSolve(ctrl uintptr, op string, onModel func(uintptr) error) (res uint32, retErr error) {
	var handle uintptr
	if l.controlSolve(ctrl, solveModeYield, nil, 0, 0, 0, &handle) == 0 {
		return 0, l.lastErr("solve " + op)
	}
	defer func() {
		if l.solveHandleClose(handle) == 0 && retErr == nil {
			retErr = l.lastErr("solve_handle_close " + op)
		}
	}()
	for {
		var model uintptr
		if l.solveHandleResume(handle) == 0 || l.solveHandleModel(handle, &model) == 0 {
			return 0, l.lastErr(op + " model")
		}
		if model == 0 {
			break
		}
		if err := onModel(model); err != nil {
			return 0, err
		}
	}
	if l.solveHandleGet(handle, &res) == 0 {
		return 0, l.lastErr("solve_handle_get " + op)
	}
	if res&solveInterrupted != 0 {
		return 0, fmt.Errorf("clingo %s: solve interrupted", op)
	}
	return res, nil
}
