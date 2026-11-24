package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gorilla/mux"
	dto "github.com/prometheus/client_model/go"
)

// requests reads the request counter for one set of labels.
func requests(t *testing.T, method, path, status string) float64 {
	t.Helper()
	var m dto.Metric
	if err := HTTPRequestsTotal.WithLabelValues(method, path, status).Write(&m); err != nil {
		t.Fatal(err)
	}
	return m.GetCounter().GetValue()
}

// A path nothing routes is counted as "other". Labelling it with the raw path would
// make a series for every URL anyone asks for, and put what is in those URLs into
// Prometheus.
func TestMetricsLabelUnmatchedPathsAsOther(t *testing.T) {
	h := Metrics()(http.NotFoundHandler())
	before := requests(t, "GET", "other", "404")

	for _, path := range []string{"/download?token=a", "/nothing/here"} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", path, nil))
	}

	if got := requests(t, "GET", "other", "404") - before; got != 2 {
		t.Fatalf("other counted %v requests, want 2", got)
	}
	for _, path := range []string{"/download", "/nothing/here"} {
		if HTTPRequestsTotal.DeleteLabelValues("GET", path, "404") {
			t.Errorf("a series is labelled with the raw path %s", path)
		}
	}
}

// A routed path is counted under its route's template, so every user ID is one series.
func TestMetricsLabelRoutesByTemplate(t *testing.T) {
	router := mux.NewRouter()
	router.Use(Metrics())
	router.HandleFunc("/api/users/{id}", func(w http.ResponseWriter, r *http.Request) {})
	before := requests(t, "GET", "/api/users/{id}", "200")

	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/api/users/42", nil))

	if got := requests(t, "GET", "/api/users/{id}", "200") - before; got != 1 {
		t.Fatalf("template counted %v requests, want 1", got)
	}
	if HTTPRequestsTotal.DeleteLabelValues("GET", "/api/users/42", "200") {
		t.Error("a series is labelled with the raw path")
	}
}
