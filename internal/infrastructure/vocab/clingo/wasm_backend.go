package clingo

import (
	"bytes"
	"compress/gzip"
	"context"
	_ "embed"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"

	"github.com/wixregiga/arclint/internal/application"
)

//go:embed clingo.wasm.gz
var embeddedClingoWasmGz []byte

const (
	solveModeYield, showTypeShown, solveSAT, solveUNSAT, solveInterrupted uint32 = 2, 2, 1, 2, 8
	truthTrue, truthFalse                                                 int32  = 1, 2
)

func extFactTerm(pred, val string) string {
	return fmt.Sprintf("ext_fact(%s,%s,%s)", warmSlot, pred, val)
}

func SolveProgram(program string) ([]string, error) {
	backend, err := loadWasmBackend()
	if err != nil {
		return nil, err
	}
	return backend.solve(program)
}

type wasmBackend struct {
	rt       wazero.Runtime
	compiled wazero.CompiledModule
	idleMu   sync.Mutex
	idle     []*wasmInstance
	maxIdle  int
}

var (
	wasmOnce   sync.Once
	wasmEngine *wasmBackend
	wasmErr    error
)

func loadWasmBackend() (*wasmBackend, error) {
	wasmOnce.Do(func() { wasmEngine, wasmErr = newWasmBackend() })
	return wasmEngine, wasmErr
}

func newWasmBackend() (*wasmBackend, error) {
	ctx := context.Background()
	gz, err := gzip.NewReader(bytes.NewReader(embeddedClingoWasmGz))
	if err != nil {
		return nil, fmt.Errorf("decompress embedded clingo wasm: %w", err)
	}
	wasmBytes, readErr := io.ReadAll(gz)
	closeErr := gz.Close()
	if readErr != nil {
		return nil, fmt.Errorf("read embedded clingo wasm: %w", readErr)
	}
	if closeErr != nil {
		return nil, fmt.Errorf("close embedded clingo wasm reader: %w", closeErr)
	}

	features := api.CoreFeaturesV2 |
		experimental.CoreFeaturesExceptionHandling |
		experimental.CoreFeaturesExtendedConst |
		experimental.CoreFeaturesTailCall
	rcfg := wazero.NewRuntimeConfig().WithCoreFeatures(features).WithDebugInfoEnabled(false)
	if cacheDir, err := os.UserCacheDir(); err == nil && cacheDir != "" {
		dir := filepath.Join(cacheDir, "arclint", "clingo-wasm-5.8.3")
		if mkErr := os.MkdirAll(dir, 0o750); mkErr == nil {
			if cache, err := wazero.NewCompilationCacheWithDir(dir); err == nil {
				rcfg = rcfg.WithCompilationCache(cache)
			}
		}
	}
	rt := wazero.NewRuntimeWithConfig(ctx, rcfg)
	if _, err := wasi_snapshot_preview1.Instantiate(ctx, rt); err != nil {
		_ = rt.Close(ctx)
		return nil, fmt.Errorf("instantiate wasi: %w", err)
	}
	compiled, err := rt.CompileModule(ctx, wasmBytes)
	if err != nil {
		_ = rt.Close(ctx)
		return nil, fmt.Errorf("compile embedded clingo wasm: %w", err)
	}
	return &wasmBackend{rt: rt, compiled: compiled, maxIdle: max(runtime.NumCPU(), 2)}, nil
}

type wasmInstance struct {
	mod                                                        api.Module
	mem                                                        api.Memory
	fnMalloc, fnFree, fnVersion                                api.Function
	fnControlNew, fnControlFree, fnControlAdd, fnControlGround api.Function
	fnControlConfig, fnConfigRoot, fnConfigMapAt, fnConfigSet  api.Function
	fnControlSolve, fnHandleResume, fnHandleModel, fnHandleGet api.Function
	fnHandleClose, fnModelSymsSize, fnModelSyms, fnModelOpt    api.Function
	fnSymStrSize, fnSymStr, fnControlSymAtoms, fnSymAtomsFind  api.Function
	fnSymAtomsValid, fnSymAtomsExt, fnSymAtomsLit, fnParseTerm api.Function
	fnAssignExternal, fnErrorMessage                           api.Function
}

func (b *wasmBackend) newInstance() (*wasmInstance, error) {
	ctx := context.Background()
	mod, err := b.rt.InstantiateModule(ctx, b.compiled, wazero.NewModuleConfig().WithName("").WithStdout(io.Discard).WithStderr(io.Discard))
	if err != nil {
		return nil, fmt.Errorf("instantiate clingo wasm: %w", err)
	}
	if init := mod.ExportedFunction("_initialize"); init != nil {
		if _, err := init.Call(ctx); err != nil {
			_ = mod.Close(ctx)
			return nil, fmt.Errorf("initialize clingo wasm: %w", err)
		}
	}
	w := &wasmInstance{mod: mod, mem: mod.Memory()}
	for _, e := range []struct {
		dst  *api.Function
		name string
	}{
		{&w.fnMalloc, "arclint_malloc"},
		{&w.fnFree, "arclint_free"},
		{&w.fnVersion, "clingo_version"},
		{&w.fnControlNew, "clingo_control_new"},
		{&w.fnControlFree, "clingo_control_free"},
		{&w.fnControlAdd, "clingo_control_add"},
		{&w.fnControlGround, "clingo_control_ground"},
		{&w.fnControlConfig, "clingo_control_configuration"},
		{&w.fnConfigRoot, "clingo_configuration_root"},
		{&w.fnConfigMapAt, "clingo_configuration_map_at"},
		{&w.fnConfigSet, "clingo_configuration_value_set"},
		{&w.fnControlSolve, "clingo_control_solve"},
		{&w.fnHandleResume, "clingo_solve_handle_resume"},
		{&w.fnHandleModel, "clingo_solve_handle_model"},
		{&w.fnHandleGet, "clingo_solve_handle_get"},
		{&w.fnHandleClose, "clingo_solve_handle_close"},
		{&w.fnModelSymsSize, "clingo_model_symbols_size"},
		{&w.fnModelSyms, "clingo_model_symbols"},
		{&w.fnModelOpt, "clingo_model_optimality_proven"},
		{&w.fnSymStrSize, "clingo_symbol_to_string_size"},
		{&w.fnSymStr, "clingo_symbol_to_string"},
		{&w.fnControlSymAtoms, "clingo_control_symbolic_atoms"},
		{&w.fnSymAtomsFind, "clingo_symbolic_atoms_find"},
		{&w.fnSymAtomsValid, "clingo_symbolic_atoms_is_valid"},
		{&w.fnSymAtomsExt, "clingo_symbolic_atoms_is_external"},
		{&w.fnSymAtomsLit, "clingo_symbolic_atoms_literal"},
		{&w.fnParseTerm, "clingo_parse_term"},
		{&w.fnAssignExternal, "clingo_control_assign_external"},
		{&w.fnErrorMessage, "clingo_error_message"},
	} {
		fn := mod.ExportedFunction(e.name)
		if fn == nil {
			_ = mod.Close(ctx)
			return nil, fmt.Errorf("missing clingo wasm export %s", e.name)
		}
		*e.dst = fn
	}
	return w, nil
}

func (w *wasmInstance) close() {
	if w.mod != nil {
		_ = w.mod.Close(context.Background())
		w.mod = nil
	}
}

func u32Len(n int) (uint32, error) {
	if n < 0 || n > math.MaxUint32 {
		return 0, fmt.Errorf("wasm allocation size %d out of range", n)
	}
	return uint32(n), nil
}

func (w *wasmInstance) malloc(n uint32) (uint32, error) {
	res, err := w.fnMalloc.Call(context.Background(), uint64(n))
	if err != nil {
		return 0, fmt.Errorf("wasm malloc(%d): %w", n, err)
	}
	if res[0] == 0 {
		return 0, fmt.Errorf("wasm malloc(%d): out of memory", n)
	}
	return api.DecodeU32(res[0]), nil
}

func (w *wasmInstance) free(p uint32) {
	if p != 0 && w.mod != nil {
		_, _ = w.fnFree.Call(context.Background(), uint64(p))
	}
}

func (w *wasmInstance) cstr(s string) (uint32, error) {
	sz, err := u32Len(len(s) + 1)
	if err != nil {
		return 0, err
	}
	p, err := w.malloc(sz)
	if err != nil {
		return 0, err
	}
	if !w.mem.WriteString(p, s) || !w.mem.WriteByte(p+sz-1, 0) {
		w.free(p)
		return 0, fmt.Errorf("wasm write string failed")
	}
	return p, nil
}

func (w *wasmInstance) lastErr(ctx context.Context, op string) error {
	res, err := w.fnErrorMessage.Call(ctx)
	if err != nil || res[0] == 0 {
		return fmt.Errorf("clingo %s: unknown error", op)
	}
	ptr := api.DecodeU32(res[0])
	var buf []byte
	for i := uint32(0); i < 4096; i++ {
		b, ok := w.mem.ReadByte(ptr + i)
		if !ok || b == 0 {
			break
		}
		buf = append(buf, b)
	}
	if msg := strings.TrimSpace(string(buf)); msg != "" {
		return fmt.Errorf("clingo %s: %s", op, msg)
	}
	return fmt.Errorf("clingo %s: unknown error", op)
}

func (w *wasmInstance) newGroundedControl(program string, args ...string) (uint32, error) {
	ctx := context.Background()
	outPtr, err := w.malloc(4)
	if err != nil {
		return 0, err
	}
	defer w.free(outPtr)

	var argvPtr uint32
	var argPtrs []uint32
	if len(args) > 0 {
		argvSz, err := u32Len(len(args) * 4)
		if err != nil {
			return 0, err
		}
		argvPtr, err = w.malloc(argvSz)
		if err != nil {
			return 0, err
		}
		defer w.free(argvPtr)
		for i, a := range args {
			ap, err := w.cstr(a)
			if err != nil {
				for _, p := range argPtrs {
					w.free(p)
				}
				return 0, err
			}
			argPtrs = append(argPtrs, ap)
			off, _ := u32Len(i * 4)
			w.mem.WriteUint32Le(argvPtr+off, ap)
		}
		defer func() {
			for _, p := range argPtrs {
				w.free(p)
			}
		}()
	}

	r, err := w.fnControlNew.Call(ctx, uint64(argvPtr), uint64(len(args)), 0, 0, 0, uint64(outPtr))
	if err != nil || r[0] == 0 {
		return 0, w.lastErr(ctx, "control_new")
	}
	ctrl, _ := w.mem.ReadUint32Le(outPtr)

	basePtr, err := w.cstr("base")
	if err != nil {
		_, _ = w.fnControlFree.Call(ctx, uint64(ctrl))
		return 0, err
	}
	defer w.free(basePtr)
	progPtr, err := w.cstr(program)
	if err != nil {
		_, _ = w.fnControlFree.Call(ctx, uint64(ctrl))
		return 0, err
	}
	defer w.free(progPtr)
	r, err = w.fnControlAdd.Call(ctx, uint64(ctrl), uint64(basePtr), 0, 0, uint64(progPtr))
	if err != nil || r[0] == 0 {
		e := w.lastErr(ctx, "control_add")
		_, _ = w.fnControlFree.Call(ctx, uint64(ctrl))
		return 0, e
	}

	partPtr, err := w.malloc(12)
	if err != nil {
		_, _ = w.fnControlFree.Call(ctx, uint64(ctrl))
		return 0, err
	}
	defer w.free(partPtr)
	w.mem.WriteUint32Le(partPtr, basePtr)
	w.mem.WriteUint32Le(partPtr+4, 0)
	w.mem.WriteUint32Le(partPtr+8, 0)
	r, err = w.fnControlGround.Call(ctx, uint64(ctrl), uint64(partPtr), 1, 0, 0)
	if err != nil || r[0] == 0 {
		e := w.lastErr(ctx, "control_ground")
		_, _ = w.fnControlFree.Call(ctx, uint64(ctrl))
		return 0, e
	}
	return ctrl, nil
}

func (w *wasmInstance) setConfig(ctrl uint32, pairs ...[2]string) error {
	if len(pairs) == 0 {
		return nil
	}
	ctx := context.Background()
	outPtr, err := w.malloc(8)
	if err != nil {
		return err
	}
	defer w.free(outPtr)
	r, err := w.fnControlConfig.Call(ctx, uint64(ctrl), uint64(outPtr))
	if err != nil || r[0] == 0 {
		return w.lastErr(ctx, "configuration")
	}
	cfg, _ := w.mem.ReadUint32Le(outPtr)
	r, err = w.fnConfigRoot.Call(ctx, uint64(cfg), uint64(outPtr+4))
	if err != nil || r[0] == 0 {
		return w.lastErr(ctx, "configuration_root")
	}
	root, _ := w.mem.ReadUint32Le(outPtr + 4)

	for _, kv := range pairs {
		key := root
		for _, seg := range strings.Split(kv[0], ".") {
			sp, err := w.cstr(seg)
			if err != nil {
				return err
			}
			r, err := w.fnConfigMapAt.Call(ctx, uint64(cfg), uint64(key), uint64(sp), uint64(outPtr+4))
			w.free(sp)
			if err != nil || r[0] == 0 {
				return w.lastErr(ctx, "config "+kv[0])
			}
			key, _ = w.mem.ReadUint32Le(outPtr + 4)
		}
		vp, err := w.cstr(kv[1])
		if err != nil {
			return err
		}
		r, err := w.fnConfigSet.Call(ctx, uint64(cfg), uint64(key), uint64(vp))
		w.free(vp)
		if err != nil || r[0] == 0 {
			return w.lastErr(ctx, "config_set "+kv[0])
		}
	}
	return nil
}

func (w *wasmInstance) readModelSymbols(model uint32, buf *[]uint64) error {
	ctx := context.Background()
	sizePtr, err := w.malloc(4)
	if err != nil {
		return err
	}
	defer w.free(sizePtr)
	r, err := w.fnModelSymsSize.Call(ctx, uint64(model), uint64(showTypeShown), uint64(sizePtr))
	if err != nil || r[0] == 0 {
		return w.lastErr(ctx, "model_symbols_size")
	}
	n, _ := w.mem.ReadUint32Le(sizePtr)
	if n == 0 {
		*buf = (*buf)[:0]
		return nil
	}
	symsPtr, err := w.malloc(n * 8)
	if err != nil {
		return err
	}
	defer w.free(symsPtr)
	r, err = w.fnModelSyms.Call(ctx, uint64(model), uint64(showTypeShown), uint64(symsPtr), uint64(n))
	if err != nil || r[0] == 0 {
		return w.lastErr(ctx, "model_symbols")
	}
	raw, ok := w.mem.Read(symsPtr, n*8)
	if !ok {
		return fmt.Errorf("wasm read model symbols failed")
	}
	if cap(*buf) < int(n) {
		*buf = make([]uint64, n)
	}
	*buf = (*buf)[:n]
	for i := range n {
		(*buf)[i] = binary.LittleEndian.Uint64(raw[i*8:])
	}
	return nil
}

func (w *wasmInstance) symbolsToStrings(syms []uint64) ([]string, error) {
	ctx := context.Background()
	sizePtr, err := w.malloc(4)
	if err != nil {
		return nil, err
	}
	defer w.free(sizePtr)

	var strBuf uint32
	var strCap uint32
	defer func() { w.free(strBuf) }()

	atoms := make([]string, 0, len(syms))
	for _, sym := range syms {
		r, err := w.fnSymStrSize.Call(ctx, sym, uint64(sizePtr))
		if err != nil || r[0] == 0 {
			return nil, w.lastErr(ctx, "symbol_size")
		}
		sz, _ := w.mem.ReadUint32Le(sizePtr)
		if sz == 0 {
			continue
		}
		if strCap < sz {
			w.free(strBuf)
			strBuf, err = w.malloc(sz)
			if err != nil {
				return nil, err
			}
			strCap = sz
		}
		r, err = w.fnSymStr.Call(ctx, sym, uint64(strBuf), uint64(sz))
		if err != nil || r[0] == 0 {
			return nil, w.lastErr(ctx, "symbol_str")
		}
		raw, ok := w.mem.Read(strBuf, sz-1)
		if !ok {
			return nil, fmt.Errorf("wasm read symbol string failed")
		}
		atoms = append(atoms, string(raw))
	}
	return atoms, nil
}

func (w *wasmInstance) runSolve(ctrl uint32, op string, onModel func(uint32) error) (res uint32, retErr error) {
	ctx := context.Background()
	outPtr, err := w.malloc(12)
	if err != nil {
		return 0, err
	}
	defer w.free(outPtr)

	r, err := w.fnControlSolve.Call(ctx, uint64(ctrl), uint64(solveModeYield), 0, 0, 0, 0, uint64(outPtr))
	if err != nil || r[0] == 0 {
		return 0, w.lastErr(ctx, "solve "+op)
	}
	handle, _ := w.mem.ReadUint32Le(outPtr)
	defer func() {
		r, err := w.fnHandleClose.Call(ctx, uint64(handle))
		if (err != nil || r[0] == 0) && retErr == nil {
			retErr = w.lastErr(ctx, "solve_handle_close "+op)
		}
	}()

	for {
		r1, err1 := w.fnHandleResume.Call(ctx, uint64(handle))
		r2, err2 := w.fnHandleModel.Call(ctx, uint64(handle), uint64(outPtr+4))
		if err1 != nil || r1[0] == 0 || err2 != nil || r2[0] == 0 {
			return 0, w.lastErr(ctx, op+" model")
		}
		model, _ := w.mem.ReadUint32Le(outPtr + 4)
		if model == 0 {
			break
		}
		if err := onModel(model); err != nil {
			return 0, err
		}
	}
	r, err = w.fnHandleGet.Call(ctx, uint64(handle), uint64(outPtr+8))
	if err != nil || r[0] == 0 {
		return 0, w.lastErr(ctx, "solve_handle_get "+op)
	}
	res, _ = w.mem.ReadUint32Le(outPtr + 8)
	if res&solveInterrupted != 0 {
		return 0, fmt.Errorf("clingo %s: solve interrupted", op)
	}
	return res, nil
}

func (w *wasmInstance) runLastModel(ctrl uint32, op string) ([]string, error) {
	var syms []uint64
	res, err := w.runSolve(ctrl, op, func(model uint32) error { return w.readModelSymbols(model, &syms) })
	if err != nil {
		return nil, err
	}
	if res&solveUNSAT != 0 || res&solveSAT == 0 {
		return nil, fmt.Errorf("clingo %s: unsatisfiable", op)
	}
	return w.symbolsToStrings(syms)
}

func (b *wasmBackend) acquireInstance() (*wasmInstance, error) {
	b.idleMu.Lock()
	if n := len(b.idle); n > 0 {
		w := b.idle[n-1]
		b.idle[n-1] = nil
		b.idle = b.idle[:n-1]
		b.idleMu.Unlock()
		return w, nil
	}
	b.idleMu.Unlock()
	return b.newInstance()
}

func (b *wasmBackend) releaseInstance(w *wasmInstance) {
	if w == nil {
		return
	}
	b.idleMu.Lock()
	limit := b.maxIdle
	if limit <= 0 {
		limit = 2
	}
	if len(b.idle) < limit {
		b.idle = append(b.idle, w)
		b.idleMu.Unlock()
		return
	}
	b.idleMu.Unlock()
	w.close()
}

func (b *wasmBackend) withControl(program string, singleShot bool, fn func(*wasmInstance, uint32) error) error {
	w, err := b.acquireInstance()
	if err != nil {
		return err
	}
	var args []string
	if singleShot {
		args = []string{"--single-shot"}
	}
	ctrl, err := w.newGroundedControl(program, args...)
	if err != nil {
		w.close()
		return err
	}
	runErr := fn(w, ctrl)
	_, freeErr := w.fnControlFree.Call(context.Background(), uint64(ctrl))
	if runErr != nil || freeErr != nil {
		w.close()
	} else {
		b.releaseInstance(w)
	}
	return runErr
}

func (b *wasmBackend) solve(program string, opts ...[2]string) (atoms []string, err error) {
	return atoms, b.withControl(program, true, func(w *wasmInstance, ctrl uint32) error {
		if err = w.setConfig(ctrl, opts...); err == nil {
			atoms, err = w.runLastModel(ctrl, "solve")
		}
		return err
	})
}

func (b *wasmBackend) solveCautiousBrave(program string) (ca, ba []string, err error) {
	return ca, ba, b.withControl(program, false, func(w *wasmInstance, ctrl uint32) error {
		if err = w.setConfig(ctrl, [2]string{cfgModels, "0"}, [2]string{cfgEnumMode, modeCautious}); err == nil {
			ca, err = w.runLastModel(ctrl, modeCautious)
		}
		if err == nil {
			if err = w.setConfig(ctrl, [2]string{cfgEnumMode, modeBrave}); err == nil {
				ba, err = w.runLastModel(ctrl, modeBrave)
			}
		}
		return err
	})
}

func (b *wasmBackend) solveOptN(program string, maxModels int) ([][]string, error) {
	var out [][]string
	seen := map[string]bool{}
	err := b.withControl(program, true, func(w *wasmInstance, ctrl uint32) error {
		if err := w.setConfig(ctrl,
			[2]string{"solve.opt_mode", "optN"}, [2]string{"solve.project", "auto,3"},
			[2]string{cfgModels, strconv.Itoa(maxModels)}, [2]string{cfgOptStrategy, optStrategyUSC},
		); err != nil {
			return err
		}
		provenPtr, err := w.malloc(1)
		if err != nil {
			return err
		}
		defer w.free(provenPtr)
		var syms []uint64
		res, err := w.runSolve(ctrl, "optN", func(model uint32) error {
			ctx := context.Background()
			r, err := w.fnModelOpt.Call(ctx, uint64(model), uint64(provenPtr))
			if err != nil || r[0] == 0 {
				return w.lastErr(ctx, "optimality_proven")
			}
			proven, _ := w.mem.ReadByte(provenPtr)
			if proven == 0 {
				return nil
			}
			if err := w.readModelSymbols(model, &syms); err != nil {
				return err
			}
			atoms, err := w.symbolsToStrings(syms)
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

type warmWasmCtrl struct {
	w        *wasmInstance
	ctrl     uint32
	lits     map[string]int32
	poisoned bool
}

type wasmCtrlPool struct {
	backend *wasmBackend
	prog    string
	terms   []string
	opts    [][2]string
	mu      sync.Mutex
	idle    []*warmWasmCtrl
	closed  bool
}

func (b *wasmBackend) newPool(prog string, terms []string, opts ...[2]string) *wasmCtrlPool {
	return &wasmCtrlPool{backend: b, prog: prog, terms: terms, opts: opts}
}

func newWarmWasmCtrl(b *wasmBackend, prog string, terms []string, opts ...[2]string) (*warmWasmCtrl, error) {
	ctx := context.Background()
	w, err := b.newInstance()
	if err != nil {
		return nil, err
	}
	ctrl, err := w.newGroundedControl(prog)
	if err != nil {
		w.close()
		return nil, err
	}
	if err := w.setConfig(ctrl, append([][2]string{{cfgModels, "0"}}, opts...)...); err != nil {
		_, _ = w.fnControlFree.Call(ctx, uint64(ctrl))
		w.close()
		return nil, err
	}
	scratch, err := w.malloc(28)
	if err != nil {
		_, _ = w.fnControlFree.Call(ctx, uint64(ctrl))
		w.close()
		return nil, err
	}
	defer w.free(scratch)
	r, err := w.fnControlSymAtoms.Call(ctx, uint64(ctrl), uint64(scratch))
	if err != nil || r[0] == 0 {
		e := w.lastErr(ctx, "symbolic_atoms")
		_, _ = w.fnControlFree.Call(ctx, uint64(ctrl))
		w.close()
		return nil, e
	}
	atomsPtr, _ := w.mem.ReadUint32Le(scratch)
	lits := make(map[string]int32, len(terms))
	for _, term := range terms {
		tp, err := w.cstr(term)
		if err != nil {
			_, _ = w.fnControlFree.Call(ctx, uint64(ctrl))
			w.close()
			return nil, err
		}
		r1, e1 := w.fnParseTerm.Call(ctx, uint64(tp), 0, 0, 0, uint64(scratch+4))
		w.free(tp)
		if e1 != nil || r1[0] == 0 {
			_, _ = w.fnControlFree.Call(ctx, uint64(ctrl))
			w.close()
			return nil, fmt.Errorf("lookup external %s failed", term)
		}
		sym, _ := w.mem.ReadUint64Le(scratch + 4)
		r2, e2 := w.fnSymAtomsFind.Call(ctx, uint64(atomsPtr), sym, uint64(scratch+12))
		if e2 != nil || r2[0] == 0 {
			_, _ = w.fnControlFree.Call(ctx, uint64(ctrl))
			w.close()
			return nil, fmt.Errorf("lookup external %s failed", term)
		}
		it, _ := w.mem.ReadUint64Le(scratch + 12)
		r3, e3 := w.fnSymAtomsValid.Call(ctx, uint64(atomsPtr), it, uint64(scratch+20))
		r4, e4 := w.fnSymAtomsExt.Call(ctx, uint64(atomsPtr), it, uint64(scratch+21))
		r5, e5 := w.fnSymAtomsLit.Call(ctx, uint64(atomsPtr), it, uint64(scratch+24))
		valid, _ := w.mem.ReadByte(scratch + 20)
		ext, _ := w.mem.ReadByte(scratch + 21)
		lit, _ := w.mem.ReadUint32Le(scratch + 24)
		if e3 != nil || r3[0] == 0 || valid == 0 || e4 != nil || r4[0] == 0 || ext == 0 || e5 != nil || r5[0] == 0 {
			_, _ = w.fnControlFree.Call(ctx, uint64(ctrl))
			w.close()
			return nil, fmt.Errorf("lookup external %s failed", term)
		}
		lits[term] = api.DecodeI32(uint64(lit))
	}
	return &warmWasmCtrl{w: w, ctrl: ctrl, lits: lits}, nil
}

func (c *warmWasmCtrl) invalidate() {
	c.poisoned = true
	if c.ctrl != 0 && c.w != nil && c.w.mod != nil {
		_, _ = c.w.fnControlFree.Call(context.Background(), uint64(c.ctrl))
		c.ctrl = 0
	}
	if c.w != nil {
		c.w.close()
		c.w = nil
	}
}

func (c *warmWasmCtrl) assignLit(lit, truth int32, label string) error {
	if c.poisoned || c.ctrl == 0 {
		return fmt.Errorf("%s: warm control is invalidated", label)
	}
	ctx := context.Background()
	r, err := c.w.fnAssignExternal.Call(ctx, uint64(c.ctrl), api.EncodeI32(lit), api.EncodeI32(truth))
	if err != nil || r[0] == 0 {
		e := c.w.lastErr(ctx, label)
		c.invalidate()
		return e
	}
	return nil
}

func (c *warmWasmCtrl) withAssigned(terms []string, fn func() error) (retErr error) {
	if c.poisoned || c.ctrl == 0 {
		return fmt.Errorf("warm control is invalidated")
	}
	touched, seen := make([]int32, 0, len(terms)), make(map[int32]bool, len(terms))
	defer func() {
		for _, lit := range touched {
			if c.poisoned || c.ctrl == 0 {
				return
			}
			if err := c.assignLit(lit, truthFalse, "reset external"); err != nil {
				if retErr == nil {
					retErr = err
				}
				return
			}
		}
	}()
	for _, t := range terms {
		lit, ok := c.lits[t]
		if !ok {
			c.invalidate()
			return fmt.Errorf("unknown external %s", t)
		}
		if !seen[lit] {
			if err := c.assignLit(lit, truthTrue, "assign external "+t); err != nil {
				return err
			}
			seen[lit], touched = true, append(touched, lit)
		}
	}
	return fn()
}

func (p *wasmCtrlPool) withCtrl(fn func(*warmWasmCtrl) error) error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return fmt.Errorf("control pool is closed")
	}
	var c *warmWasmCtrl
	if n := len(p.idle); n > 0 {
		c, p.idle = p.idle[n-1], p.idle[:n-1]
	}
	p.mu.Unlock()
	if c == nil {
		var err error
		if c, err = newWarmWasmCtrl(p.backend, p.prog, p.terms, p.opts...); err != nil {
			return err
		}
	}
	err := fn(c)
	p.mu.Lock()
	if p.closed || err != nil || c.poisoned || c.ctrl == 0 {
		p.mu.Unlock()
		c.invalidate()
		return err
	}
	p.idle = append(p.idle, c)
	p.mu.Unlock()
	return nil
}

func (p *wasmCtrlPool) warm() error { return p.withCtrl(func(*warmWasmCtrl) error { return nil }) }

func (p *wasmCtrlPool) evalCandidate(facts []application.Evidence, focus []string) (ca, ba []string, err error) {
	terms := make([]string, 0, len(facts)+len(focus))
	for _, f := range facts {
		terms = append(terms, extFactTerm(f.Predicate, boolYesNo(f.Value)))
	}
	for _, k := range focus {
		terms = append(terms, fmt.Sprintf("focus_concept(%s,%s)", warmSlot, k))
	}
	return ca, ba, p.withCtrl(func(c *warmWasmCtrl) error {
		return c.withAssigned(terms, func() error {
			if err = c.w.setConfig(c.ctrl, [2]string{cfgEnumMode, modeCautious}); err == nil {
				ca, err = c.w.runLastModel(c.ctrl, "warm cautious")
			}
			if err == nil {
				if err = c.w.setConfig(c.ctrl, [2]string{cfgEnumMode, modeBrave}); err == nil {
					ba, err = c.w.runLastModel(c.ctrl, "warm brave")
				}
			}
			return err
		})
	})
}

func (p *wasmCtrlPool) probeWhatIf(baseFacts []application.Evidence, preds []string) (map[string][]string, error) {
	base, seen := make([]string, 0, len(baseFacts)), make(map[string]bool, len(baseFacts))
	for _, f := range baseFacts {
		if t := extFactTerm(f.Predicate, boolYesNo(f.Value)); !seen[t] {
			seen[t], base = true, append(base, t)
		}
	}
	out := make(map[string][]string, len(preds)*2)
	return out, p.withCtrl(func(c *warmWasmCtrl) error {
		return c.withAssigned(base, func() error {
			for _, pred := range preds {
				for _, v := range []string{valYes, valNo} {
					t := extFactTerm(pred, v)
					lit, ok := c.lits[t]
					if !ok {
						c.invalidate()
						return fmt.Errorf("unknown probe external %s", t)
					}
					if !seen[t] {
						if err := c.assignLit(lit, truthTrue, "assign probe external "+t); err != nil {
							return err
						}
					}
					atoms, err := c.w.runLastModel(c.ctrl, "warm probe")
					if err != nil {
						c.invalidate()
						return err
					}
					if !seen[t] {
						if rerr := c.assignLit(lit, truthFalse, "reset probe external "+t); rerr != nil {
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

func (p *wasmCtrlPool) Close() error {
	p.mu.Lock()
	idle := p.idle
	p.closed, p.idle = true, nil
	p.mu.Unlock()
	for _, c := range idle {
		c.invalidate()
	}
	return nil
}
