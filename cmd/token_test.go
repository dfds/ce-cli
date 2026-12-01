package cmd

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestRandomTokenUniqueAndSized(t *testing.T) {
	a, err := randomToken()
	if err != nil {
		t.Fatal(err)
	}
	b, err := randomToken()
	if err != nil {
		t.Fatal(err)
	}
	if a == b || len(a) != 32 || len(b) != 32 {
		t.Fatalf("expected distinct 32-character tokens, got lengths %d and %d", len(a), len(b))
	}
}

func TestSuccessHandler(t *testing.T) {
	tests := []struct {
		name   string
		method string
		form   url.Values
		status int
	}{
		{"wrong state", http.MethodPost, url.Values{"token": {"t"}, "state": {"wrong"}}, http.StatusBadRequest},
		{"missing state", http.MethodPost, url.Values{"token": {"t"}}, http.StatusBadRequest},
		{"missing token", http.MethodPost, url.Values{"state": {"good-state"}}, http.StatusBadRequest},
		{"wrong method", http.MethodGet, url.Values{"token": {"t"}, "state": {"good-state"}}, http.StatusMethodNotAllowed},
		{"valid", http.MethodPost, url.Values{"token": {"<script>alert(1)</script>"}, "state": {"good-state"}}, http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tokens := make(chan string, 1)
			req := httptest.NewRequest(tt.method, "/success", strings.NewReader(tt.form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			resp := httptest.NewRecorder()
			successHandler("good-state", tokens)(resp, req)
			if resp.Code != tt.status {
				t.Fatalf("got status %d, want %d", resp.Code, tt.status)
			}
			select {
			case token := <-tokens:
				if tt.status != http.StatusOK || token != tt.form.Get("token") {
					t.Fatalf("unexpected token %q", token)
				}
				if strings.Contains(resp.Body.String(), "<script>alert(1)</script>") {
					t.Fatal("token was not HTML-escaped")
				}
			default:
				if tt.status == http.StatusOK {
					t.Fatal("valid token was not delivered")
				}
			}
		})
	}
}

func TestServeFile(t *testing.T) {
	tests := []struct {
		path        string
		contentType string
	}{
		{"/login", "text/html; charset=utf-8"},
		{"/funcs.js", "text/javascript; charset=utf-8"},
		{"/style.css", "text/css; charset=utf-8"},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			resp := httptest.NewRecorder()
			serveFile(resp, req)
			if resp.Code != http.StatusOK {
				t.Fatalf("got status %d, want %d", resp.Code, http.StatusOK)
			}
			if got := resp.Header().Get("Content-Type"); got != tt.contentType {
				t.Fatalf("got content type %q, want %q", got, tt.contentType)
			}
			if resp.Body.Len() == 0 {
				t.Fatal("expected embedded asset content")
			}
		})
	}

	req := httptest.NewRequest(http.MethodGet, "/unexpected.js", nil)
	resp := httptest.NewRecorder()
	serveFile(resp, req)
	if resp.Code != http.StatusBadRequest {
		t.Fatalf("got status %d for unrecognized asset, want %d", resp.Code, http.StatusBadRequest)
	}
}
