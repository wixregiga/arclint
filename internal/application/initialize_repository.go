package application

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/wixregiga/arclint/internal/domain/adoption"
	"github.com/wixregiga/arclint/internal/domain/distribution"
	"github.com/wixregiga/arclint/internal/domain/rule"
)

// BarePattern is the init choice that drafts the commented starter
// ruleset instead of adopting a Pattern.
const BarePattern = "bare"

// RulesetScaffold persists a drafted repository ruleset. Write refuses
// to overwrite an existing ruleset unless forced.
type RulesetScaffold interface {
	Write(content string, force bool) (path string, err error)
}

// InitializeRepositoryRequest carries the explicit choices a draft is
// built from.
type InitializeRepositoryRequest struct {
	// Languages are the runtime targets: go, ts, py, rs. Empty means go.
	Languages []string
	// Pattern selects BarePattern for the commented starter, or a
	// Pattern to adopt by reference (namespace/name@version), by
	// namespace/name at its highest available version, or by name when
	// only one available Pattern carries it. Empty means BarePattern.
	Pattern string
	// Domain is the file the project writes its Ubiquitous Language in,
	// as a path from the repository root. Empty leaves the ruleset
	// without a domain key, so discovery chooses the file; any file named
	// is written under domain.file, because naming it is an explicit
	// choice that discovery must not overrule once another default-named
	// file appears.
	Domain string
	// Force overwrites an existing ruleset.
	Force bool
}

// InitializeRepository drafts a repository ruleset from explicit
// choices: a commented starter the owner grows into real Zones and
// Rules, or a ruleset that extends an available Pattern with every
// Pattern Zone bound to its suggested paths. The draft loads through
// the same strict loader that governs every ruleset; it is never a
// copy of the Pattern's Rules.
type InitializeRepository struct {
	scaffold RulesetScaffold
	patterns []PatternSource
}

// NewInitializeRepository requires the scaffold port and the Pattern
// sources init may adopt from.
func NewInitializeRepository(scaffold RulesetScaffold, patterns ...PatternSource) (InitializeRepository, error) {
	if scaffold == nil {
		return InitializeRepository{}, fmt.Errorf("initialize repository: missing ruleset scaffold")
	}
	if err := validSources("initialize repository", patterns); err != nil {
		return InitializeRepository{}, err
	}
	return InitializeRepository{scaffold: scaffold, patterns: patterns}, nil
}

var supportedLanguages = []string{"go", "ts", "py", "rs"}

// SupportedLanguages returns the runtime targets accepted by repository
// initialization, in presentation order.
func SupportedLanguages() []string {
	return append([]string(nil), supportedLanguages...)
}

func supportsLanguage(language string) bool {
	for _, supported := range supportedLanguages {
		if language == supported {
			return true
		}
	}
	return false
}

// Patterns returns the init choices: bare, then every available
// Pattern by reference in resolution order.
func (uc InitializeRepository) Patterns() ([]string, error) {
	catalog, err := loadCatalog(uc.patterns)
	if err != nil {
		return nil, fmt.Errorf("initialize repository: %w", err)
	}
	return append([]string{BarePattern}, catalog.Spellings()...), nil
}

// Execute drafts and persists the starter ruleset, returning its path.
func (uc InitializeRepository) Execute(req InitializeRepositoryRequest) (string, error) {
	languages := req.Languages
	if len(languages) == 0 {
		languages = []string{"go"}
	}
	for _, l := range languages {
		if !supportsLanguage(l) {
			return "", fmt.Errorf("initialize repository: language %q is not one of %s", l, strings.Join(supportedLanguages, ", "))
		}
	}
	domain, err := domainBlock(req.Domain)
	if err != nil {
		return "", fmt.Errorf("initialize repository: %w", err)
	}
	content, err := uc.rulesetContent(req.Pattern, languages, domain)
	if err != nil {
		return "", err
	}
	path, err := uc.scaffold.Write(content, req.Force)
	if err != nil {
		return "", fmt.Errorf("write ruleset: %w", err)
	}
	return path, nil
}

func (uc InitializeRepository) rulesetContent(selection string, languages []string, domain string) (string, error) {
	if selection == "" || selection == BarePattern {
		return starterRuleset(languages, domain), nil
	}
	catalog, err := loadCatalog(uc.patterns)
	if err != nil {
		return "", fmt.Errorf("initialize repository: %w", err)
	}
	p, err := selectPattern(selection, catalog)
	if err != nil {
		return "", err
	}
	inst, err := adoption.NewInstallation(p)
	if err != nil {
		return "", fmt.Errorf("initialize repository: %w", err)
	}
	return adoptingRuleset(p, inst, languages, domain), nil
}

// selectPattern resolves a selection against the offline catalog:
// exact reference, namespace/name at its highest version, or bare name
// when exactly one namespace/name carries it.
func selectPattern(selection string, catalog distribution.Catalog) (rule.Pattern, error) {
	choice, err := distribution.NewSelection(selection)
	if err != nil {
		return rule.Pattern{}, fmt.Errorf("initialize repository: %w", err)
	}
	ref, err := choice.Resolve(catalog.References())
	if err != nil {
		return rule.Pattern{}, fmt.Errorf("initialize repository: %w", err)
	}
	if ref.IsZero() {
		choices := append([]string{BarePattern}, catalog.Spellings()...)
		return rule.Pattern{}, fmt.Errorf("initialize repository: pattern %q is not one of %s", selection, strings.Join(choices, ", "))
	}
	a, _ := catalog.Lookup(ref)
	return a.Pattern, nil
}

func runtimeLine(languages []string) string {
	return fmt.Sprintf("runtime: [%s]\n\n", strings.Join(languages, ", "))
}

// domainBlock renders the domain mapping that names the project's
// DomainRecording: nothing when no file is named, else domain.file with
// the cleaned path the DomainRecording holds. A file that cannot be a
// DomainRecording is refused with the invariant it breaks.
func domainBlock(file string) (string, error) {
	if file == "" {
		return "", nil
	}
	named, err := rule.NewDomainFile(file)
	if err != nil {
		return "", fmt.Errorf("domain file: %w", err)
	}
	return "domain:\n" +
		"  # The file this repository writes its Ubiquitous Language in, YAML (.yaml, .yml) or CML (.cml).\n" +
		"  file: " + yamlScalar(named.Recording().Path()) + "\n\n", nil
}

// yamlScalar spells a path as a YAML string: plain when it uses only
// characters no YAML syntax reads, double-quoted otherwise.
func yamlScalar(s string) string {
	for _, r := range s {
		plain := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || strings.ContainsRune("_./-", r)
		if !plain {
			return yamlQuote(s)
		}
	}
	return s
}

func scanBlock(languages []string) string {
	var b strings.Builder
	b.WriteString("scan:\n")
	b.WriteString("  # error | warn | ignore for imports that classify neither stdlib,\n")
	b.WriteString("  # internal, nor declared in the dependency manifest.\n")
	b.WriteString("  unknown_imports: warn\n")
	if slices.Contains(languages, "rs") {
		b.WriteString("  exclude:\n")
		b.WriteString("    - \"target/**\"\n")
	}
	b.WriteString("\n")
	return b.String()
}

// starterRuleset renders the commented draft. It declares one Zone
// covering the repository and one vacuously-satisfied imports Rule so
// the owner sees the shape to grow: real Zones, real allow-lists.
func starterRuleset(languages []string, domain string) string {
	var b strings.Builder
	b.WriteString("# ArcLint architecture contracts.\n")
	b.WriteString("# Grow this file zone by zone: declare real Zones under `zones`,\n")
	b.WriteString("# then state what each may import under `rules`.\n")
	b.WriteString("# Query commands: arclint rules [selector] · arclint context <path>\n\n")
	b.WriteString(runtimeLine(languages))
	b.WriteString(scanBlock(languages))
	b.WriteString(domain)
	b.WriteString("zones:\n")
	b.WriteString("  # A Zone is a name and the paths it owns: one glob, a list of globs,\n")
	b.WriteString("  # or {paths, description}. Split into real Zones as the architecture\n")
	b.WriteString("  # takes shape.\n")
	b.WriteString("  source: \"**\"\n\n")
	b.WriteString("rules:\n")
	b.WriteString("  # Every Rule has an id, the Zone(s) it judges under `on`, and exactly\n")
	b.WriteString("  # one constraint: imports, structure, naming, content, layers,\n")
	b.WriteString("  # imported_by, independent, acyclic, or uses.\n")
	b.WriteString("  source/dependencies:\n")
	b.WriteString("    rationale: \"Source imports no other declared Zone.\"\n")
	b.WriteString("    on: source\n")
	b.WriteString("    imports:\n")
	b.WriteString("      # An allow-list of other declared Zones. Empty means this Zone\n")
	b.WriteString("      # may import no other declared Zone; with one Zone this is\n")
	b.WriteString("      # vacuously true and starts binding the moment you split Zones.\n")
	b.WriteString("      internal: []\n")
	return b.String()
}

// adoptingRuleset renders a ruleset that extends the Pattern with the
// drafted Installation. A Zone the Installation leaves unbound is
// written as a commented bind entry: the loader then names it unbound,
// so the owner binds it before the first check.
func adoptingRuleset(p rule.Pattern, inst adoption.Installation, languages []string, domain string) string {
	ref := p.Reference().String()
	var b strings.Builder
	fmt.Fprintf(&b, "# ArcLint architecture contracts: this repository adopts %s.\n", ref)
	for _, line := range strings.Split(strings.TrimSpace(p.Documentation()), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			fmt.Fprintf(&b, "# %s\n", line)
		}
	}
	b.WriteString("# Query commands: arclint rules [selector] · arclint context <path>\n\n")
	b.WriteString(runtimeLine(languages))
	b.WriteString(scanBlock(languages))
	b.WriteString(domain)
	b.WriteString("extends:\n")
	b.WriteString(extendsEntry(inst, "  "))
	b.WriteString("\n")
	b.WriteString("# Override a Pattern Rule under its qualified id (arclint rules lists them):\n")
	b.WriteString("#   rules:\n")
	if rules := p.Rules(); len(rules) > 0 {
		fmt.Fprintf(&b, "#     %s:\n", rules[0].ID().Qualified())
	} else {
		fmt.Fprintf(&b, "#     %s:some/rule:\n", p.Reference().Qualifier())
	}
	b.WriteString("#       severity: warning\n")
	b.WriteString("#       disable: \"why this repository does not hold it\"\n")
	b.WriteString("# House Rules go under new ids beside the overrides.\n")
	return b.String()
}

// extendsEntry renders one extends list item at the given indent: the
// reference, then a bind entry per Pattern Zone, commented out when
// the Installation leaves the Zone unbound. When nothing is bound the
// whole bind block is commented, so the document stays valid and the
// loader names the unbound Zones.
func extendsEntry(inst adoption.Installation, indent string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s- pattern: %s\n", indent, inst.Reference())
	fmt.Fprintf(&b, "%s  # bind maps every Pattern Zone to the paths it owns here. Paths live\n", indent)
	fmt.Fprintf(&b, "%s  # only in bind: the Pattern's Rules never change when a folder moves.\n", indent)
	off := ""
	if len(inst.Bindings()) == 0 {
		off = "# "
	}
	fmt.Fprintf(&b, "%s  %sbind:\n", indent, off)
	for _, m := range inst.Zones() {
		fmt.Fprintf(&b, "%s    # %s\n", indent, m.Description())
		bound, ok := inst.Binding(m.Name())
		if !ok {
			fmt.Fprintf(&b, "%s    # %s: <glob>\n", indent, m.Name())
			continue
		}
		fmt.Fprintf(&b, "%s    %s: %s\n", indent, m.Name(), bindPaths(bound.Paths()))
	}
	return b.String()
}

// bindPaths spells a Binding's paths: one quoted glob, or a flow list.
func bindPaths(paths []rule.Glob) string {
	if len(paths) == 1 {
		return yamlQuote(paths[0].String())
	}
	quoted := make([]string, 0, len(paths))
	for _, g := range paths {
		quoted = append(quoted, yamlQuote(g.String()))
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}

// yamlQuote spells a glob as a double-quoted YAML scalar so `*` and
// `{` never read as YAML syntax.
func yamlQuote(s string) string {
	// strconv.Quote escapes a backslash, a quote and every control
	// character with escapes a YAML double-quoted scalar reads the same
	// way, so a name with a line break or a tab stays one value.
	return strconv.Quote(s)
}
