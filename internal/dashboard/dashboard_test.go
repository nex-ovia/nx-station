package dashboard

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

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
