package application

import (
	"ci-simple/internal/domain"
	"context"
)

type Repository interface {
	Save(string, any) error
	Load(string, any) error
	Reports(string) ([]domain.Report, error)
	Submissions(string) ([]domain.Submission, error)
}
type Artifacts interface {
	Put(string, []byte) error
	Get(string) ([]byte, error)
}
type Store struct {
	Files Artifacts
	Meta  Repository
}

func (s Store) Save(meta domain.Submission, data []byte) error {
	if err := meta.Validate(); err != nil {
		return err
	}
	if err := s.Files.Put(meta.ID, data); err != nil {
		return err
	}
	return s.Meta.Save(meta.ID, meta)
}

type Source interface {
	Download(context.Context, string) ([]byte, error)
}
type Analyzer struct {
	Source Source
	Repo   Repository
}

func (a Analyzer) Analyze(ctx context.Context, s domain.Submission) (domain.Report, error) {
	if err := s.Validate(); err != nil {
		return domain.Report{}, err
	}
	data, err := a.Source.Download(ctx, s.ID)
	if err != nil {
		return domain.Report{}, err
	}
	report := domain.Check(s, data)
	return report, a.Repo.Save(s.ID, report)
}
