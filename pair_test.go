package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"testing"
)

func TestPairCodeVector(t *testing.T) {
	got := pairCode("http://192.168.1.50:8787", "0123456789abcdef01234567")
	want := "SVOBS1-eyJhIjoiaHR0cDovLzE5Mi4xNjguMS41MDo4Nzg3IiwicyI6IjAxMjM0NTY3ODlhYmNkZWYwMTIzNDU2NyJ9-CRT3"
	if got != want {
		t.Fatalf("pairing code changed:\n got %s\nwant %s", got, want)
	}
}

func TestSecretIsMadeKeptAndReplaced(t *testing.T) {
	p, f := pairPaths()
	os.Remove(p)
	os.Remove(f)
	if pairExists() {
		t.Fatal("no secret expected yet")
	}
	a := pairSecret()
	if len(a) != 24 || !pairExists() {
		t.Fatalf("secret not made: %q", a)
	}
	if b := pairSecret(); b != a {
		t.Fatal("the secret must stay the same between calls")
	}
	n := newPairSecret()
	if n == a || len(n) != 24 || pairSecret() != n {
		t.Fatal("a new secret must replace the old one")
	}
	if st, err := os.Stat(p); err == nil && runtime.GOOS != "windows" && st.Mode().Perm()&0o077 != 0 {
		t.Errorf("the secret file must be private, mode %v", st.Mode())
	}
}

func TestSecretPageIsLocalAndNeedsTheHeader(t *testing.T) {
	r := newRelay()
	srv := httptest.NewServer(r)
	defer srv.Close()
	do := func(method, path string, hdr map[string]string, host string) (int, string, http.Header) {
		req, _ := http.NewRequest(method, srv.URL+path, nil)
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		if host != "" {
			req.Host = host
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b := make([]byte, 4096)
		n, _ := resp.Body.Read(b)
		return resp.StatusCode, string(b[:n]), resp.Header
	}
	if code, _, _ := do("GET", "/api/secret", nil, ""); code != 403 {
		t.Errorf("without the header: %d", code)
	}
	if code, _, _ := do("GET", "/api/secret", map[string]string{"X-Relay-Open": "1"}, "evil.example:8787"); code != 403 {
		t.Errorf("with a DNS name as host: %d", code)
	}
	code, body, h := do("GET", "/api/secret", map[string]string{"X-Relay-Open": "1"}, "")
	if code != 200 || !strings.Contains(body, pairSecret()) || !strings.Contains(body, "SVOBS1-") {
		t.Fatalf("local call: %d %s", code, body)
	}
	if h.Get("Access-Control-Allow-Origin") != "" {
		t.Error("the secret must never be sent with CORS headers")
	}
	old := pairSecret()
	if code, _, _ := do("POST", "/api/secret/new", nil, ""); code != 403 {
		t.Errorf("reset without the header: %d", code)
	}
	if pairSecret() != old {
		t.Fatal("refused reset changed the secret")
	}
	code, body, _ = do("POST", "/api/secret/new", map[string]string{"X-Relay-Open": "1"}, "")
	if code != 200 || pairSecret() == old || !strings.Contains(body, pairSecret()) {
		t.Fatalf("reset: %d %s", code, body)
	}
}

func TestEveryExtensionCallNeedsTheSecret(t *testing.T) {
	r := newRelay()
	srv := httptest.NewServer(r)
	defer srv.Close()
	secret := pairSecret()
	body := `{"text":"hi","voice":"a"}`
	for _, c := range []struct{ method, path string }{{"POST", "/send?id=abcdefgh1234"}, {"GET", "/status?id=abcdefgh1234"}} {
		for _, auth := range []string{"", "Bearer nope", secret} {
			req, _ := http.NewRequest(c.method, srv.URL+c.path, strings.NewReader(body))
			if auth != "" {
				req.Header.Set("Authorization", auth)
			}
			resp, _ := http.DefaultClient.Do(req)
			resp.Body.Close()
			// a wrong secret, and a bare secret without "Bearer ", are both refused
			if resp.StatusCode != 401 {
				t.Errorf("%s %s auth=%q: %d", c.method, c.path, auth, resp.StatusCode)
			}
		}
		req, _ := http.NewRequest(c.method, srv.URL+c.path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+secret)
		resp, _ := http.DefaultClient.Do(req)
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Errorf("%s %s with the secret: %d", c.method, c.path, resp.StatusCode)
		}
	}
	// the OBS page's calls and /info stay open
	for _, p := range []string{"/info", "/overlay.html", "/overlay.js"} {
		resp, _ := http.Get(srv.URL + p)
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Errorf("%s must stay open: %d", p, resp.StatusCode)
		}
	}
	// the old speech proxy is gone
	resp, _ := http.Post(srv.URL+"/tts?id=abcdefgh1234", "application/json", strings.NewReader(`{}`))
	resp.Body.Close()
	if resp.StatusCode != 404 {
		t.Errorf("/tts must be gone: %d", resp.StatusCode)
	}
}

func TestPayloadHasNoSpeedOrFormat(t *testing.T) {
	p := validate(map[string]interface{}{"text": "hi", "voice": "a", "speed": 2.0, "format": "mp3", "endpoint": "http://x/"})
	if p == nil || p.V != 3 || p.Model != "tts-1-hd" {
		t.Fatalf("payload: %+v", p)
	}
	if validate(map[string]interface{}{"text": "hi"}) != nil {
		t.Error("a voice is required")
	}
}
