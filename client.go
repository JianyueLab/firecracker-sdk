package firecracker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	defaultTimeout   = 30 * time.Second
	maxConnections   = 8
	maxErrorBodySize = 64 << 10
)

// Client sends requests to a single Firecracker API socket. It is safe for concurrent use after construction.
// Firecracker controls which operations are legal in the current VM state. A canceled request may still take effect.
type Client struct {
	transport *http.Transport
	timeout   time.Duration
}

type clientOptions struct {
	timeout time.Duration
}

// Option configures a Client at construction time.
type Option func(*clientOptions) error

// WithTimeout overrides the default 30-second timeout for a complete request, including response reads.
// Zero disables this timeout. A deadline on the request context still applies.
func WithTimeout(timeout time.Duration) Option {
	return func(options *clientOptions) error {
		if timeout < 0 {
			return errors.New("request timeout must not be negative")
		}
		options.timeout = timeout
		return nil
	}
}

// NewClient creates a client without contacting Firecracker. Relative socket paths are resolved immediately
// against the current working directory without cleaning the supplied path.
func NewClient(socketPath string, opts ...Option) (*Client, error) {
	if socketPath == "" || strings.ContainsRune(socketPath, 0) {
		return nil, errors.New("invalid Firecracker socket path")
	}
	if !filepath.IsAbs(socketPath) {
		workingDir, err := os.Getwd()
		if err != nil {
			return nil, fmt.Errorf("resolve Firecracker socket path: %w", err)
		}
		// Let the OS resolve symlinks and parent components in their original order.
		socketPath = strings.TrimRight(workingDir, string(filepath.Separator)) + string(filepath.Separator) + socketPath
	}

	options := clientOptions{timeout: defaultTimeout}
	for _, opt := range opts {
		if opt == nil {
			return nil, errors.New("nil Firecracker client option")
		}
		if err := opt(&options); err != nil {
			return nil, err
		}
	}

	dialer := &net.Dialer{}
	return &Client{
		timeout: options.timeout,
		transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return dialer.DialContext(ctx, "unix", socketPath)
			},
			MaxConnsPerHost:     maxConnections,
			MaxIdleConnsPerHost: maxConnections,
			IdleConnTimeout:     90 * time.Second,
			DisableCompression:  true,
		},
	}, nil
}

// CloseIdleConnections closes pooled connections without interrupting active requests or disabling the client.
func (c *Client) CloseIdleConnections() {
	c.transport.CloseIdleConnections()
}

// APIError reports an unexpected HTTP status returned by Firecracker.
type APIError struct {
	Method     string
	Path       string
	StatusCode int
	Message    string

	cause error
}

// Error returns the HTTP operation, status, and Firecracker fault message.
func (e *APIError) Error() string {
	return fmt.Sprintf("firecracker: %s %s: HTTP %d: %s", e.Method, e.Path, e.StatusCode, e.Message)
}

// Unwrap returns the underlying error, if any, from reading the fault response.
func (e *APIError) Unwrap() error {
	return e.cause
}

func newRequest(ctx context.Context, method, path string, payload any) (*http.Request, error) {
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("encode request: %w", err)
		}
		body = bytes.NewReader(encoded)
	}

	req, err := http.NewRequestWithContext(ctx, method, "http://localhost", body)
	if err != nil {
		return nil, err
	}
	// Firecracker parses the raw request target without percent-decoding resource IDs.
	// All paths are fixed or use a validated ID before reaching this method.
	req.URL = &url.URL{Scheme: "http", Host: "localhost", Path: path, Opaque: path}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
		req.GetBody = nil
	}
	return req, nil
}

func (c *Client) request(ctx context.Context, method, path string, payload, result any, expectedStatus int) error {
	req, err := newRequest(ctx, method, path, payload)
	if err != nil {
		return fmt.Errorf("firecracker: %s %s: %w", method, path, err)
	}
	if c.timeout > 0 {
		requestContext, cancel := context.WithTimeout(req.Context(), c.timeout)
		defer cancel()
		req = req.WithContext(requestContext)
	}

	// RoundTrip does not follow redirects. The SDK never resubmits a write that may have reached the server.
	resp, err := c.transport.RoundTrip(req)
	if err != nil {
		return fmt.Errorf("firecracker: %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != expectedStatus {
		return readAPIError(resp, method, path)
	}
	if result == nil {
		return nil
	}
	if err := decodeResponse(resp.Body, result); err != nil {
		return fmt.Errorf("firecracker: %s %s: decode response: %w", method, path, err)
	}
	return nil
}

func readAPIError(resp *http.Response, method, path string) *APIError {
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxErrorBodySize+1))
	if len(body) > maxErrorBodySize {
		body = body[:maxErrorBodySize]
	}

	var fault struct {
		FaultMessage string `json:"fault_message"`
		Error        string `json:"error"`
	}
	message := strings.TrimSpace(string(body))
	if err == nil && json.Unmarshal(body, &fault) == nil {
		if fault.FaultMessage != "" {
			message = fault.FaultMessage
		} else if fault.Error != "" {
			message = fault.Error
		}
	}
	if message == "" {
		message = http.StatusText(resp.StatusCode)
		if message == "" {
			message = "unexpected HTTP status"
		}
	}
	return &APIError{Method: method, Path: path, StatusCode: resp.StatusCode, Message: message, cause: err}
}

func decodeResponse(body io.Reader, result any) error {
	decoder := json.NewDecoder(body)
	decoder.UseNumber()
	if err := decoder.Decode(result); err != nil {
		return err
	}
	var trailing json.RawMessage
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err != nil {
			return err
		}
		return errors.New("unexpected additional JSON value")
	}
	return nil
}

func get[T any](ctx context.Context, c *Client, path string) (T, error) {
	var zero T
	var result *T
	if err := c.request(ctx, http.MethodGet, path, nil, &result, http.StatusOK); err != nil {
		return zero, err
	}
	if result == nil {
		return zero, fmt.Errorf("firecracker: GET %s: expected a JSON object, got null", path)
	}
	return *result, nil
}

func (c *Client) write(ctx context.Context, method, path string, payload any) error {
	return c.request(ctx, method, path, payload, nil, http.StatusNoContent)
}
