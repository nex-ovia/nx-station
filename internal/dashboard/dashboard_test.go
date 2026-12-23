package dashboard

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nex-ovia/nx-station/internal/session"
)

func TestHandler(t *testing.T) {
	const id = "aaaaaaaa-0000-4000-8000-000000000001"
	resumed := 0
	pass := filepath.Join(t.TempDir(), "p")
	if err := SavePasscode(pass, "short"); err == nil {
		t.Fatal("short passcode accepted")
	}
	if err := SavePasscode(pass, "correct horse"); err != nil {
		t.Fatal(err)
	}
	stopped := ""
	h := Handler(Config{
		Passcode:   pass,
		Stations:   func() ([]Station, error) { return []Station{{Spec: "a"}}, nil },
		StationAct: func(spec string, _ bool) (string, error) { stopped = spec; return "ok", nil },
		Allow:      []string{"me@x"},
		Hosts:      []string{"mac.ts.net"},
		Models:     map[string][]string{"echo": {"echo", "aaaaaaaa, ffffffff"}},
		List:       func() ([]session.Session, error) { return []session.Session{{ID: id}}, nil },
		Resume:     func(session.Session, bool) (session.Result, error) { resumed++; return session.Result{}, nil },
	})
	var cookie string
	do := func(method, path, body, login, host, origin string) (int, string) {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Host = host
		r.Header.Set("Tailscale-User-Login", login)
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Nx", "1")
		r.Header.Set("Cookie", cookie)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if c := w.Result().Cookies(); len(c) > 0 {
			cookie = c[0].Name + "=" + c[0].Value
		}
		return w.Code, w.Body.String()
	}
	const me, host, origin = "me@x", "mac.ts.net", "https://mac.ts.net"
	body := `{"id":"` + id + `"}`
	for name, c := range map[string][4]string{
		"no login":    {body, "", host, origin},
		"other login": {body, "you@x", host, origin},
		"rebinding":   {body, me, "evil.example", "https://evil.example"},
		"cross-site":  {body, me, host, "https://evil.example"},
	} {
		if code, _ := do("POST", "/api/resume", c[0], c[1], c[2], c[3]); code != http.StatusForbidden {
			t.Errorf("%s: %d", name, code)
		}
	}
	if code, _ := do("POST", "/api/resume", body, me, host, origin); code != http.StatusUnauthorized || resumed != 0 {
		t.Fatalf("locked resume: %d", code)
	}
	if code, _ := do("POST", "/api/unlock", `{"passcode":"wrong one"}`, me, host, origin); code != http.StatusBadRequest || cookie != "" {
		t.Fatalf("wrong passcode: %d", code)
	}
	if code, out := do("POST", "/api/unlock", `{"passcode":"correct horse"}`, me, host, origin); code != http.StatusOK {
		t.Fatalf("unlock: %d %s", code, out)
	}
	if code, _ := do("POST", "/api/station", `{"spec":"nope"}`, me, host, origin); code != http.StatusBadRequest || stopped != "" {
		t.Errorf("unknown station: %d", code)
	}
	if code, _ := do("POST", "/api/station", `{"spec":"a"}`, me, host, origin); code != http.StatusOK || stopped != "a" {
		t.Errorf("station: %d", code)
	}
	if code, _ := do("POST", "/api/resume", `{"id":"nope"}`, me, host, origin); code != http.StatusBadRequest || resumed != 0 {
		t.Errorf("unknown id: %d, resumed %d", code, resumed)
	}
	if code, _ := do("POST", "/api/resume", body, me, host, origin); code != http.StatusOK || resumed != 1 {
		t.Errorf("resume: %d", code)
	}
	if _, out := do("POST", "/api/ask", `{"q":"x","model":"echo"}`, me, host, origin); !strings.Contains(out, id) || strings.Contains(out, "ffff") {
		t.Errorf("ask: %s", out)
	}
	for _, p := range []string{"/", "/manifest.webmanifest", "/icon.svg", "/api/sessions"} {
		if code, _ := do("GET", p, "", me, host, ""); code != http.StatusOK {
			t.Errorf("GET %s: %d", p, code)
		}
	}
}

func TestTranscript(t *testing.T) {
	const id = "aaaaaaaa-0000-4000-8000-000000000001"
	const me, host, origin = "me@x", "mac.ts.net", "https://mac.ts.net"
	pass := filepath.Join(t.TempDir(), "p")
	if err := SavePasscode(pass, "correct horse"); err != nil {
		t.Fatal(err)
	}
	l := &lock{path: pass, tokens: map[string]time.Time{}}
	h := serve(Config{
		Passcode: pass, Allow: []string{me}, Hosts: []string{host},
		History: func(got string) ([]session.Turn, error) {
			if got != id {
				return nil, errors.New("unknown session")
			}
			return []session.Turn{{Who: "you", Text: "hi"}}, nil
		},
	}, l)
	call := func(method, path, body, cookie string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Host = host
		r.Header.Set("Tailscale-User-Login", me)
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Nx", "1")
		r.Header.Set("Cookie", cookie)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	path := "/api/transcript?id=" + id
	if res := call("GET", path, "", ""); res.Code != http.StatusUnauthorized {
		t.Fatalf("locked transcript: %d", res.Code)
	}
	unlock := call("POST", "/api/unlock", `{"passcode":"correct horse"}`, "")
	if unlock.Code != http.StatusOK {
		t.Fatalf("unlock: %d", unlock.Code)
	}
	cookie := cookieName + "=" + unlock.Result().Cookies()[0].Value
	if res := call("GET", path, "", cookie); res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `{"turns":[{"who":"you","text":"hi"}]}`) {
		t.Fatalf("transcript: %d %s", res.Code, res.Body.String())
	}
	if res := call("GET", "/api/transcript?id=nope", "", cookie); res.Code != http.StatusBadRequest {
		t.Fatalf("unknown id: %d", res.Code)
	}
}

func TestImages(t *testing.T) {
	const me, host = "me@x", "mac.ts.net"
	h := Handler(Config{Allow: []string{me}, Hosts: []string{host}})
	for _, p := range []string{"/symbol.svg", "/wordmark.svg", "/apple-touch-icon.png", "/icon-192.png", "/icon-512.png"} {
		r := httptest.NewRequest("GET", p, nil)
		r.Host = host
		r.Header.Set("Tailscale-User-Login", me)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		want := map[bool]string{true: "image/png", false: "image/svg+xml"}[strings.HasSuffix(p, ".png")]
		if w.Code != http.StatusOK || w.Header().Get("Content-Type") != want {
			t.Errorf("GET %s: %d %s", p, w.Code, w.Header().Get("Content-Type"))
		}
	}
}

func TestLockSlides(t *testing.T) {
	const me, host, origin = "me@x", "mac.ts.net", "https://mac.ts.net"
	pass := filepath.Join(t.TempDir(), "p")
	if err := SavePasscode(pass, "correct horse"); err != nil {
		t.Fatal(err)
	}
	l := &lock{path: pass, tokens: map[string]time.Time{}}
	h := serve(Config{Passcode: pass, Allow: []string{me}, Hosts: []string{host}}, l)
	// call posts with the given cookie value and returns the response.
	call := func(path, body, cookie string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		r.Host = host
		r.Header.Set("Tailscale-User-Login", me)
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Nx", "1")
		r.Header.Set("Cookie", cookie)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	// unlock returns the token value the server issued.
	unlock := func() string {
		w := call("/api/unlock", `{"passcode":"correct horse"}`, "")
		if w.Code != http.StatusOK {
			t.Fatalf("unlock: %d", w.Code)
		}
		c := w.Result().Cookies()[0]
		if c.MaxAge != 0 || !c.Expires.IsZero() {
			t.Fatalf("cookie is not a browser-session cookie: MaxAge %d", c.MaxAge)
		}
		return c.Value
	}
	setExpiry := func(tok string, exp time.Time) {
		l.mu.Lock()
		l.tokens[tok] = exp
		l.mu.Unlock()
	}
	cookie := func(tok string) string { return cookieName + "=" + tok }

	tok := unlock()
	setExpiry(tok, time.Now().Add(-time.Second))
	if w := call("/api/touch", "", cookie(tok)); w.Code != http.StatusUnauthorized {
		t.Fatalf("expired token: %d", w.Code)
	}
	if _, ok := l.tokens[tok]; ok {
		t.Fatal("expired token was kept")
	}

	tok = unlock()
	setExpiry(tok, time.Now().Add(time.Minute))
	if w := call("/api/touch", "", cookie(tok)); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"ok"`) {
		t.Fatalf("touch: %d %s", w.Code, w.Body.String())
	}
	if left := time.Until(l.tokens[tok]); left < 4*time.Minute {
		t.Fatalf("touch did not extend the window: %s left", left)
	}

	w := call("/api/lock", "", cookie(tok))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"locked"`) {
		t.Fatalf("lock: %d %s", w.Code, w.Body.String())
	}
	if c := w.Result().Cookies(); len(c) != 1 || c[0].MaxAge >= 0 {
		t.Fatalf("cookie not cleared: %+v", c)
	}
	if w := call("/api/touch", "", cookie(tok)); w.Code != http.StatusUnauthorized {
		t.Fatalf("token after lock: %d", w.Code)
	}
}
