// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

// The Twitch, YouTube and Kick APIs, used for ONE thing in this relay, like the Rumble API (rumble.go): to say whether
// a chat name is a subscriber or the channel owner. The extension reads the badges in the chat page first and asks only
// when they are not enough, so an answer can only add rights. The logins stay in a private file (platform-keys.json) and
// are never given to the extension, to a web page or to OBS, and never written to the log.
//
// What each platform can say:
//   Twitch   owner (the account that logged in) and subscribers (Helix, scope channel:read:subscriptions).
//   YouTube  owner (the channel title of the account that logged in). Members need a scope this login does not ask for.
//   Kick     owner (the account that logged in). Kick's public API has no list of subscribers.
// Twitch and YouTube use the "device" login: the user opens the platform's page and types a short code, so no
// password is ever typed here. Kick uses its normal login page and comes back to /kick/callback on this computer.

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const platformKeyFile = "platform-keys.json"

type twitchKeys struct {
	ClientID string `json:"clientId"`
	Access   string `json:"access"`
	Refresh  string `json:"refresh"`
	Expires  int64  `json:"expires"`
	UserID   string `json:"userId"`
	Login    string `json:"login"`
}

type ytKeys struct {
	ClientID     string `json:"clientId"`
	ClientSecret string `json:"clientSecret"`
	Access       string `json:"access"`
	Refresh      string `json:"refresh"`
	Expires      int64  `json:"expires"`
	Channel      string `json:"channel"`
}

type kickKeys struct {
	ClientID     string `json:"clientId"`
	ClientSecret string `json:"clientSecret"`
	Access       string `json:"access"`
	Refresh      string `json:"refresh"`
	Expires      int64  `json:"expires"`
	Login        string `json:"login"`
}

type platformKeys struct {
	Twitch  twitchKeys `json:"twitch"`
	YouTube ytKeys     `json:"youtube"`
	Kick    kickKeys   `json:"kick"`
}

const (
	twitchScopes = "moderator:read:followers channel:read:subscriptions bits:read"
	ytScope      = "https://www.googleapis.com/auth/youtube.readonly"
	kickScopes   = "user:read"
	roleKeep     = 5 * time.Minute
)

var (
	reTwitchClient  = regexp.MustCompile(`^[a-z0-9]{20,40}$`)
	reGoogleClient  = regexp.MustCompile(`^[A-Za-z0-9._-]{20,120}$`)
	reGoogleSecret  = regexp.MustCompile(`^[A-Za-z0-9._-]{10,120}$`)
	reKickID        = regexp.MustCompile(`^[A-Za-z0-9._-]{8,120}$`)
	errLoginGone    = errors.New("The login is no longer valid. Connect again.")
	platformNames   = map[string]string{"twitch": "Twitch", "youtube": "YouTube", "kick": "Kick"}
	deviceGrantType = "urn:ietf:params:oauth:grant-type:device_code"
)

// platformEndpoints are the addresses of the platforms; the tests point them at fake servers.
type platformEndpoints struct {
	TwitchID, TwitchAPI   string
	GoogleAuth, GoogleAPI string
	KickID, KickAPI       string
}

func realPlatformEndpoints() platformEndpoints {
	return platformEndpoints{
		TwitchID: "https://id.twitch.tv/oauth2", TwitchAPI: "https://api.twitch.tv/helix",
		GoogleAuth: "https://oauth2.googleapis.com", GoogleAPI: "https://www.googleapis.com/youtube/v3",
		KickID: "https://id.kick.com", KickAPI: "https://api.kick.com/public/v1",
	}
}

// loginFlow is a login that waits for the user.
type loginFlow struct {
	userCode, url   string
	expires         time.Time
	cancel          context.CancelFunc
	state, verifier string // kick: the value that comes back to the redirect address, and PKCE
	redirect        string
}

type roleHit struct {
	at   time.Time
	sub  bool
	text string
}

type platforms struct {
	mu     sync.Mutex
	path   string // empty: the private file next to the program
	keys   platformKeys
	loaded bool
	logins map[string]*loginFlow
	failed map[string]string // the last thing that went wrong, per platform
	roles  map[string]roleHit
	hc     *http.Client
	ep     platformEndpoints
	now    func() time.Time
	sleep  func(ctx context.Context, d time.Duration) bool // false when ctx ended
	ctx    context.Context
}

var plats = newPlatforms("")

func newPlatforms(path string) *platforms {
	return &platforms{path: path, logins: map[string]*loginFlow{}, failed: map[string]string{}, roles: map[string]roleHit{},
		hc: &http.Client{Timeout: 20 * time.Second}, ep: realPlatformEndpoints(), now: time.Now, ctx: context.Background(),
		sleep: func(ctx context.Context, d time.Duration) bool {
			t := time.NewTimer(d)
			defer t.Stop()
			select {
			case <-ctx.Done():
				return false
			case <-t.C:
				return true
			}
		}}
}

func (p *platforms) paths() []string {
	if p.path != "" {
		return []string{p.path}
	}
	a, b := privateFilePaths(platformKeyFile)
	return []string{a, b}
}

// load reads the file once. Call with p.mu held.
func (p *platforms) load() {
	if p.loaded {
		return
	}
	p.loaded = true
	for _, f := range p.paths() {
		if f == "" {
			continue
		}
		if b, err := os.ReadFile(f); err == nil && json.Unmarshal(b, &p.keys) == nil {
			return
		}
	}
}

// save writes the private file (empty keys remove it). Call with p.mu held.
func (p *platforms) save() {
	if p.keys == (platformKeys{}) {
		for _, f := range p.paths() {
			if f != "" {
				os.Remove(f)
			}
		}
		return
	}
	b, _ := json.MarshalIndent(p.keys, "", "  ")
	for i, f := range p.paths() {
		if f == "" {
			continue
		}
		os.MkdirAll(filepath.Dir(f), 0o700)
		tmp := f + ".tmp"
		if os.WriteFile(tmp, b, 0o600) == nil && os.Rename(tmp, f) == nil {
			if i == 0 && len(p.paths()) > 1 && p.paths()[1] != "" {
				os.Remove(p.paths()[1])
			}
			return
		}
	}
}

// ---- the small HTTP helpers ----

type tokenResp struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	Error        string `json:"error"`
	Message      string `json:"message"`
}

func (t tokenResp) errText() string { return firstNonEmpty(t.Error, t.Message) }

type deviceCode struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURI string `json:"verification_uri"`
	VerificationURL string `json:"verification_url"` // Google writes it this way
	ExpiresIn       int    `json:"expires_in"`
	Interval        int    `json:"interval"`
}

func (p *platforms) do(req *http.Request, out interface{}) (int, error) {
	req.Header.Set("Accept", "application/json")
	resp, err := p.hc.Do(req)
	if err != nil {
		return 0, errors.New("cannot reach the platform")
	}
	defer resp.Body.Close()
	if out != nil {
		json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(out)
	}
	return resp.StatusCode, nil
}

func (p *platforms) postForm(ctx context.Context, u string, form url.Values, out interface{}) (int, error) {
	req, err := http.NewRequestWithContext(ctx, "POST", u, strings.NewReader(form.Encode()))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return p.do(req, out)
}

func (p *platforms) getJSON(ctx context.Context, u string, hdr map[string]string, out interface{}) (int, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return 0, err
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	return p.do(req, out)
}

// deviceStart asks the platform for a code the user types on the platform's page.
func (p *platforms) deviceStart(ctx context.Context, u string, form url.Values) (*deviceCode, error) {
	var d deviceCode
	code, err := p.postForm(ctx, u, form, &d)
	if err != nil {
		return nil, err
	}
	if code != 200 || d.DeviceCode == "" || d.UserCode == "" {
		return nil, errors.New("The platform did not start the login. Check the Client ID" + map[bool]string{true: " and the secret", false: ""}[form.Get("client_secret") != ""] + ".")
	}
	if d.VerificationURI == "" {
		d.VerificationURI = d.VerificationURL
	}
	if d.Interval < 2 {
		d.Interval = 5
	}
	if d.ExpiresIn <= 0 || d.ExpiresIn > 1800 {
		d.ExpiresIn = 600
	}
	return &d, nil
}

// devicePoll waits until the user has allowed access (or the code ran out).
func (p *platforms) devicePoll(ctx context.Context, tokenURL string, form url.Values, d *deviceCode) (*tokenResp, error) {
	interval := time.Duration(d.Interval) * time.Second
	deadline := p.now().Add(time.Duration(d.ExpiresIn) * time.Second)
	for p.now().Before(deadline) {
		if !p.sleep(ctx, interval) {
			return nil, context.Canceled
		}
		var t tokenResp
		code, err := p.postForm(ctx, tokenURL, form, &t)
		if err != nil {
			continue
		}
		if code == 200 && t.AccessToken != "" {
			return &t, nil
		}
		switch t.errText() {
		case "authorization_pending":
		case "slow_down":
			interval += 5 * time.Second
		case "access_denied":
			return nil, errors.New("Access was not allowed.")
		default:
			if code >= 400 && code < 500 && t.errText() != "" {
				return nil, errors.New("The platform refused the login.")
			}
		}
	}
	return nil, errors.New("The code ran out. Start the login again.")
}

// refresh gets a new access token. A refusal (the login was withdrawn) is errLoginGone.
func (p *platforms) refresh(ctx context.Context, tokenURL string, form url.Values) (*tokenResp, error) {
	var t tokenResp
	code, err := p.postForm(ctx, tokenURL, form, &t)
	if err != nil {
		return nil, err
	}
	if code == 200 && t.AccessToken != "" {
		return &t, nil
	}
	if code == 400 || code == 401 {
		return nil, errLoginGone
	}
	return nil, errors.New("The platform did not renew the login (answer " + strconv.Itoa(code) + ").")
}

// beginLogin runs the waiting part in the background and remembers it for the settings page.
func (p *platforms) beginLogin(name string, dc *deviceCode, wait func(context.Context) error) *loginFlow {
	p.mu.Lock()
	if old := p.logins[name]; old != nil && old.cancel != nil {
		old.cancel()
	}
	lctx, cancel := context.WithCancel(p.ctx)
	f := &loginFlow{userCode: dc.UserCode, url: dc.VerificationURI, expires: p.now().Add(time.Duration(dc.ExpiresIn) * time.Second), cancel: cancel}
	p.logins[name] = f
	delete(p.failed, name)
	p.mu.Unlock()
	go func() {
		err := wait(lctx)
		p.mu.Lock()
		if p.logins[name] == f {
			delete(p.logins, name)
		}
		if err != nil && !errors.Is(err, context.Canceled) {
			p.failed[name] = err.Error()
		}
		p.mu.Unlock()
	}()
	return f
}

// ---- the three logins ----

func (p *platforms) startTwitch(ctx context.Context, clientID string) (*loginFlow, error) {
	clientID = strings.ToLower(strings.TrimSpace(clientID))
	if !reTwitchClient.MatchString(clientID) {
		return nil, errors.New("The Client ID looks wrong. It is about 30 letters and digits, from your application on dev.twitch.tv.")
	}
	dc, err := p.deviceStart(ctx, p.ep.TwitchID+"/device", url.Values{"client_id": {clientID}, "scopes": {twitchScopes}})
	if err != nil {
		return nil, err
	}
	return p.beginLogin("twitch", dc, func(lctx context.Context) error {
		t, err := p.devicePoll(lctx, p.ep.TwitchID+"/token", url.Values{"client_id": {clientID}, "scopes": {twitchScopes}, "device_code": {dc.DeviceCode}, "grant_type": {deviceGrantType}}, dc)
		if err != nil {
			return err
		}
		var v struct {
			UserID string `json:"user_id"`
			Login  string `json:"login"`
		}
		code, err := p.getJSON(lctx, p.ep.TwitchID+"/validate", map[string]string{"Authorization": "OAuth " + t.AccessToken}, &v)
		if err != nil || code != 200 || v.UserID == "" {
			return errors.New("Twitch did not confirm the login.")
		}
		p.mu.Lock()
		p.load()
		p.keys.Twitch = twitchKeys{ClientID: clientID, Access: t.AccessToken, Refresh: t.RefreshToken, Expires: p.now().Unix() + t.ExpiresIn, UserID: v.UserID, Login: v.Login}
		p.save()
		p.mu.Unlock()
		return nil
	}), nil
}

func (p *platforms) startYouTube(ctx context.Context, clientID, secret string) (*loginFlow, error) {
	clientID, secret = strings.TrimSpace(clientID), strings.TrimSpace(secret)
	if !reGoogleClient.MatchString(clientID) || !reGoogleSecret.MatchString(secret) {
		return nil, errors.New("The Client ID or the secret looks wrong. Both come from the OAuth client in your Google Cloud project.")
	}
	dc, err := p.deviceStart(ctx, p.ep.GoogleAuth+"/device/code", url.Values{"client_id": {clientID}, "scope": {ytScope}, "client_secret": {secret}})
	if err != nil {
		return nil, err
	}
	return p.beginLogin("youtube", dc, func(lctx context.Context) error {
		t, err := p.devicePoll(lctx, p.ep.GoogleAuth+"/token", url.Values{"client_id": {clientID}, "client_secret": {secret}, "device_code": {dc.DeviceCode}, "grant_type": {deviceGrantType}}, dc)
		if err != nil {
			return err
		}
		if t.RefreshToken == "" {
			return errors.New("Google gave no long-lasting login. Start again.")
		}
		title := p.ytChannelTitle(lctx, t.AccessToken)
		p.mu.Lock()
		p.load()
		p.keys.YouTube = ytKeys{ClientID: clientID, ClientSecret: secret, Access: t.AccessToken, Refresh: t.RefreshToken, Expires: p.now().Unix() + t.ExpiresIn, Channel: title}
		p.save()
		p.mu.Unlock()
		return nil
	}), nil
}

func (p *platforms) ytChannelTitle(ctx context.Context, access string) string {
	var ch struct {
		Items []struct {
			Snippet struct {
				Title string `json:"title"`
			} `json:"snippet"`
		} `json:"items"`
	}
	code, err := p.getJSON(ctx, p.ep.GoogleAPI+"/channels?part=snippet&mine=true", map[string]string{"Authorization": "Bearer " + access}, &ch)
	if err != nil || code != 200 || len(ch.Items) == 0 {
		return ""
	}
	return ch.Items[0].Snippet.Title
}

func pkce() (verifier, challenge string) {
	b := make([]byte, 48)
	rand.Read(b)
	verifier = base64.RawURLEncoding.EncodeToString(b)
	h := sha256.Sum256([]byte(verifier))
	return verifier, base64.RawURLEncoding.EncodeToString(h[:])
}

// startKick returns the address the user opens to allow access. redirect is this relay's own /kick/callback address.
func (p *platforms) startKick(clientID, secret, redirect string) (string, error) {
	clientID, secret = strings.TrimSpace(clientID), strings.TrimSpace(secret)
	if !reKickID.MatchString(clientID) || !reKickID.MatchString(secret) {
		return "", errors.New("The Client ID or the secret looks wrong. Both come from your app on Kick's developer page.")
	}
	ver, ch := pkce()
	sb := make([]byte, 16)
	rand.Read(sb)
	state := base64.RawURLEncoding.EncodeToString(sb)
	p.mu.Lock()
	p.load()
	p.keys.Kick.ClientID, p.keys.Kick.ClientSecret = clientID, secret
	p.logins["kick"] = &loginFlow{state: state, verifier: ver, redirect: redirect, expires: p.now().Add(10 * time.Minute)}
	delete(p.failed, "kick")
	p.mu.Unlock()
	q := url.Values{"client_id": {clientID}, "response_type": {"code"}, "redirect_uri": {redirect}, "scope": {kickScopes}, "code_challenge": {ch}, "code_challenge_method": {"S256"}, "state": {state}}
	return p.ep.KickID + "/oauth/authorize?" + q.Encode(), nil
}

// finishKick is called by the redirect page with the code.
func (p *platforms) finishKick(ctx context.Context, code, state string) error {
	p.mu.Lock()
	p.load()
	f, k := p.logins["kick"], p.keys.Kick
	p.mu.Unlock()
	if f == nil || f.state == "" || state != f.state || p.now().After(f.expires) {
		return errors.New("This login is not valid any more. Start it again in the settings.")
	}
	var t tokenResp
	st, err := p.postForm(ctx, p.ep.KickID+"/oauth/token", url.Values{"grant_type": {"authorization_code"}, "client_id": {k.ClientID}, "client_secret": {k.ClientSecret},
		"redirect_uri": {f.redirect}, "code_verifier": {f.verifier}, "code": {code}}, &t)
	if err != nil || st != 200 || t.AccessToken == "" {
		return errors.New("Kick did not accept the login.")
	}
	var me struct {
		Data []struct {
			Name string `json:"name"`
		} `json:"data"`
	}
	st, err = p.getJSON(ctx, p.ep.KickAPI+"/users", map[string]string{"Authorization": "Bearer " + t.AccessToken}, &me)
	if err != nil || st != 200 || len(me.Data) == 0 {
		return errors.New("Kick did not say who you are.")
	}
	p.mu.Lock()
	delete(p.logins, "kick")
	p.keys.Kick.Access, p.keys.Kick.Refresh, p.keys.Kick.Expires, p.keys.Kick.Login = t.AccessToken, t.RefreshToken, p.now().Unix()+t.ExpiresIn, me.Data[0].Name
	p.save()
	p.mu.Unlock()
	return nil
}

// disconnect removes one login.
func (p *platforms) disconnect(name string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.load()
	switch name {
	case "twitch":
		p.keys.Twitch = twitchKeys{}
	case "youtube":
		p.keys.YouTube = ytKeys{}
	case "kick":
		p.keys.Kick = kickKeys{}
	default:
		return
	}
	if f := p.logins[name]; f != nil && f.cancel != nil {
		f.cancel()
	}
	delete(p.logins, name)
	delete(p.failed, name)
	p.roles = map[string]roleHit{}
	p.save()
}

// platformState is what the settings page shows for one platform.
type platformState struct {
	Connected bool   `json:"connected"`
	Account   string `json:"account,omitempty"`
	Code      string `json:"code,omitempty"` // a login that waits for the user
	URL       string `json:"url,omitempty"`
	Problem   string `json:"problem,omitempty"`
}

func (p *platforms) states() map[string]platformState {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.load()
	out := map[string]platformState{
		"twitch":  {Connected: p.keys.Twitch.Refresh != "", Account: p.keys.Twitch.Login},
		"youtube": {Connected: p.keys.YouTube.Refresh != "", Account: p.keys.YouTube.Channel},
		"kick":    {Connected: p.keys.Kick.Refresh != "", Account: p.keys.Kick.Login},
	}
	for n, s := range out {
		if f := p.logins[n]; f != nil && f.userCode != "" && f.expires.After(p.now()) {
			s.Code, s.URL = f.userCode, f.url
		}
		s.Problem = p.failed[n]
		out[n] = s
	}
	return out
}

// clientIDs are shown again in the form, so a login can be started again without typing them.
func (p *platforms) clientIDs() map[string]string {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.load()
	return map[string]string{"twitch": p.keys.Twitch.ClientID, "youtube": p.keys.YouTube.ClientID, "kick": p.keys.Kick.ClientID}
}

// exportKeys / importKeys carry the logins through a backup (only ever inside the encrypted part).
func (p *platforms) exportKeys() []byte {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.load()
	if p.keys == (platformKeys{}) {
		return nil
	}
	b, _ := json.MarshalIndent(p.keys, "", "  ")
	return b
}

func (p *platforms) importKeys(data []byte) error {
	var k platformKeys
	if err := json.Unmarshal(data, &k); err != nil {
		return errors.New("The platform logins in the backup are not valid.")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.loaded = true
	p.keys = k
	p.roles = map[string]roleHit{}
	p.save()
	return nil
}

// ---- tokens ----

func (p *platforms) twitchToken(ctx context.Context) (twitchKeys, error) {
	p.mu.Lock()
	p.load()
	k := p.keys.Twitch
	p.mu.Unlock()
	if k.Refresh == "" {
		return k, errors.New("Twitch is not connected.")
	}
	if k.Access != "" && k.Expires-p.now().Unix() > 300 {
		return k, nil
	}
	t, err := p.refresh(ctx, p.ep.TwitchID+"/token", url.Values{"client_id": {k.ClientID}, "grant_type": {"refresh_token"}, "refresh_token": {k.Refresh}})
	if err != nil {
		p.noteGone("twitch", err)
		return k, err
	}
	p.mu.Lock()
	p.keys.Twitch.Access = t.AccessToken
	if t.RefreshToken != "" {
		p.keys.Twitch.Refresh = t.RefreshToken
	}
	p.keys.Twitch.Expires = p.now().Unix() + t.ExpiresIn
	p.save()
	k = p.keys.Twitch
	p.mu.Unlock()
	return k, nil
}

func (p *platforms) ytToken(ctx context.Context) (ytKeys, error) {
	p.mu.Lock()
	p.load()
	k := p.keys.YouTube
	p.mu.Unlock()
	if k.Refresh == "" {
		return k, errors.New("YouTube is not connected.")
	}
	if k.Access != "" && k.Expires-p.now().Unix() > 120 {
		return k, nil
	}
	t, err := p.refresh(ctx, p.ep.GoogleAuth+"/token", url.Values{"client_id": {k.ClientID}, "client_secret": {k.ClientSecret}, "grant_type": {"refresh_token"}, "refresh_token": {k.Refresh}})
	if err != nil {
		p.noteGone("youtube", err)
		return k, err
	}
	p.mu.Lock()
	p.keys.YouTube.Access = t.AccessToken
	p.keys.YouTube.Expires = p.now().Unix() + t.ExpiresIn
	p.save()
	k = p.keys.YouTube
	p.mu.Unlock()
	return k, nil
}

// noteGone shows "connect again" on the settings page when a platform withdrew the login.
func (p *platforms) noteGone(name string, err error) {
	if errors.Is(err, errLoginGone) {
		p.mu.Lock()
		p.failed[name] = err.Error()
		p.mu.Unlock()
	}
}

// ---- role checks ----

func (p *platforms) roleGet(key string) (roleHit, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	h, ok := p.roles[key]
	return h, ok && p.now().Sub(h.at) < roleKeep
}

func (p *platforms) rolePut(key string, h roleHit) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.roles) > 500 {
		p.roles = map[string]roleHit{}
	}
	h.at = p.now()
	p.roles[key] = h
}

// roleOf answers for one platform. known is false when the platform could not be asked.
func (p *platforms) roleOf(ctx context.Context, platform, user string) (known, subscriber, owner bool) {
	switch strings.ToLower(platform) {
	case "twitch":
		return p.twitchRole(ctx, user)
	case "youtube":
		return p.ytRole(ctx, user)
	case "kick":
		return p.kickRole(user)
	}
	return false, false, false
}

func (p *platforms) twitchRole(ctx context.Context, user string) (known, subscriber, owner bool) {
	u := nameKey(user)
	p.mu.Lock()
	p.load()
	k := p.keys.Twitch
	p.mu.Unlock()
	if u == "" || k.UserID == "" {
		return false, false, false
	}
	if u == nameKey(k.Login) {
		return true, false, true
	}
	if h, ok := p.roleGet("twitch|" + u); ok {
		return true, h.sub, false
	}
	k, err := p.twitchToken(ctx)
	if err != nil {
		return false, false, false
	}
	hdr := map[string]string{"Authorization": "Bearer " + k.Access, "Client-Id": k.ClientID}
	var who struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if code, err := p.getJSON(ctx, p.ep.TwitchAPI+"/users?login="+url.QueryEscape(u), hdr, &who); err != nil || code != 200 {
		return false, false, false
	}
	if len(who.Data) == 0 {
		p.rolePut("twitch|"+u, roleHit{})
		return true, false, false
	}
	var subs struct {
		Data []struct {
			UserID string `json:"user_id"`
		} `json:"data"`
	}
	code, err := p.getJSON(ctx, p.ep.TwitchAPI+"/subscriptions?broadcaster_id="+url.QueryEscape(k.UserID)+"&user_id="+url.QueryEscape(who.Data[0].ID), hdr, &subs)
	if err != nil || (code != 200 && code != 404) {
		return false, false, false
	}
	sub := code == 200 && len(subs.Data) > 0
	p.rolePut("twitch|"+u, roleHit{sub: sub})
	return true, sub, false
}

func (p *platforms) ytRole(ctx context.Context, user string) (known, subscriber, owner bool) {
	u := nameKey(user)
	p.mu.Lock()
	p.load()
	k := p.keys.YouTube
	p.mu.Unlock()
	if u == "" || k.Refresh == "" {
		return false, false, false
	}
	title := nameKey(k.Channel)
	if title == "" { // the login was made before the title was kept, or Google did not say: ask once
		tk, err := p.ytToken(ctx)
		if err != nil {
			return false, false, false
		}
		t := p.ytChannelTitle(ctx, tk.Access)
		if t == "" {
			return false, false, false
		}
		p.mu.Lock()
		p.keys.YouTube.Channel = t
		p.save()
		p.mu.Unlock()
		title = nameKey(t)
	}
	return true, false, u == title
}

func (p *platforms) kickRole(user string) (known, subscriber, owner bool) {
	u := nameKey(user)
	p.mu.Lock()
	p.load()
	login := p.keys.Kick.Login
	p.mu.Unlock()
	if u == "" || login == "" {
		return false, false, false
	}
	return true, false, u == nameKey(login)
}
