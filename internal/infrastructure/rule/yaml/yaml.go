// Package yamlrule loads complete Rule aggregates from rules.arclint.yaml. The
// accepted grammar is one document shape for both file kinds: a
// repository ruleset carries runtime, scan, extends, zones, and
// rules; a Pattern distribution file carries the pattern header,
// zones, and rules. Every Rule is keyed by its Rule ID and carries
// exactly one constraint key, which decides its Type; an entry with no
// constraint key is an Override of a Rule an extended Pattern
// distributes. Compact spellings are sugar the loader expands: the
// engine only ever sees complete Zones, Rules, and Patterns. A
// representation that cannot become a valid value is an error, never a
// partial value.
package yamlrule

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"

	"github.com/wixregiga/arclint/internal/domain/adoption"
	"github.com/wixregiga/arclint/internal/domain/rule"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

// PatternSource supplies the Patterns a repository may extend, as
// validated domain values.
type PatternSource interface {
	Patterns() ([]rule.Pattern, error)
}

// Repository implements the domain-owned rule.Repository port over one
// ruleset file. The recorded Ubiquitous Language is an input to rule
// configuration: expanded structure Rules resolve their globs against
// it at load time, so the engine only ever sees ordinary Rules. The
// Pattern sources supply what extends may name. The configuration is
// loaded once and memoized: every use case in one invocation sees the
// same Rules.
type Repository struct {
	path      string
	knowledge vocab.Repository
	patterns  []PatternSource

	once       sync.Once
	configured rule.Configured
	err        error
}

// NewRepository binds the repository to a ruleset file path, the
// recorded-vocabulary port expanded Rules resolve against, and the
// Pattern sources extends resolves through. A nil knowledge port means
// no recorded vocabulary: expanded Rules then resolve empty, exactly as
// with an absent domain file. No Pattern source means a
// ruleset that extends anything fails to load.
func NewRepository(path string, knowledge vocab.Repository, patterns ...PatternSource) (*Repository, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("ruleset path: %w", err)
	}
	for _, p := range patterns {
		if p == nil {
			return nil, fmt.Errorf("ruleset %s: nil pattern source", abs)
		}
	}
	return &Repository{path: abs, knowledge: knowledge, patterns: patterns}, nil
}

// Path returns the absolute ruleset file path.
func (r *Repository) Path() string { return r.path }

// Root returns the directory containing the ruleset file: the
// repository root every repo-relative path is resolved against.
func (r *Repository) Root() string { return filepath.Dir(r.path) }

// ConfiguredRules loads, validates, and translates the ruleset into
// complete Rule aggregates: its own Rules plus those of every extended
// Pattern with the repository's Overrides applied, expanded Rules
// resolved against the recorded Ubiquitous Language.
func (r *Repository) ConfiguredRules() (rule.Configured, error) {
	r.once.Do(func() { r.configured, r.err = r.load() })
	return r.configured, r.err
}

func (r *Repository) load() (rule.Configured, error) {
	data, err := os.ReadFile(r.path)
	if err != nil {
		return rule.Configured{}, fmt.Errorf("read ruleset: %w", err)
	}
	parsed, err := parse(data, r.path)
	if err != nil {
		return rule.Configured{}, err
	}
	lang := vocab.UbiquitousLanguage{}
	if r.knowledge != nil {
		lang.Recording = r.knowledge.Recording()
		recorded, found, err := r.knowledge.RecordedLanguage()
		if err != nil {
			return rule.Configured{}, fmt.Errorf("load domain model: %w", err)
		}
		if found {
			lang = recorded
		}
	}
	if parsed.pattern != nil {
		return rule.Configured{}, fmt.Errorf("%s: a pattern distribution file is not a repository ruleset", r.path)
	}
	var available []rule.Pattern
	if len(parsed.extends) > 0 {
		for _, source := range r.patterns {
			ps, err := source.Patterns()
			if err != nil {
				return rule.Configured{}, fmt.Errorf("%s: load patterns: %w", r.path, err)
			}
			available = append(available, ps...)
		}
	}
	return parsed.repository(lang, available)
}

// Document is one parsed and translated ruleset file: exactly one of
// Configured (a repository ruleset) or Pattern (a distribution file)
// is meaningful.
type Document struct {
	Configured rule.Configured
	// Pattern is non-nil for Pattern distribution files.
	Pattern *rule.Pattern
}

// Load parses one ruleset document strictly and translates it. A
// repository ruleset resolves extends against the available Patterns
// and expanded structure Rules against the given recorded language; a
// Pattern distribution file becomes a Pattern without Extension
// sources (LoadPattern attaches those).
func Load(data []byte, source string, lang vocab.UbiquitousLanguage, available []rule.Pattern) (Document, error) {
	parsed, err := parse(data, source)
	if err != nil {
		return Document{}, err
	}
	if parsed.pattern != nil {
		p, err := parsed.distribution(nil)
		if err != nil {
			return Document{}, err
		}
		return Document{Pattern: &p}, nil
	}
	cfg, err := parsed.repository(lang, available)
	if err != nil {
		return Document{}, err
	}
	return Document{Configured: cfg}, nil
}

// LoadPattern parses one Pattern distribution file and attaches the
// Extension sources it ships with.
func LoadPattern(data []byte, source string, extensions []rule.PatternExtension) (rule.Pattern, error) {
	parsed, err := parse(data, source)
	if err != nil {
		return rule.Pattern{}, err
	}
	if parsed.pattern == nil {
		return rule.Pattern{}, fmt.Errorf("%s: missing pattern header (namespace, name, version)", source)
	}
	return parsed.distribution(extensions)
}

// Top-level and nested keys of the grammar.
const (
	keyPattern       = "pattern"
	keyDomain        = "domain"
	keyRuntime       = "runtime"
	keyScan          = "scan"
	keyExtends       = "extends"
	keyZones         = "zones"
	keyRules         = "rules"
	keyNamespace     = "namespace"
	keyName          = "name"
	keyVersion       = "version"
	keyCoverage      = "coverage"
	keyDocumentation = "documentation"
	keyUnknown       = "unknown_imports"
	keyExclude       = "exclude"
	keyTestdata      = "include_testdata"
	keyBind          = "bind"
	keyPaths         = "paths"
	keyDescription   = "description"
	keyContext       = "context"
	keyRationale     = "rationale"
	keySeverity      = "severity"
	keyTimeLimit     = "time_limit"
	keyOn            = "on"
	keyFiles         = "files"
	keyWith          = "with"
	keyDisable       = "disable"
	keySuppress      = "suppress"
	keyReason        = "reason"
	keyInternal      = "internal"
	keyExternal      = "external"
	keyStdlib        = "stdlib"
	keyRequire       = "require"
	keyForbid        = "forbid"
	keyEach          = "each"
	keyCase          = "case"
)

// document is the strictly parsed file before domain translation.
type document struct {
	source  string
	pattern *patternHeader
	// recording is the DomainRecording the ruleset names under
	// domain.file, the zero DomainRecording when it names none.
	recording vocab.DomainRecording
	runtime   []rule.Language
	scan      rule.Scan
	extends   []extension
	zones     []zoneEntry
	rules     []ruleEntry
}

type patternHeader struct {
	namespace     string
	name          string
	version       string
	coverage      []rule.Language
	documentation string
}

type extension struct {
	where    string
	ref      rule.PatternReference
	bindings []adoption.Binding
}

// zoneEntry is one zones entry; paths is nil when the entry
// carries none (legal only in a Pattern file).
type zoneEntry struct {
	where       string
	name        rule.ZoneName
	description string
	paths       []rule.Glob
	hasPaths    bool
	context     string
	hasContext  bool
}

// ruleEntry is one rules entry: a Rule (constraint set) or an Override
// (constraint empty).
type ruleEntry struct {
	where          string
	id             string
	rationale      string
	severity       string
	timeLimit      *string
	on             []rule.ZoneName
	onPresent      bool
	files          []rule.Glob
	constraint     string
	constraintNode *yaml.Node
	with           map[string]any
	withPresent    bool
	disable        *string
	exclude        *exclusionEntry
	suppress       *suppressionEntry
}

type exclusionEntry struct {
	paths  []rule.Glob
	zones  []rule.ZoneName
	reason string
}

type suppressionEntry struct {
	paths  []rule.Glob
	reason string
}

// parse reads the document strictly: unknown keys anywhere, wrong
// value shapes, and keys the file kind does not accept are errors.
func parse(data []byte, source string) (*document, error) {
	top, empty, err := topLevel(data, source)
	if err != nil {
		return nil, err
	}
	if empty {
		return nil, fmt.Errorf("%s: empty document", source)
	}
	doc := &document{source: source}
	fail := func(format string, args ...any) (*document, error) {
		return nil, fmt.Errorf("%s: %s", source, fmt.Sprintf(format, args...))
	}
	if err := top.allow(keyPattern, keyDomain, keyRuntime, keyScan, keyExtends, keyZones, keyRules); err != nil {
		return fail("%v", err)
	}
	if doc.recording, err = parseDomain(top); err != nil {
		return fail("%v", err)
	}
	if n := top.get(keyPattern); n != nil {
		header, err := parsePatternHeader(n)
		if err != nil {
			return fail("%v", err)
		}
		doc.pattern = &header
		for _, k := range []string{keyRuntime, keyScan, keyExtends} {
			if top.get(k) != nil {
				return fail("%s: a pattern distribution file does not accept %s; that is repository policy", k, k)
			}
		}
	}
	if n := top.get(keyRuntime); n != nil {
		targets, err := stringList(n, keyRuntime)
		if err != nil {
			return fail("%v", err)
		}
		if len(targets) == 0 {
			return fail("runtime: names no language; expected one or more of %s", strings.Join(runtimeTargets(), ", "))
		}
		if doc.runtime, err = translateTargets(keyRuntime, targets); err != nil {
			return fail("%v", err)
		}
	}
	if n := top.get(keyScan); n != nil {
		scan, err := parseScan(n)
		if err != nil {
			return fail("%v", err)
		}
		doc.scan = scan
	} else if doc.scan.UnknownImports, err = rule.ParseUnknownImportPolicy(""); err != nil {
		return fail("%v", err)
	}
	if n := top.get(keyExtends); n != nil {
		exts, err := parseExtends(n)
		if err != nil {
			return fail("%v", err)
		}
		doc.extends = exts
	}
	if n := top.get(keyZones); n != nil {
		mods, err := parseZones(n, doc.pattern != nil)
		if err != nil {
			return fail("%v", err)
		}
		doc.zones = mods
	}
	if n := top.get(keyRules); n != nil {
		rules, err := parseRules(n)
		if err != nil {
			return fail("%v", err)
		}
		doc.rules = rules
	}
	return doc, nil
}

func parsePatternHeader(n *yaml.Node) (patternHeader, error) {
	m, err := asMapping(n, keyPattern)
	if err != nil {
		return patternHeader{}, err
	}
	if err := m.allow(keyNamespace, keyName, keyVersion, keyCoverage, keyDocumentation); err != nil {
		return patternHeader{}, err
	}
	var h patternHeader
	for _, k := range []string{keyNamespace, keyName, keyVersion} {
		v := m.get(k)
		if v == nil {
			return patternHeader{}, fmt.Errorf("pattern: %s is required (namespace, name, and version identify a pattern)", k)
		}
		s, err := scalarString(v, keyPattern+"."+k)
		if err != nil {
			return patternHeader{}, err
		}
		switch k {
		case keyNamespace:
			h.namespace = s
		case keyName:
			h.name = s
		case keyVersion:
			h.version = s
		}
	}
	if v := m.get(keyCoverage); v != nil {
		names, err := stringList(v, "pattern.coverage")
		if err != nil {
			return patternHeader{}, err
		}
		if h.coverage, err = translateTargets("pattern.coverage", names); err != nil {
			return patternHeader{}, err
		}
	}
	if v := m.get(keyDocumentation); v != nil {
		s, err := scalarString(v, "pattern.documentation")
		if err != nil {
			return patternHeader{}, err
		}
		h.documentation = s
	}
	return h, nil
}

func parseScan(n *yaml.Node) (rule.Scan, error) {
	m, err := asMapping(n, keyScan)
	if err != nil {
		return rule.Scan{}, err
	}
	if err := m.allow(keyUnknown, keyExclude, keyTestdata); err != nil {
		return rule.Scan{}, err
	}
	var out rule.Scan
	policy := ""
	if v := m.get(keyUnknown); v != nil {
		if policy, err = scalarString(v, "scan.unknown_imports"); err != nil {
			return rule.Scan{}, err
		}
	}
	if out.UnknownImports, err = rule.ParseUnknownImportPolicy(policy); err != nil {
		return rule.Scan{}, fmt.Errorf("scan: %v", err)
	}
	if v := m.get(keyExclude); v != nil {
		patterns, err := stringList(v, "scan.exclude")
		if err != nil {
			return rule.Scan{}, err
		}
		if out.Exclude, err = rule.NewGlobs(patterns); err != nil {
			return rule.Scan{}, fmt.Errorf("scan.exclude: %v", err)
		}
	}
	if v := m.get(keyTestdata); v != nil {
		if out.IncludeTestdata, err = boolValue(v, "scan.include_testdata"); err != nil {
			return rule.Scan{}, err
		}
	}
	return out, nil
}

func parseExtends(n *yaml.Node) ([]extension, error) {
	if n.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("extends: expected a list of {pattern, bind} entries")
	}
	var out []extension
	seen := map[string]string{}
	for i, item := range n.Content {
		where := fmt.Sprintf("extends[%d]", i)
		m, err := asMapping(item, where)
		if err != nil {
			return nil, err
		}
		if err := m.allow(keyPattern, keyBind); err != nil {
			return nil, fmt.Errorf("%s: %v", where, err)
		}
		pv := m.get(keyPattern)
		if pv == nil {
			return nil, fmt.Errorf("%s: pattern is required (namespace/name@version)", where)
		}
		spelled, err := scalarString(pv, where+".pattern")
		if err != nil {
			return nil, err
		}
		ref, err := rule.ParsePatternReference(spelled)
		if err != nil {
			return nil, fmt.Errorf("%s: %v", where, err)
		}
		// One Pattern extends at one version: its qualifier names every
		// Rule it distributes, so a second version could only collide.
		if prior, dup := seen[ref.Qualifier()]; dup {
			if prior == ref.String() {
				return nil, fmt.Errorf("%s: pattern %s is extended twice", where, ref)
			}
			return nil, fmt.Errorf("%s: pattern %s is already extended as %s; one Pattern extends at one version", where, ref, prior)
		}
		seen[ref.Qualifier()] = ref.String()
		ext := extension{where: where, ref: ref}
		if bv := m.get(keyBind); bv != nil {
			if ext.bindings, err = parseBindings(bv, where+".bind"); err != nil {
				return nil, err
			}
		}
		out = append(out, ext)
	}
	return out, nil
}

// parseBindings reads one extends entry's bind map: Pattern Zone
// name to the local paths that stand in for it.
func parseBindings(n *yaml.Node, where string) ([]adoption.Binding, error) {
	bm, err := asMapping(n, where)
	if err != nil {
		return nil, err
	}
	var out []adoption.Binding
	for _, key := range bm.keys() {
		name, err := rule.NewZoneName(key)
		if err != nil {
			return nil, fmt.Errorf("%s.%s: %v", where, key, err)
		}
		patterns, err := stringOrList(bm.get(key), where+"."+key)
		if err != nil {
			return nil, err
		}
		globs, err := rule.NewGlobs(patterns)
		if err != nil {
			return nil, fmt.Errorf("%s.%s: %v", where, key, err)
		}
		b, err := adoption.NewBinding(name, globs)
		if err != nil {
			return nil, fmt.Errorf("%s: %v", where, err)
		}
		out = append(out, b)
	}
	return out, nil
}

// parseZones expands the zone sugar. In a repository ruleset a
// string or a list is the Zone's paths; in a Pattern file a string
// is its description. The object form spells both.
func parseZones(n *yaml.Node, inPattern bool) ([]zoneEntry, error) {
	m, err := asMapping(n, keyZones)
	if err != nil {
		return nil, err
	}
	var out []zoneEntry
	for _, key := range m.keys() {
		where := "zones." + key
		name, err := rule.NewZoneName(key)
		if err != nil {
			return nil, fmt.Errorf("%s: %v", where, err)
		}
		entry := zoneEntry{where: where, name: name}
		v := m.get(key)
		switch v.Kind {
		case yaml.ScalarNode:
			s, err := scalarString(v, where)
			if err != nil {
				return nil, err
			}
			if inPattern {
				entry.description = s
			} else {
				g, err := rule.NewGlob(s)
				if err != nil {
					return nil, fmt.Errorf("%s: %v", where, err)
				}
				entry.paths = []rule.Glob{g}
				entry.hasPaths = true
			}
		case yaml.SequenceNode:
			if inPattern {
				return nil, fmt.Errorf("%s: a pattern lists a zone by its description; the adopting repository binds its paths", where)
			}
			patterns, err := stringList(v, where)
			if err != nil {
				return nil, err
			}
			if entry.paths, err = rule.NewGlobs(patterns); err != nil {
				return nil, fmt.Errorf("%s: %v", where, err)
			}
			entry.hasPaths = true
		case yaml.MappingNode:
			om, err := asMapping(v, where)
			if err != nil {
				return nil, err
			}
			accepted := []string{keyPaths, keyDescription, keyContext}
			if inPattern {
				if om.get(keyContext) != nil {
					return nil, fmt.Errorf("%s.context: a pattern zone cannot declare a bounded context; pattern templates do not know repository bounded contexts", where)
				}
				accepted = []string{keyPaths, keyDescription}
			}
			if err := om.allow(accepted...); err != nil {
				return nil, fmt.Errorf("%s: %v", where, err)
			}
			if cv := om.get(keyContext); cv != nil {
				if entry.context, err = scalarString(cv, where+".context"); err != nil {
					return nil, err
				}
				entry.hasContext = true
			}
			if dv := om.get(keyDescription); dv != nil {
				if entry.description, err = scalarString(dv, where+".description"); err != nil {
					return nil, err
				}
			}
			if pv := om.get(keyPaths); pv != nil {
				patterns, err := stringOrList(pv, where+".paths")
				if err != nil {
					return nil, err
				}
				if entry.paths, err = rule.NewGlobs(patterns); err != nil {
					return nil, fmt.Errorf("%s.paths: %v", where, err)
				}
				entry.hasPaths = true
			}
			if inPattern && strings.TrimSpace(entry.description) == "" {
				return nil, fmt.Errorf("%s: a pattern zone requires a description", where)
			}
			if !inPattern && !entry.hasPaths {
				return nil, fmt.Errorf("%s: a repository zone requires paths; a zone without paths is legal only in a pattern file", where)
			}
		default:
			return nil, fmt.Errorf("%s: expected a glob, a list of globs, or an object with paths and description", where)
		}
		if entry.hasPaths && len(entry.paths) == 0 {
			return nil, fmt.Errorf("%s: paths is empty", where)
		}
		out = append(out, entry)
	}
	return out, nil
}

// ruleKeys are the keys a rules entry may carry beside its constraint.
var ruleKeys = []string{keyRationale, keySeverity, keyTimeLimit, keyOn, keyFiles, keyWith, keyDisable, keyExclude, keySuppress}

func parseRules(n *yaml.Node) ([]ruleEntry, error) {
	m, err := asMapping(n, keyRules)
	if err != nil {
		return nil, err
	}
	var out []ruleEntry
	for _, id := range m.keys() {
		where := "rules." + id
		entry, err := parseRule(id, where, m.get(id))
		if err != nil {
			return nil, err
		}
		out = append(out, entry)
	}
	return out, nil
}

// parseRationale reads an optional authored explanation; explicit blank
// explanations are rejected instead of replaced by generated prose.
func parseRationale(m mapping, where string) (string, error) {
	node := m.get(keyRationale)
	if node == nil {
		return "", nil
	}
	value, err := scalarString(node, where+".rationale")
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(value) == "" {
		return "", fmt.Errorf("%s.rationale: an authored reason must not be blank; omit rationale when no reason is supplied", where)
	}
	return value, nil
}

func parseRule(id, where string, n *yaml.Node) (ruleEntry, error) {
	m, err := asMapping(n, where)
	if err != nil {
		return ruleEntry{}, err
	}
	if err := m.allow(append(append([]string(nil), ruleKeys...), rule.ConstraintKeys()...)...); err != nil {
		return ruleEntry{}, fmt.Errorf("%s: %v", where, err)
	}
	entry := ruleEntry{where: where, id: id}
	var constraints []string
	for _, key := range rule.ConstraintKeys() {
		if m.get(key) != nil {
			constraints = append(constraints, key)
		}
	}
	switch len(constraints) {
	case 0:
	case 1:
		entry.constraint = constraints[0]
		entry.constraintNode = m.get(constraints[0])
	default:
		return ruleEntry{}, fmt.Errorf("%s: carries %d constraints (%s); a Rule carries exactly one, so give each its own Rule ID",
			where, len(constraints), strings.Join(constraints, ", "))
	}
	entry.rationale, err = parseRationale(m, where)
	if err != nil {
		return ruleEntry{}, err
	}
	if v := m.get(keySeverity); v != nil {
		if entry.severity, err = scalarString(v, where+".severity"); err != nil {
			return ruleEntry{}, err
		}
	}
	if v := m.get(keyTimeLimit); v != nil {
		limit, err := scalarString(v, where+".time_limit")
		if err != nil {
			return ruleEntry{}, err
		}
		entry.timeLimit = &limit
	}
	if v := m.get(keyOn); v != nil {
		names, err := stringOrList(v, where+".on")
		if err != nil {
			return ruleEntry{}, err
		}
		for _, name := range names {
			mn, err := rule.NewZoneName(name)
			if err != nil {
				return ruleEntry{}, fmt.Errorf("%s.on: %v", where, err)
			}
			entry.on = append(entry.on, mn)
		}
		entry.onPresent = true
	}
	if v := m.get(keyFiles); v != nil {
		patterns, err := stringOrList(v, where+".files")
		if err != nil {
			return ruleEntry{}, err
		}
		if entry.files, err = rule.NewGlobs(patterns); err != nil {
			return ruleEntry{}, fmt.Errorf("%s.files: %v", where, err)
		}
	}
	if v := m.get(keyWith); v != nil {
		if v.Kind != yaml.MappingNode {
			return ruleEntry{}, fmt.Errorf("%s.with: expected an object of extension parameters", where)
		}
		var with map[string]any
		if err := v.Decode(&with); err != nil {
			return ruleEntry{}, fmt.Errorf("%s.with: %v", where, err)
		}
		entry.with = with
		entry.withPresent = true
	}
	if v := m.get(keyDisable); v != nil {
		reason, err := scalarString(v, where+".disable")
		if err != nil {
			return ruleEntry{}, err
		}
		if strings.TrimSpace(reason) == "" {
			return ruleEntry{}, fmt.Errorf("%s.disable: a reason is required so the decision stays inspectable", where)
		}
		entry.disable = &reason
	}
	if v := m.get(keyExclude); v != nil {
		ex, err := parseExclusion(v, where+".exclude")
		if err != nil {
			return ruleEntry{}, err
		}
		entry.exclude = &ex
	}
	if v := m.get(keySuppress); v != nil {
		su, err := parseSuppression(v, where+".suppress")
		if err != nil {
			return ruleEntry{}, err
		}
		entry.suppress = &su
	}
	return entry, nil
}

func parseExclusion(n *yaml.Node, where string) (exclusionEntry, error) {
	m, err := asMapping(n, where)
	if err != nil {
		return exclusionEntry{}, err
	}
	if err := m.allow(keyPaths, keyZones, keyReason); err != nil {
		return exclusionEntry{}, fmt.Errorf("%s: %v", where, err)
	}
	var out exclusionEntry
	if v := m.get(keyPaths); v != nil {
		patterns, err := stringOrList(v, where+".paths")
		if err != nil {
			return exclusionEntry{}, err
		}
		if out.paths, err = rule.NewGlobs(patterns); err != nil {
			return exclusionEntry{}, fmt.Errorf("%s.paths: %v", where, err)
		}
	}
	if v := m.get(keyZones); v != nil {
		names, err := stringOrList(v, where+".zones")
		if err != nil {
			return exclusionEntry{}, err
		}
		for _, name := range names {
			mn, err := rule.NewZoneName(name)
			if err != nil {
				return exclusionEntry{}, fmt.Errorf("%s.zones: %v", where, err)
			}
			out.zones = append(out.zones, mn)
		}
	}
	if out.reason, err = requiredReason(m, where); err != nil {
		return exclusionEntry{}, err
	}
	if len(out.paths)+len(out.zones) == 0 {
		return exclusionEntry{}, fmt.Errorf("%s: names no paths and no zones", where)
	}
	return out, nil
}

func parseSuppression(n *yaml.Node, where string) (suppressionEntry, error) {
	m, err := asMapping(n, where)
	if err != nil {
		return suppressionEntry{}, err
	}
	if err := m.allow(keyPaths, keyReason); err != nil {
		return suppressionEntry{}, fmt.Errorf("%s: %v", where, err)
	}
	var out suppressionEntry
	v := m.get(keyPaths)
	if v == nil {
		return suppressionEntry{}, fmt.Errorf("%s: paths is required", where)
	}
	patterns, err := stringOrList(v, where+".paths")
	if err != nil {
		return suppressionEntry{}, err
	}
	if out.paths, err = rule.NewGlobs(patterns); err != nil {
		return suppressionEntry{}, fmt.Errorf("%s.paths: %v", where, err)
	}
	if out.reason, err = requiredReason(m, where); err != nil {
		return suppressionEntry{}, err
	}
	return out, nil
}

func requiredReason(m mapping, where string) (string, error) {
	v := m.get(keyReason)
	if v == nil {
		return "", fmt.Errorf("%s: reason is required so the decision stays inspectable", where)
	}
	reason, err := scalarString(v, where+".reason")
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(reason) == "" {
		return "", fmt.Errorf("%s.reason: is blank", where)
	}
	return reason, nil
}

// distribution translates a Pattern file into a Pattern: local Rule
// IDs are qualified with the Pattern's namespace/name, Zones carry
// descriptions and suggested paths, and every Rule names only listed
// Zones.
func (d *document) distribution(extensions []rule.PatternExtension) (rule.Pattern, error) {
	h := d.pattern
	fail := func(format string, args ...any) (rule.Pattern, error) {
		return rule.Pattern{}, fmt.Errorf("%s: %s", d.source, fmt.Sprintf(format, args...))
	}
	if _, err := rule.NewPatternReference(h.namespace, h.name, h.version); err != nil {
		return fail("%v", err)
	}
	zones := make([]rule.PatternZone, 0, len(d.zones))
	declared := map[rule.ZoneName]bool{}
	universe := make([]rule.ZoneName, 0, len(d.zones))
	for _, m := range d.zones {
		pm, err := rule.NewPatternZone(m.name, m.description, m.paths)
		if err != nil {
			return fail("%s: %v", m.where, err)
		}
		zones = append(zones, pm)
		declared[m.name] = true
		universe = append(universe, m.name)
	}
	var rules []rule.Rule
	for _, e := range d.rules {
		if e.constraint == "" {
			return fail("%s: carries no constraint; a pattern distributes Rules and cannot override", e.where)
		}
		id, err := rule.NewID(e.id)
		if err != nil {
			return fail("%s: %v", e.where, err)
		}
		if id.Qualifier() != "" {
			return fail("%s: rule ids inside a pattern are local; the loader qualifies them with %q", e.where, h.namespace+"/"+h.name)
		}
		e.id = h.namespace + "/" + h.name + ":" + id.Local()
		r, err := e.build(vocab.UbiquitousLanguage{}, declared, universe)
		if err != nil {
			return fail("%v", err)
		}
		rules = append(rules, r)
	}
	p, err := rule.NewPattern(rule.PatternSpec{
		Namespace:     h.namespace,
		Name:          h.name,
		Version:       h.version,
		Documentation: h.documentation,
		Coverage:      h.coverage,
		Zones:         zones,
		Rules:         rules,
		Extensions:    extensions,
	})
	if err != nil {
		return fail("%v", err)
	}
	return p, nil
}

// projectRecording is the DomainRecording the project records its
// domain in, for a message that tells the author where to record it:
// the file this ruleset names, else the file the language was read from
// or would be written in, else the file a project with no domain file
// yet records in.
func (d *document) projectRecording(lang vocab.UbiquitousLanguage) string {
	switch {
	case !d.recording.IsZero():
		return d.recording.Path()
	case !lang.Recording.IsZero():
		return lang.Recording.Path()
	default:
		return vocab.DefaultDomainRecordingPath
	}
}

// repository translates a repository ruleset: extended Patterns are
// resolved and bound, their Rules re-expanded against the recorded
// language, Overrides applied, and local Rules added.
func (d *document) repository(lang vocab.UbiquitousLanguage, available []rule.Pattern) (rule.Configured, error) {
	fail := func(format string, args ...any) (rule.Configured, error) {
		return rule.Configured{}, fmt.Errorf("%s: %s", d.source, fmt.Sprintf(format, args...))
	}
	byRef := map[string]rule.Pattern{}
	for _, p := range available {
		byRef[p.Reference().String()] = p
	}

	var zones []rule.Zone
	zoneIndex := map[rule.ZoneName]int{}
	addZone := func(m rule.Zone, where string) error {
		if i, dup := zoneIndex[m.Name()]; dup {
			if sameGlobs(zones[i].Paths(), m.Paths()) {
				return nil
			}
			return fmt.Errorf("%s: zone %q is already declared with different paths", where, m.Name())
		}
		zoneIndex[m.Name()] = len(zones)
		zones = append(zones, m)
		return nil
	}

	var rules []rule.Rule
	distributed := map[string]int{}
	native, err := rule.BuiltInFor(lang)
	if err != nil {
		return fail("%v", err)
	}
	for _, r := range native {
		distributed[r.ID().Qualified()] = len(rules)
		rules = append(rules, r)
	}
	var extensions []rule.ConfiguredExtension
	for _, ext := range d.extends {
		p, ok := byRef[ext.ref.String()]
		if !ok {
			return fail("%s: pattern %s is not available; known patterns: %s", ext.where, ext.ref, knownPatterns(available))
		}
		bound, err := adoption.Bind(p, ext.bindings)
		if err != nil {
			return fail("%s: %v", ext.where, err)
		}
		for _, m := range bound {
			if err := addZone(m, ext.where+".bind"); err != nil {
				return fail("%v", err)
			}
		}
		for _, r := range p.Rules() {
			r, err := r.Reexpand(lang)
			if err != nil {
				return fail("%s: %v", ext.where, err)
			}
			distributed[r.ID().Qualified()] = len(rules)
			rules = append(rules, r)
		}
		for _, e := range p.Extensions() {
			extensions = append(extensions, rule.ConfiguredExtension{Pattern: p.Reference(), Extension: e})
		}
	}
	for _, m := range d.zones {
		mod, err := rule.NewZone(m.name, m.description, m.paths)
		if err != nil {
			return fail("%s: %v", m.where, err)
		}
		if m.hasContext {
			if mod, err = mod.WithContext(m.context); err != nil {
				return fail("%s.context: %v", m.where, err)
			}
			if err := mod.ValidateContext(lang); err != nil {
				return fail("%s.context: %v", m.where, err)
			}
		}
		if _, dup := zoneIndex[m.name]; dup {
			return fail("%s: zone %q is already bound by an extended pattern", m.where, m.name)
		}
		if err := addZone(mod, m.where); err != nil {
			return fail("%v", err)
		}
	}
	declared := map[rule.ZoneName]bool{}
	for _, m := range zones {
		declared[m.Name()] = true
	}

	seen := map[string]bool{}
	for _, e := range d.rules {
		id, err := rule.NewID(e.id)
		if err != nil {
			return fail("%s: %v", e.where, err)
		}
		q := id.Qualified()
		if e.constraint == "" {
			i, ok := distributed[q]
			if !ok && rule.BuiltInID(id) {
				return fail("%s: rule %s is built in, and exists once a domain is recorded; record the domain in %s or remove the override",
					e.where, q, d.projectRecording(lang))
			}
			if !ok {
				return fail("%s: carries no constraint, so it is an override, but no extended pattern or built-in rule distributes rule %s; give a new Rule one constraint key (%s)",
					e.where, q, strings.Join(rule.ConstraintKeys(), ", "))
			}
			if seen[q] {
				return fail("%s: rule %s is overridden twice", e.where, q)
			}
			seen[q] = true
			overridden, err := e.applyOverride(id, rules[i])
			if err != nil {
				return fail("%v", err)
			}
			rules[i] = overridden
			continue
		}
		if rule.BuiltInID(id) {
			return fail("%s: rule %s is built in; arclint composes it from the recorded domain, and a ruleset adopts it with an override (severity, disable, exclude, suppress)",
				e.where, q)
		}
		if _, ok := distributed[q]; ok {
			return fail("%s: rule %s is distributed by an extended pattern; to change what it asserts, disable it with a reason and add a local Rule under a new ID",
				e.where, q)
		}
		if seen[q] {
			return fail("%s: duplicate rule id %q", e.where, q)
		}
		seen[q] = true
		r, err := e.build(lang, declared, nil)
		if err != nil {
			return fail("%v", err)
		}
		rules = append(rules, r)
	}
	if err := (rule.RulesetCheck{}).ValidateConfigured(rules, zones); err != nil {
		return fail("%v", err)
	}
	return rule.Configured{
		Rules:      rules,
		Zones:      zones,
		Languages:  d.runtime,
		Scan:       d.scan,
		Extensions: extensions,
	}, nil
}

func knownPatterns(available []rule.Pattern) string {
	if len(available) == 0 {
		return "none"
	}
	names := make([]string, 0, len(available))
	for _, p := range available {
		names = append(names, p.Reference().String())
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}

func sameGlobs(a, b []rule.Glob) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].String() != b[i].String() {
			return false
		}
	}
	return true
}

// applyOverride translates the entry and preserves its location on domain errors.
func (e ruleEntry) applyOverride(id rule.ID, r rule.Rule) (rule.Rule, error) {
	override, err := e.buildOverride(id)
	if err != nil {
		return rule.Rule{}, err
	}
	overridden, err := override.Apply(r)
	if err != nil {
		return rule.Rule{}, fmt.Errorf("%s: %w", e.where, err)
	}
	return overridden, nil
}

// buildOverride decodes adoption decisions without giving an Override a
// constraint, rationale, parameters, or scope of its own.
func (e ruleEntry) buildOverride(id rule.ID) (adoption.Override, error) {
	for _, bad := range []struct {
		set  bool
		key  string
		hint string
	}{
		{e.rationale != "", keyRationale, "a rule keeps its own rationale"},
		{e.onPresent, keyOn, "a pattern rule keeps its own zones; use exclude to narrow it"},
		{len(e.files) > 0, keyFiles, "a pattern rule keeps its own files; use exclude to narrow it"},
		{e.withPresent, keyWith, "a pattern rule keeps its own parameters"},
	} {
		if bad.set {
			return adoption.Override{}, fmt.Errorf("%s: an override does not accept %s (%s); to change what the rule asserts, disable it with a reason and add a local Rule under a new ID",
				e.where, bad.key, bad.hint)
		}
	}
	values, err := e.decodeAdoption()
	if err != nil {
		return adoption.Override{}, err
	}
	override, err := adoption.NewOverride(id, values.severity, values.timeLimit, values.exclusion, values.suppression, values.disablement)
	if err != nil {
		return adoption.Override{}, fmt.Errorf("%s: %w", e.where, err)
	}
	return override, nil
}

// adoptionValues holds the decoded values shared by local Rule entries and
// Override entries; source locations belong to decoding, not domain decisions.
type adoptionValues struct {
	severity    rule.Severity
	timeLimit   rule.TimeLimit
	exclusion   *rule.Exclusion
	suppression *rule.Suppression
	disablement *rule.Disablement
}

func (e ruleEntry) decodeAdoption() (adoptionValues, error) {
	var values adoptionValues
	if e.severity != "" {
		s, err := rule.ParseSeverity(e.severity)
		if err != nil {
			return adoptionValues{}, fmt.Errorf("%s.severity: %v", e.where, err)
		}
		values.severity = s
	}
	if e.timeLimit != nil {
		t, err := rule.ParseTimeLimit(*e.timeLimit)
		if err != nil {
			return adoptionValues{}, fmt.Errorf("%s.time_limit: %v", e.where, err)
		}
		values.timeLimit = t
	}
	if e.exclude != nil {
		ex, err := rule.NewExclusion(e.exclude.paths, e.exclude.zones, e.exclude.reason)
		if err != nil {
			return adoptionValues{}, fmt.Errorf("%s.exclude: %v", e.where, err)
		}
		values.exclusion = &ex
	}
	if e.suppress != nil {
		su, err := rule.NewSuppression(e.suppress.paths, e.suppress.reason)
		if err != nil {
			return adoptionValues{}, fmt.Errorf("%s.suppress: %v", e.where, err)
		}
		values.suppression = &su
	}
	if e.disable != nil {
		dis, err := rule.NewDisablement(*e.disable)
		if err != nil {
			return adoptionValues{}, fmt.Errorf("%s.disable: %v", e.where, err)
		}
		values.disablement = &dis
	}
	return values, nil
}

// adopt applies the adoption decisions carried by a local Rule entry.
func (e ruleEntry) adopt(r rule.Rule) (rule.Rule, error) {
	values, err := e.decodeAdoption()
	if err != nil {
		return rule.Rule{}, err
	}
	if values.severity != "" {
		r, err = r.WithSeverity(values.severity)
		if err != nil {
			return rule.Rule{}, fmt.Errorf("%s: %v", e.where, err)
		}
	}
	if !values.timeLimit.IsZero() {
		r, err = r.WithTimeLimit(values.timeLimit)
		if err != nil {
			return rule.Rule{}, fmt.Errorf("%s: %v", e.where, err)
		}
	}
	if values.exclusion != nil {
		r, err = r.Exclude(*values.exclusion)
		if err != nil {
			return rule.Rule{}, fmt.Errorf("%s: %v", e.where, err)
		}
	}
	if values.suppression != nil {
		r = r.Suppress(*values.suppression)
	}
	if values.disablement != nil {
		r = r.Disable(*values.disablement)
	}
	return r, nil
}

// build constructs the Rule an entry with a constraint spells, then
// applies its own adoption decisions. declared is the set of Zones
// the entry may name; universe, non-nil only inside a Pattern, lists
// the Pattern's Zones in order, and it is what an empty acyclic
// scope resolves to: a Pattern's Rules speak about the Pattern's
// Zones, never about Zones the adopting repository or a sibling
// Pattern declares. In the repository ruleset the empty scope stays
// open and covers every declared Zone at evaluation.
func (e ruleEntry) build(lang vocab.UbiquitousLanguage, declared map[rule.ZoneName]bool, universe []rule.ZoneName) (rule.Rule, error) {
	t, ok := rule.KindOfConstraintKey(e.constraint)
	if !ok {
		return rule.Rule{}, fmt.Errorf("%s: unknown constraint %q", e.where, e.constraint)
	}
	if e.withPresent && t != rule.TypeExtension {
		return rule.Rule{}, fmt.Errorf("%s: with belongs to uses; %s carries its parameters under %s", e.where, e.constraint, e.constraint)
	}
	if len(e.files) > 0 && !t.AcceptsFiles() {
		return rule.Rule{}, fmt.Errorf("%s: %s does not accept files; it judges whole zones", e.where, e.constraint)
	}
	for _, m := range e.on {
		if !declared[m] {
			return rule.Rule{}, fmt.Errorf("%s.on: zone %q is not declared", e.where, m)
		}
	}
	spec := rule.Spec{ID: e.id, Rationale: e.rationale, Severity: e.severity}
	var err error
	// A protected Rule names its target in on, but evaluates importers across
	// the repository. Other Rules use on directly as their selected Zones.
	if t == rule.TypeProtected {
		if len(e.on) != 1 {
			return rule.Rule{}, fmt.Errorf("%s: %s requires on naming exactly one zone", e.where, e.constraint)
		}
		spec.Scope, err = rule.RepositoryScope()
	} else if e.onPresent {
		spec.Scope, err = rule.ZoneScope(e.on, e.files...)
	} else {
		spec.Scope, err = rule.RepositoryScope(e.files...)
	}
	if err != nil {
		return rule.Rule{}, fmt.Errorf("%s: %v", e.where, err)
	}
	where := e.where + "." + e.constraint
	switch t {
	case rule.TypeConsumes:
		spec.Constraint, err = parseImports(e.constraintNode, where)
	case rule.TypeStructure:
		spec.Constraint, spec.Expansion, err = parseStructure(e.constraintNode, where, lang)
	case rule.TypeNaming:
		spec.Constraint, err = parseNaming(e.constraintNode, where)
	case rule.TypeLayers:
		spec.Constraint, err = parseLayers(e.constraintNode, where)
	case rule.TypeProtected:
		spec.Constraint, err = parseImportedBy(e.constraintNode, where, e.on[0])
	case rule.TypeIndependence:
		spec.Constraint, err = parseIndependent(e.constraintNode, where)
	case rule.TypeAcyclic:
		spec.Constraint, err = parseAcyclic(e.constraintNode, where, universe)
	case rule.TypeContent:
		spec.Constraint, err = parseContent(e.constraintNode, where)
	case rule.TypeExtension:
		spec.Constraint, err = parseUses(e.constraintNode, where, e.with)
	case rule.TypeDomain, rule.ConstraintKindWordLimit:
		// Built in, never spelled: no constraint key resolves to either.
	}
	if err != nil {
		return rule.Rule{}, err
	}
	r, err := rule.New(spec)
	if err != nil {
		return rule.Rule{}, fmt.Errorf("%s: %v", e.where, err)
	}
	for _, m := range r.ReferencedZones() {
		if !declared[m] {
			return rule.Rule{}, fmt.Errorf("%s: names zone %q, which is not declared", e.where, m)
		}
	}
	return e.adopt(r)
}

func parseImports(n *yaml.Node, where string) (rule.Constraint, error) {
	m, err := asMapping(n, where)
	if err != nil {
		return nil, err
	}
	if err := m.allow(keyInternal, keyExternal, keyStdlib); err != nil {
		return nil, fmt.Errorf("%s: %v", where, err)
	}
	params := rule.ConsumesConstraint{}
	if v := m.get(keyInternal); v != nil {
		names, err := stringList(v, where+".internal")
		if err != nil {
			return nil, err
		}
		zoneNames := make([]rule.ZoneName, 0, len(names))
		for _, name := range names {
			mn, err := rule.NewZoneName(name)
			if err != nil {
				return nil, fmt.Errorf("%s.internal: %v", where, err)
			}
			zoneNames = append(zoneNames, mn)
		}
		allow, err := rule.NewAllowList(zoneNames...)
		if err != nil {
			return nil, fmt.Errorf("%s.internal: %v", where, err)
		}
		params.Internal = &allow
	}
	policy := func(key string) (rule.ImportPolicy, error) {
		s := ""
		if v := m.get(key); v != nil {
			var err error
			if s, err = scalarString(v, where+"."+key); err != nil {
				return "", err
			}
		}
		p, err := rule.ParseImportPolicy(s)
		if err != nil {
			return "", fmt.Errorf("%s.%s: %v", where, key, err)
		}
		return p, nil
	}
	if params.External, err = policy(keyExternal); err != nil {
		return nil, err
	}
	if params.Stdlib, err = policy(keyStdlib); err != nil {
		return nil, err
	}
	return params, nil
}

func parseStructure(n *yaml.Node, where string, lang vocab.UbiquitousLanguage) (rule.Constraint, *rule.Expansion, error) {
	m, err := asMapping(n, where)
	if err != nil {
		return nil, nil, err
	}
	if err := m.allow(keyRequire, keyForbid, keyEach); err != nil {
		return nil, nil, fmt.Errorf("%s: %v", where, err)
	}
	lists := map[string][]string{}
	for _, key := range []string{keyRequire, keyForbid} {
		if v := m.get(key); v != nil {
			if lists[key], err = stringList(v, where+"."+key); err != nil {
				return nil, nil, err
			}
		}
	}
	if v := m.get(keyEach); v != nil {
		source, err := scalarString(v, where+".each")
		if err != nil {
			return nil, nil, err
		}
		expansion, err := rule.NewExpansion(source, lists[keyRequire], lists[keyForbid])
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %v", where, err)
		}
		params, err := expansion.Resolve(lang)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %v", where, err)
		}
		return params, &expansion, nil
	}
	require, err := rule.NewGlobs(lists[keyRequire])
	if err != nil {
		return nil, nil, fmt.Errorf("%s.require: %v", where, err)
	}
	forbid, err := rule.NewGlobs(lists[keyForbid])
	if err != nil {
		return nil, nil, fmt.Errorf("%s.forbid: %v", where, err)
	}
	return rule.StructureConstraint{Require: require, Forbid: forbid}, nil, nil
}

func parseNaming(n *yaml.Node, where string) (rule.Constraint, error) {
	var spelled string
	switch n.Kind {
	case yaml.ScalarNode:
		s, err := scalarString(n, where)
		if err != nil {
			return nil, err
		}
		spelled = s
	case yaml.MappingNode:
		m, err := asMapping(n, where)
		if err != nil {
			return nil, err
		}
		if err := m.allow(keyCase); err != nil {
			return nil, fmt.Errorf("%s: %v", where, err)
		}
		v := m.get(keyCase)
		if v == nil {
			return nil, fmt.Errorf("%s: case is required", where)
		}
		if spelled, err = scalarString(v, where+".case"); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("%s: expected a case spec such as snake_case, or an object with case", where)
	}
	caseSpec, err := rule.NewCaseSpec(spelled)
	if err != nil {
		return nil, fmt.Errorf("%s: %v", where, err)
	}
	return rule.NamingConstraint{Case: caseSpec}, nil
}

func parseLayers(n *yaml.Node, where string) (rule.Constraint, error) {
	layers, err := zoneNameList(n, where)
	if err != nil {
		return nil, err
	}
	return rule.LayersConstraint{Layers: layers}, nil
}

func parseImportedBy(n *yaml.Node, where string, protected rule.ZoneName) (rule.Constraint, error) {
	allow, err := zoneNameList(n, where)
	if err != nil {
		return nil, err
	}
	return rule.ProtectedConstraint{Zone: protected, Allow: allow}, nil
}

func parseIndependent(n *yaml.Node, where string) (rule.Constraint, error) {
	patterns, err := stringList(n, where)
	if err != nil {
		return nil, err
	}
	globs, err := rule.NewGlobs(patterns)
	if err != nil {
		return nil, fmt.Errorf("%s: %v", where, err)
	}
	return rule.IndependenceConstraint{Folders: globs}, nil
}

// parseAcyclic reads the cycle scope: a list of at least two Zones,
// or {} for every declared Zone. Inside a Pattern, {} is resolved
// now to the Pattern's own Zones (universe), so the Rule it
// distributes names exactly what the Pattern declared.
func parseAcyclic(n *yaml.Node, where string, universe []rule.ZoneName) (rule.Constraint, error) {
	switch n.Kind {
	case yaml.SequenceNode:
		zones, err := zoneNameList(n, where)
		if err != nil {
			return nil, err
		}
		if len(zones) < 2 {
			return nil, fmt.Errorf("%s: a cycle needs at least two zones; use {} for every declared zone", where)
		}
		return rule.AcyclicConstraint{Zones: zones}, nil
	case yaml.MappingNode:
		if len(n.Content) != 0 {
			return nil, fmt.Errorf("%s: expected a list of zones or {} for every declared zone", where)
		}
		return rule.AcyclicConstraint{Zones: append([]rule.ZoneName(nil), universe...)}, nil
	default:
		return nil, fmt.Errorf("%s: expected a list of zones or {} for every declared zone", where)
	}
}

func parseContent(n *yaml.Node, where string) (rule.Constraint, error) {
	m, err := asMapping(n, where)
	if err != nil {
		return nil, err
	}
	if err := m.allow(keyForbid); err != nil {
		return nil, fmt.Errorf("%s: %v", where, err)
	}
	v := m.get(keyForbid)
	if v == nil {
		return nil, fmt.Errorf("%s: forbid is required (a regular expression no line may match)", where)
	}
	pattern, err := scalarString(v, where+".forbid")
	if err != nil {
		return nil, err
	}
	return rule.ContentConstraint{Forbid: pattern}, nil
}

func parseUses(n *yaml.Node, where string, with map[string]any) (rule.Constraint, error) {
	name, err := scalarString(n, where)
	if err != nil {
		return nil, err
	}
	return rule.ExtensionConstraint{Uses: name, With: with}, nil
}

func zoneNameList(n *yaml.Node, where string) ([]rule.ZoneName, error) {
	names, err := stringList(n, where)
	if err != nil {
		return nil, err
	}
	out := make([]rule.ZoneName, 0, len(names))
	for _, name := range names {
		mn, err := rule.NewZoneName(name)
		if err != nil {
			return nil, fmt.Errorf("%s: %v", where, err)
		}
		out = append(out, mn)
	}
	return out, nil
}

// runtimeTargets are the one spelling of language targets the ruleset
// format accepts, under runtime in a repository ruleset and under
// pattern.coverage in a Pattern file alike; each resolves to a
// published Language.
var runtimeTargetLanguages = map[string]rule.Language{
	"go": rule.LanguageGo,
	"ts": rule.LanguageTypeScript,
	"py": rule.LanguagePython,
	"rs": rule.LanguageRust,
}

func runtimeTargets() []string { return []string{"go", "ts", "py", "rs"} }

// translateTargets resolves a list of runtime targets to Languages,
// rejecting unknown spellings and repeats; where names the key the
// error is about.
func translateTargets(where string, targets []string) ([]rule.Language, error) {
	out := make([]rule.Language, 0, len(targets))
	seen := map[string]bool{}
	for _, target := range targets {
		l, ok := runtimeTargetLanguages[target]
		if !ok {
			return nil, fmt.Errorf("%s target %q: not one of %s", where, target, strings.Join(runtimeTargets(), ", "))
		}
		if seen[target] {
			return nil, fmt.Errorf("%s target %q: listed twice", where, target)
		}
		seen[target] = true
		out = append(out, l)
	}
	return out, nil
}

// mapping is a strict view over a YAML mapping node: keys in document
// order, duplicate keys rejected, unknown keys reported by name.
type mapping struct {
	where string
	order []string
	nodes map[string]*yaml.Node
	// lines holds the line each key is written on.
	lines map[string]int
}

func asMapping(n *yaml.Node, where string) (mapping, error) {
	if n == nil || n.Kind != yaml.MappingNode {
		return mapping{}, fmt.Errorf("%s: expected an object", where)
	}
	m := mapping{where: where, nodes: map[string]*yaml.Node{}, lines: map[string]int{}}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k := n.Content[i]
		if k.Kind != yaml.ScalarNode {
			return mapping{}, fmt.Errorf("%s: keys must be plain strings", where)
		}
		if _, dup := m.nodes[k.Value]; dup {
			return mapping{}, fmt.Errorf("%s: key %q appears twice", where, k.Value)
		}
		m.order = append(m.order, k.Value)
		m.nodes[k.Value] = n.Content[i+1]
		m.lines[k.Value] = k.Line
	}
	return m, nil
}

func (m mapping) keys() []string { return m.order }

func (m mapping) get(key string) *yaml.Node { return m.nodes[key] }

// allow rejects the first key, in document order, outside the accepted
// set.
func (m mapping) allow(accepted ...string) error {
	ok := map[string]bool{}
	for _, k := range accepted {
		ok[k] = true
	}
	for _, k := range m.order {
		if !ok[k] {
			sorted := append([]string(nil), accepted...)
			sort.Strings(sorted)
			return fmt.Errorf("unknown key %q (accepted: %s)", k, strings.Join(sorted, ", "))
		}
	}
	return nil
}

func scalarString(n *yaml.Node, where string) (string, error) {
	if n.Kind != yaml.ScalarNode || n.Tag == "!!null" {
		return "", fmt.Errorf("%s: expected a string", where)
	}
	if n.Tag != "!!str" {
		return "", fmt.Errorf("%s: expected a string, got %s", where, strings.TrimPrefix(n.Tag, "!!"))
	}
	return n.Value, nil
}

func boolValue(n *yaml.Node, where string) (bool, error) {
	if n.Kind != yaml.ScalarNode || n.Tag != "!!bool" {
		return false, fmt.Errorf("%s: expected true or false", where)
	}
	var b bool
	if err := n.Decode(&b); err != nil {
		return false, fmt.Errorf("%s: %v", where, err)
	}
	return b, nil
}

func stringList(n *yaml.Node, where string) ([]string, error) {
	if n.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("%s: expected a list of strings", where)
	}
	out := make([]string, 0, len(n.Content))
	for i, item := range n.Content {
		s, err := scalarString(item, fmt.Sprintf("%s[%d]", where, i))
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

// stringOrList expands the one-or-many sugar: a scalar is a one-item
// list.
func stringOrList(n *yaml.Node, where string) ([]string, error) {
	if n.Kind == yaml.ScalarNode {
		s, err := scalarString(n, where)
		if err != nil {
			return nil, err
		}
		return []string{s}, nil
	}
	list, err := stringList(n, where)
	if err != nil {
		return nil, fmt.Errorf("%s: expected a string or a list of strings", where)
	}
	if len(list) == 0 {
		return nil, fmt.Errorf("%s: list is empty", where)
	}
	return list, nil
}

// DiscoverPath locates the ruleset file: from a starting directory
// upward to the filesystem root.
func DiscoverPath(start, filename string) (string, error) {
	abs, err := filepath.Abs(start)
	if err != nil {
		return "", fmt.Errorf("ruleset discovery: %w", err)
	}
	if info, err := os.Stat(abs); err == nil && !info.IsDir() {
		abs = filepath.Dir(abs)
	}
	dir := abs
	for {
		candidate := filepath.Join(dir, filename)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("no %s found in %s or any parent directory", filename, abs)
		}
		dir = parent
	}
}
