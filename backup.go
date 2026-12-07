// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

// A small password-protected backup of this relay's own secrets and settings: the pairing secret, the Rumble key, the
// Twitch, YouTube and Kick logins and the few settings. It is a zip with AES-256 encryption (readable by 7-Zip and similar programs). Everything but
// the manifest is encrypted, always, because the file holds secrets. A restore checks the whole file (password and
// integrity) before it changes anything.

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"strings"
	"time"
	"unicode"

	"voicestudio-obs-relay/internal/aeszip"
)

const (
	backupFormat    = "voicestudio-obs-relay-backup"
	backupFormatVer = 1
	backupMax       = 1 << 20
)

// settings that are carried over (not HOST: an address belongs to one computer)
var backupSettingKeys = []string{"PORT", "VOICESTUDIO", "UPDATECHECK"}

type backupManifest struct {
	Format        string   `json:"format"`
	FormatVersion int      `json:"formatVersion"`
	App           string   `json:"app"`
	AppVersion    string   `json:"appVersion"`
	Created       string   `json:"created"`
	Files         []string `json:"files"`
	Encrypted     bool     `json:"encrypted"`
}

// checkBackupPassword: at least 10 characters, one capital letter, one digit, one special character.
func checkBackupPassword(p string) error {
	if len([]rune(p)) < 10 {
		return errors.New("The password needs at least 10 characters.")
	}
	if len(p) > 200 {
		return errors.New("The password is too long (200 characters at most).")
	}
	var up, dig, sp bool
	for _, r := range p {
		switch {
		case unicode.IsUpper(r):
			up = true
		case unicode.IsDigit(r):
			dig = true
		case unicode.IsPunct(r) || unicode.IsSymbol(r):
			sp = true
		case unicode.IsControl(r):
			return errors.New("The password has a character that cannot be used.")
		}
	}
	if !up || !dig || !sp {
		return errors.New("The password needs at least one capital letter, one digit and one special character (for example ! # % & ?).")
	}
	return nil
}

func settingsText() []byte {
	s := readSettings()
	var b strings.Builder
	for _, k := range backupSettingKeys {
		if v := strings.TrimSpace(s[k]); v != "" && !strings.ContainsAny(v, "\r\n") {
			b.WriteString(k + "=" + v + "\r\n")
		}
	}
	return []byte(b.String())
}

// makeBackup returns the zip.
func makeBackup(password string) ([]byte, error) {
	if err := checkBackupPassword(password); err != nil {
		return nil, err
	}
	files := map[string][]byte{"pairing-secret.txt": []byte(pairSecret() + "\n"), "settings.txt": settingsText()}
	if k := readRumbleKey(); k != "" {
		files["rumble-key.txt"] = []byte(k + "\n")
	}
	if k := plats.exportKeys(); k != nil {
		files[platformKeyFile] = k
	}
	var names []string
	for _, n := range []string{"pairing-secret.txt", "settings.txt", "rumble-key.txt", platformKeyFile} {
		if _, ok := files[n]; ok {
			names = append(names, n)
		}
	}
	var buf bytes.Buffer
	zw := aeszip.NewWriter(&buf)
	man, _ := json.MarshalIndent(backupManifest{Format: backupFormat, FormatVersion: backupFormatVer, App: "VoiceStudio OBS Connector Relay", AppVersion: version,
		Created: time.Now().UTC().Format(time.RFC3339), Files: names, Encrypted: true}, "", "  ")
	w, err := zw.Create("manifest.json")
	if err == nil {
		_, err = w.Write(man)
	}
	for _, n := range names {
		if err != nil {
			break
		}
		var ew io.Writer
		if ew, err = zw.Encrypt(n, password, aeszip.AES256Encryption); err == nil {
			_, err = ew.Write(files[n])
		}
	}
	if err == nil {
		err = zw.Close()
	}
	if err != nil {
		return nil, errors.New("The backup could not be made.")
	}
	return buf.Bytes(), nil
}

type restoreResult struct {
	Restored      []string `json:"restored"`
	RestartNeeded bool     `json:"restartNeeded"`
	PairAgain     bool     `json:"pairAgain"`
}

func restoreError(err error) error {
	switch {
	case errors.Is(err, aeszip.ErrPassword):
		return errors.New("The password is wrong. Nothing was changed.")
	case errors.Is(err, aeszip.ErrAuthentication), errors.Is(err, aeszip.ErrChecksum):
		return errors.New("The backup is damaged (a check failed). Nothing was changed.")
	case errors.Is(err, aeszip.ErrDecryption):
		return errors.New("The backup could not be decrypted. Is the password right? Nothing was changed.")
	}
	return errors.New("The backup could not be read: " + err.Error() + ". Nothing was changed.")
}

// restoreBackup reads and checks everything first, then writes.
func restoreBackup(data []byte, password string) (*restoreResult, error) {
	zr, err := aeszip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(zr.File) == 0 || len(zr.File) > 8 {
		return nil, errors.New("This is not a backup of this program, or it is damaged.")
	}
	got := map[string][]byte{}
	var man *backupManifest
	for _, e := range zr.File {
		if e.UncompressedSize64 > 64<<10 {
			return nil, errors.New("This is not a backup of this program.")
		}
		switch e.Name {
		case "manifest.json", "pairing-secret.txt", "settings.txt", "rumble-key.txt", platformKeyFile:
		default:
			return nil, errors.New("This is not a backup of this program (an unexpected file is in it).")
		}
		if e.IsEncrypted() {
			e.SetPassword(password)
		}
		rc, err := e.Open()
		if err != nil {
			return nil, restoreError(err)
		}
		b, err := io.ReadAll(io.LimitReader(rc, 64<<10))
		rc.Close()
		if err != nil {
			return nil, restoreError(err)
		}
		got[e.Name] = b
	}
	mb, ok := got["manifest.json"]
	if !ok || json.Unmarshal(mb, &man) != nil || man.Format != backupFormat || man.FormatVersion != backupFormatVer {
		return nil, errors.New("This is not a backup of this program.")
	}
	if cmpVersion(man.AppVersion, version) > 0 {
		return nil, errors.New("This backup was made by a newer version (" + plainShort(man.AppVersion) + "). Update the relay first.")
	}
	res := &restoreResult{}
	// checked values
	var secret, key string
	if b, ok := got["pairing-secret.txt"]; ok {
		secret = strings.TrimSpace(string(b))
		if !isHex(secret, 24, 64) {
			return nil, errors.New("The pairing secret in the backup is not valid.")
		}
	}
	if b, ok := got["rumble-key.txt"]; ok {
		if key = cleanRumbleKey(string(b)); key == "" {
			return nil, errors.New("The Rumble key in the backup is not valid.")
		}
	}
	if b, ok := got[platformKeyFile]; ok {
		var check platformKeys
		if json.Unmarshal(b, &check) != nil {
			return nil, errors.New("The platform logins in the backup are not valid.")
		}
	}
	set := map[string]string{}
	if b, ok := got["settings.txt"]; ok {
		for _, line := range strings.Split(string(b), "\n") {
			line = strings.TrimSpace(line)
			i := strings.Index(line, "=")
			if i <= 0 {
				continue
			}
			k, v := strings.ToUpper(line[:i]), strings.TrimSpace(line[i+1:])
			allowed := false
			for _, a := range backupSettingKeys {
				allowed = allowed || a == k
			}
			if !allowed {
				continue
			}
			switch k {
			case "PORT":
				if !validPort(v) {
					continue
				}
			case "VOICESTUDIO":
				if v = cleanVoiceStudioURL(v); v == "" {
					continue
				}
			case "UPDATECHECK":
				if v != "on" && v != "off" {
					continue
				}
			}
			set[k] = v
		}
	}
	// now change things
	if secret != "" {
		if savePair(secret) == "" {
			return nil, errors.New("The pairing secret could not be saved.")
		}
		res.Restored = append(res.Restored, "pairing secret")
		res.PairAgain = true
	}
	if key != "" {
		if err := saveRumbleKey(key); err != nil {
			return nil, err
		}
		res.Restored = append(res.Restored, "Rumble key")
	}
	if b, ok := got[platformKeyFile]; ok {
		if err := plats.importKeys(b); err != nil {
			return nil, err
		}
		res.Restored = append(res.Restored, "Twitch, YouTube and Kick logins")
	}
	for k, v := range set {
		if err := writeSetting(k, v); err == nil {
			res.RestartNeeded = true
		}
	}
	if len(set) > 0 {
		res.Restored = append(res.Restored, "settings")
	}
	return res, nil
}

func plainShort(s string) string {
	if len(s) > 20 {
		s = s[:20]
	}
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' || r == '-' {
			return r
		}
		return '?'
	}, s)
}

func cmpVersion(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < 3; i++ {
		var x, y int
		if i < len(pa) {
			for _, c := range pa[i] {
				if c < '0' || c > '9' {
					break
				}
				x = x*10 + int(c-'0')
			}
		}
		if i < len(pb) {
			for _, c := range pb[i] {
				if c < '0' || c > '9' {
					break
				}
				y = y*10 + int(c-'0')
			}
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

// passwordFromHeader: the password travels in a header, percent-encoded (so any character survives).
func passwordFromHeader(v string) string {
	if p, err := url.PathUnescape(v); err == nil {
		return p
	}
	return v
}
