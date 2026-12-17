//go:build linux

package clingo

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"

	"github.com/ebitengine/purego"
)

const (
	solveModeYield, showTypeShown, solveSAT, solveUNSAT, solveInterrupted uint32 = 2, 2, 1, 2, 8
	truthTrue, truthFalse                                                 int32  = 1, 2
)

type clingoPart struct {
	name *byte
	_    *uint64
	_    uintptr
}

type clingoLib struct {
	version                                                      func(*int32, *int32, *int32)
	controlNew                                                   func(**byte, uintptr, uintptr, uintptr, uint32, *uintptr) uint8
	controlFree                                                  func(uintptr)
	controlAdd                                                   func(uintptr, string, **byte, uintptr, string) uint8
	controlGround                                                func(uintptr, *clingoPart, uintptr, uintptr, uintptr) uint8
	controlConfiguration, controlSymbolicAtoms, solveHandleModel func(uintptr, *uintptr) uint8
	configRoot, solveHandleGet                                   func(uintptr, *uint32) uint8
	configMapAt                                                  func(uintptr, uint32, string, *uint32) uint8
	configValueSet                                               func(uintptr, uint32, string) uint8
	controlSolve                                                 func(uintptr, uint32, *int32, uintptr, uintptr, uintptr, *uintptr) uint8
	solveHandleResume, solveHandleClose                          func(uintptr) uint8
	modelSymbolsSize                                             func(uintptr, uint32, *uintptr) uint8
	modelSymbols                                                 func(uintptr, uint32, *uint64, uintptr) uint8
	modelOptimalityProven                                        func(uintptr, *uint8) uint8
	symbolToStringSize                                           func(uint64, *uintptr) uint8
	symbolToString                                               func(uint64, *byte, uintptr) uint8
	symbolicAtomsFind                                            func(uintptr, uint64, *uint64) uint8
	symbolicAtomsIsValid, symbolicAtomsIsExt                     func(uintptr, uint64, *uint8) uint8
	symbolicAtomsLiteral                                         func(uintptr, uint64, *int32) uint8
	parseTerm                                                    func(string, uintptr, uintptr, uint32, *uint64) uint8
	controlAssignExternal                                        func(uintptr, int32, int32) uint8
	errorMessage                                                 func() string
}

var (
	libOnce   sync.Once
	loadedLib *clingoLib
	loadedErr error
)

func loadNativeLib() (*clingoLib, error) {
	libOnce.Do(func() { loadedLib, loadedErr = openClingoLib() })
	return loadedLib, loadedErr
}

func openClingoLib() (*clingoLib, error) {
	lastErr := errors.New("libclingo.so.4 (5.8.3) not found; install clingo 5.8.3 or set ARCLINT_CLINGO_LIB")
	var paths []string
	seen := map[string]bool{}
	add := func(p string) {
		if p = strings.TrimSpace(p); p != "" && !seen[p] {
			seen[p], paths = true, append(paths, p)
		}
	}
	add(os.Getenv("ARCLINT_CLINGO_LIB"))
	add("libclingo.so.4")
	if bin, err := exec.LookPath("clingo"); err == nil {
		add(filepath.Join(filepath.Dir(bin), "..", "lib", "libclingo.so.4"))
		if rb, err := filepath.EvalSymlinks(bin); err == nil {
			add(filepath.Join(filepath.Dir(rb), "..", "lib", "libclingo.so.4"))
		}
	}
	if dataDir := strings.TrimSpace(os.Getenv("MISE_DATA_DIR")); dataDir != "" {
		ms, _ := filepath.Glob(filepath.Join(dataDir, "installs/conda-clingo/*/lib/libclingo.so.4"))
		sort.Sort(sort.Reverse(sort.StringSlice(ms)))
		for _, m := range ms {
			add(m)
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		ms, _ := filepath.Glob(filepath.Join(home, ".local/share/mise/installs/conda-clingo/*/lib/libclingo.so.4"))
		sort.Sort(sort.Reverse(sort.StringSlice(ms)))
		for _, m := range ms {
			add(m)
		}
	}
	for _, path := range paths {
		h, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_LOCAL)
		if err != nil {
			lastErr = err
			continue
		}
		lib, err := bindClingoSymbols(h)
		if err == nil {
			var maj, minor, rev int32
			lib.version(&maj, &minor, &rev)
			if maj == 5 && minor == 8 && rev == 3 {
				return lib, nil
			}
			err = fmt.Errorf("unsupported libclingo %d.%d.%d at %s (requires 5.8.3)", maj, minor, rev, path)
		}
		_ = purego.Dlclose(h)
		lastErr = err
	}
	return nil, fmt.Errorf("load native libclingo 5.8.3: %w", lastErr)
}

func bindClingoSymbols(h uintptr) (*clingoLib, error) {
	l := &clingoLib{}
	for _, e := range []struct {
		dst  any
		name string
	}{
		{&l.version, "clingo_version"},
		{&l.controlNew, "clingo_control_new"},
		{&l.controlFree, "clingo_control_free"},
		{&l.controlAdd, "clingo_control_add"},
		{&l.controlGround, "clingo_control_ground"},
		{&l.controlConfiguration, "clingo_control_configuration"},
		{&l.configRoot, "clingo_configuration_root"},
		{&l.configMapAt, "clingo_configuration_map_at"},
		{&l.configValueSet, "clingo_configuration_value_set"},
		{&l.controlSolve, "clingo_control_solve"},
		{&l.solveHandleResume, "clingo_solve_handle_resume"},
		{&l.solveHandleModel, "clingo_solve_handle_model"},
		{&l.solveHandleGet, "clingo_solve_handle_get"},
		{&l.solveHandleClose, "clingo_solve_handle_close"},
		{&l.modelSymbolsSize, "clingo_model_symbols_size"},
		{&l.modelSymbols, "clingo_model_symbols"},
		{&l.modelOptimalityProven, "clingo_model_optimality_proven"},
		{&l.symbolToStringSize, "clingo_symbol_to_string_size"},
		{&l.symbolToString, "clingo_symbol_to_string"},
		{&l.controlSymbolicAtoms, "clingo_control_symbolic_atoms"},
		{&l.symbolicAtomsFind, "clingo_symbolic_atoms_find"},
		{&l.symbolicAtomsIsValid, "clingo_symbolic_atoms_is_valid"},
		{&l.symbolicAtomsIsExt, "clingo_symbolic_atoms_is_external"},
		{&l.symbolicAtomsLiteral, "clingo_symbolic_atoms_literal"},
		{&l.parseTerm, "clingo_parse_term"},
		{&l.controlAssignExternal, "clingo_control_assign_external"},
		{&l.errorMessage, "clingo_error_message"},
	} {
		sym, err := purego.Dlsym(h, e.name)
		if err != nil {
			return nil, fmt.Errorf("dlsym %s: %w", e.name, err)
		}
		purego.RegisterFunc(e.dst, sym)
	}
	return l, nil
}

func (l *clingoLib) lastErr(op string) error {
	if msg := strings.TrimSpace(l.errorMessage()); msg != "" {
		return fmt.Errorf("clingo %s: %s", op, msg)
	}
	return fmt.Errorf("clingo %s: unknown error", op)
}

func (l *clingoLib) newGroundedControl(program string, args ...string) (uintptr, error) {
	var ctrl uintptr
	var argv **byte
	var bufs [][]byte
	var ptrs []*byte
	if len(args) > 0 {
		bufs, ptrs = make([][]byte, len(args)), make([]*byte, len(args))
		for i, a := range args {
			bufs[i] = append([]byte(a), 0)
			ptrs[i] = &bufs[i][0]
		}
		argv = &ptrs[0]
	}
	okNew := l.controlNew(argv, uintptr(len(args)), 0, 0, 0, &ctrl) != 0
	runtime.KeepAlive(bufs)
	runtime.KeepAlive(ptrs)
	if !okNew {
		return 0, l.lastErr("control_new")
	}
	base := []byte("base\x00")
	part := clingoPart{name: &base[0]}
	ok := l.controlAdd(ctrl, "base", nil, 0, program) != 0 && l.controlGround(ctrl, &part, 1, 0, 0) != 0
	runtime.KeepAlive(base)
	if !ok {
		err := l.lastErr("add/ground")
		l.controlFree(ctrl)
		return 0, err
	}
	return ctrl, nil
}

func (l *clingoLib) setConfig(ctrl uintptr, pairs ...[2]string) error {
	var cfg uintptr
	var root uint32
	if l.controlConfiguration(ctrl, &cfg) == 0 || l.configRoot(cfg, &root) == 0 {
		return l.lastErr("configuration")
	}
	for _, kv := range pairs {
		key := root
		for _, seg := range strings.Split(kv[0], ".") {
			if l.configMapAt(cfg, key, seg, &key) == 0 {
				return l.lastErr("config " + kv[0])
			}
		}
		if l.configValueSet(cfg, key, kv[1]) == 0 {
			return l.lastErr("config_set " + kv[0])
		}
	}
	return nil
}

func (l *clingoLib) readModelSymbols(model uintptr, buf *[]uint64) error {
	var n uintptr
	if l.modelSymbolsSize(model, showTypeShown, &n) == 0 {
		return l.lastErr("model_symbols_size")
	}
	if n == 0 {
		*buf = (*buf)[:0]
		return nil
	}
	if uintptr(cap(*buf)) < n {
		*buf = make([]uint64, n)
	}
	*buf = (*buf)[:n]
	if l.modelSymbols(model, showTypeShown, &(*buf)[0], n) == 0 {
		return l.lastErr("model_symbols")
	}
	return nil
}

func (l *clingoLib) symbolsToStrings(syms []uint64) ([]string, error) {
	atoms, buf := make([]string, 0, len(syms)), []byte(nil)
	for _, sym := range syms {
		var sz uintptr
		if l.symbolToStringSize(sym, &sz) == 0 {
			return nil, l.lastErr("symbol_size")
		}
		if sz == 0 {
			continue
		}
		if uintptr(cap(buf)) < sz {
			buf = make([]byte, sz)
		}
		if l.symbolToString(sym, &buf[0], sz) == 0 {
			return nil, l.lastErr("symbol_str")
		}
		atoms = append(atoms, string(buf[:sz-1]))
	}
	return atoms, nil
}
