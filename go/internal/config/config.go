// Package config loads the documented process-environment settings for the
// standalone write-mcp server.
//
// The product has exactly one AIDataWrite connection and no discovery, profile
// selection, .env loading, compatibility aliases, or fallback. Settings are read
// from the process environment only; loading them opens no network connection
// and creates no directory.
package config

import (
	"fmt"
	"math"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	BaseURLEnv     = "WRITE_MCP_FOR_1C_HTTP_SERVICE_BASE_URL"
	UsernameEnv    = "WRITE_MCP_FOR_1C_HTTP_SERVICE_USERNAME"
	PasswordEnv    = "WRITE_MCP_FOR_1C_HTTP_SERVICE_PASSWORD"
	VerifyTLSEnv   = "WRITE_MCP_FOR_1C_VERIFY_TLS"
	TimeoutEnv     = "WRITE_MCP_FOR_1C_HTTP_TIMEOUT_SECONDS"
	EnableApplyEnv = "WRITE_MCP_FOR_1C_ENABLE_APPLY"

	DefaultTimeoutSeconds = 60.0

	// A time.Duration is a signed 64-bit nanosecond count. Keep the parsed
	// value in [1, 2^63) so neither rounding to zero nor overflow can pass.
	maxDurationNanoseconds = 1 << 63
)

// Settings is one resolved AIDataWrite connection. Password is never included
// in String.
type Settings struct {
	BaseURL     string
	Username    string
	Password    string
	VerifyTLS   bool
	Timeout     time.Duration
	EnableApply bool
}

// String redacts the password so accidental diagnostics never echo it.
func (s Settings) String() string {
	return fmt.Sprintf(
		"Settings{BaseURL:%q, Username:%q, Password:<redacted>, VerifyTLS:%t, Timeout:%s, EnableApply:%t}",
		s.BaseURL, s.Username, s.VerifyTLS, s.Timeout, s.EnableApply,
	)
}

// Load reads settings from an os.Environ-shaped slice. Only the three required
// variables are mandatory; optional values use the documented defaults. The
// password may be explicitly empty only when the base URL host is loopback
// (localhost or a literal loopback IP, without DNS resolution); an absent
// password remains an error for every host.
func Load(environ []string) (Settings, error) {
	env := make(map[string]string, len(environ))
	for _, entry := range environ {
		key, value, ok := strings.Cut(entry, "=")
		if ok {
			env[key] = value
		}
	}

	baseURL, err := required(env, BaseURLEnv)
	if err != nil {
		return Settings{}, err
	}
	baseURL = strings.TrimSpace(baseURL)
	username, err := required(env, UsernameEnv)
	if err != nil {
		return Settings{}, err
	}
	password, err := required(env, PasswordEnv)
	if err != nil {
		return Settings{}, err
	}
	verifyTLS, err := parseBoolean(env, VerifyTLSEnv, true)
	if err != nil {
		return Settings{}, err
	}
	timeout, err := parseTimeout(env)
	if err != nil {
		return Settings{}, err
	}
	enableApply, err := parseBoolean(env, EnableApplyEnv, false)
	if err != nil {
		return Settings{}, err
	}
	loopback, err := validateBaseURL(baseURL, verifyTLS)
	if err != nil {
		return Settings{}, err
	}
	if password == "" && !loopback {
		return Settings{}, fmt.Errorf(
			"%s must not be empty unless %s host is loopback.",
			PasswordEnv, BaseURLEnv,
		)
	}
	if username == "" {
		return Settings{}, fmt.Errorf("%s must not be empty.", UsernameEnv)
	}
	return Settings{
		BaseURL:     baseURL,
		Username:    username,
		Password:    password,
		VerifyTLS:   verifyTLS,
		Timeout:     timeout,
		EnableApply: enableApply,
	}, nil
}

func required(env map[string]string, name string) (string, error) {
	value, ok := env[name]
	if !ok {
		return "", fmt.Errorf("missing required environment variable: %s", name)
	}
	return value, nil
}

// validateBaseURL checks the fixed publication URL and reports whether its
// host is loopback (localhost or a literal loopback IP), without DNS resolution.
func validateBaseURL(baseURL string, verifyTLS bool) (bool, error) {
	if baseURL == "" || strings.HasSuffix(baseURL, "/") {
		return false, fmt.Errorf(
			"%s must be the publication base including the service root and must not end with '/'.",
			BaseURLEnv,
		)
	}
	if strings.ContainsAny(baseURL, "?#") {
		return false, fmt.Errorf("%s must not contain a query or fragment delimiter.", BaseURLEnv)
	}
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return false, fmt.Errorf("%s is not a valid absolute http(s) URL.", BaseURLEnv)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return false, fmt.Errorf(
			"%s must be an absolute http(s) URL without userinfo, query, or fragment.",
			BaseURLEnv,
		)
	}
	if parsed.Host == "" || parsed.Hostname() == "" {
		return false, fmt.Errorf(
			"%s must be an absolute http(s) URL without userinfo, query, or fragment.",
			BaseURLEnv,
		)
	}
	if parsed.User != nil {
		return false, fmt.Errorf(
			"%s must not contain userinfo and must use a valid port.",
			BaseURLEnv,
		)
	}
	if port := parsed.Port(); port != "" {
		number, err := strconv.Atoi(port)
		if err != nil || number <= 0 || number >= 65536 {
			return false, fmt.Errorf(
				"%s must not contain userinfo and must use a valid port.",
				BaseURLEnv,
			)
		}
	}
	loopback := isLoopbackHost(parsed.Hostname())
	if parsed.Scheme == "http" && !loopback {
		return false, fmt.Errorf(
			"%s must use https outside loopback; plain http is allowed only for a local diagnostic contour.",
			BaseURLEnv,
		)
	}
	if !verifyTLS && !loopback {
		return false, fmt.Errorf(
			"%s=false is allowed only for a loopback diagnostic contour.",
			VerifyTLSEnv,
		)
	}
	if !strings.HasSuffix(parsed.Path, "/hs/ai-data-write") {
		return false, fmt.Errorf(
			"%s must include the /hs/ai-data-write service root.",
			BaseURLEnv,
		)
	}
	return loopback, nil
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	address := net.ParseIP(host)
	return address != nil && address.IsLoopback()
}

func parseBoolean(env map[string]string, name string, fallback bool) (bool, error) {
	raw, ok := env[name]
	if !ok {
		return fallback, nil
	}
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on":
		return true, nil
	case "0", "false", "no", "off":
		return false, nil
	}
	return false, fmt.Errorf("%s must be one of true/false, 1/0, yes/no, or on/off.", name)
}

func parseTimeout(env map[string]string) (time.Duration, error) {
	raw, ok := env[TimeoutEnv]
	if !ok {
		return time.Duration(DefaultTimeoutSeconds * float64(time.Second)), nil
	}
	seconds, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds <= 0 {
		return 0, fmt.Errorf("%s must be a positive number.", TimeoutEnv)
	}
	nanoseconds := seconds * float64(time.Second)
	if nanoseconds < 1 || nanoseconds >= maxDurationNanoseconds {
		return 0, fmt.Errorf("%s must be a positive number.", TimeoutEnv)
	}
	return time.Duration(nanoseconds), nil
}
