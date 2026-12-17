package cli

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/wixregiga/arclint/internal/application"
)

const (
	workbenchFmtMD, workbenchFmtJSON, workbenchFmtFlag = "md", "json", "format"
	flagAll                                            = "all"
	flagCompact                                        = "compact"
	flagAudience                                       = "audience"
	audienceOwner                                      = "owner"
	flagExpectedRev                                    = "expected-revision"
	flagDigest                                         = "digest"
	flagApply                                          = "apply"
	flagDryRun                                         = "dry-run"
	flagClassifier                                     = "classifier"
	flagConcepts                                       = "concepts"
)

// VocabCodec decodes strict JSON/YAML domain workbench inputs and renders compact outputs.
type VocabCodec interface {
	ValidateFormat(subcmd, format string) error
	DecodeBatch(raw []byte) (application.ClassificationBatch, error)
	DecodeEvaluate(raw []byte) (application.EvaluateRequest, error)
	DecodeDefine(raw []byte) (application.DefineBatch, error)
	WriteSchema(w io.Writer, doc application.SchemaDocument, format string) error
	WriteDiscover(w io.Writer, res application.DiscoverResult, format string) error
	WriteEvaluate(w io.Writer, res application.EvaluateResult, format string) error
	WriteReport(w io.Writer, rep application.ClassificationReport, format string, compactJSON bool) error
	WriteDefine(w io.Writer, res application.DefineResult, format string) error
}

// DomainWorkbench groups the canonical DDD discovery, evaluation, classification,
// and evidence-gated recording dependencies wired under `arclint domain`.
type DomainWorkbench struct {
	Classify application.ClassifyDomain
	Discover application.DiscoverDomain
	Evaluate application.EvaluateDomain
	Define   application.DefineClassifiedDomain
	Codec    VocabCodec
}

func workbenchSubcommand(wb DomainWorkbench, name, short string, maxArgs int, fmts []string, extra []Flag, fn func(Context, string) error) Command {
	flags := append([]Flag{{Name: workbenchFmtFlag, Default: workbenchFmtMD, Doc: "output format: " + strings.Join(fmts, ", "), Options: fmts}}, extra...)
	return Command{
		Name: name, Short: short, MaxArgs: maxArgs, Flags: flags,
		Run: func(ctx Context) error {
			format := ctx.String(workbenchFmtFlag)
			if name == "classify" && ctx.Bool("stream") && !ctx.Changed(workbenchFmtFlag) {
				format = workbenchFmtJSON
			}
			if err := wb.Codec.ValidateFormat(name, format); err != nil {
				return ConfigError(err)
			}
			if err := fn(ctx, format); err != nil {
				var exitErr *ExitError
				if errors.As(err, &exitErr) {
					return err
				}
				return ConfigError(err)
			}
			return nil
		},
	}
}

func domainWorkbenchSubcommands(wb DomainWorkbench) []Command {
	return []Command{
		workbenchSubcommand(wb, "discover", "search existing domain terms, homonyms, and scoped canonical criteria", 1, []string{workbenchFmtMD, workbenchFmtJSON}, []Flag{
			{Name: "terms", Doc: "comma-separated candidate terms or names to look up"},
			{Name: "claims", Doc: "comma-separated canonical DDD claims to inspect"},
			{Name: contextCommand, Doc: "filter lookup to one bounded context"},
			{Name: "level", Default: "2", Doc: "detail level 1..4"},
		}, func(ctx Context, format string) error {
			level := 2
			if rawLvl := strings.TrimSpace(ctx.String("level")); rawLvl != "" {
				parsed, err := strconv.Atoi(rawLvl)
				if err != nil || parsed < 1 || parsed > 4 {
					return fmt.Errorf("domain discover: level must be 1..4, got %q", rawLvl)
				}
				level = parsed
			}
			res, err := wb.Discover.Execute(application.DiscoverRequest{
				Terms:   splitCSV(ctx.String("terms")),
				Claims:  splitCSV(ctx.String("claims")),
				Context: strings.TrimSpace(ctx.String(contextCommand)),
				Level:   level,
			})
			if err != nil {
				return fmt.Errorf("domain discover: %w", err)
			}
			if err := wb.Codec.WriteDiscover(ctx.Stdout, res, format); err != nil {
				return fmt.Errorf("write discover: %w", err)
			}
			return nil
		}),
		workbenchSubcommand(wb, "evaluate", "evaluate sourced claims against the live domain model and preview impact", 1, []string{workbenchFmtMD, workbenchFmtJSON}, []Flag{
			{Name: flagAudience, Default: flagAll, Doc: "filter next questions by audience: all, owner, team, developer", Options: []string{flagAll, audienceOwner, "team", "developer"}},
			{Name: flagExpectedRev, Doc: "require live recording revision to match before evaluating"},
		}, func(ctx Context, format string) error {
			raw, err := readWorkbenchInput(ctx)
			if err != nil {
				return err
			}
			req, err := wb.Codec.DecodeEvaluate(raw)
			if err != nil {
				return fmt.Errorf("domain evaluate: %w", err)
			}
			if ctx.Changed(flagAudience) || strings.TrimSpace(req.Audience) == "" {
				req.Audience = ctx.String(flagAudience)
			}
			if rev := strings.TrimSpace(ctx.String(flagExpectedRev)); rev != "" {
				req.ExpectedRevision = rev
			}
			res, err := wb.Evaluate.Execute(req)
			if err != nil {
				return fmt.Errorf("domain evaluate: %w", err)
			}
			if err := wb.Codec.WriteEvaluate(ctx.Stdout, res, format); err != nil {
				return fmt.Errorf("write evaluate: %w", err)
			}
			if res.Status == "stale_revision" {
				return ViolationsExit()
			}
			return nil
		}),
		workbenchSubcommand(wb, "classify", "classify candidate evidence from a file or stdin", 1, []string{workbenchFmtMD, workbenchFmtJSON, "yaml"}, []Flag{
			{Name: flagAll, Bool: true, Doc: "include Open concepts in output"},
			{Name: flagCompact, Bool: true, Doc: "omit alternatives and limit next questions to the top item"},
			{Name: flagAudience, Default: flagAll, Doc: "filter next questions by audience: all, owner, team, developer", Options: []string{flagAll, audienceOwner, "team", "developer"}},
			{Name: "no-rank", Bool: true, Doc: "skip next-question ranking"},
			{Name: "stream", Bool: true, Doc: "read NDJSON batches from file or stdin over one warm session"},
		}, func(ctx Context, format string) error {
			if ctx.Bool("stream") {
				return runWorkbenchStream(ctx, wb, format)
			}
			raw, err := readWorkbenchInput(ctx)
			if err != nil {
				return err
			}
			batch, err := wb.Codec.DecodeBatch(raw)
			if err != nil {
				return fmt.Errorf("domain classify: %w", err)
			}
			batch.Rank, batch.ShowAll, batch.Compact, batch.Audience = !ctx.Bool("no-rank"), ctx.Bool(flagAll), ctx.Bool(flagCompact), ctx.String(flagAudience)
			rep, err := wb.Classify.Execute(batch)
			if err != nil {
				return fmt.Errorf("domain classify: %w", err)
			}
			if err := wb.Codec.WriteReport(ctx.Stdout, rep, format, batch.Compact && format == workbenchFmtJSON); err != nil {
				return fmt.Errorf("write report: %w", err)
			}
			return nil
		}),
	}
}

func domainSchemaCommand(publish schemaPublisher, wb DomainWorkbench, render Renderer) Command {
	cmd := newSchemaCommand(
		"print or write the domain file JSON Schema, or inspect the canonical classification schema",
		schemaLong,
		schemaExample,
		publish,
		render,
	)
	baseRun := cmd.Run
	cmd.Flags = append(cmd.Flags,
		Flag{Name: flagClassifier, Bool: true, Doc: "print the canonical DDD classification schema"},
		Flag{Name: flagConcepts, Doc: "comma-separated canonical concepts to inspect in the classification schema"},
		Flag{Name: workbenchFmtFlag, Default: workbenchFmtMD, Doc: "output format for --classifier/--concepts: md, json", Options: []string{workbenchFmtMD, workbenchFmtJSON}},
	)
	cmd.Run = func(ctx Context) error {
		conceptsRaw := strings.TrimSpace(ctx.String(flagConcepts))
		if !ctx.Bool(flagClassifier) && conceptsRaw == "" {
			return baseRun(ctx)
		}
		if ctx.Bool("write") || ctx.Changed("dir") {
			return ConfigError(fmt.Errorf("--write and --dir apply only to the domain file JSON Schema, not --%s or --%s", flagClassifier, flagConcepts))
		}
		format := ctx.String(workbenchFmtFlag)
		if err := wb.Codec.ValidateFormat("schema", format); err != nil {
			return ConfigError(err)
		}
		var doc application.SchemaDocument
		var err error
		if conceptsRaw != "" {
			doc, err = wb.Classify.ConceptSchema(strings.Split(conceptsRaw, ","))
		} else {
			doc, err = wb.Classify.Schema()
		}
		if err != nil {
			return ConfigError(fmt.Errorf("domain schema: %w", err))
		}
		if err := wb.Codec.WriteSchema(ctx.Stdout, doc, format); err != nil {
			return fmt.Errorf("write schema: %w", err)
		}
		return nil
	}
	return cmd
}

func isBatchDefineInvocation(ctx Context) bool {
	if ctx.Bool(flagApply) || ctx.Bool(flagDryRun) || ctx.Changed(flagExpectedRev) || ctx.Changed(flagDigest) {
		return true
	}
	return len(ctx.Args) == 1 && ctx.Args[0] == "-"
}

func runBatchDefine(ctx Context, wb DomainWorkbench) error {
	if ctx.Bool("guided") || ctx.Changed("context") || ctx.Changed("owner") {
		return ConfigError(fmt.Errorf("evidence-gated batch define cannot be combined with --guided, --context, or --owner"))
	}
	if err := rejectFlags(ctx, propertyFlags...); err != nil {
		return err
	}
	if len(ctx.Args) > 1 {
		return ConfigError(fmt.Errorf("domain define batch accepts at most one input file or -"))
	}
	format := ctx.String(workbenchFmtFlag)
	if err := wb.Codec.ValidateFormat("define", format); err != nil {
		return ConfigError(err)
	}
	raw, err := readWorkbenchInput(ctx)
	if err != nil {
		return ConfigError(err)
	}
	batch, err := wb.Codec.DecodeDefine(raw)
	if err != nil {
		return ConfigError(fmt.Errorf("domain define: %w", err))
	}
	if rev := strings.TrimSpace(ctx.String(flagExpectedRev)); rev != "" {
		batch.ExpectedRevision = rev
	}
	if dig := strings.TrimSpace(ctx.String(flagDigest)); dig != "" {
		batch.Digest = dig
	}
	res, err := wb.Define.Execute(batch, ctx.Bool(flagApply) && !ctx.Bool(flagDryRun))
	if err != nil {
		return ConfigError(fmt.Errorf("domain define: %w", err))
	}
	if err := wb.Codec.WriteDefine(ctx.Stdout, res, format); err != nil {
		return fmt.Errorf("write define: %w", err)
	}
	if len(res.Refusals) > 0 || len(res.Errors) > 0 {
		return ViolationsExit()
	}
	return nil
}

func runWorkbenchStream(ctx Context, wb DomainWorkbench, format string) error {
	r := ctx.Stdin
	if len(ctx.Args) > 0 && strings.TrimSpace(ctx.Args[0]) != "" && strings.TrimSpace(ctx.Args[0]) != "-" {
		f, err := os.Open(ctx.Args[0])
		if err != nil {
			return fmt.Errorf("open %s: %w", ctx.Args[0], err)
		}
		defer func() { _ = f.Close() }()
		r = f
	}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	if err := wb.Classify.ExecuteStream(func() (application.ClassificationBatch, bool, error) {
		for sc.Scan() {
			if line := bytes.TrimSpace(sc.Bytes()); len(line) > 0 {
				batch, err := wb.Codec.DecodeBatch(line)
				if err != nil {
					return application.ClassificationBatch{}, false, fmt.Errorf("decode stream batch: %w", err)
				}
				batch.Rank, batch.ShowAll, batch.Compact, batch.Audience = !ctx.Bool("no-rank"), ctx.Bool(flagAll), ctx.Bool(flagCompact), ctx.String(flagAudience)
				return batch, true, nil
			}
		}
		return application.ClassificationBatch{}, false, sc.Err()
	}, func(rep application.ClassificationReport) error {
		return wb.Codec.WriteReport(ctx.Stdout, rep, format, format == workbenchFmtJSON)
	}); err != nil {
		return fmt.Errorf("domain classify stream: %w", err)
	}
	return nil
}

func readWorkbenchInput(ctx Context) ([]byte, error) {
	if len(ctx.Args) == 0 || strings.TrimSpace(ctx.Args[0]) == "-" {
		data, err := io.ReadAll(ctx.Stdin)
		if err != nil {
			return nil, fmt.Errorf("read stdin: %w", err)
		}
		return data, nil
	}
	data, err := os.ReadFile(ctx.Args[0])
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", ctx.Args[0], err)
	}
	return data, nil
}

func splitCSV(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}
