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
	metaFmtMD, metaFmtJSON, metaFmtFlag = "md", "json", "format"
	metaDefCmd                          = "define"
	metaFlagAll                         = "all"
	metaFlagCompact                     = "compact"
	metaFlagAudience                    = "audience"
	metaAudienceOwner                   = "owner"
	metaFlagExpectedRev                 = "expected-revision"
)

// MetaCodec decodes strict JSON/YAML meta inputs and renders compact outputs.
type MetaCodec interface {
	ValidateFormat(subcmd, format string) error
	DecodeBatch(raw []byte) (application.ClassificationBatch, error)
	DecodeEvaluate(raw []byte) (application.EvaluateRequest, error)
	DecodeDefine(raw []byte) (application.DefineBatch, error)
	WriteSchema(w io.Writer, doc application.SchemaDocument, format string) error
	WriteDiscover(w io.Writer, res application.DiscoverResult, format string) error
	WriteEvaluate(w io.Writer, res application.EvaluateResult, format string) error
	WriteReport(w io.Writer, rep application.ClassificationReport, format string, compactJSON bool) error
	WriteIntake(w io.Writer, res application.IntakeResult, format string) error
	WriteDefine(w io.Writer, res application.DefineResult, format string) error
}

// NewMetaCommand builds `arclint meta` with schema, discover, evaluate, classify, intake, and define.
func NewMetaCommand(classify application.ClassifyDomain, discover application.DiscoverDomain, evaluate application.EvaluateDomain, intake application.IntakeDomain, define application.DefineClassifiedDomain, codec MetaCodec) Command {
	sub := func(name, short string, maxArgs int, fmts []string, extra []Flag, fn func(Context, string) error) Command {
		flags := append([]Flag{{Name: metaFmtFlag, Default: metaFmtMD, Doc: "output format: " + strings.Join(fmts, ", "), Options: fmts}}, extra...)
		return Command{
			Name: name, Short: short, MaxArgs: maxArgs, Flags: flags,
			Run: func(ctx Context) error {
				format := ctx.String(metaFmtFlag)
				if name == "classify" && ctx.Bool("stream") && !ctx.Changed(metaFmtFlag) {
					format = metaFmtJSON
				}
				if err := codec.ValidateFormat(name, format); err != nil {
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
	return Command{
		Name: "meta", Short: "classify domain candidates against the canonical DDD meta-model",
		Subcommands: []Command{
			sub("schema", "print the executable black-box classification schema", 0, []string{metaFmtMD, metaFmtJSON}, []Flag{
				{Name: "concepts", Doc: "comma-separated canonical concepts to inspect"},
			}, func(ctx Context, format string) error {
				var doc application.SchemaDocument
				var err error
				if raw := strings.TrimSpace(ctx.String("concepts")); raw != "" {
					doc, err = classify.ConceptSchema(strings.Split(raw, ","))
				} else {
					doc, err = classify.Schema()
				}
				if err != nil {
					return fmt.Errorf("meta schema: %w", err)
				}
				if err := codec.WriteSchema(ctx.Stdout, doc, format); err != nil {
					return fmt.Errorf("write schema: %w", err)
				}
				return nil
			}),
			sub("discover", "search existing domain terms, homonyms, and scoped canonical criteria", 1, []string{metaFmtMD, metaFmtJSON}, []Flag{
				{Name: "terms", Doc: "comma-separated candidate terms or names to look up"},
				{Name: "claims", Doc: "comma-separated canonical DDD claims to inspect"},
				{Name: contextCommand, Doc: "filter lookup to one bounded context"},
				{Name: "level", Default: "2", Doc: "detail level 1..4"},
			}, func(ctx Context, format string) error {
				level := 2
				if rawLvl := strings.TrimSpace(ctx.String("level")); rawLvl != "" {
					parsed, err := strconv.Atoi(rawLvl)
					if err != nil || parsed < 1 || parsed > 4 {
						return fmt.Errorf("meta discover: level must be 1..4, got %q", rawLvl)
					}
					level = parsed
				}
				res, err := discover.Execute(application.DiscoverRequest{
					Terms:   splitCSV(ctx.String("terms")),
					Claims:  splitCSV(ctx.String("claims")),
					Context: strings.TrimSpace(ctx.String(contextCommand)),
					Level:   level,
				})
				if err != nil {
					return fmt.Errorf("meta discover: %w", err)
				}
				if err := codec.WriteDiscover(ctx.Stdout, res, format); err != nil {
					return fmt.Errorf("write discover: %w", err)
				}
				return nil
			}),
			sub("evaluate", "evaluate sourced claims against the live domain model and preview impact", 1, []string{metaFmtMD, metaFmtJSON}, []Flag{
				{Name: metaFlagAudience, Default: metaFlagAll, Doc: "filter next questions by audience: all, owner, team, developer", Options: []string{metaFlagAll, metaAudienceOwner, "team", "developer"}},
				{Name: metaFlagExpectedRev, Doc: "require live recording revision to match before evaluating"},
			}, func(ctx Context, format string) error {
				raw, err := readMetaInput(ctx)
				if err != nil {
					return err
				}
				req, err := codec.DecodeEvaluate(raw)
				if err != nil {
					return fmt.Errorf("meta evaluate: %w", err)
				}
				if ctx.Changed(metaFlagAudience) || strings.TrimSpace(req.Audience) == "" {
					req.Audience = ctx.String(metaFlagAudience)
				}
				if rev := strings.TrimSpace(ctx.String(metaFlagExpectedRev)); rev != "" {
					req.ExpectedRevision = rev
				}
				res, err := evaluate.Execute(req)
				if err != nil {
					return fmt.Errorf("meta evaluate: %w", err)
				}
				if err := codec.WriteEvaluate(ctx.Stdout, res, format); err != nil {
					return fmt.Errorf("write evaluate: %w", err)
				}
				if res.Status == "stale_revision" {
					return ViolationsExit()
				}
				return nil
			}),
			sub("classify", "classify candidate evidence from a file or stdin", 1, []string{metaFmtMD, metaFmtJSON, "yaml"}, []Flag{
				{Name: metaFlagAll, Bool: true, Doc: "include Open concepts in output"},
				{Name: metaFlagCompact, Bool: true, Doc: "omit alternatives and limit next questions to the top item"},
				{Name: metaFlagAudience, Default: metaFlagAll, Doc: "filter next questions by audience: all, owner, team, developer", Options: []string{metaFlagAll, metaAudienceOwner, "team", "developer"}},
				{Name: "no-rank", Bool: true, Doc: "skip next-question ranking"},
				{Name: "stream", Bool: true, Doc: "read NDJSON batches from file or stdin over one warm session"},
			}, func(ctx Context, format string) error {
				if ctx.Bool("stream") {
					return runMetaStream(ctx, classify, codec, format)
				}
				raw, err := readMetaInput(ctx)
				if err != nil {
					return err
				}
				batch, err := codec.DecodeBatch(raw)
				if err != nil {
					return fmt.Errorf("meta classify: %w", err)
				}
				batch.Rank, batch.ShowAll, batch.Compact, batch.Audience = !ctx.Bool("no-rank"), ctx.Bool(metaFlagAll), ctx.Bool(metaFlagCompact), ctx.String(metaFlagAudience)
				rep, err := classify.Execute(batch)
				if err != nil {
					return fmt.Errorf("meta classify: %w", err)
				}
				if err := codec.WriteReport(ctx.Stdout, rep, format, batch.Compact && format == metaFmtJSON); err != nil {
					return fmt.Errorf("write report: %w", err)
				}
				return nil
			}),
			sub("intake", "extract candidate skeletons from the repository's domain file", 1, []string{metaFmtMD, metaFmtJSON}, []Flag{
				{Name: "classify", Bool: true, Doc: "classify extracted candidates"},
				{Name: metaFlagAll, Bool: true, Doc: "include full traces and alternatives in classified intake"},
			}, func(ctx Context, format string) error {
				res, err := intake.Execute(ctx.Bool("classify"), ctx.Bool(metaFlagAll))
				if err != nil {
					return fmt.Errorf("meta intake: %w", err)
				}
				if err := codec.WriteIntake(ctx.Stdout, res, format); err != nil {
					return fmt.Errorf("write intake: %w", err)
				}
				return nil
			}),
			sub(metaDefCmd, "classify evidence and record only Supported domain entries", 1, []string{metaFmtMD, metaFmtJSON}, []Flag{
				{Name: "apply", Bool: true, Doc: "write validated changes atomically"},
				{Name: "dry-run", Bool: true, Doc: "validate and preview without writing (default)"},
				{Name: metaFlagExpectedRev, Doc: "require live recording revision to match before applying"},
				{Name: "digest", Doc: "require computed dry-run digest to match before applying"},
			}, func(ctx Context, format string) error {
				raw, err := readMetaInput(ctx)
				if err != nil {
					return err
				}
				batch, err := codec.DecodeDefine(raw)
				if err != nil {
					return fmt.Errorf("meta define: %w", err)
				}
				if rev := strings.TrimSpace(ctx.String(metaFlagExpectedRev)); rev != "" {
					batch.ExpectedRevision = rev
				}
				if dig := strings.TrimSpace(ctx.String("digest")); dig != "" {
					batch.Digest = dig
				}
				res, err := define.Execute(batch, ctx.Bool("apply") && !ctx.Bool("dry-run"))
				if err != nil {
					return fmt.Errorf("meta define: %w", err)
				}
				if err := codec.WriteDefine(ctx.Stdout, res, format); err != nil {
					return fmt.Errorf("write define: %w", err)
				}
				if len(res.Refusals) > 0 || len(res.Errors) > 0 {
					return ViolationsExit()
				}
				return nil
			}),
		},
	}
}

func runMetaStream(ctx Context, classify application.ClassifyDomain, codec MetaCodec, format string) error {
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
	if err := classify.ExecuteStream(func() (application.ClassificationBatch, bool, error) {
		for sc.Scan() {
			if line := bytes.TrimSpace(sc.Bytes()); len(line) > 0 {
				batch, err := codec.DecodeBatch(line)
				if err != nil {
					return application.ClassificationBatch{}, false, fmt.Errorf("decode stream batch: %w", err)
				}
				batch.Rank, batch.ShowAll, batch.Compact, batch.Audience = !ctx.Bool("no-rank"), ctx.Bool(metaFlagAll), ctx.Bool(metaFlagCompact), ctx.String(metaFlagAudience)
				return batch, true, nil
			}
		}
		return application.ClassificationBatch{}, false, sc.Err()
	}, func(rep application.ClassificationReport) error {
		return codec.WriteReport(ctx.Stdout, rep, format, format == metaFmtJSON)
	}); err != nil {
		return fmt.Errorf("meta stream: %w", err)
	}
	return nil
}

func readMetaInput(ctx Context) ([]byte, error) {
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
