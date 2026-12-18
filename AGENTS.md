# AGENTS.md: VoiceStudio OBS Connector Relay

Notes for AI coding assistants and new contributors. Read this before changing code.
User-facing docs are in README.md. Version history is in CHANGELOG.md.

## What this is

A small native program written in Go (standard library only, one binary, no installer, no runtime needed).
It connects the browser extension (Chrome, Firefox) to OBS and runs on Windows 10/11 (tray icon, no window), macOS and Linux.
The extension is a separate project: https://github.com/eikira/VoiceStudio-SimpleVoice-OBS-Connector

```
Extension --POST /send?id=ID--> Relay <--GET /poll?id=ID--- OBS Browser Source (overlay.html)
                                  |                                        |
                                  +<--- POST /vs/v1/audio/speech ----------+
                                  |
                                  +--- /vs/* (voices, models, health, speech) ---> VoiceStudio (address: VOICESTUDIO setting)
```

- Default address `127.0.0.1:8787`. Only this computer can reach it unless the user chooses a LAN address (page `/network`, `--set-host`; see `network.go`). Private ranges are offered, VPN-looking adapters are flagged, and the saved address falls back to 127.0.0.1 if the PC no longer has it. Requests "from this computer" include the PC's own addresses (`isLocalClient`), because a LAN-only relay is reached through that address.
- The ID is the secret that pairs one extension with one OBS source (8-64 chars `[A-Za-z0-9_-]`).
- **Why the relay exists:** VoiceStudio refuses requests that come from web pages. A request made by this program is
  not one. Since 0.1.1 the extension and the OBS page talk **only to the relay**: `vs.go` passes four calls (`GET /vs/health`,
  `/vs/v1/audio/voices`, `/vs/v1/models`, `POST /vs/v1/audio/speech?id=`) to the address in `VOICESTUDIO` (default `http://127.0.0.1:3900`, set
  with `getVoiceStudio`/`setVoiceStudio`, saved by `/api/voicestudio`, `--set-voicestudio` or the tray menu). Nothing else under `/vs/` is
  passed. The `/tts` proxy and the overlay `endpoint` were removed in 0.1.5.
- **Pairing (0.1.5, protocol 4; 0.2.0, protocol 5):** `pair.go`. The relay owns the secret (`pairing-secret.txt`, 24 hex chars); it is shown on `/network` (this computer only), by `--show-secret` and `--new-secret`, and carried in the pairing code `SVOBS1-<base64url JSON {a,s}>-<CRC-32>`. `/send`, `/status`, `/v1/roles/check` and the `/vs/` GET calls (health, voices, models) are signed with the secret (`Authorization: SV4 ...`, `sign.go`, identical in SimpleVoice OBS's relay); `/info` (reports `kind: voicestudio`) and the OBS page's own calls (events, overlay, `POST /vs/v1/audio/speech?id=`) do not. The extension can never fetch or reset the secret.
- **Strict separation:** this relay serves VoiceStudio only; SimpleVoice OBS has its own relay on the same port 8787. `portBusyMessage` names the other program.

## Files

| Path | Role |
|---|---|
| `main.go` | Version, flags (`--port --host --set-port --set-host --yes-not-private --list-addresses --open-network --set-voicestudio --show-secret --new-secret --stop --open-folder --check-update --set-updates --restarted --version`), settings file, start and restart logic. |
| `network.go`, `network.html` | Listening address: adapter list (`listAdapters`, `classifyIP`, `looksVirtual`), `isLocalClient`, `dialHost`, `resolveHost` (fallback to 127.0.0.1), the page `/network` and `/api/network*`, `/api/voicestudio`. The page has the two prominent notices and the firewall note. |
| `vs.go` | VoiceStudio pass-through (`handleVS`), the VoiceStudio address (`cleanVoiceStudioURL`), `describeErr`, `vsStatus`. |
| `probe.go`, `gateway_windows.go`, `gateway_other.go` | The firewall connection attempt after start on a network address (`firewallProbe`) and the gateway lookup. |
| `proc_windows.go`, `proc_other.go` | `restartSelf` / `restartEnabled` (`RELAY_NO_RESTART=1` switches the restart off for tests). |
| `server.go` | HTTP server: `/` (text page), `/send`, `/events` (SSE hub; `poll.go` hands the same events to the pages, which must never keep a connection open), `/status`, `/info`, `/v1/roles/check`, `/open-folder`, `/shutdown`, static overlay files. |
| `pair.go`, `pair_test.go` | The pairing secret (`pairing-secret.txt`), the pairing code, `/api/secret`, `/api/secret/new`, `--show-secret`, `--new-secret`. |
| `platforms.go`, `platforms_test.go` | Twitch (device login, Helix), YouTube (device login, channel title) and Kick (login page, callback `/kick/callback`, this computer only): owner and subscriber lookups for the role check, 5 minute cache (`roleKeep`); logins in `platform-keys.json` (0600), written by `privateFilePaths`, part of the backup. Scopes: Twitch `channel:read:subscriptions`, Kick `user:read`. |
| `rumble.go`, `rumble_test.go` | Rumble Live Stream API (0.2.0): key file `rumble-key.txt` (0600), `connectRumble`, `rumbleRole` (30 s cache), `rolesCheck` (`POST /v1/roles/check`). The key is never logged, echoed or given to the extension. |
| `settings.go`, `settings.html` | The small settings page `/settings` (this computer only; changes need `X-Relay-Open: 1`): Rumble key, backup and restore. Tray menu entry `idSet`. |
| `backup.go`, `internal/aeszip/` | Password-protected backup (pairing secret, Rumble key, PORT/VOICESTUDIO/UPDATECHECK): AES-256 zip, password rules, check-then-write restore. |
| `sign.go`, `sign_test.go` | Signed calls (SV4), shared verbatim with SimpleVoice OBS's relay. |
| `update.go`, `update_test.go` | Update check: asks GitHub for the newest release tag once a day, compares versions, remembers the result. `go test` covers the version comparison. |
| `overlay.html`, `overlay.js` | The OBS Browser Source page. Embedded into the binary with `//go:embed`. Plays the speech. |
| `tray_windows.go` | Windows tray icon, menu (status page, open folder, log, change port, update entries, autostart), "Change port" window, autostart registry key. Raw Win32 calls through `syscall`, no libraries. |
| `tray_other.go` | macOS and Linux: no tray, runs in the terminal; `openPath` uses `open` / `xdg-open`. |
| `relay.ico`, `rsrc_windows_*.syso` | Icon and Windows resources. `tools/mkico.py` and `tools/mksyso.py` regenerate them. |
| `build.sh` | Cross-compiles all targets and makes the zips (`VoiceStudio-OBS-Connector-Relay-<version>-<OS>.zip`) into `dist/`; `bash build.sh windows\|mac\|linux` builds one. The folder inside each zip is always `VoiceStudio-OBS-Connector-Relay`, without version or OS, so an update can replace it. |
| `windows/`, `macos/`, `linux/`, `common/` | The per-OS files that go into the zips (start/stop/change-port scripts, `README.txt` of that system); `common/settings.txt` goes into every zip. Each OS has its own folder; keep it that way. |
| `*_test.go` | Go unit tests (network, VoiceStudio pass-through, probe, update version comparison, pairing, Rumble, platforms, signing, backup zip). `testmain_test.go` points the config folders (`HOME`, `XDG_CONFIG_HOME`, `APPDATA`, `LOCALAPPDATA`) at a temporary folder for the whole test run, so a test can never touch the real pairing secret or Rumble key of the person running it. |
| `tests/harness.js`, `tests/relay.test.js`, `tests/update.test.js`, `tests/protocol2.test.js`, `tests/network.test.js` | Tests that start the compiled binary and talk to it over HTTP. The harness gives each run its own temporary config folder and removes it afterwards, and reads the expected version from `main.go`. The update tests use a fake GitHub server and a fake file manager. |

## Design rules (keep these)

- **Standard library only.** No third-party Go modules. `go.mod` has no requirements. **One documented exception (0.2.0):** `internal/aeszip`, a small vendored copy of an AES zip library (MIT + BSD, notices in `THIRD-PARTY-NOTICES.txt`) for the encrypted backup; Go 1.24 or newer is needed (it uses `crypto/pbkdf2`).
- **Small binary, quiet.** Windows build uses `-H windowsgui` so no console window or taskbar button appears.
- **Windows 10 and 11 only.** Windows 7/8 are not supported on purpose (current Go needs Windows 10).
- **This computer only by default.** The listening address is `127.0.0.1` until the user chooses a LAN address. `/shutdown`, `/open-folder`, `/network` and `/api/*` only work from this computer (`isLocalClient`: loopback or one of the PC's own addresses) and the changing ones need a custom header. Offer private ranges only; flag VPN-looking adapters; non-private addresses need an explicit confirmation. Never offer `0.0.0.0` on the page.
- **Firewall probe:** one TCP attempt from the listening address to the gateway (port 80) after start on a network address, never in loopback mode, never to the internet.
- **Proxy errors** are mapped to the same short codes the overlay expects: `ECONNREFUSED`, `ENOTFOUND`, `ETIMEDOUT`.
- **GPL-3.0-or-later.** Keep the license, the copyright header (eikira), `THIRD-PARTY-NOTICES.txt` (Go's BSD license) and the credit to
  Social Stream Ninja (inspiration only; no SSN code).
- **Updates are manual.** The update check only informs (log, tray, `/info`, extension settings). Never download, replace or run files
  from the internet. The download page is the fixed `releasePage` constant, never a URL taken from GitHub's answer.
- The update check is on by default, can be switched off (`UPDATECHECK=off`, tray menu, `--set-updates`), and must stay quiet when GitHub is unreachable.
- `RELAY_UPDATE_URL` (environment variable) points the check at a fake server. It exists for the automatic tests only.
- `/open-folder` and `/shutdown` must stay protected: this computer only plus a custom header. Never add those headers to the CORS allow-list.
- **Protocol version:** `/info` reports `protocol` (`protocolVersion` in `server.go`: 4 since 0.1.5 (signed calls), 5 since 0.2.0 (role check)). The extension refuses to speak unless it is >= 4 (`RELAY_MIN_PROTOCOL`); it uses the role check only with >= 5. Raise it when the extension needs something new from the relay; keep old fields working.
- `/send` payload extras (0.0.7): `intro`, `kind` (only `chat`), `maxQueue` (1-100, only for chat). `validate()` rejects a malformed `intro` with 400. The overlay requests both clips in parallel, waits for both, plays intro then message; chat-kind items beyond `maxQueue` drop the oldest waiting chat item.
- Keep the HTTP interface compatible: the extension and overlay depend on `/send`, `/poll`, `/status`, `/vs/*` and `/info` (which the extension reads: `name`, `listening`, `adapter` and `voicestudio` too; the extension decides from `voicestudio` whether this relay can pass VoiceStudio through).

## Chat lines (protocol 6)

The chat page draws every line with left, center and right sections (`rows` in the chat style, `a,b|c|d`).

The chat page draws donations like other messages (only box colour, opacity, glow); the extension cuts lines to its length limit before sending, so the relay needs no change for that.

Extension: `lib/chatmaker.js` (settings, presets, own presets, donations, random lines, the packed line), `chat/` (the overlay page), `chatmaker-ui.js`. Content scripts add `don` (donation), `lid` (line id) and report removed rows (`chatdel`). The orders `{v:1,x:[ids]}`, `{v:1,xa:1}`, `{v:1,pin:id}` and `{v:1,unpin:id}` travel as chat lines; `POST /chat/control {act,lid,id,k}` (`chat.go`; this computer or a private address inside one of the PC's own networks, with the chat ID's control key kept in `chat-styles.json`) sends them to every room for the page `chat/control.html`. Relays: `chat.go` (identical in both), `chat_glue.go`, `chatpage/` (copies of `extension/chat/*` and `extension/lib/chatmaker.js`; copy them again after any change: `sh tools/sync-chat.sh <relay folder>` in the extension repository), `chat_test.go`, the message kind `chatline`, `/v1/chat/style`, `chat-styles.json`, the event `chatstyle`, the field `gain`.

## Settings

`PORT`, `HOST` and `VOICESTUDIO` are saved in `settings.txt` next to the executable, or in the user config folder if that is not writable.
`--set-port N`, `--set-host` and `--set-voicestudio` write it, `--stop` stops a running relay. Changing the port in the packaged scripts stops the old relay first, then saves.

## Build and test

```
go vet ./...
./build.sh                 # all platforms into dist/
go build -o relay-test .   # test binary the tests look for in the repo root
go test -race ./...        # unit tests (-race needs a C compiler: gcc)
node --test tests/*.test.js   # Node 18+, run from the repo root with the file list (the update tests take about 20 s)
```

The tests start the binary `relay-test` (`relay-test.exe` on Windows) in the repo root, or the one named in the `RELAY_BIN` environment variable. Assertions about Unix file modes are skipped on Windows (`runtime.GOOS`); the full suite is meant to run on Linux or macOS. Test addresses use `192.168.50.x` and `10.0.0.x`, never real ones.

## Known gaps

- The **Windows tray icon, menu ("Open relay folder", the update entries, "Listening address (network)...", "VoiceStudio address...", the balloon messages) and "Change port" window were only compiled
  and checked for struct sizes by the author's tooling** (the owner tested relay 0.1.1 with extension 0.3.0 on Windows and reported that it works). The Windows gateway lookup (`gateway_windows.go`) and the firewall prompt of Windows Firewall / simplewall depend on a real Windows machine. Test on Windows 10/11 after any change in `tray_windows.go`.
- The **Rumble API** was only tried against a fake server; the tray entry "Settings: Rumble API, backup..." and the settings page were not tried on a real Windows PC; the backup was not opened with 7-Zip (Python `pyzipper` reads it).
- macOS and Linux builds are tested with the tests above but there is no tray on those systems by design.
- There is no automatic update on purpose (see the design rules). People download new releases by hand; the relay only tells them.

## Releasing

Raise the version in `main.go` (the tests read it from there), add a short entry to `CHANGELOG.md`, run the tests, then `./build.sh` (or start a build workflow, below), and attach the three zips to a new
GitHub release with a matching tag. The changelog starts at 0.0.5, the first public version. Versions go 0.0.9, 0.1.0, 0.1.1 ...

## GitHub Actions
Two workflows, both by hand only (`workflow_dispatch`; never add a push, tag or schedule trigger, and never pre-select a runner, a job or a tick box): `.github/workflows/build-self-hosted.yml` (`runs-on: [self-hosted]`, the default label; the owner's own machines are the runners) and `build-github-hosted.yml` (`ubuntu-latest`). They are generated from one template, so they differ only in the runner and in a tool check of the self-hosted one. One run builds all three zips with `bash build.sh`, uploads them as one artifact and then makes or fills a DRAFT release `v<version>` titled `VoiceStudio OBS Connector Relay <version>` whose text is the CHANGELOG entry of the version (the `awk` step). The draft is looked up by its title and created through the REST API (`POST /releases`, id from the answer); each zip is uploaded to it, a zip of the same name replaced. The tick box `run_tests` is off by default; the tests it runs are `go vet`, `go test -race` and the Node tests. A self-hosted runner needs go, gh, curl, awk, sed, zip (or 7-Zip) and a POSIX shell, and for the tests Node.js. Before 0.2.1 there were three per-OS workflows; they were replaced. When the owner reports a log, read the failed step first.

## Emoji overlay

`emoji.go` and `emoji_test.go` are identical in both relays; `emojipage/` is copied from the extension (`tools/sync-chat.sh`; `rules.js` = `lib/emoji.js`). The relay passes emojis on and keeps the looks; all choosing and moving happens in the page.

## Credits roll

`credits.go` and `credits_test.go` are identical in both relays; `creditspage/` is copied from the extension (`tools/sync-chat.sh`). Signed calls `/v1/credits/*` feed the list; `/credits/credits.html?id=` draws it and starts again when OBS makes its source active.
