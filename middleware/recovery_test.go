package middleware

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rs/zerolog"
)

func serve(t *testing.T, h http.HandlerFunc) (*httptest.Server, *bytes.Buffer) {
	t.Helper()
	logs := &bytes.Buffer{}
	srv := httptest.NewServer(RecoveryWithLogger(zerolog.New(logs))(h))
	t.Cleanup(srv.Close)
	return srv, logs
}

func TestRecoveryAbortsWhenTheResponseIsHalfSent(t *testing.T) {
	srv, logs := serve(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("partial,row\n"))
		w.(http.Flusher).Flush()
		panic(http.ErrAbortHandler)
	})
	resp, err := http.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err == nil {
		t.Fatalf("clean end of file after an abort, body %q", body)
	}
	if strings.Contains(string(body), "Internal Server Error") {
		t.Fatalf("error text appended to a half-sent body: %q", body)
	}
	if logs.Len() != 0 {
		t.Fatalf("an abort is not logged, got %s", logs)
	}
}

func TestRecoveryStillAnswers500AndLogsOtherPanics(t *testing.T) {
	srv, logs := serve(t, func(w http.ResponseWriter, r *http.Request) {
		panic("boom")
	})
	resp, err := http.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusInternalServerError || !strings.Contains(string(body), "Internal Server Error") {
		t.Fatalf("got %d %q", resp.StatusCode, body)
	}
	if !strings.Contains(logs.String(), "Panic recovered") {
		t.Fatalf("no log line: %s", logs)
	}
}
