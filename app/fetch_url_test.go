package app

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/webitel/webitel-go-kit/infra/transport/egress"
	"github.com/webitel/webitel-go-kit/infra/transport/httpclient"
)

func testEgressClient(t *testing.T, allow ...string) *httpclient.Client {
	t.Helper()

	client, err := newEgressClient(egress.Policy{Allow: allow}, httpclient.ProxyConfig{})
	if err != nil {
		t.Fatalf("newEgressClient() error = %v", err)
	}

	return client
}

func testFetchServer(t *testing.T) *httptest.Server {
	t.Helper()

	mux := http.NewServeMux()
	mux.HandleFunc("/file", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "content")
	})
	mux.HandleFunc("/missing", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "internal page", http.StatusNotFound)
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

func TestFetchURLRefusesAddress(t *testing.T) {
	srv := testFetchServer(t)
	_, port, err := net.SplitHostPort(srv.Listener.Addr().String())
	if err != nil {
		t.Fatalf("server address: %v", err)
	}

	tests := []struct {
		name string
		url  string
		want string
	}{
		{"loopback address", srv.URL + "/file", ErrFetchURLDeniedId},
		{"loopback name", "http://localhost:" + port + "/file", ErrFetchURLDeniedId},
		{"cloud metadata", "http://169.254.169.254/latest/meta-data/", ErrFetchURLDeniedId},
		{"private network", "http://10.0.0.1/file", ErrFetchURLDeniedId},
		{"file scheme", "file:///etc/passwd", ErrFetchURLInvalidId},
		{"gopher scheme", "gopher://example.com/1", ErrFetchURLInvalidId},
		{"ftp scheme", "ftp://example.com/file", ErrFetchURLInvalidId},
		{"no host", "/file", ErrFetchURLInvalidId},
	}

	client := testEgressClient(t)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := FetchURL(t.Context(), client, tt.url, nil)
			if err == nil {
				t.Fatalf("FetchURL(%q) error = nil; want %s", tt.url, tt.want)
			}
			if got := err.GetId(); got != tt.want {
				t.Fatalf("FetchURL(%q) error id = %s; want %s", tt.url, got, tt.want)
			}
		})
	}
}

func TestFetchURLRefusesResponse(t *testing.T) {
	srv := testFetchServer(t)

	tests := []struct {
		name string
		path string
		want string
	}{
		{"not found", "/missing", ErrFetchURLStatusId},
		{"redirect to a private address", "/to-private", ErrFetchURLDeniedId},
	}

	client := testEgressClient(t, srv.Listener.Addr().String())

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := FetchURL(t.Context(), client, srv.URL+tt.path, nil)
			if err == nil {
				t.Fatalf("FetchURL(%q) error = nil; want %s", tt.path, tt.want)
			}
			if got := err.GetId(); got != tt.want {
				t.Fatalf("FetchURL(%q) error id = %s; want %s", tt.path, got, tt.want)
			}
		})
	}
}

func TestFetchURLErrorHidesAddress(t *testing.T) {
	srv := testFetchServer(t)

	_, err := FetchURL(t.Context(), testEgressClient(t), srv.URL+"/file", nil)
	if err == nil {
		t.Fatal("FetchURL() error = nil; want the address refused")
	}

	addr := srv.Listener.Addr().String()
	if got := err.ToJson(); strings.Contains(got, addr) {
		t.Fatalf("FetchURL() error = %s; want it without %s", got, addr)
	}
}

func TestFetchURLAllowedAddress(t *testing.T) {
	srv := testFetchServer(t)

	res, err := FetchURL(t.Context(), testEgressClient(t, srv.Listener.Addr().String()), srv.URL+"/file", nil)
	if err != nil {
		t.Fatalf("FetchURL() error = %v", err)
	}
	defer res.Body.Close()

	got, readErr := io.ReadAll(res.Body)
	if readErr != nil {
		t.Fatalf("read body: %v", readErr)
	}
	if string(got) != "content" {
		t.Fatalf("body = %q; want %q", got, "content")
	}
	if bodyErr := res.BodyErr(); bodyErr != nil {
		t.Fatalf("BodyErr() = %v; want nil", bodyErr)
	}
}

func TestFetchURLBodyCutShort(t *testing.T) {
	srv := testFetchServer(t)

	res, err := FetchURL(t.Context(), testEgressClient(t, srv.Listener.Addr().String()), srv.URL+"/cut", nil)
	if err != nil {
		t.Fatalf("FetchURL() error = %v", err)
	}
	defer res.Body.Close()

	if _, readErr := io.ReadAll(res.Body); readErr == nil {
		t.Fatal("read body error = nil; want the body cut short")
	}

	bodyErr := res.BodyErr()
	if bodyErr == nil {
		t.Fatalf("BodyErr() = nil; want %s", ErrFetchURLFailedId)
	}
	if got := bodyErr.GetId(); got != ErrFetchURLFailedId {
		t.Fatalf("BodyErr() id = %s; want %s", got, ErrFetchURLFailedId)
	}
}
