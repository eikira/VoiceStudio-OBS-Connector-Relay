package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakePlatforms answers like Twitch, Google and Kick, and counts the questions it was asked.
type fakePlatforms struct {
	*httptest.Server
	mu    sync.Mutex
	calls int
}

func newFakePlatforms(t *testing.T) *fakePlatforms {
	f := &fakePlatforms{}
	mux := http.NewServeMux()
	count := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			f.mu.Lock()
			f.calls++
			f.mu.Unlock()
			h(w, r)
		}
	}
	mux.HandleFunc("/id/device", count(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"device_code":"dc","user_code":"WXYZ","verification_uri":"https://twitch.example/activate","expires_in":300,"interval":2}`))
	}))
	mux.HandleFunc("/id/token", count(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"access_token":"AT","refresh_token":"RT","expires_in":3600}`))
	}))
	mux.HandleFunc("/id/validate", count(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"user_id":"42","login":"Streamer"}`))
	}))
	mux.HandleFunc("/api/users", count(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("login") {
		case "subby":
			w.Write([]byte(`{"data":[{"id":"11"}]}`))
		case "plain":
			w.Write([]byte(`{"data":[{"id":"12"}]}`))
		default:
			w.Write([]byte(`{"data":[]}`))
		}
	}))
	mux.HandleFunc("/api/subscriptions", count(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("broadcaster_id") == "42" && r.URL.Query().Get("user_id") == "11" {
			w.Write([]byte(`{"data":[{"user_id":"11"}]}`))
			return
		}
		w.WriteHeader(404)
	}))
	mux.HandleFunc("/g/device/code", count(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"device_code":"gdc","user_code":"GGGG","verification_url":"https://google.example/device","expires_in":300,"interval":2}`))
	}))
	mux.HandleFunc("/g/token", count(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"access_token":"GAT","refresh_token":"GRT","expires_in":3600}`))
	}))
	mux.HandleFunc("/yt/channels", count(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"items":[{"snippet":{"title":"Big Channel"}}]}`))
	}))
	mux.HandleFunc("/kick/oauth/token", count(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		if r.Form.Get("code") != "good" || r.Form.Get("code_verifier") == "" {
			w.WriteHeader(400)
			return
		}
		w.Write([]byte(`{"access_token":"KAT","refresh_token":"KRT","expires_in":3600}`))
	}))
	mux.HandleFunc("/kick/api/users", count(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"data":[{"user_id":7,"name":"KickBoss"}]}`))
	}))
	f.Server = httptest.NewServer(mux)
	t.Cleanup(f.Close)
	return f
}

func testPlatforms(t *testing.T, f *fakePlatforms) *platforms {
	p := newPlatforms(filepath.Join(t.TempDir(), "keys.json"))
	p.ep = platformEndpoints{TwitchID: f.URL + "/id", TwitchAPI: f.URL + "/api", GoogleAuth: f.URL + "/g", GoogleAPI: f.URL + "/yt", KickID: f.URL + "/kick", KickAPI: f.URL + "/kick/api"}
	p.sleep = func(ctx context.Context, d time.Duration) bool {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(5 * time.Millisecond):
			return true
		}
	}
	return p
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for i := 0; i < 400; i++ {
		if ok() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("waited for %s", what)
}

func TestLoginsAndRolesOfTheOtherPlatforms(t *testing.T) {
	f := newFakePlatforms(t)
	p := testPlatforms(t, f)
	ctx := context.Background()

	if _, err := p.startTwitch(ctx, "not a client id"); err == nil {
		t.Fatal("a bad Client ID was accepted")
	}
	fl, err := p.startTwitch(ctx, "abcdefghijklmnopqrstuvwxyz1234")
	if err != nil || fl.userCode != "WXYZ" {
		t.Fatalf("%v %+v", err, fl)
	}
	if s := p.states()["twitch"]; s.Code != "WXYZ" || s.Connected {
		t.Fatalf("a login that waits shows its code: %+v", s)
	}
	waitFor(t, "the Twitch login", func() bool { return p.states()["twitch"].Connected })
	if s := p.states()["twitch"]; s.Account != "Streamer" || s.Code != "" {
		t.Fatalf("%+v", s)
	}
	if k, s, o := p.roleOf(ctx, "twitch", "@Subby"); !k || !s || o {
		t.Fatalf("twitch subscriber %v %v %v", k, s, o)
	}
	if k, s, o := p.roleOf(ctx, "twitch", "plain"); !k || s || o {
		t.Fatalf("twitch plain %v %v %v", k, s, o)
	}
	if _, _, o := p.roleOf(ctx, "twitch", "streamer"); !o {
		t.Fatal("the account that logged in is the owner")
	}
	f.mu.Lock()
	before := f.calls
	f.mu.Unlock()
	p.roleOf(ctx, "twitch", "subby")
	f.mu.Lock()
	if f.calls != before {
		t.Fatal("the same name must be answered from the memory")
	}
	f.mu.Unlock()

	if _, err := p.startYouTube(ctx, "short", "x"); err == nil {
		t.Fatal("a bad YouTube client was accepted")
	}
	if _, err := p.startYouTube(ctx, "abcdefghijklmnopqrstuvwxyz.apps", "secretsecret12"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the YouTube login", func() bool { return p.states()["youtube"].Connected })
	if k, _, o := p.roleOf(ctx, "youtube", "big channel"); !k || !o {
		t.Fatalf("youtube owner %v %v", k, o)
	}
	if k, s, o := p.roleOf(ctx, "youtube", "someone"); !k || s || o {
		t.Fatalf("youtube other %v %v %v", k, s, o)
	}

	redirect := "http://127.0.0.1:8787/kick/callback"
	open, err := p.startKick("kickclientid", "kicksecret12", redirect)
	if err != nil || !strings.Contains(open, "code_challenge=") {
		t.Fatalf("%v %s", err, open)
	}
	state := mustQuery(t, open, "state")
	if err := p.finishKick(ctx, "good", "wrong-state"); err == nil {
		t.Fatal("a wrong state was accepted")
	}
	if err := p.finishKick(ctx, "good", state); err != nil {
		t.Fatal(err)
	}
	if k, _, o := p.roleOf(ctx, "kick", "KICKBOSS"); !k || !o {
		t.Fatalf("kick owner %v %v", k, o)
	}
	if k, s, o := p.roleOf(ctx, "kick", "someone"); !k || s || o {
		t.Fatalf("kick other %v %v %v", k, s, o)
	}

	// what is saved is private, and comes back after a restart and through a backup
	keys := p.exportKeys()
	if keys == nil || !strings.Contains(string(keys), "RT") {
		t.Fatal("nothing to back up")
	}
	q := testPlatforms(t, f)
	if err := q.importKeys(keys); err != nil {
		t.Fatal(err)
	}
	if k, _, o := q.roleOf(ctx, "twitch", "streamer"); !k || !o {
		t.Fatal("restored login does not work")
	}
	if q.importKeys([]byte("not json")) == nil {
		t.Fatal("a broken backup part was accepted")
	}

	p.disconnect("twitch")
	if p.states()["twitch"].Connected {
		t.Fatal("disconnect did not remove the login")
	}
	if k, _, _ := p.roleOf(ctx, "twitch", "subby"); k {
		t.Fatal("nothing is known after a disconnect")
	}
	if k, _, _ := p.roleOf(ctx, "other", "x"); k {
		t.Fatal("unknown platform")
	}
}

func mustQuery(t *testing.T, raw, key string) string {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil || u.Query().Get(key) == "" {
		t.Fatalf("no %s in %s", key, raw)
	}
	return u.Query().Get(key)
}

func TestPlatformSettingsAreForThisComputerOnly(t *testing.T) {
	old := plats
	t.Cleanup(func() { plats = old })
	f := newFakePlatforms(t)
	plats = testPlatforms(t, f)
	r := newRelay()
	call := func(method, path, remote, body string, header bool) (int, string) {
		req := httptest.NewRequest(method, "http://127.0.0.1:8787"+path, strings.NewReader(body))
		req.RemoteAddr = remote
		if header {
			req.Header.Set("X-Relay-Open", "1")
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}
	if code, _ := call("GET", "/api/platform", "127.0.0.1:5000", "", false); code == 200 {
		t.Fatal("the platform list needs the custom header")
	}
	if code, _ := call("GET", "/api/platform", "8.8.8.8:5000", "", true); code == 200 {
		t.Fatal("another computer must not read it")
	}
	code, b := call("GET", "/api/platform", "127.0.0.1:5000", "", true)
	if code != 200 || !strings.Contains(b, `"twitch"`) {
		t.Fatalf("%d %s", code, b)
	}
	if code, _ = call("POST", "/api/platform/connect", "127.0.0.1:5000", `{"platform":"twitch","clientId":"bad"}`, true); code != 400 {
		t.Fatalf("bad client id: %d", code)
	}
	code, b = call("POST", "/api/platform/connect", "127.0.0.1:5000", `{"platform":"kick","clientId":"kickclientid","secret":"kicksecret12"}`, true)
	var out struct {
		OK   bool
		Open string
	}
	json.Unmarshal([]byte(b), &out)
	if code != 200 || !out.OK || !strings.Contains(out.Open, f.URL) {
		t.Fatalf("%d %s", code, b)
	}
	state := mustQuery(t, out.Open, "state")
	if code, _ = call("GET", "/kick/callback?code=good&state="+state, "8.8.8.8:5000", "", false); code != 403 {
		t.Fatalf("the callback is for this computer only: %d", code)
	}
	if code, _ = call("GET", "/kick/callback?code=good&state="+state, "127.0.0.1:5000", "", false); code != 200 {
		t.Fatalf("callback: %d", code)
	}
	if !plats.states()["kick"].Connected {
		t.Fatal("kick did not connect")
	}
	if code, _ = call("POST", "/api/platform/disconnect", "127.0.0.1:5000", `{"platform":"kick"}`, true); code != 200 || plats.states()["kick"].Connected {
		t.Fatalf("disconnect: %d", code)
	}
}
