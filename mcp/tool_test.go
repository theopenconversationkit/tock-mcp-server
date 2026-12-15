package mcp

import "testing"

func TestSanitizeHeaders(t *testing.T) {
	headers := map[string]string{
		"X-Toki-Filter":       "category:faq",
		"Authorization":       "Bearer secret",
		"cookie":              "session=secret",
		"X-Api-Key":           "secret-key",
		"Proxy-Authorization": "Basic secret",
	}

	got := sanitizeHeaders(headers)

	if got["X-Toki-Filter"] != "category:faq" {
		t.Fatalf("expected non-sensitive header preserved, got %q", got["X-Toki-Filter"])
	}
	for _, name := range []string{"Authorization", "cookie", "X-Api-Key", "Proxy-Authorization"} {
		if got[name] != "[REDACTED]" {
			t.Fatalf("expected %q to be redacted, got %q", name, got[name])
		}
	}
	if sanitizeHeaders(nil) != nil {
		t.Fatalf("expected nil map for nil input")
	}
}
