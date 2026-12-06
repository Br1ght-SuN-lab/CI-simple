package infrastructure

import (
	"ci-simple/internal/domain"
	"context"
)

type Upstream struct{ StoreClient, AnalysisClient Client }

func (u Upstream) Store(ctx context.Context, s domain.Submission, b []byte) error {
	var saved domain.Submission
	return u.StoreClient.Call(ctx, "POST", "/artifacts", Upload{s, b}, &saved)
}
func (u Upstream) Analyze(ctx context.Context, s domain.Submission) (domain.Report, error) {
	var r domain.Report
	err := u.AnalysisClient.Call(ctx, "POST", "/analyze", s, &r)
	return r, err
}
func (u Upstream) Metadata(ctx context.Context, id string) (domain.Submission, error) {
	var upload Upload
	err := u.StoreClient.Call(ctx, "GET", "/artifacts/"+id, nil, &upload)
	return upload.Meta, err
}
