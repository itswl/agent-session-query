package server

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itswl/agent-session-query/internal/app"
	"github.com/itswl/agent-session-query/internal/fixture"
	"github.com/itswl/agent-session-query/internal/index"
)

// The audit's hardening, each under the check that used to let it through.

func TestStartupWarningsAreSaidLoudly(t *testing.T) {
	s, _, _ := build(t, Options{Host: "0.0.0.0", Token: token})
	warnings := strings.Join(s.startupWarnings(), "\n")
	if !strings.Contains(warnings, "cleartext") || !strings.Contains(warnings, "only 29 characters") {
		// token (the fixture) is 29 characters: short of the recommended 32, past the
		// floor of 16 New refuses below. Warned about, not refused.
		t.Errorf("warnings = %q", warnings)
	}
	loop, _, _ := build(t, Options{Token: "a-token-of-thirty-two-characters!"})
	for _, w := range loop.startupWarnings() {
		if strings.Contains(w, "cleartext") {
			t.Errorf("loopback with a proxy-less token warned of cleartext: %q", w)
		}
	}
	proxied, _, _ := build(t, Options{Host: "0.0.0.0", Token: "a-token-of-thirty-two-characters!", ProxyHeader: "X-Real-IP"})
	if len(proxied.startupWarnings()) != 0 {
		t.Errorf("behind a declared proxy, warnings = %v", proxied.startupWarnings())
	}
}

func TestEveryReplyStartsConfined(t *testing.T) {
	s, _, _ := build(t, Options{})
	rec := call{path: "/api/auth"}.do(s)
	if csp := rec.Header().Get("Content-Security-Policy"); !strings.HasPrefix(csp, "default-src 'none'") {
		t.Errorf("an API reply's CSP = %q, want the confined default", csp)
	}
	if rec.Header().Get("Permissions-Policy") == "" {
		t.Error("no Permissions-Policy on an API reply")
	}
	// The page's own policy still overrides the default (see TestPage).
	if rec := (call{path: "/"}).do(s); rec.Header().Get("Content-Security-Policy") != pageCSP {
		t.Errorf("the page's CSP = %q", rec.Header().Get("Content-Security-Policy"))
	}
}

func loginCookie(t *testing.T, s *Server, remote string, header map[string]string) string {
	t.Helper()
	h := map[string]string{}
	for k, v := range header {
		h[k] = v
	}
	rec := call{method: http.MethodPost, path: "/api/login", body: `{"token":"` + token + `"}`, header: h, remote: remote}.do(s)
	if rec.Code != http.StatusOK {
		t.Fatalf("login = %d %s", rec.Code, rec.Body)
	}
	cs := rec.Result().Cookies()
	if len(cs) != 1 {
		t.Fatalf("login cookies = %d", len(cs))
	}
	return cs[0].Name + "=" + cs[0].Value
}

func TestACookieFromAnotherOriginIsNotAPassword(t *testing.T) {
	s, _, _ := build(t, Options{Host: "0.0.0.0", Token: token, Origins: []string{"https://dash.example"}})
	cookie := loginCookie(t, s, "", nil)
	with := func(extra map[string]string) map[string]string {
		h := map[string]string{"Cookie": cookie}
		for k, v := range extra {
			h[k] = v
		}
		return h
	}
	if rec := (call{path: "/api/sessions", header: with(nil)}).do(s); rec.Code != http.StatusOK {
		t.Errorf("the cookie, no Origin = %d", rec.Code)
	}
	if rec := (call{path: "/api/sessions", header: with(map[string]string{"Origin": "http://127.0.0.1:7717"})}).do(s); rec.Code != http.StatusOK {
		t.Errorf("the cookie, same origin = %d", rec.Code)
	}
	// A listed origin is let through the guard to be answered, but its cookie is not
	// believed: it must bring the token itself.
	if rec := (call{path: "/api/sessions", header: with(map[string]string{"Origin": "https://dash.example"})}).do(s); rec.Code != http.StatusUnauthorized {
		t.Errorf("the cookie from a listed other origin = %d, want 401", rec.Code)
	}
	bearer := with(map[string]string{"Origin": "https://dash.example", "Authorization": "Bearer " + token})
	if rec := (call{path: "/api/sessions", header: bearer}).do(s); rec.Code != http.StatusOK {
		t.Errorf("the token from a listed other origin = %d", rec.Code)
	}
}

func TestACookieMadeMutationMustBeJSON(t *testing.T) {
	// As in keep_test.go: keeping writes under the app's own state directory.
	h := fixture.Write(t)
	cfg := h.Config(t)
	cfg.State = t.TempDir()
	a, err := app.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if _, err := a.Sync(t.Context(), index.SyncOptions{}); err != nil {
		t.Fatal(err)
	}
	s, err := New(a, Options{Page: page, Token: token})
	if err != nil {
		t.Fatal(err)
	}
	cookie := loginCookie(t, s, "", nil)
	path := "/api/sessions/claude/" + fixture.Alpha[:8] + "/keep"
	plain := map[string]string{"Cookie": cookie, "Content-Type": "text/plain"}
	if rec := (call{method: http.MethodPost, path: path, body: `{"keep":true}`, header: plain}).do(s); rec.Code != http.StatusUnsupportedMediaType {
		t.Errorf("a cookie keep sent as text = %d, want 415", rec.Code)
	}
	json := map[string]string{"Cookie": cookie, "Content-Type": "application/json; charset=utf-8"}
	if rec := (call{method: http.MethodPost, path: path, body: `{"keep":true}`, header: json}).do(s); rec.Code != http.StatusOK {
		t.Errorf("a cookie keep sent as JSON = %d %s", rec.Code, rec.Body)
	}
	// A bearer caller is a program: no content-type rule (its body still parsed).
	bearer := map[string]string{"Authorization": "Bearer " + token}
	if rec := (call{method: http.MethodPost, path: path, body: `{"keep":false}`, header: bearer}).do(s); rec.Code != http.StatusOK {
		t.Errorf("a bearer keep with no content type = %d %s", rec.Code, rec.Body)
	}
}

func TestLogoutRetiresEveryCookie(t *testing.T) {
	state := t.TempDir()
	s, _, _ := build(t, Options{Token: token, State: state})
	cookie := loginCookie(t, s, "", nil)
	if rec := (call{path: "/api/sessions", header: map[string]string{"Cookie": cookie}}).do(s); rec.Code != http.StatusOK {
		t.Fatalf("before logout = %d", rec.Code)
	}
	// An unauthenticated logout retires nothing.
	call{method: http.MethodPost, path: "/api/logout"}.do(s)
	if rec := (call{path: "/api/sessions", header: map[string]string{"Cookie": cookie}}).do(s); rec.Code != http.StatusOK {
		t.Errorf("after a bare logout = %d", rec.Code)
	}
	call{method: http.MethodPost, path: "/api/logout", header: map[string]string{"Cookie": cookie}}.do(s)
	if rec := (call{path: "/api/sessions", header: map[string]string{"Cookie": cookie}}).do(s); rec.Code != http.StatusUnauthorized {
		t.Errorf("the retired cookie = %d, want 401", rec.Code)
	}
	if _, err := os.Stat(filepath.Join(state, epochFile)); err != nil {
		t.Errorf("the epoch was not kept beside the secret: %v", err)
	}
	// Signing in again works, under the new epoch, and the old cookie stays retired.
	fresh := loginCookie(t, s, "", nil)
	if rec := (call{path: "/api/sessions", header: map[string]string{"Cookie": fresh}}).do(s); rec.Code != http.StatusOK {
		t.Errorf("signed in again = %d", rec.Code)
	}
	// A new server over the same state directory still retires the pre-logout cookie.
	s2, _, _ := build(t, Options{Token: token, State: state})
	if rec := (call{path: "/api/sessions", header: map[string]string{"Cookie": cookie}}).do(s2); rec.Code != http.StatusUnauthorized {
		t.Errorf("the retired cookie at a restarted server = %d", rec.Code)
	}
	if rec := (call{path: "/api/sessions", header: map[string]string{"Cookie": fresh}}).do(s2); rec.Code != http.StatusOK {
		t.Errorf("the new cookie at a restarted server = %d", rec.Code)
	}
}

func TestAForwardedProtoIsBelievedOnlyFromADeclaredProxy(t *testing.T) {
	header := map[string]string{"X-Forwarded-Proto": "https"}
	// secure signs in and then signs out, and reports the Secure flag of each cookie set.
	secure := func(opts Options, remote string) (login, logout bool) {
		s, _, _ := build(t, opts)
		h := map[string]string{}
		for k, v := range header {
			h[k] = v
		}
		rec := call{method: http.MethodPost, path: "/api/login", body: `{"token":"` + token + `"}`, header: h, remote: remote}.do(s)
		cs := rec.Result().Cookies()
		if len(cs) != 1 {
			t.Fatalf("login = %d %s", rec.Code, rec.Body)
		}
		login, h["Cookie"] = cs[0].Secure, cs[0].Name+"="+cs[0].Value
		if rec = (call{method: http.MethodPost, path: "/api/logout", header: h, remote: remote}).do(s); rec.Code != http.StatusOK {
			t.Fatalf("logout = %d %s", rec.Code, rec.Body)
		}
		if cs = rec.Result().Cookies(); len(cs) != 1 {
			t.Fatalf("logout cookies = %d", len(cs))
		}
		return login, cs[0].Secure
	}
	// A proxy is not always next door: in a container it connects from the bridge's
	// address, behind a proxy on another host from that network's.
	for _, remote := range []string{"127.0.0.1:50000", "192.168.215.1:40000", "198.51.100.7:40000"} {
		if login, logout := secure(Options{Token: token, ProxyHeader: "X-Forwarded-For"}, remote); !login || !logout {
			t.Errorf("a declared proxy connecting from %s says https: cookies Secure = %t, %t", remote, login, logout)
		}
	}
	for _, remote := range []string{"127.0.0.1:50000", "198.51.100.7:40000"} {
		if login, logout := secure(Options{Token: token}, remote); login || logout {
			t.Errorf("no proxy declared: a forwarded proto from %s made the cookies Secure = %t, %t", remote, login, logout)
		}
	}
}

func TestALiveDirectoryServesOnlyThePagesOwnFiles(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"index.html":     "<!doctype html><title>asq</title>",
		"app.js":         "export {}",
		"notes.txt":      "not the page",
		"secret.json":    "{}",
		".env":           "TOKEN=x",
		".hidden/app.js": "export const hid = 1",
		"js/.secret.js":  "export const hid = 2",
		"js/ok.mjs":      "export const ok = 1",
		"sub/data.json":  "{}",
		"sub/notes.md":   "not the page",
	} {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s, _, _ := build(t, Options{Page: os.DirFS(dir), Live: true})
	for path, want := range map[string]int{
		"/":               http.StatusOK,
		"/app.js":         http.StatusOK,
		"/js/ok.mjs":      http.StatusOK,
		"/notes.txt":      http.StatusNotFound,
		"/secret.json":    http.StatusNotFound,
		"/.env":           http.StatusNotFound,
		"/.hidden/app.js": http.StatusNotFound,
		"/js/.secret.js":  http.StatusNotFound,
		"/sub/data.json":  http.StatusNotFound,
		"/sub/notes.md":   http.StatusNotFound,
		"/missing.js":     http.StatusNotFound,
	} {
		if rec := (call{path: path}).do(s); rec.Code != want {
			t.Errorf("live %s = %d, want %d", path, rec.Code, want)
		}
	}
	// A deep link is still the page.
	if rec := (call{path: "/s/claude/x"}).do(s); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<title>asq</title>") {
		t.Errorf("a live deep link = %d %s", rec.Code, rec.Body)
	}
}
