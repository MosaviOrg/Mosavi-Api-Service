package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type answer struct {
	Code int `json:"code"`
}

// Errors name the method and the host, never the path or query (a webhook path is itself the secret).
func TestErrorsCarryHostOnly(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("internal details"))
	}))
	defer srv.Close()

	_, err := PostAPI[answer](srv.URL+"/services/T0/B0/SECRETTOKEN?k=SECRETQUERY", nil, map[string]string{"a": "b"})
	if err == nil {
		t.Fatal("want an error for HTTP 500")
	}
	msg := err.Error()
	host := strings.TrimPrefix(srv.URL, "http://")
	if !strings.Contains(msg, "POST "+host) || strings.Contains(msg, "SECRET") || strings.Contains(msg, "internal details") {
		t.Errorf("error = %q", msg)
	}

	_, err = GetAPI[answer]("https://hooks.example.com/services/SECRETTOKEN\x7f", nil)
	if err == nil || strings.Contains(err.Error(), "SECRET") {
		t.Errorf("malformed URL error = %v", err)
	}

	_, err = GetAPI[answer]("http://127.0.0.1:1/path/SECRETTOKEN", nil)
	if err == nil || strings.Contains(err.Error(), "SECRET") || !strings.Contains(err.Error(), "GET 127.0.0.1:1") {
		t.Errorf("transport error = %v", err)
	}
}

func TestNonJSONBodyIsZeroValue(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()
	res, err := PostAPI[answer](srv.URL, nil, map[string]string{"a": "b"})
	if err != nil || res.Code != 0 {
		t.Errorf("plain-text answer: %v %v", res, err)
	}
}
