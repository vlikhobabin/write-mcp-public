// Package aidatawrite is the direct, fixed-route HTTP transport for the
// AIDataWrite custom HTTP service.
//
// There is exactly one request per tool call: no retry, no redirect following,
// no environment proxy discovery, and no fallback route or profile. A service
// JSON response is returned as the MCP result; local/transport failures become
// LocalError values that never include credentials or arbitrary upstream text.
package aidatawrite

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"write-mcp-for-1c/internal/config"
)

const (
	PingPath = "/ping/"
	InfoPath = "/info/"

	ServiceName = "ai-data-write"

	maxResponseBytes = 1 << 20
)

// LocalError is a transport, argument, or protocol failure without a service
// JSON envelope.
type LocalError struct {
	ErrorKind  string
	Message    string
	HTTPStatus *int
	Details    map[string]any
}

// Error implements error.
func (e *LocalError) Error() string { return e.Message }

// Envelope is the contract-shaped local error object returned to MCP callers.
type Envelope struct {
	OK         bool           `json:"ok"`
	ErrorKind  string         `json:"error_kind"`
	Message    string         `json:"message"`
	HTTPStatus *int           `json:"http_status"`
	Details    map[string]any `json:"details"`
}

// Envelope returns the contract-shaped local error object.
func (e *LocalError) Envelope() Envelope {
	details := e.Details
	if details == nil {
		details = map[string]any{}
	}
	return Envelope{
		OK:         false,
		ErrorKind:  e.ErrorKind,
		Message:    e.Message,
		HTTPStatus: e.HTTPStatus,
		Details:    details,
	}
}

// Client is a bounded synchronous client for the fixed AIDataWrite routes.
type Client struct {
	baseURL    string
	username   string
	password   string
	httpClient *http.Client
}

// New builds a client for one explicit connection. No request is sent here.
func New(settings config.Settings) *Client {
	transport := &http.Transport{
		// Never discover proxy settings from the environment.
		Proxy:             nil,
		DisableKeepAlives: true,
		TLSClientConfig: &tls.Config{
			// Verification is on unless the operator explicitly selected the
			// local diagnostic contour.
			InsecureSkipVerify: !settings.VerifyTLS,
		},
	}
	return &Client{
		baseURL:  settings.BaseURL,
		username: settings.Username,
		password: settings.Password,
		httpClient: &http.Client{
			Transport: transport,
			Timeout:   settings.Timeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				// Surface a 3xx response as the service result instead of
				// following it.
				return http.ErrUseLastResponse
			},
		},
	}
}

// rawResponse is one bounded HTTP response before any route-specific decoding.
type rawResponse struct {
	status int
	header http.Header
	body   []byte
}

// do sends exactly one request. It never retries and never follows redirects.
// A non-2xx response is returned as data so each route can distinguish a
// structured service envelope from an unconfirmed/proxy response.
func (c *Client) do(
	ctx context.Context,
	method, path string,
	body []byte,
	correlationID string,
) (*rawResponse, *LocalError) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	request, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return nil, &LocalError{
			ErrorKind: "request_build_error",
			Message:   "Could not build the AIDataWrite request.",
		}
	}
	request.SetBasicAuth(c.username, c.password)
	request.Header.Set("Accept", "application/json")
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if correlationID != "" {
		request.Header.Set("X-Correlation-Id", correlationID)
	}

	response, err := c.httpClient.Do(request)
	if err != nil {
		return nil, &LocalError{
			ErrorKind: "transport_error",
			Message:   "The AIDataWrite request did not complete.",
			Details:   map[string]any{"cause": transportCause(err)},
		}
	}
	defer response.Body.Close()

	payload, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		return nil, &LocalError{
			ErrorKind:  "transport_error",
			Message:    "The AIDataWrite response body could not be read.",
			HTTPStatus: intPointer(response.StatusCode),
		}
	}
	if len(payload) > maxResponseBytes {
		return nil, &LocalError{
			ErrorKind:  "response_too_large",
			Message:    "The AIDataWrite response exceeds the local limit.",
			HTTPStatus: intPointer(response.StatusCode),
		}
	}
	return &rawResponse{
		status: response.StatusCode,
		header: response.Header,
		body:   payload,
	}, nil
}

// Get sends one fixed GET request and returns either the service JSON value or
// a local error.
func (c *Client) Get(ctx context.Context, path string) (any, *LocalError) {
	response, localError := c.do(ctx, http.MethodGet, path, nil, "")
	if localError != nil {
		return nil, localError
	}
	if response.status < 200 || response.status >= 300 {
		return nil, serviceError(response.status, response.body)
	}
	object, ok := decodeJSONObject(response.body)
	if !ok {
		return nil, &LocalError{
			ErrorKind:  "invalid_response",
			Message:    "AIDataWrite returned a non-JSON response.",
			HTTPStatus: intPointer(response.status),
		}
	}
	service, _ := object["service"].(string)
	if service != ServiceName {
		return nil, &LocalError{
			ErrorKind:  "unexpected_service",
			Message:    "The response is not from the configured AIDataWrite service.",
			HTTPStatus: intPointer(response.status),
		}
	}
	payload, localError := sanitizePayload(object)
	if localError == nil && path == InfoPath {
		copyDiscovery(payload.(map[string]any), object)
	}
	return payload, localError
}

// Ping checks service availability through GET /ping/.
func (c *Client) Ping(ctx context.Context) (any, *LocalError) {
	return c.Get(ctx, PingPath)
}

// Info reads service metadata through GET /info/.
func (c *Client) Info(ctx context.Context) (any, *LocalError) {
	return c.Get(ctx, InfoPath)
}

func serviceError(status int, body []byte) *LocalError {
	if status == http.StatusUnauthorized {
		return &LocalError{
			ErrorKind:  "unauthorized",
			Message:    "AIDataWrite authentication failed.",
			HTTPStatus: intPointer(status),
		}
	}
	if status == http.StatusForbidden {
		return &LocalError{
			ErrorKind:  "forbidden",
			Message:    "AIDataWrite permission denied.",
			HTTPStatus: intPointer(status),
		}
	}
	var envelope struct {
		Code string `json:"code"`
	}
	if json.Unmarshal(body, &envelope) == nil && envelope.Code != "" {
		return &LocalError{
			ErrorKind:  safeErrorKind(envelope.Code),
			Message:    safeErrorMessage(envelope.Code),
			HTTPStatus: intPointer(status),
		}
	}
	return &LocalError{
		ErrorKind:  "http_error",
		Message:    fmt.Sprintf("AIDataWrite returned HTTP %d.", status),
		HTTPStatus: intPointer(status),
	}
}

func safeErrorKind(code string) string {
	switch code {
	case "invalid_request", "invalid_json", "invalid_parameter",
		"request_too_large", "response_limit_exceeded",
		"operation_not_allowed", "write_disabled", "internal_error":
		return code
	default:
		return "service_error"
	}
}

func safeErrorMessage(code string) string {
	switch code {
	case "invalid_request", "invalid_json", "invalid_parameter":
		return "AIDataWrite rejected the request as invalid."
	case "request_too_large", "response_limit_exceeded":
		return "The AIDataWrite request or response exceeds a configured limit."
	case "operation_not_allowed", "write_disabled":
		return "The requested AIDataWrite operation is not allowed."
	case "internal_error":
		return "AIDataWrite reported an internal error."
	default:
		return "AIDataWrite rejected the request."
	}
}

func transportCause(err error) string {
	if err == nil {
		return "unknown"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	if errors.Is(err, context.Canceled) {
		return "canceled"
	}
	// Do not copy arbitrary upstream text into the MCP result.
	return "network_or_timeout"
}

func intPointer(value int) *int { return &value }
