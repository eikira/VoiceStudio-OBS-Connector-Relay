// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"html"
	"io"
	"net/http"
)

//go:embed settings.html
var settingsHTML []byte

// handleSettings serves the small settings page (this computer only) and its calls. Changes need the same custom
// header as the other local pages (a web page cannot send it).
func (r *relay) handleSettings(w http.ResponseWriter, req *http.Request, path string) bool {
	switch {
	case req.Method == http.MethodGet && path == "/settings":
		if !isLocalClient(req.RemoteAddr) || !hostOK(req.Host) {
			fail(w, 403, "forbidden")
			return true
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(bytes.ReplaceAll(settingsHTML, []byte("{{VERSION}}"), []byte(version)))
	case req.Method == http.MethodGet && path == "/api/rumble":
		if guardLocal(w, req) {
			rumbleMu.Lock()
			name := rumbleSnap.name
			rumbleMu.Unlock()
			writeLocalJSON(w, map[string]interface{}{"connected": readRumbleKey() != "", "account": name})
		}
	case req.Method == http.MethodPost && path == "/api/rumble":
		if !guardLocal(w, req) {
			return true
		}
		var b struct{ Key string }
		if json.NewDecoder(io.LimitReader(req.Body, 4<<10)).Decode(&b) != nil {
			writeLocalJSONStatus(w, 400, map[string]interface{}{"ok": false, "error": "Bad request."})
			return true
		}
		name, err := connectRumble(req.Context(), b.Key)
		if err != nil {
			writeLocalJSONStatus(w, 400, map[string]interface{}{"ok": false, "error": err.Error()})
			return true
		}
		logf("The Rumble API was connected.")
		writeLocalJSON(w, map[string]interface{}{"ok": true, "account": name})
	case req.Method == http.MethodPost && path == "/api/rumble/disconnect":
		if guardLocal(w, req) {
			saveRumbleKey("")
			writeLocalJSON(w, map[string]interface{}{"ok": true})
		}
	case req.Method == http.MethodGet && path == "/api/platform":
		if guardLocal(w, req) {
			writeLocalJSON(w, map[string]interface{}{"platforms": plats.states(), "clients": plats.clientIDs()})
		}
	case req.Method == http.MethodPost && path == "/api/platform/connect":
		if !guardLocal(w, req) {
			return true
		}
		var b struct{ Platform, ClientID, Secret string }
		if json.NewDecoder(io.LimitReader(req.Body, 8<<10)).Decode(&b) != nil {
			writeLocalJSONStatus(w, 400, map[string]interface{}{"ok": false, "error": "Bad request."})
			return true
		}
		var err error
		out := map[string]interface{}{"ok": true}
		switch b.Platform {
		case "twitch":
			_, err = plats.startTwitch(plats.ctx, b.ClientID)
		case "youtube":
			_, err = plats.startYouTube(plats.ctx, b.ClientID, b.Secret)
		case "kick":
			var u string
			if u, err = plats.startKick(b.ClientID, b.Secret, "http://"+req.Host+"/kick/callback"); err == nil {
				out["open"] = u
			}
		default:
			err = errors.New("Unknown platform.")
		}
		if err != nil {
			writeLocalJSONStatus(w, 400, map[string]interface{}{"ok": false, "error": err.Error()})
			return true
		}
		writeLocalJSON(w, out)
	case req.Method == http.MethodPost && path == "/api/platform/disconnect":
		if !guardLocal(w, req) {
			return true
		}
		var b struct{ Platform string }
		json.NewDecoder(io.LimitReader(req.Body, 1<<10)).Decode(&b)
		plats.disconnect(b.Platform)
		writeLocalJSON(w, map[string]interface{}{"ok": true})
	case req.Method == http.MethodGet && path == "/kick/callback":
		// Kick sends the browser back here after the user allowed access. Only this computer may use it.
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		msg := "Kick is connected. You can close this page."
		if !isLocalClient(req.RemoteAddr) || !hostOK(req.Host) {
			w.WriteHeader(403)
			msg = "Not allowed."
		} else if err := plats.finishKick(req.Context(), req.URL.Query().Get("code"), req.URL.Query().Get("state")); err != nil {
			w.WriteHeader(400)
			msg = err.Error()
		}
		io.WriteString(w, "<!doctype html><meta charset=utf-8><title>VoiceStudio OBS Connector Relay</title><body style=\"font:16px system-ui;padding:2em\">"+html.EscapeString(msg))
	case req.Method == http.MethodPost && path == "/api/backup/create":
		if !guardLocal(w, req) {
			return true
		}
		zip, err := makeBackup(passwordFromHeader(req.Header.Get("X-Backup-Password")))
		if err != nil {
			writeLocalJSONStatus(w, 400, map[string]interface{}{"ok": false, "error": err.Error()})
			return true
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="voicestudio-relay-backup.zip"`)
		w.Header().Set("Cache-Control", "no-store")
		w.Write(zip)
	case req.Method == http.MethodPost && path == "/api/backup/restore":
		if !guardLocal(w, req) {
			return true
		}
		data, err := io.ReadAll(io.LimitReader(req.Body, backupMax+1))
		if err != nil || len(data) == 0 || len(data) > backupMax {
			writeLocalJSONStatus(w, 400, map[string]interface{}{"ok": false, "error": "This is not a backup of this program (wrong size)."})
			return true
		}
		res, err := restoreBackup(data, passwordFromHeader(req.Header.Get("X-Backup-Password")))
		if err != nil {
			writeLocalJSONStatus(w, 400, map[string]interface{}{"ok": false, "error": err.Error()})
			return true
		}
		logf("A backup was restored.")
		writeLocalJSON(w, map[string]interface{}{"ok": true, "result": res})
	default:
		return false
	}
	return true
}

func writeLocalJSONStatus(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
