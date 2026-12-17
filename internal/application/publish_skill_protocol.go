package application

import (
	"fmt"

	"github.com/wixregiga/arclint/internal/domain/vocab"
)

// PublishSkillProtocol renders and writes the domain-librarian SKILL.md
// protocol file from domain-owned skill taxonomy constants.
type PublishSkillProtocol struct {
	writer ArtifactWriter
}

// NewPublishSkillProtocol requires the artifact writer port.
func NewPublishSkillProtocol(writer ArtifactWriter) (PublishSkillProtocol, error) {
	if writer == nil {
		return PublishSkillProtocol{}, fmt.Errorf("publish skill protocol: missing artifact writer")
	}
	return PublishSkillProtocol{writer: writer}, nil
}

// Render returns the SKILL.md content byte-exact to the litmus file.
func (uc PublishSkillProtocol) Render() string {
	return vocab.SkillMarkdown()
}

// Execute writes SKILL.md under dir, one of SkillDirectories, reporting
// whether the file changed and its path.
func (uc PublishSkillProtocol) Execute(dir string) (changed bool, path string, err error) {
	content := []byte(uc.Render())
	changed, path, err = uc.writer.Write(dir, vocab.SkillProtocolFile, content)
	if err != nil {
		return false, path, fmt.Errorf("publish skill protocol: %w", err)
	}
	return changed, path, nil
}

// RenderExamples returns the executable references/examples.md content.
func (uc PublishSkillProtocol) RenderExamples() string {
	return vocab.SkillExamplesMarkdown()
}

// ExecuteExamples writes references/examples.md under dir, reporting whether it changed.
func (uc PublishSkillProtocol) ExecuteExamples(dir string) (changed bool, path string, err error) {
	content := []byte(uc.RenderExamples())
	changed, path, err = uc.writer.Write(dir, vocab.SkillExamplesFile, content)
	if err != nil {
		return false, path, fmt.Errorf("publish skill examples: %w", err)
	}
	return changed, path, nil
}
