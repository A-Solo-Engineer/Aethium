package stdlib

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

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
