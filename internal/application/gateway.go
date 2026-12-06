package application

import (
	"ci-simple/internal/domain"
	"context"
	"fmt"
)

type Upstream interface {
	Store(context.Context, domain.Submission, []byte) error
	Analyze(context.Context, domain.Submission) (domain.Report, error)
	Metadata(context.Context, string) (domain.Submission, error)
}
type Gateway struct{ Remote Upstream }
type SavedError struct {
	Submission domain.Submission
	Cause      error
}

func (e *SavedError) Error() string {
	return "Файл сохранён, анализ недоступен. Повторите проверку по ID."
}
func (g Gateway) Submit(ctx context.Context, s domain.Submission, data []byte) (domain.Report, error) {
	if err := s.Validate(); err != nil {
		return domain.Report{}, err
	}
	if err := g.Remote.Store(ctx, s, data); err != nil {
		return domain.Report{}, fmt.Errorf("хранение: %w", err)
	}
	report, err := g.Remote.Analyze(ctx, s)
	if err != nil {
		return domain.Report{}, &SavedError{s, err}
	}
	return report, nil
}
func (g Gateway) Retry(ctx context.Context, id string) (domain.Report, error) {
	s, err := g.Remote.Metadata(ctx, id)
	if err != nil {
		return domain.Report{}, err
	}
	return g.Remote.Analyze(ctx, s)
}
