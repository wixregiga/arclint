package main

// End-to-end shell completion tests: the compiled binary is driven
// through cobra's hidden __complete command exactly as a shell would
// on TAB. Candidates end with the ":4" directive line (the numeric
// form of ShellCompDirectiveNoFileComp), which the shell parses and
// never displays.

import (
	"os"
	"strings"
	"testing"
)

// completionRules is a minimal but real ruleset: one naming Rule
// whose id the completion callbacks must surface.
const completionRules = `runtime: [go]
zones:
  src: src/**
rules:
  src/snake:
    on: src
    files: "src/**/*.go"
    naming: snake_case
`

// containsLine reports whether output has want as one complete line;
// completion candidates and the directive are line-oriented.
func containsLine(output, want string) bool {
	for _, line := range strings.Split(output, "\n") {
		if line == want || strings.HasPrefix(line, want+"\t") {
			return true
		}
	}
	return false
}

// TestCompletionListsRuleIDs proves rules completes its
// positional argument from the configured ruleset.
func TestCompletionListsRuleIDs(t *testing.T) {
	root := t.TempDir()
	write(t, root, "rules.arclint.yaml", completionRules)
	write(t, root, "src/ok.go", "package src\n")

	for _, sub := range []string{"rules"} {
		stdout, stderr, code := runBin(t, root, os.Environ(), "__complete", sub, "")
		if code != 0 {
			t.Fatalf("__complete %s: exit %d\nstdout: %s\nstderr: %s", sub, code, stdout, stderr)
		}
		if !containsLine(stdout, "src/snake") {
			t.Errorf("__complete %s misses the rule id\n%s", sub, stdout)
		}
		if !containsLine(stdout, ":4") {
			t.Errorf("__complete %s misses the NoFileComp directive\n%s", sub, stdout)
		}
	}
}

// TestCompletionListsFormatValues proves the check --format flag
// completes its closed value set.
func TestCompletionListsFormatValues(t *testing.T) {
	root := t.TempDir()
	write(t, root, "rules.arclint.yaml", completionRules)

	stdout, stderr, code := runBin(t, root, os.Environ(), "__complete", "check", "--format", "")
	if code != 0 {
		t.Fatalf("__complete check --format: exit %d\nstderr: %s", code, stderr)
	}
	for _, want := range []string{"human", "json"} {
		if !containsLine(stdout, want) {
			t.Errorf("--format completion misses %q\n%s", want, stdout)
		}
	}
	if !containsLine(stdout, ":4") {
		t.Errorf("--format completion misses the NoFileComp directive\n%s", stdout)
	}
}

// TestCompletionListsInitLanguages proves the init --languages flag
// completes both an empty value and the trailing item of a comma list.
func TestCompletionListsInitLanguages(t *testing.T) {
	root := t.TempDir()
	for _, tc := range []struct {
		toComplete string
		wantPrefix string
	}{
		{wantPrefix: ""},
		{toComplete: "go,", wantPrefix: "go,"},
	} {
		stdout, stderr, code := runBin(t, root, os.Environ(), "__complete", "init", "--languages", tc.toComplete)
		if code != 0 {
			t.Fatalf("__complete init --languages %q: exit %d\nstderr: %s", tc.toComplete, code, stderr)
		}
		for _, language := range []string{"go", "ts", "py", "rs"} {
			if want := tc.wantPrefix + language; !containsLine(stdout, want) {
				t.Errorf("--languages completion misses %q\n%s", want, stdout)
			}
		}
		if !containsLine(stdout, ":4") {
			t.Errorf("--languages completion misses the NoFileComp directive\n%s", stdout)
		}
	}
}

func TestCompletionListsInitPatterns(t *testing.T) {
	root := t.TempDir()
	stdout, stderr, code := runBin(t, root, os.Environ(), "__complete", "init", "--pattern", "")
	if code != 0 {
		t.Fatalf("__complete init --pattern: exit %d\nstderr: %s", code, stderr)
	}
	// bare, then every available Pattern by its exact reference: the
	// spelling that pins one version in extends.
	for _, name := range []string{"bare", "arclint/hexagonal@0.1.0-beta.3", "arclint/vertical@0.1.0"} {
		if !containsLine(stdout, name) {
			t.Errorf("--pattern completion misses %q\n%s", name, stdout)
		}
	}
	if !containsLine(stdout, ":4") {
		t.Errorf("--pattern completion misses the NoFileComp directive\n%s", stdout)
	}
}

func TestCompletionListsPatternSubcommandsAndRustProject(t *testing.T) {
	t.Run("patterns subcommands and languages", func(t *testing.T) {
		root := t.TempDir()
		for _, sub := range []string{"install", "vendor", "export"} {
			stdout, stderr, code := runBin(t, root, os.Environ(), "__complete", "patterns", sub, "")
			if code != 0 {
				t.Fatalf("__complete patterns %s: exit %d\nstderr: %s", sub, code, stderr)
			}
			for _, want := range []string{"arclint/hexagonal@0.1.0-beta.3", "arclint/vertical@0.1.0"} {
				if !containsLine(stdout, want) {
					t.Errorf("__complete patterns %s misses %q\n%s", sub, want, stdout)
				}
			}
			if !containsLine(stdout, ":4") {
				t.Errorf("__complete patterns %s misses :4\n%s", sub, stdout)
			}
		}

		for _, tc := range []struct {
			toComplete string
			wantPrefix string
		}{
			{wantPrefix: ""},
			{toComplete: "go,", wantPrefix: "go,"},
		} {
			stdout, stderr, code := runBin(t, root, os.Environ(), "__complete", "patterns", "install", "--languages", tc.toComplete)
			if code != 0 {
				t.Fatalf("__complete patterns install --languages %q: exit %d\nstderr: %s", tc.toComplete, code, stderr)
			}
			for _, language := range []string{"go", "ts", "py", "rs"} {
				if want := tc.wantPrefix + language; !containsLine(stdout, want) {
					t.Errorf("patterns install --languages completion misses %q\n%s", want, stdout)
				}
			}
			if !containsLine(stdout, ":4") {
				t.Errorf("patterns install --languages completion misses :4\n%s", stdout)
			}
		}
	})

	t.Run("rust project rules zones and domain", func(t *testing.T) {
		root := t.TempDir()
		write(t, root, "Cargo.toml", "[package]\nname = \"ordering\"\nversion = \"0.1.0\"\nedition = \"2021\"\n")
		write(t, root, "src/lib.rs", "pub struct Order;\n")
		write(t, root, "rules.arclint.yaml", `runtime: [rs]
zones:
  domain: src/**
rules:
  domain/stdlib-only:
    on: domain
    imports:
      internal: []
      external: forbid
`)
		write(t, root, "domain.arclint.yaml", `version: 1
project: ordering
contexts:
  ordering:
    definition: Taking orders.
    aggregates:
      Order:
        definition: A customer's request.
        identity: OrderID
        invariants:
          has-total: An Order carries a total.
`)

		for _, tc := range []struct {
			name string
			args []string
			want []string
		}{
			{"rules", []string{"__complete", "rules", ""}, []string{"domain/stdlib-only"}},
			{"context zone", []string{"__complete", "context", "--zone", ""}, []string{"domain"}},
			{"domain show", []string{"__complete", "domain", "show", ""}, []string{"Order", "ordering"}},
		} {
			stdout, stderr, code := runBin(t, root, os.Environ(), tc.args...)
			if code != 0 {
				t.Fatalf("%s: exit %d\nstderr: %s", tc.name, code, stderr)
			}
			for _, want := range tc.want {
				if !containsLine(stdout, want) {
					t.Errorf("%s misses %q\n%s", tc.name, want, stdout)
				}
			}
			if !containsLine(stdout, ":4") {
				t.Errorf("%s misses :4\n%s", tc.name, stdout)
			}
		}
	})
}

// TestCompletionDegradesWithoutRuleset pins the contract: with no
// rules.arclint.yaml anywhere, completion exits 0 with no dynamic candidates
// and no error text; the shell must never see a failure on TAB.
// Static subcommand names (schema, test) still complete: they need no
// ruleset.
func TestCompletionDegradesWithoutRuleset(t *testing.T) {
	root := t.TempDir()
	stdout, stderr, code := runBin(t, root, os.Environ(), "__complete", "rules", "")
	if code != 0 {
		t.Fatalf("__complete rules without ruleset: exit %d\nstderr: %s", code, stderr)
	}
	// No dynamic candidates: only the static subcommands and the
	// directive may appear.
	for _, line := range strings.Split(strings.TrimSpace(stdout), "\n") {
		if line == ":4" || strings.HasPrefix(line, "schema\t") || strings.HasPrefix(line, "test\t") {
			continue
		}
		t.Errorf("dynamic candidate without a ruleset: %q\n%s", line, stdout)
	}
	if !containsLine(stdout, ":4") {
		t.Errorf("missing the NoFileComp directive\n%s", stdout)
	}
	// Cobra prints an informational directive note to stderr, which
	// shells discard; error text must not appear.
	if strings.Contains(stderr, "arclint:") || strings.Contains(stderr, "Error") {
		t.Errorf("completion must degrade silently, stderr: %s", stderr)
	}
}
