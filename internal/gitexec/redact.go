package gitexec

import (
	"encoding/base64"
	"net/url"
	"strings"
)

// RedactSecrets replaces all non-empty secret strings (including URL-escaped variants)
// with "***" before any log line or error message leaves gitexec.
func RedactSecrets(input string, secrets []string) string {
	if input == "" || len(secrets) == 0 {
		return input
	}
	out := input
	for _, s := range secrets {
		if s == "" {
			continue
		}
		out = strings.ReplaceAll(out, s, "***")
		if qe := url.QueryEscape(s); qe != "" && qe != s {
			out = strings.ReplaceAll(out, qe, "***")
		}
		if pe := url.PathEscape(s); pe != "" && pe != s {
			out = strings.ReplaceAll(out, pe, "***")
		}
	}
	return out
}

// BuildHTTPSAuthEnv injects ephemeral Git HTTPS Basic Auth via GIT_CONFIG_* environment
// variables without ever touching .git/config or triggering macOS Keychain prompts.
// Returns the updated environment slice and all secret values to redact from logs.
func BuildHTTPSAuthEnv(baseEnv []string, host, username, token string) (env []string, secrets []string) {
	out := stripEnvPrefixes(baseEnv, "GIT_TERMINAL_PROMPT=", "GIT_CONFIG_COUNT=", "GIT_CONFIG_KEY_", "GIT_CONFIG_VALUE_")
	out = append(out, "GIT_TERMINAL_PROMPT=0")

	token = strings.TrimSpace(token)
	if token == "" {
		return out, nil
	}

	user := strings.TrimSpace(username)
	if user == "" {
		user = "x-access-token"
	}
	rawPair := user + ":" + token
	b64 := base64.StdEncoding.EncodeToString([]byte(rawPair))

	headerKey := "http.extraHeader"
	if h := strings.TrimSpace(host); h != "" {
		headerKey = "http.https://" + h + "/.extraHeader"
	}

	out = append(out,
		"GIT_CONFIG_COUNT=2",
		"GIT_CONFIG_KEY_0=credential.helper",
		"GIT_CONFIG_VALUE_0=",
		"GIT_CONFIG_KEY_1="+headerKey,
		"GIT_CONFIG_VALUE_1=Authorization: Basic "+b64,
	)

	secrets = []string{token, b64, rawPair}
	return out, secrets
}

func stripEnvPrefixes(base []string, prefixes ...string) []string {
	out := make([]string, 0, len(base))
	for _, entry := range base {
		skip := false
		for _, p := range prefixes {
			if strings.HasPrefix(entry, p) {
				skip = true
				break
			}
		}
		if !skip {
			out = append(out, entry)
		}
	}
	return out
}
