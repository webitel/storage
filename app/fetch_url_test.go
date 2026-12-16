package app

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/webitel/webitel-go-kit/infra/transport/egress"
	"github.com/webitel/webitel-go-kit/infra/transport/httpclient"

	"github.com/webitel/storage/model"
)

func testEgressClient(t *testing.T, proxy httpclient.ProxyConfig, allow ...string) *httpclient.Client {
	t.Helper()

	client, err := newEgressClient(egress.Policy{Allow: allow}, proxy, nil)
	if err != nil {
		t.Fatalf("newEgressClient() error = %v", err)
	}

	return client
}

func testFetchURLError(t *testing.T, client *httpclient.Client, rawURL string) model.AppError {
	t.Helper()

	res, err := FetchURL(t.Context(), client, rawURL, nil)
	if err == nil {
		_ = res.Body.Close()

		t.Fatalf("FetchURL(%q) error = nil; want an error", rawURL)
	}

	return err
}

func testFetchServer(t *testing.T) *httptest.Server {
	t.Helper()

	mux := http.NewServeMux()
	mux.HandleFunc("/file", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "content "+r.Header.Get("X-Key"))
	})
	mux.HandleFunc("/post", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_, _ = io.WriteString(w, r.Method+" "+r.Header.Get("Content-Type")+" "+string(body))
	})
	mux.HandleFunc("/missing", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "internal page", http.StatusNotFound)
	})
	mux.HandleFunc("/unavailable", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "internal page", http.StatusServiceUnavailable)
	})
	mux.HandleFunc("/cut", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "64")
		_, _ = io.WriteString(w, "content")
	})
	mux.HandleFunc("/to-private", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://10.0.0.1/file", http.StatusFound)
	})

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	return srv
}

func TestFetchURLRefusesURL(t *testing.T) {
	srv := testFetchServer(t)

	tests := []struct {
		name string
		url  string
		want string
	}{
		{"address out of the policy", srv.URL + "/file", errFetchURLDeniedID},
		{"file scheme", "file:///etc/passwd", errFetchURLInvalidID},
		{"ftp scheme", "ftp://example.com/file", errFetchURLInvalidID},
		{"no host", "/file", errFetchURLInvalidID},
	}

	client := testEgressClient(t, httpclient.ProxyConfig{})

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := testFetchURLError(t, client, tt.url)

			if got := err.GetId(); got != tt.want {
				t.Errorf("FetchURL(%q) error id = %s; want %s", tt.url, got, tt.want)
			}

			if got := err.GetStatusCode(); got != http.StatusBadRequest {
				t.Errorf("FetchURL(%q) error code = %d; want %d", tt.url, got, http.StatusBadRequest)
			}
		})
	}
}

func TestFetchURLRefusesResponse(t *testing.T) {
	srv := testFetchServer(t)

	tests := []struct {
		name     string
		path     string
		want     string
		wantCode int
	}{
		{"not found", "/missing", errFetchURLStatusID, http.StatusBadRequest},
		{"unavailable", "/unavailable", errFetchURLStatusID, http.StatusBadGateway},
		{"redirect to a private address", "/to-private", errFetchURLDeniedID, http.StatusBadRequest},
	}

	client := testEgressClient(t, httpclient.ProxyConfig{}, srv.Listener.Addr().String())

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := testFetchURLError(t, client, srv.URL+tt.path)

			if got := err.GetId(); got != tt.want {
				t.Errorf("FetchURL(%q) error id = %s; want %s", tt.path, got, tt.want)
			}

			if got := err.GetStatusCode(); got != tt.wantCode {
				t.Errorf("FetchURL(%q) error code = %d; want %d", tt.path, got, tt.wantCode)
			}
		})
	}
}

func TestFetchURLRefusesAddressThroughProxy(t *testing.T) {
	var requests atomic.Int32

	proxy := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		requests.Add(1)
	}))
	t.Cleanup(proxy.Close)

	client := testEgressClient(t, httpclient.ProxyConfig{HTTPProxy: proxy.URL})

	err := testFetchURLError(t, client, "http://10.0.0.1/file")

	if got := err.GetId(); got != errFetchURLDeniedID {
		t.Errorf("FetchURL() error id = %s; want %s", got, errFetchURLDeniedID)
	}

	if got := requests.Load(); got != 0 {
		t.Errorf("proxy got %d requests; want 0", got)
	}
}

func TestFetchURLErrorHidesAddress(t *testing.T) {
	srv := testFetchServer(t)

	err := testFetchURLError(t, testEgressClient(t, httpclient.ProxyConfig{}), srv.URL+"/file")

	addr := srv.Listener.Addr().String()
	if got := err.ToJson(); strings.Contains(got, addr) {
		t.Fatalf("FetchURL() error = %s; want it without %s", got, addr)
	}
}

func TestFetchURLAllowedAddress(t *testing.T) {
	srv := testFetchServer(t)
	client := testEgressClient(t, httpclient.ProxyConfig{}, srv.Listener.Addr().String())

	res, err := FetchURL(t.Context(), client, srv.URL+"/file", http.Header{"X-Key": {"value"}})
	if err != nil {
		t.Fatalf("FetchURL() error = %v", err)
	}
	defer res.Body.Close()

	got, readErr := io.ReadAll(res.Body)
	if readErr != nil {
		t.Fatalf("read body: %v", readErr)
	}

	if want := "content value"; string(got) != want {
		t.Fatalf("body = %q; want %q", got, want)
	}
}

func TestPostURL(t *testing.T) {
	srv := testFetchServer(t)
	client := testEgressClient(t, httpclient.ProxyConfig{}, srv.Listener.Addr().String())

	res, err := PostURL(t.Context(), client, srv.URL+"/post", "text/plain", strings.NewReader("data"))
	if err != nil {
		t.Fatalf("PostURL() error = %v", err)
	}
	defer res.Body.Close()

	got, readErr := io.ReadAll(res.Body)
	if readErr != nil {
		t.Fatalf("read body: %v", readErr)
	}

	if want := "POST text/plain data"; string(got) != want {
		t.Fatalf("body = %q; want %q", got, want)
	}
}

func TestPostURLRefusesAddress(t *testing.T) {
	srv := testFetchServer(t)

	res, err := PostURL(t.Context(), testEgressClient(t, httpclient.ProxyConfig{}), srv.URL+"/post", "text/plain", strings.NewReader("data"))
	if err == nil {
		_ = res.Body.Close()

		t.Fatalf("PostURL() error = nil; want %s", errFetchURLDeniedID)
	}

	if got := err.GetId(); got != errFetchURLDeniedID {
		t.Fatalf("PostURL() error id = %s; want %s", got, errFetchURLDeniedID)
	}
}

func TestFetchURLBodyCutShort(t *testing.T) {
	srv := testFetchServer(t)
	client := testEgressClient(t, httpclient.ProxyConfig{}, srv.Listener.Addr().String())

	res, err := FetchURL(t.Context(), client, srv.URL+"/cut", nil)
	if err != nil {
		t.Fatalf("FetchURL() error = %v", err)
	}
	defer res.Body.Close()

	if _, readErr := io.ReadAll(res.Body); !errors.Is(readErr, errFetchURLBody) {
		t.Fatalf("read body error = %v; want %v", readErr, errFetchURLBody)
	}
}
