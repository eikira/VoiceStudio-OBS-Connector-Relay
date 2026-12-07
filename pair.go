// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later
//
// The pairing secret. This relay owns it: it makes the secret the first time it is needed, shows it on its own
// page (this computer only) and can replace it. The extension never reads or resets it; the user pastes the
// secret, or the pairing code that carries it, into the extension once. Every call of the extension must be
// signed with it (protocol 4, see sign.go: the secret itself never travels). Only /info and the OBS page's own
// calls (events, audio, overlay) do not.

package main

import (
	"encoding/base64"
	"encoding/json"
	"hash/crc32"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const pairFileName = "pairing-secret.txt"

var pairMu sync.Mutex

// pairPaths: next to the program, or in the user's config folder when the program folder cannot be written.
func pairPaths() (primary, fallback string) {
	if exe, err := os.Executable(); err == nil {
		primary = filepath.Join(filepath.Dir(exe), pairFileName)
	}
	if d, err := os.UserConfigDir(); err == nil {
		fallback = filepath.Join(d, "VoiceStudioOBSConnectorRelay", pairFileName)
	}
	return
}

func readPairFile(path string) string {
	if path == "" {
		return ""
	}
	if data, err := os.ReadFile(path); err == nil {
		if s := strings.TrimSpace(string(data)); len(s) >= 24 {
			return s
		}
	}
	return ""
}

// pairExists: a secret is already saved.
func pairExists() bool {
	p, f := pairPaths()
	return readPairFile(p) != "" || readPairFile(f) != ""
}

// pairSecret returns the saved secret and makes one the first time it is needed.
func pairSecret() string {
	pairMu.Lock()
	defer pairMu.Unlock()
	p, f := pairPaths()
	if s := readPairFile(p); s != "" {
		return s
	}
	if s := readPairFile(f); s != "" {
		return s
	}
	return savePair(randomHex(12))
}

// savePair writes the secret (private file). Returns "" if it could not be written anywhere.
func savePair(s string) string {
	p, f := pairPaths()
	for _, path := range []string{p, f} {
		if path == "" {
			continue
		}
		os.MkdirAll(filepath.Dir(path), 0o755)
		if os.WriteFile(path, []byte(s+"\n"), 0o600) == nil {
			if path == p {
				os.Remove(f) // one place decides
			}
			return s
		}
	}
	return ""
}

// newPairSecret replaces the secret: every extension that had the old one has to be given the new one.
func newPairSecret() string {
	pairMu.Lock()
	defer pairMu.Unlock()
	return savePair(randomHex(12))
}

// paired checks the pairing secret of a call (see authorize in sign.go: a signature, or the plain secret from
// this computer only). A wrong secret is answered slowly.
func (r *relay) paired(w http.ResponseWriter, req *http.Request) bool {
	res := authorize(w, req, pairSecret(), "the relay's page (Pairing secret)")
	if res.OK {
		return true
	}
	if res.Slow {
		time.Sleep(500 * time.Millisecond)
	}
	writeJSON(w, 401, authBody(res))
	return false
}

// pairInfo is what the relay's page shows: the secret, and the pairing code that carries the secret and the
// address the relay listens on. local is true when that address only works on this computer.
func pairInfo(secret string) map[string]interface{} {
	host, _ := listeningInfo()
	port := activeCfg.port
	if port == "" {
		port = "8787"
	}
	addr := "http://" + net.JoinHostPort(host, port)
	return map[string]interface{}{"secret": secret, "code": pairCode(addr, secret), "address": addr, "local": isLocalOnly(host)}
}

// pairCode is one line that sets up the extension: SVOBS1-<address and secret, base64url JSON>-<check>.
// It is not encrypted: whoever has it has the secret.
func pairCode(addr, secret string) string {
	b, _ := json.Marshal(struct {
		A string `json:"a"`
		S string `json:"s"`
	}{addr, secret})
	p := base64.RawURLEncoding.EncodeToString(b)
	return "SVOBS1-" + p + "-" + pairCheck(p)
}

// pairCheck are 4 characters from the CRC-32 of the middle part; the extension recomputes them to catch a damaged copy.
func pairCheck(p string) string {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	sum := crc32.ChecksumIEEE([]byte(p))
	out := make([]byte, 4)
	for i := range out {
		out[i] = alphabet[(sum>>(5*uint(i)))&31]
	}
	return string(out)
}

// hostOK refuses requests whose Host header is a name (other than localhost). That stops a web page from
// reaching the secret through a DNS name that points to this computer.
func hostOK(h string) bool {
	if host, _, err := net.SplitHostPort(h); err == nil {
		h = host
	}
	h = strings.Trim(h, "[]")
	return h == "localhost" || net.ParseIP(h) != nil
}

// guardLocal is for the secret page: this computer only, a numeric or localhost host name, and a header that a
// web page cannot send without a preflight (which is refused). The answer has no CORS headers.
func guardLocal(w http.ResponseWriter, req *http.Request) bool {
	if !hostOK(req.Host) || !isLocalClient(req.RemoteAddr) || req.Header.Get("X-Relay-Open") != "1" {
		fail(w, 403, "forbidden")
		return false
	}
	return true
}

func writeLocalJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(v)
}

// handlePair serves the secret page's two calls.
func (r *relay) handlePair(w http.ResponseWriter, req *http.Request, path string) bool {
	switch {
	case req.Method == http.MethodGet && path == "/api/secret":
		if guardLocal(w, req) {
			writeLocalJSON(w, pairInfo(pairSecret()))
		}
	case req.Method == http.MethodPost && path == "/api/secret/new":
		if guardLocal(w, req) {
			s := newPairSecret()
			logf("A new pairing secret was made. Extensions that had the old one must be given the new one.")
			writeLocalJSON(w, pairInfo(s))
		}
	default:
		return false
	}
	return true
}
