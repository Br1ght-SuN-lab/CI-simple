package infrastructure

import (
	"bytes"
	"ci-simple/internal/domain"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestFlow(t *testing.T) {
	store := httptest.NewServer(Handler("store", t.TempDir(), "", ""))
	defer store.Close()
	analyze := httptest.NewServer(Handler("analyze", t.TempDir(), store.URL, ""))
	defer analyze.Close()
	gateway := httptest.NewServer(Handler("gateway", t.TempDir(), store.URL, analyze.URL))
	defer gateway.Close()
	submit := func(data []byte) (int, []byte) {
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		form.WriteField("student", "Student")
		form.WriteField("assignment", "hw3")
		f, _ := form.CreateFormFile("file", "work.txt")
		f.Write(data)
		form.Close()
		resp, err := http.Post(gateway.URL+"/submissions", form.FormDataContentType(), &body)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, b
	}
	for _, tc := range []struct {
		data    []byte
		success bool
	}{{[]byte("hello"), true}, {nil, false}} {
		code, b := submit(tc.data)
		if code != 201 {
			t.Fatalf("%d: %s", code, b)
		}
		var report domain.Report
		if err := json.Unmarshal(b, &report); err != nil {
			t.Fatal(err)
		}
		if report.Success != tc.success {
			t.Fatal(report)
		}
		resp, err := http.Get(gateway.URL + "/reports/" + report.ID)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != 200 {
			t.Fatal(resp.StatusCode)
		}
		resp.Body.Close()
	}
	resp, err := http.Get(gateway.URL + "/assignments/hw3/reports")
	if err != nil {
		t.Fatal(err)
	}
	var summary struct{ Total, Passed, Failed int }
	json.NewDecoder(resp.Body).Decode(&summary)
	resp.Body.Close()
	if summary.Total != 2 || summary.Passed != 1 || summary.Failed != 1 {
		t.Fatal(summary)
	}
	missingID := "00000000000000000000000000000000"
	missingReport, err := http.Get(gateway.URL + "/reports/" + missingID)
	if err != nil {
		t.Fatal(err)
	}
	missingReport.Body.Close()
	if missingReport.StatusCode != http.StatusNotFound {
		t.Fatalf("отсутствующий отчёт: HTTP %d", missingReport.StatusCode)
	}
	missingRetry, err := http.Post(gateway.URL+"/submissions/"+missingID+"/retry", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	missingRetry.Body.Close()
	if missingRetry.StatusCode != http.StatusNotFound {
		t.Fatalf("отсутствующая сдача: HTTP %d", missingRetry.StatusCode)
	}
	analyze.Close()
	code, b := submit([]byte("saved"))
	if code != 503 {
		t.Fatalf("%d: %s", code, b)
	}
	var saved struct{ Submission domain.Submission }
	json.Unmarshal(b, &saved)
	if saved.Submission.ID == "" {
		t.Fatal(string(b))
	}
	store.Close()
	code, _ = submit([]byte("fail"))
	if code != 503 {
		t.Fatal(code)
	}
}

func TestSavedSubmissionAppearsInSummaryAfterAnalyzeFailure(t *testing.T) {
	store := httptest.NewServer(Handler("store", t.TempDir(), "", ""))
	defer store.Close()
	var unavailable atomic.Bool
	analysisHandler := Handler("analyze", t.TempDir(), store.URL, "")
	analyze := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if unavailable.Load() {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		analysisHandler.ServeHTTP(w, r)
	}))
	defer analyze.Close()
	gateway := httptest.NewServer(Handler("gateway", t.TempDir(), store.URL, analyze.URL))
	defer gateway.Close()

	unavailable.Store(true)
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	form.WriteField("student", "Student")
	form.WriteField("assignment", "hw3")
	file, _ := form.CreateFormFile("file", "work.txt")
	file.Write([]byte("work"))
	form.Close()
	resp, err := http.Post(gateway.URL+"/submissions", form.FormDataContentType(), &body)
	if err != nil {
		t.Fatal(err)
	}
	var saved struct{ Submission domain.Submission }
	if err := json.NewDecoder(resp.Body).Decode(&saved); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 503 || saved.Submission.ID == "" {
		t.Fatalf("submission status %d, ID %q", resp.StatusCode, saved.Submission.ID)
	}

	unavailable.Store(false)
	checkSummary := func(status string, passed, pending int) {
		t.Helper()
		resp, err := http.Get(gateway.URL + "/assignments/hw3/reports")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var summary struct {
			Reports                        []domain.Report
			Total, Passed, Failed, Pending int
		}
		if err := json.NewDecoder(resp.Body).Decode(&summary); err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != 200 || summary.Total != 1 || summary.Passed != passed || summary.Failed != 0 || summary.Pending != pending || len(summary.Reports) != 1 || summary.Reports[0].ID != saved.Submission.ID || summary.Reports[0].Status != status {
			t.Fatalf("summary: HTTP %d, %+v", resp.StatusCode, summary)
		}
	}
	checkSummary("pending", 0, 1)
	resp, err = http.Post(gateway.URL+"/submissions/"+saved.Submission.ID+"/retry", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("retry: HTTP %d", resp.StatusCode)
	}
	checkSummary("passed", 1, 0)
}
