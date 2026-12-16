package cli

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/wixregiga/arclint/internal/application"
)

const (
	metaFmtMD   = "md"
	metaFmtJSON = "json"
	metaFmtFlag = "format"
	metaDefCmd  = "define"
)

// MetaCodec decodes LLM-friendly JSON/YAML inputs and writes compact outputs.
type MetaCodec interface {
	DecodeBatch(raw []byte) (application.ClassificationBatch, error)
	DecodeDefine(raw []byte) (application.DefineBatch, error)
	WriteSchema(w io.Writer, doc application.SchemaDocument, format string) error
	WriteReport(w io.Writer, rep application.ClassificationReport, format string, compactJSON bool) error
	WriteIntake(w io.Writer, res application.IntakeResult, format string) error
	WriteDefine(w io.Writer, res application.DefineResult, format string) error
}

// NewMetaCommand builds `arclint meta` with schema, classify, intake, and define.
func NewMetaCommand(classify application.ClassifyDomain, intake application.IntakeDomain, define application.DefineClassifiedDomain, codec MetaCodec) Command {
	fmtFlag := func(opts ...string) Flag {
		return Flag{Name: metaFmtFlag, Default: metaFmtMD, Doc: "output format: " + strings.Join(opts, ", "), Options: opts}
	}
	return Command{
		Name: "meta", Short: "classify domain candidates against the canonical DDD meta-model",
		Subcommands: []Command{
			{
				Name: "schema", Short: "print the compact black-box classification schema", Flags: []Flag{fmtFlag(metaFmtMD, metaFmtJSON)},
				Run: func(ctx Context) error {
					doc, err := classify.Schema()
					if err == nil {
						err = codec.WriteSchema(ctx.Stdout, doc, ctx.String(metaFmtFlag))
					}
					return wrapMetaErr(err)
				},
			},
			{
				Name: "classify", Short: "classify candidate evidence from a file or stdin", MaxArgs: 1,
				Flags: []Flag{
					fmtFlag(metaFmtMD, metaFmtJSON, "yaml"),
					{Name: "all", Bool: true, Doc: "include Open concepts in output"},
					{Name: "no-rank", Bool: true, Doc: "skip next-question ranking"},
					{Name: "stream", Bool: true, Doc: "read NDJSON batches on stdin over one warm session"},
				},
				Run: func(ctx Context) error {
					if ctx.Bool("stream") {
						return runMetaStream(ctx, classify, codec)
					}
					raw, err := readMetaInput(ctx)
					if err != nil {
						return ConfigError(err)
					}
					batch, err := codec.DecodeBatch(raw)
					if err != nil {
						return ConfigError(err)
					}
					batch.Rank, batch.ShowAll = !ctx.Bool("no-rank"), ctx.Bool("all")
					rep, err := classify.Execute(batch)
					if err == nil {
						err = codec.WriteReport(ctx.Stdout, rep, ctx.String(metaFmtFlag), false)
					}
					return wrapMetaErr(err)
				},
			},
			{
				Name: "intake", Short: "extract candidate skeletons from the repository's domain file", MaxArgs: 1,
				Flags: []Flag{{Name: "classify", Bool: true, Doc: "classify extracted candidates"}, fmtFlag(metaFmtMD, metaFmtJSON)},
				Run: func(ctx Context) error {
					res, err := intake.Execute(ctx.Bool("classify"))
					if err == nil {
						err = codec.WriteIntake(ctx.Stdout, res, ctx.String(metaFmtFlag))
					}
					return wrapMetaErr(err)
				},
			},
			{
				Name: metaDefCmd, Short: "classify evidence and record only Supported domain entries", MaxArgs: 1,
				Flags: []Flag{
					{Name: "apply", Bool: true, Doc: "write validated changes atomically"},
					{Name: "dry-run", Bool: true, Doc: "validate and preview without writing (default)"},
					fmtFlag(metaFmtMD, metaFmtJSON),
				},
				Run: func(ctx Context) error {
					raw, err := readMetaInput(ctx)
					if err != nil {
						return ConfigError(err)
					}
					batch, err := codec.DecodeDefine(raw)
					if err != nil {
						return ConfigError(err)
					}
					res, err := define.Execute(batch, ctx.Bool("apply") && !ctx.Bool("dry-run"))
					if err == nil {
						err = codec.WriteDefine(ctx.Stdout, res, ctx.String(metaFmtFlag))
					}
					if err != nil {
						return ConfigError(err)
					}
					if len(res.Refusals) > 0 || len(res.Errors) > 0 {
						return ViolationsExit()
					}
					return nil
				},
			},
		},
	}
}

func runMetaStream(ctx Context, classify application.ClassifyDomain, codec MetaCodec) error {
	format := ctx.String(metaFmtFlag)
	if !ctx.Changed(metaFmtFlag) {
		format = metaFmtJSON
	}
	sc := bufio.NewScanner(ctx.Stdin)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	err := classify.ExecuteStream(func() (application.ClassificationBatch, bool, error) {
		for sc.Scan() {
			line := bytes.TrimSpace(sc.Bytes())
			if len(line) == 0 {
				continue
			}
			batch, err := codec.DecodeBatch(line)
			if err != nil {
				return application.ClassificationBatch{}, false, fmt.Errorf("decode stream batch: %w", err)
			}
			batch.Rank, batch.ShowAll = !ctx.Bool("no-rank"), ctx.Bool("all")
			return batch, true, nil
		}
		return application.ClassificationBatch{}, false, sc.Err()
	}, func(rep application.ClassificationReport) error {
		return codec.WriteReport(ctx.Stdout, rep, format, format == metaFmtJSON)
	})
	return wrapMetaErr(err)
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

func wrapMetaErr(err error) error {
	if err != nil {
		return ConfigError(err)
	}
	return nil
}
