//go:build !linux

package clingo

import (
	"errors"

	"github.com/wixregiga/arclint/internal/application"
)

type (
	clingoLib struct{}
	ctrlPool  struct{}
)

var errNoNative = errors.New("native libclingo 5.8.3 requires linux")

func loadNativeLib() (*clingoLib, error) { return nil, errNoNative }

func (*clingoLib) solve(string, ...[2]string) ([]string, error) { return nil, errNoNative }

func (*clingoLib) solveCautiousBrave(string) ([]string, []string, error) {
	return nil, nil, errNoNative
}

func (*clingoLib) solveOptN(string, int) ([][]string, error) { return nil, errNoNative }

func newCtrlPool(*clingoLib, string, []string, ...[2]string) *ctrlPool { return nil }

func (*ctrlPool) warm() error { return errNoNative }

func (*ctrlPool) evalCandidate([]application.Evidence, []string) ([]string, []string, error) {
	return nil, nil, errNoNative
}

func (*ctrlPool) probeWhatIf([]application.Evidence, []string) (map[string][]string, error) {
	return nil, errNoNative
}

func (*ctrlPool) Close() error { return nil }
