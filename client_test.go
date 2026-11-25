package firecracker_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/JianyueLab/firecracker-sdk"
)

const versionJSON = `{"firecracker_version":"1.18.0"}`

func sendBody(t *testing.T, w http.ResponseWriter, body string) {
	t.Helper()
	if _, err := io.WriteString(w, body); err != nil {
		t.Error(err)
	}
}

func TestLifecycleHelpers(t *testing.T) {
	t.Parallel()
	cases := []endpointCase{
		bodylessCase("Start", http.MethodPut, "/actions", (*firecracker.Client).Start).
			withBody(`{"action_type":"InstanceStart"}`),
		bodylessCase("Pause", http.MethodPatch, "/vm", (*firecracker.Client).Pause).withBody(`{"state":"Paused"}`),
		bodylessCase("Resume", http.MethodPatch, "/vm", (*firecracker.Client).Resume).withBody(`{"state":"Resumed"}`),
		bodylessCase("FlushMetrics", http.MethodPut, "/actions", (*firecracker.Client).FlushMetrics).
			withBody(`{"action_type":"FlushMetrics"}`),
		bodylessCase("SendCtrlAltDel", http.MethodPut, "/actions", (*firecracker.Client).SendCtrlAltDel).
			withBody(`{"action_type":"SendCtrlAltDel"}`),
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			runEndpointCase(t, tc)
		})
	}
}

func TestLoggerModuleFilter(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		module *string
		body   string
	}{
		{"preserve filter", nil, `{}`},
		{"set filter", ptr("api_server"), `{"module":"api_server"}`},
		{"clear filter", ptr(""), `{"module":""}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			runEndpointCase(t, writeCase(tc.name, http.MethodPut, "/logger", tc.body,
				(*firecracker.Client).PutLogger, firecracker.Logger{Module: tc.module}))
		})
	}
}

func TestNewClientValidation(t *testing.T) {
	t.Parallel()
	for _, path := range []string{"", "bad\x00socket"} {
		if _, err := firecracker.NewClient(path); err == nil {
			t.Errorf("accepted invalid socket path %q", path)
		}
	}
	if _, err := firecracker.NewClient("api.sock", firecracker.WithTimeout(-time.Second)); err == nil {
		t.Error("accepted negative timeout")
	}
	if _, err := firecracker.NewClient("api.sock", nil); err == nil {
		t.Error("accepted nil option")
	}
}

func TestRelativeSocketPath(t *testing.T) { //nolint:paralleltest // Changing the working directory is process-wide
	path := startUnixServer(t, func(w http.ResponseWriter, _ *http.Request) {
		sendBody(t, w, versionJSON)
	})
	t.Chdir(filepath.Dir(path))
	client := newTestClient(t, filepath.Base(path))
	t.Chdir(t.TempDir())
	if version, err := client.GetVersion(t.Context()); err != nil || version.FirecrackerVersion != "1.18.0" {
		t.Fatalf("version = %+v, error = %v", version, err)
	}
}

//nolint:paralleltest // Changing the working directory is process-wide
func TestSocketPathPreservesSymlinkTraversal(t *testing.T) {
	dir := shortTempDir(t)
	targetDir := filepath.Join(dir, "target")
	childDir := filepath.Join(targetDir, "child")
	if err := os.MkdirAll(childDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(childDir, filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	startUnixServerAt(t, filepath.Join(targetDir, "api.sock"), func(w http.ResponseWriter, _ *http.Request) {
		sendBody(t, w, versionJSON)
	})
	startUnixServerAt(t, filepath.Join(dir, "api.sock"), func(w http.ResponseWriter, _ *http.Request) {
		sendBody(t, w, `{"firecracker_version":"wrong socket"}`)
	})

	t.Chdir(dir)
	const relativePath = "link/../api.sock"
	absolute := newTestClient(t, dir+"/"+relativePath)
	relative := newTestClient(t, relativePath)
	t.Chdir(t.TempDir())
	for _, client := range []*firecracker.Client{absolute, relative} {
		version, err := client.GetVersion(t.Context())
		if err != nil || version.FirecrackerVersion != "1.18.0" {
			t.Errorf("expected target socket version, got %+v, error = %v", version, err)
		}
	}
}

func TestMissingSocket(t *testing.T) {
	t.Parallel()
	// A long test temp path exceeds Unix socket path limits on some operating systems.
	client := newTestClient(t, filepath.Join(shortTempDir(t), "missing.sock"))
	_, err := client.GetVersion(t.Context())
	var opError *net.OpError
	if !errors.Is(err, os.ErrNotExist) || !errors.As(err, &opError) || opError.Net != "unix" {
		t.Fatalf("expected underlying Unix socket error, got %v", err)
	}
}

func TestAPIError(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		status  int
		body    string
		message string
	}{
		{"fault", http.StatusBadRequest, `{"fault_message":"not configured","error":"fallback"}`, "not configured"},
		{"legacy fault", http.StatusForbidden, `{"error":"denied"}`, "denied"},
		{"plain text", http.StatusBadGateway, "unexpected upstream response\n", "unexpected upstream response"},
		{"empty", http.StatusNotFound, "", "Not Found"},
		{"unexpected success", http.StatusAccepted, "", "Accepted"},
		{"read returned no content", http.StatusNoContent, "", "No Content"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			path := startUnixServer(t, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				if tc.body != "" {
					sendBody(t, w, tc.body)
				}
			})
			_, err := newTestClient(t, path).GetVersion(t.Context())
			assertAPIError(t, err, http.MethodGet, "/version", tc.status, tc.message)
		})
	}
}

func assertAPIError(t *testing.T, err error, method, path string, status int, message string) {
	t.Helper()
	var apiError *firecracker.APIError
	if !errors.As(err, &apiError) {
		t.Fatalf("expected *APIError, got %v", err)
	}
	if apiError.Method != method || apiError.Path != path || apiError.StatusCode != status ||
		apiError.Message != message {
		t.Errorf("unexpected API error: %+v", apiError)
	}
}

func TestUnexpectedWriteSuccess(t *testing.T) {
	t.Parallel()
	path := startUnixServer(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	err := newTestClient(t, path).Start(t.Context())
	assertAPIError(t, err, http.MethodPut, "/actions", http.StatusOK, "OK")
}

func TestInvalidJSONResponse(t *testing.T) {
	t.Parallel()
	cases := []struct{ name, body, message string }{
		{"malformed", `{"firecracker_version":@}`, "invalid character"},
		{"wrong type", `{"firecracker_version":42}`, "cannot unmarshal number"},
		{"missing version", `{"unrelated":1}`, "missing or empty firecracker_version"},
		{"empty version", `{"firecracker_version":""}`, "missing or empty firecracker_version"},
		{"null version", `{"firecracker_version":null}`, "missing or empty firecracker_version"},
		{"blank version", `{"firecracker_version":"  "}`, "missing or empty firecracker_version"},
		{"null", `null`, "expected a JSON object"},
		{"trailing", versionJSON + ` {}`, "unexpected additional JSON value"},
		{"truncated", `{"firecracker_version":`, "unexpected EOF"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			path := startUnixServer(t, func(w http.ResponseWriter, _ *http.Request) { sendBody(t, w, tc.body) })
			got, err := newTestClient(t, path).GetVersion(t.Context())
			if err == nil || !strings.Contains(err.Error(), tc.message) || got != (firecracker.Version{}) {
				t.Fatalf("version = %+v, error = %v, want %q", got, err, tc.message)
			}
			if tc.name == "malformed" {
				var syntaxError *json.SyntaxError
				if !errors.As(err, &syntaxError) {
					t.Errorf("expected wrapped JSON syntax error, got %v", err)
				}
			}
		})
	}
}

func TestDescribeInstanceRequiredFields(t *testing.T) {
	t.Parallel()
	valid := map[string]string{
		"app_name": "Firecracker", "id": "example", "state": "Paused", "vmm_version": "1.18.0",
	}
	for field := range valid {
		t.Run(field, func(t *testing.T) {
			t.Parallel()
			response := make(map[string]string, len(valid)-1)
			for key, value := range valid {
				if key != field {
					response[key] = value
				}
			}
			body, err := json.Marshal(response)
			if err != nil {
				t.Fatal(err)
			}
			path := startUnixServer(t, func(w http.ResponseWriter, _ *http.Request) {
				sendBody(t, w, string(body))
			})
			got, err := newTestClient(t, path).DescribeInstance(t.Context())
			if err == nil || !strings.Contains(err.Error(), "missing or empty "+field) ||
				got != (firecracker.InstanceInfo{}) {
				t.Fatalf("instance = %+v, error = %v, want missing-field error for %s", got, err, field)
			}
		})
	}
}

func TestGetMMDSRaw(t *testing.T) {
	t.Parallel()
	cases := []struct{ name, body string }{
		{"object", `{"number":9007199254740993}`},
		{"array", `["example",9007199254740993]`},
		{"string", `"example"`},
		{"number", `9007199254740993`},
		{"boolean", `false`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			runEndpointCase(t, readCase(tc.name, "/mmds", tc.body,
				(*firecracker.Client).GetMMDSRaw, json.RawMessage(tc.body)))
		})
	}
}

func TestRejectsInvalidArgumentsBeforeSending(t *testing.T) {
	t.Parallel()
	path := startUnixServer(t, func(_ http.ResponseWriter, req *http.Request) {
		t.Errorf("invalid request reached server: %s %s", req.Method, req.RequestURI)
	})
	client := newTestClient(t, path)
	ctx := t.Context()
	for _, id := range []string{"", "a/b", "..", "a-b", "a?b", "#f", "%2F", "space here", "a\nb", "\xff"} {
		for _, err := range []error{
			client.PutDrive(ctx, firecracker.Drive{DriveID: id}),
			client.PatchPmem(ctx, firecracker.PmemPatch{ID: id}),
			client.DeleteNetworkInterface(ctx, id),
		} {
			if err == nil || !strings.Contains(err.Error(), "invalid device ID") {
				t.Errorf("device ID %q: expected local validation error, got %v", id, err)
			}
		}
	}
	for _, err := range []error{client.PutMMDS(ctx, nil), client.PatchMMDS(ctx, nil)} {
		if err == nil || !strings.Contains(err.Error(), "expected a JSON object") {
			t.Errorf("expected local MMDS validation error, got %v", err)
		}
	}
	err := client.PutMMDS(ctx, map[string]any{"invalid": make(chan int)})
	var typeError *json.UnsupportedTypeError
	if !errors.As(err, &typeError) {
		t.Errorf("expected local JSON encoding error, got %v", err)
	}
}

func TestUnicodeDeviceID(t *testing.T) {
	t.Parallel()
	runEndpointCase(t, writeCase("unicode drive", http.MethodPatch, "/drives/磁盘_1", `{"drive_id":"磁盘_1"}`,
		(*firecracker.Client).PatchDrive, firecracker.DrivePatch{DriveID: "磁盘_1"}))
}

func TestRedirectNotFollowed(t *testing.T) {
	t.Parallel()
	for _, location := range []string{"/elsewhere", "http://example.invalid/elsewhere", "%"} {
		t.Run(location, func(t *testing.T) {
			t.Parallel()
			var count atomic.Int32
			path := startUnixServer(t, func(w http.ResponseWriter, _ *http.Request) {
				if count.Add(1) != 1 {
					t.Error("redirect was followed")
				}
				w.Header().Set("Location", location)
				w.WriteHeader(http.StatusFound)
			})
			_, err := newTestClient(t, path).GetVersion(t.Context())
			assertAPIError(t, err, http.MethodGet, "/version", http.StatusFound, "Found")
			if got := count.Load(); got != 1 {
				t.Fatalf("expected one request, got %d", got)
			}
		})
	}
}

func TestContextCancellation(t *testing.T) {
	t.Parallel()
	started := make(chan struct{})
	path := startUnixServer(t, func(w http.ResponseWriter, req *http.Request) {
		w.WriteHeader(http.StatusOK)
		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Error(err)
		}
		close(started)
		<-req.Context().Done()
	})
	client := newTestClient(t, path, firecracker.WithTimeout(0))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := client.GetVersion(ctx)
		done <- err
	}()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("request did not start")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected cancellation, got %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("request did not stop")
	}
}

func TestTimeouts(t *testing.T) {
	t.Parallel()
	const limit = 100 * time.Millisecond
	for _, useOption := range []bool{true, false} {
		name := "context"
		if useOption {
			name = "client option"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			path := startUnixServer(t, func(_ http.ResponseWriter, req *http.Request) {
				<-req.Context().Done()
			})
			timeout := time.Duration(0)
			if useOption {
				timeout = limit
			}
			client := newTestClient(t, path, firecracker.WithTimeout(timeout))
			ctx, cancel := context.WithTimeout(t.Context(), limit)
			defer cancel()
			if useOption {
				ctx = t.Context()
			}
			_, err := client.GetVersion(ctx)
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("expected deadline error, got %v", err)
			}
		})
	}
}

func TestConcurrentReuseAndCloseIdleConnections(t *testing.T) {
	t.Parallel()
	ids := make(chan uint64, 24)
	path := startUnixServer(t, func(w http.ResponseWriter, req *http.Request) {
		id, ok := req.Context().Value(connectionIDKey{}).(uint64)
		if !ok {
			t.Error("request has no connection ID")
		}
		ids <- id
		sendBody(t, w, versionJSON)
	})
	client := newTestClient(t, path)
	checkVersion := func() {
		t.Helper()
		if version, err := client.GetVersion(t.Context()); err != nil || version.FirecrackerVersion != "1.18.0" {
			t.Fatalf("version = %+v, error = %v", version, err)
		}
	}
	checkVersion()
	first := <-ids
	checkVersion()
	if reused := <-ids; reused != first {
		t.Errorf("expected connection %d to be reused, got %d", first, reused)
	}
	client.CloseIdleConnections()
	checkVersion()
	if next := <-ids; next == first {
		t.Errorf("connection %d remained idle after close", next)
	}
	var group sync.WaitGroup
	for range 20 {
		group.Go(func() {
			version, err := client.GetVersion(t.Context())
			if err != nil || version.FirecrackerVersion != "1.18.0" {
				t.Errorf("version = %+v, error = %v", version, err)
			}
		})
	}
	group.Wait()
}

func TestWriteNotReplayedAfterServerDisconnect(t *testing.T) {
	t.Parallel()
	var writes atomic.Int32
	path := startUnixServer(t, func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			sendBody(t, w, versionJSON)
			return
		}
		writes.Add(1)
		if _, err := io.Copy(io.Discard, req.Body); err != nil {
			t.Error(err)
		}
		conn, _, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
	})
	client := newTestClient(t, path)
	if _, err := client.GetVersion(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := client.Start(t.Context()); err == nil || writes.Load() != 1 {
		t.Fatalf(
			"expected a single write that reports a transport error, got %d writes, error = %v",
			writes.Load(),
			err,
		)
	}
}

func TestErrorResponseReadTimeout(t *testing.T) {
	t.Parallel()
	path := startUnixServer(t, func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Length", "100")
		w.WriteHeader(http.StatusBadRequest)
		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Error(err)
		}
		<-req.Context().Done()
	})
	client := newTestClient(t, path, firecracker.WithTimeout(250*time.Millisecond))
	_, err := client.GetVersion(t.Context())
	assertAPIError(t, err, http.MethodGet, "/version", http.StatusBadRequest, "Bad Request")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("expected underlying deadline error, got %v", err)
	}
}

func TestLargeErrorResponseIsBounded(t *testing.T) {
	t.Parallel()
	const maxFaultBytes = 64 << 10
	path := startUnixServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		sendBody(t, w, strings.Repeat("x", maxFaultBytes+1))
	})
	_, err := newTestClient(t, path).GetVersion(t.Context())
	assertAPIError(
		t,
		err,
		http.MethodGet,
		"/version",
		http.StatusInternalServerError,
		strings.Repeat("x", maxFaultBytes),
	)
}
