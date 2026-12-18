package cli

import (
	"fmt"
	"strings"

	"github.com/wixregiga/arclint/internal/application"
)

func NewAgentsCommand(
	publish application.PublishAgentsContext,
	publishProtocol application.PublishSkillProtocol,
	publishSchema application.PublishDomainSchema,
	render Renderer,
	extraCommands ...Command,
) Command {
	return Command{
		Name:  "agents",
		Short: "AGENTS.md architecture block and arclint-domain skill artifacts",
		Subcommands: append([]Command{
			newAgentsMDCommand(publish, render),
			newAgentsSkillCommand(publishProtocol, publishSchema, render),
		}, extraCommands...),
	}
}

func newAgentsMDCommand(publish application.PublishAgentsContext, render Renderer) Command {
	return Command{
		Name:    "md",
		Aliases: []string{"markdown", "agentsmd"},
		Short:   "print or install the generated AGENTS.md architecture block",
		Flags: []Flag{
			{Name: "write", Bool: true, Doc: "install or refresh the block in <repo-root>/AGENTS.md"},
		},
		Run: func(ctx Context) error {
			if !ctx.Bool("write") {
				block, err := publish.Render()
				if err != nil {
					return ConfigError(err)
				}
				if _, err := fmt.Fprint(ctx.Stdout, block); err != nil {
					return fmt.Errorf("write output: %w", err)
				}
				return nil
			}
			changed, path, err := publish.Execute()
			if err != nil {
				return ConfigError(err)
			}
			if err := render.Render(ctx.Stdout, ArtifactStatusReport{
				Writes: []ArtifactWrite{{Changed: changed, Path: path}},
			}); err != nil {
				return fmt.Errorf("write output: %w", err)
			}
			return nil
		},
	}
}

func newAgentsSkillCommand(
	protocol application.PublishSkillProtocol,
	schema application.PublishDomainSchema,
	render Renderer,
) Command {
	return Command{
		Name:  "skill",
		Short: "write arclint-domain skill artifacts (SKILL.md, agents/openai.yaml, references/*.md) and the domain schema for human YAML editors",
		Flags: []Flag{
			{
				Name:   "dir",
				Repeat: true,
				Doc:    "directory to write skill artifacts into; repeatable; default " + strings.Join(application.SkillDirectories(nil), " and ") + "; the schema always lands under " + application.SchemaDirectory,
			},
		},
		Run: func(ctx Context) error {
			dirs := application.SkillDirectories(ctx.Strings("dir"))
			writes := make([]ArtifactWrite, 0, len(protocol.Artifacts())*len(dirs)+1)

			for _, dir := range dirs {
				published, err := protocol.ExecuteAll(dir)
				if err != nil {
					return ConfigError(err)
				}
				for _, w := range published {
					writes = append(writes, ArtifactWrite{Changed: w.Changed, Path: w.Path})
				}
			}

			changed, path, err := schema.Execute(application.SchemaDirectory)
			if err != nil {
				return ConfigError(err)
			}
			writes = append(writes, ArtifactWrite{Changed: changed, Path: path})

			if err := render.Render(ctx.Stdout, ArtifactStatusReport{Writes: writes}); err != nil {
				return fmt.Errorf("write output: %w", err)
			}
			return nil
		},
	}
}
