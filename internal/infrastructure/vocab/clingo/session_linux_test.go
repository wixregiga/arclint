//go:build linux

package clingo

import (
	"testing"

	"github.com/wixregiga/arclint/internal/application"
)

// P0 #3 regression: any assign or reset failure must poison and free the native
// control exactly once, never call AssignExternal with ctrl==0 or after failure,
// and never return a damaged control to the pool.
func TestWarmCtrlPoisonAndPoolDiscardOnAssignResetFailures(t *testing.T) {
	t.Parallel()

	type call struct {
		ctrl  uintptr
		lit   int32
		truth int32
	}

	runCase := func(t *testing.T, failAt int, useProbe, failSolve bool) {
		t.Helper()
		var (
			calls     []call
			frees     map[uintptr]int
			failed    bool
			afterFail bool
			zeroCtrl  bool
		)
		frees = map[uintptr]int{}
		callIdx := 0

		fakeLib := &clingoLib{
			errorMessage: func() string { return "injected failure" },
			controlFree: func(c uintptr) {
				frees[c]++
			},
			controlAssignExternal: func(c uintptr, lit, truth int32) uint8 {
				callIdx++
				if c == 0 {
					zeroCtrl = true
				}
				if failed {
					afterFail = true
				}
				calls = append(calls, call{ctrl: c, lit: lit, truth: truth})
				if failAt > 0 && callIdx == failAt {
					failed = true
					return 0
				}
				return 1
			},
			controlSolve: func(_ uintptr, _ uint32, _ *int32, _ uintptr, _, _ uintptr, out *uintptr) uint8 {
				if failSolve {
					failed = true
					return 0
				}
				*out = 0x2222
				return 1
			},
			solveHandleResume: func(uintptr) uint8 { return 1 },
			solveHandleModel: func(_ uintptr, out *uintptr) uint8 {
				*out = 0
				return 1
			},
			solveHandleGet: func(_ uintptr, res *uint32) uint8 {
				*res = solveSAT
				return 1
			},
			solveHandleClose: func(uintptr) uint8 { return 1 },
		}

		handle := uintptr(0x1111)
		wc := &warmCtrl{
			lib:  fakeLib,
			ctrl: handle,
			lits: map[string]int32{
				"ext_fact(cand_0,identity,yes)":   10,
				"ext_fact(cand_0,continuity,yes)": 11,
				"ext_fact(cand_0,immutable,yes)":  12,
				"ext_fact(cand_0,immutable,no)":   13,
			},
		}
		pool := &ctrlPool{lib: fakeLib, idle: []*warmCtrl{wc}}

		var err error
		if useProbe {
			_, err = pool.probeWhatIf(
				[]application.Evidence{
					{Predicate: "identity", Value: true},
					{Predicate: "continuity", Value: true},
				},
				[]string{"immutable"},
			)
		} else {
			err = pool.withCtrl(func(w *warmCtrl) error {
				return w.withAssigned([]string{
					"ext_fact(cand_0,identity,yes)",
					"ext_fact(cand_0,continuity,yes)",
				}, func() error { return nil })
			})
		}

		if err == nil {
			t.Fatalf("expected error for failAt=%d useProbe=%v (calls=%d)", failAt, useProbe, len(calls))
		}
		if zeroCtrl {
			t.Fatalf("AssignExternal called with ctrl==0 (calls=%+v)", calls)
		}
		if afterFail {
			t.Fatalf("AssignExternal called after prior failure on poisoned control (calls=%+v)", calls)
		}
		if frees[handle] != 1 {
			t.Fatalf("controlFree count for handle=%x: got %d, want 1", handle, frees[handle])
		}
		if len(pool.idle) != 0 {
			t.Fatalf("poisoned control returned to pool: idle=%d", len(pool.idle))
		}
		if wc.ctrl != 0 || !wc.poisoned {
			t.Fatalf("warmCtrl not invalidated: ctrl=%x poisoned=%v", wc.ctrl, wc.poisoned)
		}
	}

	t.Run("withAssigned_first_assign_fails", func(t *testing.T) { runCase(t, 1, false, false) })
	t.Run("withAssigned_second_assign_fails", func(t *testing.T) { runCase(t, 2, false, false) })
	t.Run("withAssigned_first_reset_fails", func(t *testing.T) { runCase(t, 3, false, false) })
	t.Run("withAssigned_second_reset_fails", func(t *testing.T) { runCase(t, 4, false, false) })
	t.Run("probeWhatIf_probe_assign_fails", func(t *testing.T) { runCase(t, 3, true, false) })
	t.Run("probeWhatIf_probe_reset_fails", func(t *testing.T) { runCase(t, 4, true, false) })
	t.Run("probeWhatIf_base_reset_fails", func(t *testing.T) { runCase(t, 7, true, false) })
	t.Run("probeWhatIf_solve_fails", func(t *testing.T) { runCase(t, 0, true, true) })
}
