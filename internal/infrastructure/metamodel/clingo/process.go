package clingo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
)

type solverBackend interface {
	solve(program string, opts ...[2]string) ([]string, error)
	solveCautiousBrave(program string) ([]string, []string, error)
	solveOptN(program string, maxModels int) ([][]string, error)
}

type processBackend struct{ bin string }

func newProcessBackend() (processBackend, error) {
	if bin, err := exec.LookPath("clingo"); err == nil {
		return processBackend{bin: bin}, nil
	}
	if home, err := os.UserHomeDir(); err == nil {
		for _, sub := range []string{"bin", ".mise-bins"} {
			matches, _ := filepath.Glob(filepath.Join(home, ".local", "share", "mise", "installs", "conda-clingo", "*", sub, "clingo"))
			sort.Sort(sort.Reverse(sort.StringSlice(matches)))
			if len(matches) > 0 {
				return processBackend{bin: matches[0]}, nil
			}
		}
	}
	return processBackend{}, errors.New("clingo binary not found on PATH")
}

type clingoJSON struct {
	Result string `json:"Result"`
	Call   []struct {
		Witnesses []struct {
			Value []string `json:"Value"`
			Costs []int64  `json:"Costs"`
		} `json:"Witnesses"`
	} `json:"Call"`
}

func (b processBackend) execJSON(program string, extra ...string) (clingoJSON, error) {
	args := append(append([]string{"-Wno-atom-undefined", "--outf=2"}, extra...), "-")
	//nolint:gosec // clingo binary path is resolved from PATH or pinned mise install.
	cmd := exec.CommandContext(context.Background(), b.bin, args...)
	cmd.Stdin = strings.NewReader(program)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) || !slices.Contains([]int{0, 10, 20, 30}, exitErr.ExitCode()) {
			return clingoJSON{}, fmt.Errorf("clingo subprocess failed: %w: %s", err, strings.TrimSpace(stderr.String()))
		}
	}
	var out clingoJSON
	if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
		return clingoJSON{}, fmt.Errorf("parse clingo JSON: %w", err)
	}
	return out, nil
}

func (b processBackend) solve(program string, opts ...[2]string) ([]string, error) {
	var flags []string
	for _, kv := range opts {
		switch kv[0] {
		case cfgEnumMode:
			flags = append(flags, "--enum-mode="+kv[1], "--quiet=1")
		case cfgOptStrategy:
			flags = append(flags, "--opt-strategy="+kv[1], "--quiet=1")
		}
	}
	sol, err := b.execJSON(program, flags...)
	if err != nil {
		return nil, err
	}
	if sol.Result != "SATISFIABLE" && sol.Result != "OPTIMUM FOUND" {
		return nil, fmt.Errorf("clingo solve: %s", sol.Result)
	}
	if len(sol.Call) == 0 || len(sol.Call[len(sol.Call)-1].Witnesses) == 0 {
		return nil, nil
	}
	ws := sol.Call[len(sol.Call)-1].Witnesses
	return slices.Clone(ws[len(ws)-1].Value), nil
}

func (b processBackend) solveCautiousBrave(program string) ([]string, []string, error) {
	ca, err := b.solve(program, [2]string{cfgEnumMode, modeCautious})
	if err != nil {
		return nil, nil, err
	}
	ba, err := b.solve(program, [2]string{cfgEnumMode, modeBrave})
	return ca, ba, err
}

func (b processBackend) solveOptN(program string, maxModels int) ([][]string, error) {
	sol, err := b.execJSON(program, "--opt-mode=optN", "--project", "--models="+strconv.Itoa(maxModels), "--opt-strategy=usc")
	if err != nil || (sol.Result != "SATISFIABLE" && sol.Result != "OPTIMUM FOUND") || len(sol.Call) == 0 {
		return nil, err
	}
	ws := sol.Call[len(sol.Call)-1].Witnesses
	if len(ws) == 0 {
		return nil, nil
	}
	best := ws[len(ws)-1].Costs
	var models [][]string
	for _, w := range ws {
		if len(best) == 0 || slices.Equal(w.Costs, best) {
			models = append(models, w.Value)
		}
	}
	return dedupeSortedModelSets(models), nil
}

func dedupeSortedModelSets(models [][]string) [][]string {
	seen, out := make(map[string]bool, len(models)), make([][]string, 0, len(models))
	for _, atoms := range models {
		cp := slices.Clone(atoms)
		sort.Strings(cp)
		if key := strings.Join(cp, "\x00"); !seen[key] {
			seen[key], out = true, append(out, cp)
		}
	}
	return out
}
