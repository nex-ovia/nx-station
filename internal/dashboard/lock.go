package dashboard

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// The lock is a second factor on top of the Tailscale login: it covers an
// unlocked phone and other programs on this Mac that forge the login header.
const (
	// MinPasscode is the shortest passcode accepted.
	MinPasscode = 8
	iterations  = 600_000
	keyLen      = 32
	unlockFor   = 5 * time.Minute // sliding: every request that passes require renews it
	maxFails    = 5
	lockout     = 15 * time.Minute
	cookieName  = "nx"
)

// SavePasscode stores a salted hash of pass at path, readable by the owner only.
func SavePasscode(path, pass string) error {
	if len([]rune(pass)) < MinPasscode {
		return fmt.Errorf("passcode needs at least %d characters", MinPasscode)
	}
	salt := rand.Text()
	key, err := pbkdf2.Key(sha256.New, pass, []byte(salt), iterations, keyLen)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(salt+":"+hex.EncodeToString(key)+"\n"), 0o600)
}

func checkPasscode(path, pass string) (bool, error) {
	b, err := os.ReadFile(path) // #nosec G304 -- fixed path under the owner's config folder
	if errors.Is(err, os.ErrNotExist) {
		return false, errors.New("no passcode yet: on the Mac run nx-station dashboard passcode")
	}
	if err != nil {
		return false, err
	}
	salt, want, _ := strings.Cut(strings.TrimSpace(string(b)), ":")
	key, err := pbkdf2.Key(sha256.New, pass, []byte(salt), iterations, keyLen)
	if err != nil {
		return false, err
	}
	return subtle.ConstantTimeCompare([]byte(hex.EncodeToString(key)), []byte(want)) == 1, nil
}

// lock holds unlocked sessions and the failure count. A restart locks again.
type lock struct {
	path   string
	mu     sync.Mutex
	tokens map[string]time.Time // token to expiry
	fails  int
	until  time.Time // no attempts before this
}

func (l *lock) unlock(pass string) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if time.Now().Before(l.until) {
		return "", fmt.Errorf("too many wrong passcodes; wait until %s", l.until.Format(time.Kitchen))
	}
	ok, err := checkPasscode(l.path, pass)
	if err != nil {
		return "", err
	}
	if !ok {
		if l.fails++; l.fails >= maxFails {
			l.fails, l.until = 0, time.Now().Add(lockout)
		}
		return "", errors.New("wrong passcode")
	}
	l.fails = 0
	token := rand.Text()
	l.tokens[token] = time.Now().Add(unlockFor)
	return token, nil
}

func token(r *http.Request) string {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return ""
	}
	return c.Value
}

// extend renews the caller's token to now+unlockFor. An expired token is
// deleted and never revived.
func (l *lock) extend(r *http.Request) bool {
	t := token(r)
	l.mu.Lock()
	defer l.mu.Unlock()
	exp, ok := l.tokens[t]
	if !ok {
		return false
	}
	if !time.Now().Before(exp) {
		delete(l.tokens, t)
		return false
	}
	l.tokens[t] = time.Now().Add(unlockFor)
	return true
}

// require serves next only to an unlocked browser.
func (l *lock) require(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !l.extend(r) {
			http.Error(w, "locked", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func (l *lock) serveUnlock(w http.ResponseWriter, r *http.Request) {
	q, err := decode(w, r)
	if err != nil {
		reply(w, nil, err)
		return
	}
	token, err := l.unlock(q.Passcode)
	if err != nil {
		reply(w, nil, err)
		return
	}
	// No Path: the browser scopes it to <mount>/api/. No MaxAge: a browser-session
	// cookie, and the server alone decides expiry.
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: token, HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode})
	reply(w, map[string]string{"message": "unlocked"}, nil)
}

func serveTouch(w http.ResponseWriter, _ *http.Request) {
	reply(w, map[string]string{"message": "ok"}, nil)
}

// serveLock drops the caller's token and clears the cookie.
func (l *lock) serveLock(w http.ResponseWriter, r *http.Request) {
	l.mu.Lock()
	delete(l.tokens, token(r))
	l.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", MaxAge: -1, HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode})
	reply(w, map[string]string{"message": "locked"}, nil)
}
