package application

import (
	"fmt"

	"github.com/wixregiga/arclint/internal/domain/vocab"
)

type PublishedSkillFile struct {
	Changed bool
	Path    string
}

type PublishSkillProtocol struct {
	writer ArtifactWriter
}

func NewPublishSkillProtocol(writer ArtifactWriter) (PublishSkillProtocol, error) {
	if writer == nil {
		return PublishSkillProtocol{}, fmt.Errorf("publish skill protocol: missing artifact writer")
	}
	return PublishSkillProtocol{writer: writer}, nil
}

func (uc PublishSkillProtocol) Render() string {
	return vocab.SkillMarkdown()
}

func (uc PublishSkillProtocol) Artifacts() []vocab.SkillArtifact {
	return vocab.SkillArtifacts()
}

func (uc PublishSkillProtocol) Execute(dir string) (changed bool, path string, err error) {
	content := []byte(uc.Render())
	changed, path, err = uc.writer.Write(dir, vocab.SkillProtocolFile, content)
	if err != nil {
		return false, path, fmt.Errorf("publish skill protocol: %w", err)
	}
	return changed, path, nil
}

func (uc PublishSkillProtocol) ExecuteAll(dir string) ([]PublishedSkillFile, error) {
	artifacts := vocab.SkillArtifacts()
	writes := make([]PublishedSkillFile, 0, len(artifacts))
	for _, a := range artifacts {
		changed, path, err := uc.writer.Write(dir, a.Path, []byte(a.Render()))
		if err != nil {
			return nil, fmt.Errorf("publish skill artifact %s: %w", a.Path, err)
		}
		writes = append(writes, PublishedSkillFile{Changed: changed, Path: path})
	}
	return writes, nil
}
