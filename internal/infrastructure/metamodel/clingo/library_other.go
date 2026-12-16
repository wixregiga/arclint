//go:build !linux

package clingo

import (
	"errors"

	"github.com/wixregiga/arclint/internal/application"
)

type (
	clingoLib     struct{}
	nativeBackend struct{ lib *clingoLib }
	warmSession   struct{}
)

var errNoNative = errors.New("native libclingo requires linux")

func loadNativeLib() (*clingoLib, error) { return nil, errNoNative }

func (nativeBackend) solve(string, ...[2]string) ([]string, error) { return nil, errNoNative }

func (nativeBackend) solveCautiousBrave(string) ([]string, []string, error) {
	return nil, nil, errNoNative
}

func (nativeBackend) solveOptN(string, int) ([][]string, error) { return nil, errNoNative }

func openProbeSession(*clingoLib, embeddedPrograms, *metamodel) (*warmSession, error) {
	return nil, errNoNative
}

func openWarmSession(*clingoLib, embeddedPrograms, *metamodel) (*warmSession, error) {
	return nil, errNoNative
}
func (*warmSession) Close() error { return nil }
func (*warmSession) evalCandidate([]application.Evidence, []string) ([]string, []string, error) {
	return nil, nil, errNoNative
}

func (*warmSession) probeWhatIf([]application.Evidence, []string) (map[string][]string, error) {
	return nil, errNoNative
}
