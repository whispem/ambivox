package hub

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	maxWrongKeys    = 10
	wrongKeysWindow = time.Second
	shortAccessKey  = 16
)

// keyAttempts throttles wrong access keys across all clients, so that guessing
// one takes years whatever the number of connections.
type keyAttempts struct {
	mu     sync.Mutex
	window time.Time
	wrong  int
}

func (a *keyAttempts) check(now time.Time, right func() bool) (ok, throttled bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if now.Sub(a.window) >= wrongKeysWindow {
		a.window, a.wrong = now, 0
	}
	if a.wrong >= maxWrongKeys {
		return false, true
	}
	if right() {
		return true, false
	}
	a.wrong++
	return false, false
}

type grant struct {
	Room    string `json:"room"`
	Token   string `json:"token,omitempty"`
	Expires string `json:"expires,omitempty"`
}

func (h *Hub) InviteOnly() bool {
	return h.cfg.Invites != nil
}

func (h *Hub) AccessKeyRequired() bool {
	return h.cfg.AccessKey != ""
}

func (h *Hub) authorized(r *http.Request) (ok, throttled bool) {
	if h.cfg.AccessKey == "" {
		return true, false
	}
	given, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	return h.keys.check(time.Now(), func() bool {
		a, b := sha256.Sum256([]byte(given)), sha256.Sum256([]byte(h.cfg.AccessKey))
		return subtle.ConstantTimeCompare(a[:], b[:]) == 1
	})
}

// CreateRoom picks an unguessable room name and, unless rooms are open,
// signs the invitation that lets two people into it.
func (h *Hub) CreateRoom(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	ok, throttled := h.authorized(r)
	if throttled {
		http.Error(w, "too many wrong access keys, try again in a moment", http.StatusTooManyRequests)
		return
	}
	if !ok {
		time.Sleep(250 * time.Millisecond)
		http.Error(w, "a valid access key is required to start a call", http.StatusUnauthorized)
		return
	}
	room := grant{Room: newID() + newID()}
	if h.cfg.Invites != nil {
		token, expires := h.cfg.Invites.Issue(room.Room)
		room.Token, room.Expires = token, expires.UTC().Format(time.RFC3339)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(room)
}
