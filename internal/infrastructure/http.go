package infrastructure

import (
	"bytes"
	"ci-simple/internal/application"
	"ci-simple/internal/domain"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"time"
)

type Client struct {
	Base string
	HTTP *http.Client
}

type upstreamError struct {
	status  int
	message string
}

func (e *upstreamError) Error() string { return e.message }

func upstreamStatus(err error) int {
	var upstream *upstreamError
	if errors.As(err, &upstream) && upstream.status == http.StatusNotFound {
		return http.StatusNotFound
	}
	return http.StatusServiceUnavailable
}

func (c Client) Call(ctx context.Context, method, path string, body any, out any) error {
	var input io.Reader
	if body != nil {
		b, e := json.Marshal(body)
		if e != nil {
			return e
		}
		input = bytes.NewReader(b)
	}
	req, e := http.NewRequestWithContext(ctx, method, c.Base+path, input)
	if e != nil {
		return e
	}
	req.Header.Set("Content-Type", "application/json")
	resp, e := c.HTTP.Do(req)
	if e != nil {
		return fmt.Errorf("сервис недоступен: %w", e)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return &upstreamError{status: resp.StatusCode, message: fmt.Sprintf("сервис вернул HTTP %d", resp.StatusCode)}
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(out)
}
func (c Client) Download(ctx context.Context, id string) ([]byte, error) {
	var payload Upload
	err := c.Call(ctx, "GET", "/artifacts/"+id, nil, &payload)
	return payload.Data, err
}

type Upload struct {
	Meta domain.Submission `json:"meta"`
	Data []byte            `json:"data"`
}

func respond(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}
func failure(w http.ResponseWriter, code int, err error) {
	respond(w, code, map[string]string{"error": err.Error()})
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 8<<20)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if e := d.Decode(v); e != nil {
		failure(w, 400, e)
		return false
	}
	return true
}
func Handler(role, root, storeURL, analysisURL string) http.Handler {
	mux := http.NewServeMux()
	client := &http.Client{Timeout: 10 * time.Second}
	storeClient := Client{storeURL, client}
	analysisClient := Client{analysisURL, client}
	files := Disk{filepath.Join(root, "artifacts")}
	repo := Disk{filepath.Join(root, "records")}
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { respond(w, 200, map[string]string{"status": "ok"}) })
	switch role {
	case "store":
		service := application.Store{Files: files, Meta: repo}
		mux.HandleFunc("POST /artifacts", func(w http.ResponseWriter, r *http.Request) {
			var u Upload
			if !decode(w, r, &u) {
				return
			}
			if !idPattern.MatchString(u.Meta.ID) || len(u.Data) > domain.MaxFile {
				failure(w, 400, fmt.Errorf("неверный ID или размер файла"))
				return
			}
			if e := service.Save(u.Meta, u.Data); e != nil {
				failure(w, 400, e)
				return
			}
			respond(w, 201, u.Meta)
		})
		mux.HandleFunc("GET /artifacts/{id}", func(w http.ResponseWriter, r *http.Request) {
			id := r.PathValue("id")
			var meta domain.Submission
			if e := repo.Load(id, &meta); e != nil {
				failure(w, 404, e)
				return
			}
			b, e := files.Get(id)
			if e != nil {
				failure(w, 500, e)
				return
			}
			respond(w, 200, Upload{meta, b})
		})
		mux.HandleFunc("GET /assignments/{assignment}/submissions", func(w http.ResponseWriter, r *http.Request) {
			submissions, e := repo.Submissions(r.PathValue("assignment"))
			if e != nil {
				failure(w, 500, e)
				return
			}
			respond(w, 200, submissions)
		})
	case "analyze":
		service := application.Analyzer{Source: storeClient, Repo: repo}
		mux.HandleFunc("POST /analyze", func(w http.ResponseWriter, r *http.Request) {
			var s domain.Submission
			if !decode(w, r, &s) {
				return
			}
			result, e := service.Analyze(r.Context(), s)
			if e != nil {
				failure(w, upstreamStatus(e), e)
				return
			}
			respond(w, 200, result)
		})
		mux.HandleFunc("GET /reports/{id}", func(w http.ResponseWriter, r *http.Request) {
			var report domain.Report
			if e := repo.Load(r.PathValue("id"), &report); e != nil {
				failure(w, 404, e)
				return
			}
			respond(w, 200, report)
		})
		mux.HandleFunc("GET /assignments/{assignment}/reports", func(w http.ResponseWriter, r *http.Request) {
			reports, e := repo.Reports(r.PathValue("assignment"))
			if e != nil {
				failure(w, 500, e)
				return
			}
			passed := 0
			for _, v := range reports {
				if v.Success {
					passed++
				}
			}
			respond(w, 200, map[string]any{"reports": reports, "total": len(reports), "passed": passed, "failed": len(reports) - passed})
		})
	case "gateway":
		mux.HandleFunc("POST /submissions", func(w http.ResponseWriter, r *http.Request) {
			r.Body = http.MaxBytesReader(w, r.Body, domain.MaxFile+(1<<20))
			if e := r.ParseMultipartForm(1 << 20); e != nil {
				failure(w, 400, e)
				return
			}
			defer r.MultipartForm.RemoveAll()
			file, header, e := r.FormFile("file")
			if e != nil {
				failure(w, 400, e)
				return
			}
			defer file.Close()
			b, e := io.ReadAll(io.LimitReader(file, domain.MaxFile+1))
			if e != nil || len(b) > domain.MaxFile {
				failure(w, 413, fmt.Errorf("максимальный размер файла — 5 МиБ"))
				return
			}
			id := make([]byte, 16)
			if _, e = rand.Read(id); e != nil {
				failure(w, 500, e)
				return
			}
			s := domain.Submission{ID: hex.EncodeToString(id), Student: r.FormValue("student"), Assignment: r.FormValue("assignment"), Filename: header.Filename, Created: time.Now().UTC()}
			if e = s.Validate(); e != nil {
				failure(w, 400, e)
				return
			}
			report, e := (application.Gateway{Remote: Upstream{storeClient, analysisClient}}).Submit(r.Context(), s, b)
			if e != nil {
				if saved, ok := e.(*application.SavedError); ok {
					respond(w, 503, map[string]any{"error": saved.Error(), "submission": saved.Submission})
					return
				}
				failure(w, 503, e)
				return
			}
			respond(w, 201, report)
		})
		mux.HandleFunc("POST /submissions/{id}/retry", func(w http.ResponseWriter, r *http.Request) {
			id := r.PathValue("id")
			if !idPattern.MatchString(id) {
				failure(w, 400, fmt.Errorf("неверный ID"))
				return
			}
			result, e := (application.Gateway{Remote: Upstream{storeClient, analysisClient}}).Retry(r.Context(), id)
			if e != nil {
				failure(w, upstreamStatus(e), e)
				return
			}
			respond(w, 200, result)
		})
		mux.HandleFunc("GET /reports/{id}", func(w http.ResponseWriter, r *http.Request) {
			var result domain.Report
			if e := analysisClient.Call(r.Context(), "GET", r.URL.EscapedPath(), nil, &result); e != nil {
				failure(w, upstreamStatus(e), e)
				return
			}
			respond(w, 200, result)
		})
		mux.HandleFunc("GET /assignments/{assignment}/reports", func(w http.ResponseWriter, r *http.Request) {
			path := r.URL.EscapedPath()
			var submissions []domain.Submission
			if e := storeClient.Call(r.Context(), "GET", "/assignments/"+url.PathEscape(r.PathValue("assignment"))+"/submissions", nil, &submissions); e != nil {
				failure(w, upstreamStatus(e), e)
				return
			}
			var analyzed struct {
				Reports []domain.Report `json:"reports"`
			}
			if e := analysisClient.Call(r.Context(), "GET", path, nil, &analyzed); e != nil {
				failure(w, upstreamStatus(e), e)
				return
			}
			byID := make(map[string]domain.Report, len(analyzed.Reports))
			for _, report := range analyzed.Reports {
				byID[report.ID] = report
			}
			reports := make([]domain.Report, 0, len(submissions))
			passed, failed, pending := 0, 0, 0
			for _, submission := range submissions {
				report, ok := byID[submission.ID]
				if !ok {
					report = domain.Report{Submission: submission, Status: "pending"}
					pending++
				} else if report.Success {
					passed++
				} else {
					failed++
				}
				reports = append(reports, report)
			}
			sort.Slice(reports, func(i, j int) bool { return reports[i].Created.Before(reports[j].Created) })
			respond(w, 200, map[string]any{"reports": reports, "total": len(reports), "passed": passed, "failed": failed, "pending": pending})
		})
	}
	return mux
}
func Env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
