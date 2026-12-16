//go:build linux

package clingo

import (
	"fmt"
	"runtime"
	"strconv"
)

type nativeBackend struct{ lib *clingoLib }

func (b nativeBackend) withControl(program string, fn func(ctrl uintptr) error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ctrl, err := b.lib.newGroundedControl(program)
	if err != nil {
		return err
	}
	defer b.lib.controlFree(ctrl)
	return fn(ctrl)
}

func (b nativeBackend) solve(program string, opts ...[2]string) ([]string, error) {
	var atoms []string
	return atoms, b.withControl(program, func(ctrl uintptr) error {
		if err := b.lib.setConfig(ctrl, opts...); err != nil {
			return err
		}
		var err error
		atoms, err = b.lib.runLastModel(ctrl, "solve")
		return err
	})
}

func (b nativeBackend) solveCautiousBrave(program string) ([]string, []string, error) {
	var ca, ba []string
	return ca, ba, b.withControl(program, func(ctrl uintptr) error {
		var err error
		if err = b.lib.setConfig(ctrl, [2]string{cfgModels, "0"}, [2]string{cfgEnumMode, modeCautious}); err == nil {
			ca, err = b.lib.runLastModel(ctrl, modeCautious)
		}
		if err == nil {
			err = b.lib.setConfig(ctrl, [2]string{cfgEnumMode, modeBrave})
		}
		if err == nil {
			ba, err = b.lib.runLastModel(ctrl, modeBrave)
		}
		return err
	})
}

func (b nativeBackend) solveOptN(program string, maxModels int) ([][]string, error) {
	var models [][]string
	err := b.withControl(program, func(ctrl uintptr) error {
		if err := b.lib.setConfig(ctrl,
			[2]string{"solve.opt_mode", "optN"}, [2]string{"solve.project", "auto,3"},
			[2]string{cfgModels, strconv.Itoa(maxModels)}, [2]string{cfgOptStrategy, "usc"},
		); err != nil {
			return err
		}
		res, err := b.lib.runSolve(ctrl, "optN", func(model uintptr) error {
			var proven uint8
			if b.lib.modelOptimalityProven(model, &proven) == 0 {
				return b.lib.lastErr("optimality_proven")
			}
			if proven == 0 {
				return nil
			}
			atoms, err := b.lib.readModelAtoms(model)
			if err == nil {
				models = append(models, atoms)
			}
			return err
		})
		if err == nil && (res&solveUNSAT != 0 || res&solveSAT == 0) {
			models = nil
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return dedupeSortedModelSets(models), nil
}

func (l *clingoLib) runLastModel(ctrl uintptr, op string) ([]string, error) {
	var last []string
	res, err := l.runSolve(ctrl, op, func(model uintptr) error {
		atoms, err := l.readModelAtoms(model)
		if err == nil {
			last = atoms
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	if res&solveUNSAT != 0 || res&solveSAT == 0 {
		return nil, fmt.Errorf("clingo %s: unsatisfiable", op)
	}
	return last, nil
}

func (l *clingoLib) runSolve(ctrl uintptr, op string, onModel func(uintptr) error) (uint32, error) {
	var handle uintptr
	if l.controlSolve(ctrl, solveModeYield, nil, 0, 0, 0, &handle) == 0 {
		return 0, l.lastErr("solve " + op)
	}
	defer func() { _ = l.solveHandleClose(handle) }()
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
	var res uint32
	if l.solveHandleGet(handle, &res) == 0 {
		return 0, l.lastErr("solve_handle_get " + op)
	}
	if res&solveInterrupted != 0 {
		return 0, fmt.Errorf("clingo %s: solve interrupted", op)
	}
	return res, nil
}
