package cli

import (
	"io"
	"strings"
	"testing"
)

// A dry run at a terminal says what it would send and how to read the requests, rather than
// pouring out lines of JSON hundreds of kilobytes long; asked for JSON, or piped, it prints
// the requests.
func TestADryRunAtATerminalSaysWhatItWouldSend(t *testing.T) {
	h, indexPath := setup(t)
	defer func(was func(io.Writer) bool) { toTerminal = was }(toTerminal)
	toTerminal = func(io.Writer) bool { return true }

	out, errs, code := asq(t, h, indexPath, "otel", "--dry-run", "--since", "all")
	if code != 0 || out != "" || !strings.Contains(errs, "would send ") || !strings.Contains(errs, "pipe them to jq or to a file") {
		t.Errorf("a dry run at a terminal: exit %d\n%s%s", code, out, errs)
	}
	out, errs, code = asq(t, h, indexPath, "otel", "--dry-run", "--since", "all", "--json")
	if code != 0 || !strings.Contains(out, `"resourceSpans"`) || strings.Contains(errs, "pipe them") {
		t.Errorf("a dry run at a terminal, asked for JSON: exit %d\n%.300s%s", code, out, errs)
	}
	toTerminal = func(io.Writer) bool { return false }
	out, errs, code = asq(t, h, indexPath, "otel", "--dry-run", "--since", "all")
	if code != 0 || !strings.Contains(out, `"resourceSpans"`) || strings.Contains(errs, "pipe them") {
		t.Errorf("a dry run into a pipe: exit %d\n%.300s%s", code, out, errs)
	}
}

func TestCollectorValidationDoesNotEchoSecrets(t *testing.T) {
	// A malformed --header is not quoted back: its tail may be the secret meant as value.
	_, _, err := collector("", []string{"AuthorizationBasic-abc123"})
	if err == nil || strings.Contains(err.Error(), "abc123") {
		t.Fatalf("malformed header error: %v", err)
	}
	// LANGFUSE_HOST needs a scheme, and https off loopback, when keys are set.
	t.Setenv("LANGFUSE_PUBLIC_KEY", "pk")
	t.Setenv("LANGFUSE_SECRET_KEY", "sk")
	t.Setenv("LANGFUSE_HOST", "cloud.langfuse.com")
	if _, _, err := collector("", nil); err == nil || !strings.Contains(err.Error(), "scheme") {
		t.Fatalf("schemeless LANGFUSE_HOST: %v", err)
	}
	t.Setenv("LANGFUSE_HOST", "http://langfuse.example.com")
	if _, _, err := collector("", nil); err == nil || !strings.Contains(err.Error(), "unencrypted") {
		t.Fatalf("plain-HTTP LANGFUSE_HOST: %v", err)
	}
	t.Setenv("LANGFUSE_HOST", "http://127.0.0.1:3000")
	if ep, _, err := collector("", nil); err != nil || ep != "http://127.0.0.1:3000/api/public/otel" {
		t.Fatalf("loopback LANGFUSE_HOST: %q, %v", ep, err)
	}
	// Userinfo is stripped from a bad endpoint echoed in an error.
	if _, _, err := collector("ftp://user:hunter2@collector.example", nil); err == nil || strings.Contains(err.Error(), "hunter2") {
		t.Fatalf("endpoint error echoes userinfo: %v", err)
	}
}
