package main

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func cleanRumbleFiles(t *testing.T) {
	t.Helper()
	saveRumbleKey("")
	t.Cleanup(func() { saveRumbleKey("") })
}

func fakeRumble(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("key") != "SECRETKEY123" {
			w.WriteHeader(401)
			return
		}
		w.Write([]byte(`{"username":"Owner","subscribers":{"recent_subscribers":[{"username":"SubX"}]},"livestreams":[{"stream_key":"NEVER"}]}`))
	}))
	old := rumbleAPI
	rumbleAPI = srv.URL
	t.Cleanup(func() { rumbleAPI = old; srv.Close() })
	return srv
}

func TestRumbleKeyAndRoles(t *testing.T) {
	cleanRumbleFiles(t)
	fakeRumble(t)
	if _, err := connectRumble(context.Background(), "https://x/?key=WRONGKEY99"); err == nil || strings.Contains(err.Error(), "WRONGKEY99") {
		t.Fatalf("wrong key: %v", err)
	}
	if _, err := connectRumble(context.Background(), "nope nope"); err == nil {
		t.Fatal("bad text accepted")
	}
	name, err := connectRumble(context.Background(), "https://rumble.com/-livestream-api/get-data?key=SECRETKEY123")
	if err != nil || name != "Owner" {
		t.Fatalf("%v %q", err, name)
	}
	if readRumbleKey() != "SECRETKEY123" {
		t.Fatal("key not kept")
	}
	if k, s, o := rumbleRole(context.Background(), "@subx"); !k || !s || o {
		t.Fatal("subscriber")
	}
	if _, _, o := rumbleRole(context.Background(), "OWNER"); !o {
		t.Fatal("owner")
	}
	if k, _, _ := rumbleRole(context.Background(), "x"); !k {
		t.Fatal("known")
	}
	p, f := rumbleKeyPaths()
	for _, path := range []string{p, f} {
		if st, err := os.Stat(path); err == nil && runtime.GOOS != "windows" && st.Mode().Perm()&0o077 != 0 {
			t.Errorf("key file not private: %v", st.Mode())
		}
	}
	saveRumbleKey("")
	if k, _, _ := rumbleRole(context.Background(), "x"); k {
		t.Fatal("no key = unknown")
	}
}

func TestRolesCheckIsSignedAndLocalPagesNeedHeader(t *testing.T) {
	cleanRumbleFiles(t)
	fakeRumble(t)
	r := signTestRelay(t)
	secret := pairSecret()
	if _, err := connectRumble(context.Background(), "SECRETKEY123"); err != nil {
		t.Fatal(err)
	}
	body := []byte(`{"platform":"rumble","user":"subx"}`)
	if code, _ := callRelay(r, otherPC, "POST", "/v1/roles/check", "", body); code != 401 {
		t.Fatalf("unsigned: %d", code)
	}
	auth, _ := signHeader(secret, "POST", "/v1/roles/check", body, time.Now())
	code, m := callRelay(r, otherPC, "POST", "/v1/roles/check", auth, body)
	if code != 200 || m["known"] != true || m["subscriber"] != true || m["owner"] != false {
		t.Fatalf("%d %v", code, m)
	}
	// settings page: local only, changes need the header, the key is never shown
	for _, path := range []string{"/api/rumble"} {
		if code, _ := callRelay(r, otherPC, "GET", path, "", nil); code != 403 {
			t.Fatalf("%s from another computer: %d", path, code)
		}
	}
	req := httptest.NewRequest("GET", "http://127.0.0.1:8787/api/rumble", nil)
	req.RemoteAddr = "127.0.0.1:5000"
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 403 {
		t.Fatalf("no header: %d", w.Code)
	}
	req.Header.Set("X-Relay-Open", "1")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 200 || strings.Contains(w.Body.String(), "SECRETKEY123") || !strings.Contains(w.Body.String(), `"connected":true`) {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}

func TestBackupRoundTripAndHostileFiles(t *testing.T) {
	cleanRumbleFiles(t)
	fakeRumble(t)
	connectRumble(context.Background(), "SECRETKEY123")
	oldPlats := plats
	t.Cleanup(func() { plats = oldPlats })
	plats = newPlatforms(filepath.Join(t.TempDir(), "keys.json"))
	plats.keys.Twitch = twitchKeys{ClientID: "cid", Refresh: "TWITCHREFRESH", UserID: "1", Login: "me"}
	plats.loaded = true
	oldSecret := pairSecret()
	pw := "Good-Passw0rd!"
	if _, err := makeBackup("weak"); err == nil {
		t.Fatal("weak password accepted")
	}
	data, err := makeBackup(pw)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte("SECRETKEY123")) || bytes.Contains(data, []byte(oldSecret)) || bytes.Contains(data, []byte("TWITCHREFRESH")) {
		t.Fatal("secrets are readable inside the zip")
	}
	newPairSecret()
	saveRumbleKey("")
	plats.disconnect("twitch")
	if _, err := restoreBackup(data, "Wrong-Passw0rd!"); err == nil || pairSecret() == oldSecret {
		t.Fatalf("wrong password must change nothing: %v", err)
	}
	res, err := restoreBackup(data, pw)
	if err != nil || !res.PairAgain {
		t.Fatalf("%v %+v", err, res)
	}
	if pairSecret() != oldSecret || readRumbleKey() != "SECRETKEY123" {
		t.Fatal("not restored")
	}
	if s := plats.states()["twitch"]; !s.Connected || s.Account != "me" {
		t.Fatalf("the Twitch login is not back: %+v", s)
	}
	// a zip with a path trick and a plain zip are refused
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("../evil.txt")
	w.Write([]byte("x"))
	zw.Close()
	if _, err := restoreBackup(buf.Bytes(), pw); err == nil {
		t.Fatal("hostile zip accepted")
	}
	if _, err := restoreBackup([]byte("not a zip"), pw); err == nil {
		t.Fatal("garbage accepted")
	}
	// a backup made by a newer version is refused
	if cmpVersion("9.0.0", version) <= 0 || cmpVersion(version, version) != 0 {
		t.Fatal("version compare")
	}
}
