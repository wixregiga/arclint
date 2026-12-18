package application_test

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/wixregiga/arclint/internal/application"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller: no source location")
	}
	return filepath.Join(filepath.Dir(file), "..", "..")
}

func TestPublishSkillProtocolArtifactsMatchLitmus(t *testing.T) {
	uc, err := application.NewPublishSkillProtocol(stubArtifactWriter{})
	if err != nil {
		t.Fatalf("NewPublishSkillProtocol: %v", err)
	}
	for _, artifact := range uc.Artifacts() {
		t.Run(artifact.Path, func(t *testing.T) {
			want, err := os.ReadFile(filepath.Join(repoRoot(t), filepath.FromSlash(vocab.AgentsSkillDirectory), filepath.FromSlash(artifact.Path)))
			if err != nil {
				t.Fatalf("read litmus %s: %v", artifact.Path, err)
			}
			got := []byte(artifact.Render())
			if !bytes.Equal(got, want) {
				t.Fatalf("PublishSkillProtocol artifact %s drifted from litmus; regenerate via arclint agents skill", artifact.Path)
			}
		})
	}
}

type stubArtifactWriter struct{}

func (stubArtifactWriter) Write(dir, filename string, content []byte) (bool, string, error) {
	return false, filepath.Join(dir, filename), nil
}
