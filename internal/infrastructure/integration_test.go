package infrastructure

import (
	"bytes"
	"ci-simple/internal/domain"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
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
