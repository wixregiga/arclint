package vocab_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/wixregiga/arclint/internal/domain/vocab"
)

func TestSkillArtifactsMatchLitmus(t *testing.T) {
	for _, artifact := range vocab.SkillArtifacts() {
		t.Run(artifact.Path, func(t *testing.T) {
			got := []byte(artifact.Render())
			if bytes.ContainsRune(got, '\u2014') {
				t.Fatalf("%s contains an em dash", artifact.Path)
			}
			wantPath := filepath.Join(repoRoot(t), filepath.FromSlash(vocab.AgentsSkillDirectory), filepath.FromSlash(artifact.Path))
			want, err := os.ReadFile(wantPath)
			if err != nil {
				t.Fatalf("read litmus %s: %v", artifact.Path, err)
			}
			if !bytes.Equal(got, want) {
				t.Fatalf("%s drifted from litmus; regenerate via arclint agents skill\n--- first diff hint ---\n%s", artifact.Path, firstDiff(got, want))
			}
		})
	}
	lines := strings.Count(vocab.SkillMarkdown(), "\n")
	if lines > 110 {
		t.Fatalf("SKILL.md has %d lines, want <= 110", lines)
	}
}

func firstDiff(got, want []byte) string {
	n := len(got)
	if len(want) < n {
		n = len(want)
	}
	for i := range n {
		if got[i] != want[i] {
			start := i - 40
			if start < 0 {
				start = 0
			}
			endG := i + 80
			if endG > len(got) {
				endG = len(got)
			}
			endW := i + 80
			if endW > len(want) {
				endW = len(want)
			}
			return "byte " + strconv.Itoa(i) + "\ngot:  " + stringify(got[start:endG]) + "\nwant: " + stringify(want[start:endW])
		}
	}
	if len(got) != len(want) {
		return "lengths differ: got " + strconv.Itoa(len(got)) + " want " + strconv.Itoa(len(want))
	}
	return "no difference"
}

func stringify(b []byte) string {
	out := make([]byte, 0, len(b))
	for _, c := range b {
		switch c {
		case '\n':
			out = append(out, '\\', 'n')
		case '\t':
			out = append(out, '\\', 't')
		default:
			out = append(out, c)
		}
	}
	return string(out)
}
