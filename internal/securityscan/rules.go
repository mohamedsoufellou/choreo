package securityscan

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/mohamedsoufellou/choreo/internal/networklog"
)

var (
	tokenInQueryRe = regexp.MustCompile(`(?i)([?&])(token|api[_-]?key|access[_-]?token|auth|password|secret)=`)
	jwtRe          = regexp.MustCompile(`eyJ[A-Za-z0-9_-]+\.eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+`)
	ccRe           = regexp.MustCompile(`\b(?:\d[ -]*?){13,19}\b`)
	sqlErrRe       = regexp.MustCompile(`(?i)(sql syntax|mysql_|pg_query|sqlite_error|ORA-\d{5})`)
	stackRe        = regexp.MustCompile(`(?i)(stack trace|traceback|at \w+\.\w+\()`)
)

// Scan runs tier-1 static checks on a completed network entry.
func Scan(entry networklog.Entry) []Finding {
	if entry.Failed || entry.Method == "CONNECT" {
		return nil
	}
	var out []Finding
	out = append(out, transportRules(entry)...)
	out = append(out, headerRules(entry)...)
	out = append(out, secretRules(entry)...)
	out = append(out, responseRules(entry)...)
	out = append(out, apiPatternRules(entry)...)
	return out
}

func transportRules(entry networklog.Entry) []Finding {
	if strings.HasPrefix(strings.ToLower(entry.URL), "http://") {
		return []Finding{newFinding(
			entry.ID, "transport", SeverityHigh,
			"Cleartext HTTP",
			"Request sent over unencrypted HTTP.",
			entry.URL,
			"Use HTTPS for all API traffic.",
		)}
	}
	return nil
}

func headerRules(entry networklog.Entry) []Finding {
	var out []Finding
	if acao, ok := entry.ResponseHeaders["Access-Control-Allow-Origin"]; ok && acao == "*" {
		out = append(out, newFinding(
			entry.ID, "cors", SeverityMedium,
			"Permissive CORS",
			"Response allows any origin via Access-Control-Allow-Origin: *.",
			"Access-Control-Allow-Origin: *",
			"Restrict CORS to trusted origins.",
		))
	}
	if entry.Status >= 200 && entry.Status < 400 {
		if _, ok := entry.ResponseHeaders["Strict-Transport-Security"]; !ok && strings.HasPrefix(strings.ToLower(entry.URL), "https://") {
			out = append(out, newFinding(
				entry.ID, "headers", SeverityLow,
				"Missing HSTS",
				"HTTPS response lacks Strict-Transport-Security header.",
				entry.URL,
				"Add HSTS to prevent downgrade attacks.",
			))
		}
		if ct := strings.ToLower(entry.ResponseHeaders["Content-Type"]); strings.Contains(ct, "json") || strings.Contains(ct, "html") {
			if _, ok := entry.ResponseHeaders["X-Content-Type-Options"]; !ok {
				out = append(out, newFinding(
					entry.ID, "headers", SeverityLow,
					"Missing X-Content-Type-Options",
					"Response lacks nosniff protection.",
					"Content-Type: "+entry.ResponseHeaders["Content-Type"],
					"Set X-Content-Type-Options: nosniff.",
				))
			}
		}
	}
	for k, v := range entry.ResponseHeaders {
		if strings.EqualFold(k, "Set-Cookie") {
			lower := strings.ToLower(v)
			if !strings.Contains(lower, "secure") {
				out = append(out, newFinding(
					entry.ID, "cookies", SeverityMedium,
					"Cookie missing Secure flag",
					"Set-Cookie does not include the Secure attribute.",
					v,
					"Add Secure to cookies sent over HTTPS.",
				))
			}
			if !strings.Contains(lower, "httponly") {
				out = append(out, newFinding(
					entry.ID, "cookies", SeverityMedium,
					"Cookie missing HttpOnly flag",
					"Set-Cookie does not include HttpOnly.",
					v,
					"Add HttpOnly to reduce XSS cookie theft risk.",
				))
			}
		}
	}
	return out
}

func secretRules(entry networklog.Entry) []Finding {
	var out []Finding
	if tokenInQueryRe.MatchString(entry.URL) {
		out = append(out, newFinding(
			entry.ID, "secrets", SeverityHigh,
			"Sensitive value in URL",
			"Query string appears to contain a token, API key, or password.",
			entry.URL,
			"Move credentials to headers or request body.",
		))
	}
	if auth := entry.RequestHeaders["Authorization"]; auth != "" {
		if strings.HasPrefix(strings.ToLower(auth), "basic ") {
			out = append(out, newFinding(
				entry.ID, "auth", SeverityMedium,
				"Basic authentication",
				"Request uses Basic auth which encodes credentials in base64 (not encrypted).",
				"Authorization: Basic …",
				"Prefer Bearer tokens over HTTPS or stronger auth schemes.",
			))
		}
	}
	if jwtRe.MatchString(entry.RequestBody) || jwtRe.MatchString(entry.ResponseBody) {
		out = append(out, newFinding(
			entry.ID, "secrets", SeverityMedium,
			"JWT in request/response body",
			"A JSON Web Token was found in the captured body.",
			"JWT pattern matched",
			"Avoid exposing long-lived tokens in responses; use short-lived tokens.",
		))
	}
	return out
}

func responseRules(entry networklog.Entry) []Finding {
	var out []Finding
	body := entry.ResponseBody
	if body == "" {
		return nil
	}
	if entry.Status >= 400 {
		if sqlErrRe.MatchString(body) {
			out = append(out, newFinding(
				entry.ID, "disclosure", SeverityHigh,
				"SQL error in response",
				"Error response exposes database/SQL details.",
				truncateEvidence(body, 200),
				"Return generic errors to clients; log details server-side.",
			))
		}
		if stackRe.MatchString(body) {
			out = append(out, newFinding(
				entry.ID, "disclosure", SeverityHigh,
				"Stack trace in response",
				"Error response includes a stack trace or traceback.",
				truncateEvidence(body, 200),
				"Disable verbose errors in production.",
			))
		}
	}
	if ccRe.MatchString(body) {
		out = append(out, newFinding(
			entry.ID, "secrets", SeverityCritical,
			"Possible payment card data in response",
			"Response body matches a credit-card number pattern.",
			truncateEvidence(body, 120),
			"Never return full PAN/CVV; tokenize payment data.",
		))
	}
	return out
}

func apiPatternRules(entry networklog.Entry) []Finding {
	var out []Finding
	u, err := url.Parse(entry.URL)
	if err != nil {
		return nil
	}
	path := strings.ToLower(u.Path)
	if strings.Contains(path, "graphql") && strings.Contains(strings.ToLower(entry.RequestBody), "introspection") {
		out = append(out, newFinding(
			entry.ID, "api", SeverityMedium,
			"GraphQL introspection",
			"Request may query GraphQL schema introspection.",
			entry.RequestBody,
			"Disable introspection in production.",
		))
	}
	for _, seg := range []string{"/admin", "/debug", "/internal", "/actuator"} {
		if strings.Contains(path, seg) {
			out = append(out, newFinding(
				entry.ID, "api", SeverityMedium,
				"Sensitive path segment",
				"URL path contains a potentially privileged segment.",
				path,
				"Protect admin/debug endpoints with strong auth and network controls.",
			))
			break
		}
	}
	return out
}

func truncateEvidence(s string, max int) string {
	s = strings.TrimSpace(s)
	if len(s) <= max {
		return s
	}
	return s[:max] + "…"
}
