// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

// The Rumble Live Stream API, used for ONE thing in this relay: to say whether a chat name is a subscriber or the
// channel owner (the extension reads the badges in the chat page first and asks only when they are not enough, so an
// answer can only add rights). The key stays in a private file next to the program (or in the user's config folder).
// It is never given to the extension, to a web page or to OBS, and never written to the log.

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

const rumbleKeyFile = "rumble-key.txt"

// rumbleAPI is fixed to Rumble; tests point it at a fake server.
var rumbleAPI = "https://rumble.com/-livestream-api/get-data"

var rumbleMu sync.Mutex

type rumbleSnapshot struct {
	at    time.Time
	owner string
	subs  map[string]bool
	name  string
}

var rumbleSnap rumbleSnapshot

// privateFilePaths: where a private file lives: next to the program, or in the user's config folder if that is not writable.
func privateFilePaths(name string) (primary, fallback string) {
	if exe, err := os.Executable(); err == nil {
		primary = filepath.Join(filepath.Dir(exe), name)
	}
	if d, err := os.UserConfigDir(); err == nil {
		fallback = filepath.Join(d, "VoiceStudioOBSConnectorRelay", name)
	}
	return
}

func rumbleKeyPaths() (primary, fallback string) { return privateFilePaths(rumbleKeyFile) }

func readRumbleKey() string {
	p, f := rumbleKeyPaths()
	for _, path := range []string{p, f} {
		if path == "" {
			continue
		}
		if b, err := os.ReadFile(path); err == nil {
			if k := strings.TrimSpace(string(b)); k != "" {
				return k
			}
		}
	}
	return ""
}

// saveRumbleKey stores the key (private file). An empty key removes it.
func saveRumbleKey(key string) error {
	rumbleMu.Lock()
	defer rumbleMu.Unlock()
	rumbleSnap = rumbleSnapshot{}
	p, f := rumbleKeyPaths()
	if key == "" {
		os.Remove(p)
		os.Remove(f)
		return nil
	}
	for _, path := range []string{p, f} {
		if path == "" {
			continue
		}
		os.MkdirAll(filepath.Dir(path), 0o755)
		if os.WriteFile(path, []byte(key+"\n"), 0o600) == nil {
			if path == p {
				os.Remove(f)
			}
			return nil
		}
	}
	return errors.New("The key could not be saved.")
}

var reRumbleKey = regexp.MustCompile(`^[^\s&"'<>?#]{8,300}$`)

// cleanRumbleKey takes what was pasted: the key, or the whole address with ?key=... in it.
func cleanRumbleKey(text string) string {
	t := strings.TrimSpace(text)
	if i := strings.Index(t, "key="); i >= 0 && (strings.Contains(t, "?") || strings.Contains(t, "&")) {
		t = t[i+4:]
		if j := strings.IndexAny(t, "&# \t"); j >= 0 {
			t = t[:j]
		}
	}
	if !reRumbleKey.MatchString(t) {
		return ""
	}
	return t
}

type rumbleAnswer struct {
	Username    string `json:"username"`
	Subscribers struct {
		Recent []struct {
			User     string `json:"user"`
			Username string `json:"username"`
		} `json:"recent_subscribers"`
	} `json:"subscribers"`
}

var errRumbleKey = errors.New("Rumble did not accept the key.")

func fetchRumble(ctx context.Context, key string) (*rumbleAnswer, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", rumbleAPI+"?key="+url.QueryEscape(key), nil)
	if err != nil {
		return nil, errors.New("bad address")
	}
	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return nil, errors.New("Cannot reach Rumble.") // the text never holds the key
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == 401 || resp.StatusCode == 403 || resp.StatusCode == 404:
		return nil, errRumbleKey
	case resp.StatusCode != 200:
		return nil, errors.New("Rumble answered " + http.StatusText(resp.StatusCode) + ".")
	}
	var a rumbleAnswer
	if json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&a) != nil {
		return nil, errors.New("Rumble gave no usable answer.")
	}
	return &a, nil
}

func nameKey(s string) string { return strings.ToLower(strings.TrimPrefix(strings.TrimSpace(s), "@")) }

func noteRumble(a *rumbleAnswer) {
	subs := map[string]bool{}
	for _, s := range a.Subscribers.Recent {
		n := s.Username
		if n == "" {
			n = s.User
		}
		if k := nameKey(n); k != "" && len(subs) < 20000 {
			subs[k] = true
		}
	}
	rumbleMu.Lock()
	rumbleSnap = rumbleSnapshot{at: time.Now(), owner: nameKey(a.Username), subs: subs, name: a.Username}
	rumbleMu.Unlock()
}

// connectRumble checks the key once and saves it.
func connectRumble(ctx context.Context, text string) (string, error) {
	key := cleanRumbleKey(text)
	if key == "" {
		return "", errors.New("This does not look like a Rumble key. Paste the whole Live Stream API address from Rumble, or just the key.")
	}
	a, err := fetchRumble(ctx, key)
	if err != nil {
		return "", err
	}
	if err := saveRumbleKey(key); err != nil {
		return "", err
	}
	noteRumble(a)
	return a.Username, nil
}

// rumbleRole answers "is this chat name a subscriber or the owner?" (the data is 30 seconds old at most).
func rumbleRole(ctx context.Context, user string) (known, subscriber, owner bool) {
	key := readRumbleKey()
	if key == "" {
		return false, false, false
	}
	rumbleMu.Lock()
	snap := rumbleSnap
	rumbleMu.Unlock()
	if snap.subs == nil || time.Since(snap.at) > 30*time.Second {
		a, err := fetchRumble(ctx, key)
		if err != nil {
			return false, false, false
		}
		noteRumble(a)
		rumbleMu.Lock()
		snap = rumbleSnap
		rumbleMu.Unlock()
	}
	u := nameKey(user)
	return true, u != "" && snap.subs[u], u != "" && u == snap.owner
}

// rolesCheck: POST /v1/roles/check (signed). Body {"platform":"rumble|twitch|youtube|kick","user":"name"}. Rumble is answered here,
// the others by platforms.go.
func (r *relay) rolesCheck(w http.ResponseWriter, req *http.Request) {
	var b struct{ Platform, User string }
	if json.NewDecoder(io.LimitReader(req.Body, 4<<10)).Decode(&b) != nil || len(b.User) == 0 || len(b.User) > 80 {
		fail(w, 400, "bad request")
		return
	}
	var known, sub, owner bool
	if strings.EqualFold(b.Platform, "rumble") {
		known, sub, owner = rumbleRole(req.Context(), b.User)
	} else {
		known, sub, owner = plats.roleOf(req.Context(), b.Platform, b.User)
	}
	writeJSON(w, 200, map[string]interface{}{"ok": true, "known": known, "subscriber": sub, "owner": owner})
}
