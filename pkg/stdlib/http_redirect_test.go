package stdlib

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"aethium/pkg/sandbox"
	"aethium/pkg/vm"
)

func httpBuiltinForTest(t *testing.T, sb *sandbox.Sandbox, name string) *vm.BuiltinFunction {
	t.Helper()
	builtin, ok := LoadModulesWithSandbox(sb)["http"].Exports[name].(*vm.BuiltinFunction)
	if !ok {
		t.Fatalf("http.%s is not a builtin function", name)
	}
	return builtin
}

func TestHTTPRedirectChecksAllowlistForGetAndPost(t *testing.T) {
	for _, method := range []string{"get", "post"} {
		t.Run(method, func(t *testing.T) {
			var server *httptest.Server
			var targetRequests atomic.Int32
			server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/redirect" {
					target := strings.Replace(server.URL, "127.0.0.1", "localhost", 1) + "/target"
					http.Redirect(w, r, target, http.StatusFound)
					return
				}
				if r.URL.Path == "/target" {
					targetRequests.Add(1)
				}
			}))
			defer server.Close()

			sb := sandbox.NewSandbox(&sandbox.SecurityPolicy{
				AllowNetwork: true,
				AllowedHosts: []string{"127.0.0.1"},
			})
			args := []vm.Value{vm.StringValue(server.URL + "/redirect")}
			if method == "post" {
				args = append(args, vm.StringValue("{}"))
			}
			_, err := httpBuiltinForTest(t, sb, method).Fn(args...)
			if err == nil || !strings.Contains(err.Error(), "outbound connection") {
				t.Fatalf("redirect to unlisted host was not denied by the sandbox: %v", err)
			}
			if got := targetRequests.Load(); got != 0 {
				t.Fatalf("unlisted redirect target received %d requests", got)
			}
		})
	}
}

func TestHTTPRedirectLimit(t *testing.T) {
	var server *httptest.Server
	var requests atomic.Int32
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		http.Redirect(w, r, server.URL+"/loop", http.StatusFound)
	}))
	defer server.Close()

	sb := sandbox.NewSandbox(&sandbox.SecurityPolicy{
		AllowNetwork: true,
		AllowedHosts: []string{"127.0.0.1"},
	})
	_, err := httpBuiltinForTest(t, sb, "get").Fn(vm.StringValue(server.URL + "/loop"))
	if err == nil || !strings.Contains(err.Error(), "redirect limit of 5 exceeded") {
		t.Fatalf("expected the redirect limit error, got %v", err)
	}
	if got, want := requests.Load(), int32(maxHTTPRedirects+1); got != want {
		t.Fatalf("handled %d requests before stopping; want %d", got, want)
	}
}

func TestHTTPRedirectRejectsUnsupportedSchemes(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "file:///etc/passwd", http.StatusFound)
	}))
	defer server.Close()

	sb := sandbox.NewSandbox(&sandbox.SecurityPolicy{
		AllowNetwork: true,
		AllowedHosts: []string{"127.0.0.1"},
	})
	_, err := httpBuiltinForTest(t, sb, "get").Fn(vm.StringValue(server.URL))
	if err == nil || !strings.Contains(err.Error(), "unsupported redirect scheme") {
		t.Fatalf("expected unsupported redirect scheme to be denied, got %v", err)
	}
}

func TestHTTPURLValidationUsesParsedHost(t *testing.T) {
	sb := sandbox.NewSandbox(&sandbox.SecurityPolicy{
		AllowNetwork: true,
		AllowedHosts: []string{"example.com"},
	})
	for _, rawURL := range []string{
		"http://127.0.0.1#.example.com/",
		"http://user:pass@example.com/",
		"file:///etc/passwd",
		"http:///missing-host",
	} {
		t.Run(rawURL, func(t *testing.T) {
			_, err := httpBuiltinForTest(t, sb, "get").Fn(vm.StringValue(rawURL))
			if err == nil {
				t.Fatalf("invalid or unauthorized URL %q was accepted", rawURL)
			}
			if strings.Contains(rawURL, "#") && !strings.Contains(err.Error(), "restricted IP") {
				t.Fatalf("fragment-confused URL was not rejected by the host policy: %v", err)
			}
		})
	}
}

func TestSandboxHTTPClientLimitsAndProxyPolicy(t *testing.T) {
	client := newSandboxHTTPClient(sandbox.NewSandbox(&sandbox.SecurityPolicy{
		AllowNetwork: true,
		AllowedHosts: []string{"*"},
	}))
	if client.Timeout != httpRequestTimeout {
		t.Fatalf("request timeout = %v, want %v", client.Timeout, httpRequestTimeout)
	}
	transport, ok := client.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("HTTP client transport has unexpected type %T", client.Transport)
	}
	if transport.ResponseHeaderTimeout != httpResponseHeaderTimeout {
		t.Fatalf("response-header timeout = %v, want %v", transport.ResponseHeaderTimeout, httpResponseHeaderTimeout)
	}
	if transport.Proxy != nil {
		t.Fatal("sandbox HTTP client unexpectedly uses environment proxies")
	}
	if transport.DialContext == nil {
		t.Fatal("sandbox HTTP client has no validated dialer")
	}
	if transport.DialTLS != nil || transport.DialTLSContext != nil || transport.TLSNextProto != nil {
		t.Fatal("sandbox HTTP client has an alternate dial path")
	}
}

func TestHTTPResponseBodyLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.WriteString(w, strings.Repeat("x", maxHTTPResponseBodyBytes+1)); err != nil {
			t.Errorf("writing test response: %v", err)
		}
	}))
	defer server.Close()

	sb := sandbox.NewSandbox(&sandbox.SecurityPolicy{
		AllowNetwork: true,
		AllowedHosts: []string{"127.0.0.1"},
	})
	_, err := httpBuiltinForTest(t, sb, "get").Fn(vm.StringValue(server.URL))
	if err == nil || !strings.Contains(err.Error(), "response body exceeds") {
		t.Fatalf("oversized response was not rejected: %v", err)
	}
}

func TestHTTPResponseReadErrorIsReturned(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100")
		w.WriteHeader(http.StatusOK)
		if _, err := io.WriteString(w, "partial"); err != nil {
			t.Errorf("writing truncated test response: %v", err)
		}
	}))
	defer server.Close()

	sb := sandbox.NewSandbox(&sandbox.SecurityPolicy{
		AllowNetwork: true,
		AllowedHosts: []string{"127.0.0.1"},
	})
	_, err := httpBuiltinForTest(t, sb, "get").Fn(vm.StringValue(server.URL))
	if err == nil || !strings.Contains(err.Error(), "reading response body") {
		t.Fatalf("truncated response was returned as success: %v", err)
	}
}

func TestHTTPResponseHeaderTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(httpResponseHeaderTimeout + 100*time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	sb := sandbox.NewSandbox(&sandbox.SecurityPolicy{
		AllowNetwork: true,
		AllowedHosts: []string{"127.0.0.1"},
	})
	_, err := httpBuiltinForTest(t, sb, "get").Fn(vm.StringValue(server.URL))
	if err == nil || !strings.Contains(err.Error(), "timeout awaiting response headers") {
		t.Fatalf("slow response headers did not time out: %v", err)
	}
}
