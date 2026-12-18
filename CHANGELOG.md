# Changelog (VoiceStudio OBS Connector Relay)

## 0.3.0
Adds what the credits roll and the emoji overlay of extension 0.5.0 need. Protocol stays 6; works with extension 0.3.5 or newer for speech.

- **New: credits roll** for the extension: the relay keeps the list of names (`credits.json`), serves `/credits/credits.html?id=` and takes the signed calls under `/v1/credits/`, including a test roll with made-up names. At the end everything except the closing line rolls off.
- **New: emoji overlay** for the extension: `/emoji/emoji.html?id=`, signed `/v1/emoji/*`, shown on the global page too when the extension says so.
- **Changed:** the settings page and the network page have the same look as SimpleVoice OBS and the extension, in two columns on a wide window.
- **Fixed:** with several OBS sources on one relay, pictures, videos and sounds could stop loading. The pages no longer keep a connection open; they ask the relay ten times a second.

**Not verified:** a live stream, the chat controls from a second PC.

## 0.2.5
Adds what the chat overlay of extension 0.4.5 needs. Protocol 6 (was 5). Works with extension 0.3.5 or newer for speech, 0.4.5 for the chat overlay. Numbered 0.2.5 (0.2.1 rounded up).

- **New: chat overlay support.** The extension sends chat lines (`chatline` in `/send`); the relay shows them on the pages under `/chat/` and keeps the look per chat ID (`POST /v1/chat/style`, signed, up to 32 KB, saved in `chat-styles.json`).
- **New: chat controls.** `/chat/control.html?id=&k=` and `POST /chat/control` pin, unpin and delete messages on every open overlay. They work from this PC and from devices in the relay's own network (never from the internet), and only with the chat ID and its control key, which the extension sets with the look.
- **New:** `gain` (0.1 to 1.5) for one spoken message, so the OBS page can play it louder than 100 %. The chat inside the global OBS page makes no sound.
- **Changed:** the network page and the start-up warning now say what others on your network can do without the pairing secret (have audio made for themselves; see what your OBS page gets if they know your ID). Sending to your OBS page needs the secret. The role-check text in the settings page says it only adds rights.
- **Fixed:** the message "Could not reach VoiceStudio" names a refused connection correctly on Windows in other languages.

**Tested:** the Go tests (including the chat controls and their network and key checks), vet and gofmt clean, on Linux; a real relay on Windows with the chat page and the controls in a browser. **Not verified:** OBS's own browser, a live stream, the chat controls from a second PC.

## 0.2.1
Works with extension 0.4.2 (and 0.3.5 or newer for speech). Small fix release; protocol stays 5.

- **Fixed: a damaged or hand-made backup zip could crash the relay.** A file entry that claimed to be encrypted but came with no password made the zip reader panic; it now answers "password needed".
- **Fixed: the tests no longer touch your real settings.** Some tests deleted or rewrote the pairing secret and the Rumble key of whoever ran them. All tests now run in a temporary config folder that is removed afterwards.
- **Fixed: the tests run on Windows too** (checks of Unix file modes are skipped there; test binary name, profile folders and cleanup handled). The tests read the expected version from `main.go`.
- **Fixed: the shared signing file** (`sign.go`, identical in SimpleVoice OBS's relay) allowed large bodies on the wrong path; the voice upload path is `/v1/voices/draft`. No effect on this relay, which has no such call.
- **Documentation:** the README now lists every outgoing connection (Rumble, Twitch, YouTube, Kick besides the GitHub update check), the routes `/`, `/api/secret`, `/api/secret/new`, `/kick/callback` and the options `--show-secret` and `--new-secret`; the `speed` field is gone from the `intro` description. The per-system READMEs no longer name a version, name the real Linux program files and list all tray entries.
- **Licence:** GPL-3.0-or-later everywhere (README, files that named it). The AES zip library keeps its own MIT/BSD notices.
- **Repository:** the per-system files moved from `packaging/` to `windows/`, `macos/`, `linux/` and `common/`. Three per-system workflows became two: one for a self-hosted runner and one for a GitHub-hosted runner; each builds all three zips and makes a draft release (see README).
- **Tests use neutral addresses** (`192.168.50.x`, `10.0.0.x`).
- **Tested:** `gofmt`, `go vet`, `go test -race` and the 38 Node tests on Linux (Ubuntu) and macOS (Apple Silicon); on Windows only compile and `go vet`. **Not verified:** the Windows tray and settings page on a real PC, the Rumble API and the platform logins against live accounts, 7-Zip opening a backup, the new workflows on GitHub (read and parsed only). One run of the Node test `--show-secret: the pairing code carries the port...` failed once on Linux and passed in every repeat; the cause is not established.

## 0.2.0
Works with extension 0.4.0 (relay protocol 5). Extension 0.3.5 still works with it for speech (protocol 4 is accepted); only the role check below needs 0.4.0.

- **New: Rumble API for a role check.** A small settings page (this computer only: Windows tray menu *Settings: Rumble API, backup...*, or `http://127.0.0.1:8787/settings`) takes your Rumble Live Stream API key. With it the relay can say whether a chat name is a subscriber or the channel's own account (`POST /v1/roles/check`, signed; the answer is 30 seconds old at most). The extension still reads the badges in the chat page; it is asked when those badges are not enough and only adds rights. **The key never leaves the relay**: it is not given to the extension, to a web page or to OBS, and not written to the log. It is stored in `rumble-key.txt` (only this user can read it) and goes only to rumble.com.
- **New: the same sure role check for Twitch, YouTube and Kick** (settings page: *Connect* per platform). Twitch says owner and subscribers; YouTube and Kick say only whether a name is the channel's own account (neither has a public list of members or subscribers). The logins stay in `platform-keys.json` (only this user can read it) and are never given to the extension. Not tried against live accounts.
- **New: password-protected backup and restore** (on the same page). One zip with the pairing secret, the Rumble key, the platform logins and the few settings (port, VoiceStudio address, update check; not the listening address, which belongs to one computer). Password: 10 or more characters with a capital letter, a digit and a special character. Everything except a small manifest is encrypted with AES-256 (the WinZip method). A restore checks the whole file first, then writes. This uses a small vendored copy of an AES zip library (`internal/aeszip`; the one exception to "standard library only", see THIRD-PARTY-NOTICES.txt). Building now needs Go 1.24 or newer.
- **`/info` reports `protocol: 5`.**
- **Build:** `build.sh` can build one system (`bash build.sh windows|mac|linux`) and uses 7-Zip where there is no `zip`. New in the repository: three GitHub Actions workflows (`.github/workflows/build-linux.yml`, `-macos.yml`, `-windows.yml`), started by hand only; each builds that system's zip from source and end by making (or filling) a draft release with this entry as its text. They were run on GitHub on 8 December and the owner reported all builds green.
- **Documentation:** the 0.1.5 entry and the README said "Bearer" and "protocol 3". Since 0.1.5 every call of the extension is signed (`Authorization: SV4 ...`, protocol 4); corrected.
- **Tested:** `go vet` and `gofmt` for Linux, Windows and macOS; `go test -race` (a fake Rumble server, the backup round trip, wrong passwords, damaged files); the Node tests against the built program; the extension's tests against this relay; the backup read with another zip program (Python `pyzipper`). **Not verified:** the Rumble API against a real channel (fake server only); opening the backup in 7-Zip; the new tray entry and the settings page on a real Windows PC; macOS and Linux on real machines; against a real VoiceStudio.
- Events and alerts of the platforms are not part of this relay (SimpleVoice OBS has them); here the platforms serve the role check only.

## 0.1.5
Works with extension 0.3.5 (needs protocol 4, signed calls). Older extensions do not work with this relay.

- **Mandatory pairing.** The relay makes, shows and resets the secret; the extension can never pull or reset it. Paste the secret or the pairing code (it also holds the address) into the extension once. `/send`, `/status` and the VoiceStudio GET calls (health, voices, models) are signed with the secret (`Authorization: SV4 ...`); a wrong secret waits 500 ms and gets 401. `/info` and the OBS page (ID only) stay open. Show or renew it: page `/network`, Windows tray "Pairing secret...", `--show-secret`, `--new-secret`.
- **`/info`** reports `kind: "voicestudio"` and `protocol: 4`.
- **VoiceStudio only.** The `/tts` proxy and the overlay `endpoint` are removed. Port 8787 is shared with SimpleVoice OBS's relay, so one runs at a time; if the other holds the port you get a clear message.
- Fixed: `--show-secret --port N` printed a pairing code with port 8787.
- **Tested:** `go vet`, `go test -race`, the Node tests against the built program, and a real Chrome with the real extension against this relay. **Not verified:** the Windows tray menu and secret page on a real Windows PC; macOS and Linux on real machines; against a real VoiceStudio.

## 0.1.3
Works with extension 0.3.2 (and 0.3.1, 0.3.0, 0.2.0, 0.1.1 as before). No change in behavior.

- Internal: the code that hands VoiceStudio's answer on is shared by the voices, models and speech calls.
- The port notice on the `/network` page, in the command-line hint and in the packaging READMEs no longer mentions the extension's *Detect relay* (removed in extension 0.3.2): the extension reaches the relay at the Relay address you set there.
- Cleanup: two outdated comments in the overlay script were corrected.
- **Tested:** `go vet`, `go test`, the Node tests against the built program. **Not verified:** the Windows tray menu and the network page in a real Windows session.

## 0.1.2
Works with extension 0.3.1 (and 0.3.0, 0.2.0, 0.1.1 as before). Small fix release; nothing else changed.

- **Fixed: the Copy button on the "Listening address" page (/network) did nothing.** The browser only allows its copy function on secure pages; the page opened over a network address (http://192.168...) is not one, so the button silently did nothing. It now copies through a fallback. It shows "Copied" only when the copy worked; otherwise it selects the address and shows "Press Ctrl+C" (Cmd+C on a Mac).
- **Linux:** the same page now shows a short firewall hint (only on Linux): if the extension on another computer cannot find the relay, check `sudo ufw status` and allow the port.
- **Tested:** `go test`, `go vet`, the page's script with a simulated browser (copy works / copy blocked). **Not verified:** the button in a real browser on a real network address; the Linux hint on a real Linux machine; macOS (built only).

## 0.1.1
Works with extension 0.3.0 (for VoiceStudio the extension needs this relay, 0.1.1 or newer) and, as before, with extension 0.1.1 and 0.2.0 for everything except the new network features.

- **VoiceStudio goes through the relay.** The relay knows where VoiceStudio is (setting `VOICESTUDIO`, default `http://127.0.0.1:3900`, right when VoiceStudio runs on the same computer as the relay) and passes four calls through: `GET /vs/health`, `GET /vs/v1/audio/voices`, `GET /vs/v1/models` and `POST /vs/v1/audio/speech` (needs `?id=`). Nothing else is passed through. The extension (0.3.0) and the OBS page now only need the relay's address: no second address for VoiceStudio, no `&endpoint=` in the OBS URL, and VoiceStudio never sees a web page's request.
- **Set where the relay finds VoiceStudio:** Windows tray menu "VoiceStudio address...", the `/network` page (section "VoiceStudio address", with a check), `--set-voicestudio ADDRESS`, or `VOICESTUDIO=` in `settings.txt`. The change applies at once, no restart.
- **Listening address:** choose which network address the relay answers on, for OBS or the extension on another computer. A page that only this computer can open (`/network`) lists the addresses of this computer with the adapter name of each. Private ranges (192.168.x.x, 10.x.x.x, 172.16-31.x.x) are offered; adapters whose names look like a VPN or a virtual adapter, and the 100.64.x.x range, are marked in red; other (not private) addresses are hidden in a section with a red warning and a confirmation box. Two prominent notices: choose your real network, not a VPN; and the extension's Detect looks on one port only, so the port must match.
- Opened from: Windows tray menu "Listening address (network)...", macOS `Network Address.command`, Linux `network.sh`, or `--open-network`. Without a browser: `--list-addresses` and `--set-host ADDRESS` (`--yes-not-private` confirms a not-private address). Saving restarts the relay. The page also shows the address to enter in the extension (with the adapter name and a Copy button).
- If the saved address no longer belongs to this computer (the network changed), the relay starts on this PC only (127.0.0.1) and says why on the page and in the log.
- **Firewall question:** when the relay starts on a network address, it makes one short connection attempt from that address to the gateway of that network (port 80; the answer does not matter, and nothing goes to the internet). A firewall such as Windows Firewall or simplewall only asks about a program when it sees its traffic; listening alone shows nothing. The log says what happened ("Firewall check: ..."). Never done in "this PC only" mode. The gateway comes from Windows (adapter list) or, on Linux, from the default route of that adapter; otherwise the .1 address of the network is used.
- The panel-like calls (`/shutdown`, `/open-folder`, the network page) accept requests from this computer under any of its own addresses, not only 127.0.0.1, because with a LAN address the local PC reaches the relay through that address. The tray menu and `--stop` use the listening address.
- `GET /info` also reports `name`, `listening` (the address it listens on), `adapter` and `voicestudio` (the address it uses for VoiceStudio), so the extension can recognise this relay when it searches the network and show where it listens.
- `HOST=0.0.0.0` in `settings.txt` still works but is no longer recommended.
- Older extensions that send their own `endpoint` keep working (the OBS page still understands it).
- **Tested by the owner:** relay 0.1.1 together with extension 0.3.0 on Windows; he reported that it works as wanted (what exactly was tried is not recorded here).
- **Not verified by the author's tooling:** macOS and the Windows tray menu entries (built and checked with `go vet` only); the Windows gateway lookup; the exact behaviour of Windows Firewall and simplewall; real LAN and VPN adapters (adapter detection is by name and address range and was tested with simulated lists); a VoiceStudio on a second computer (tested with a fake VoiceStudio on one computer: voices, models, health and speech through the relay, played by the OBS page in Chrome).

## 0.0.8
- Names and links only, nothing else changed: the Chrome extension is now called **VoiceStudio+SimpleVoice OBS Connector** (it also works with SimpleVoice OBS) and lives at github.com/eikira/VoiceStudio-SimpleVoice-OBS-Connector. This relay is still the one for VoiceStudio, and its own name and address are unchanged. Works with extension 0.1.1 and 0.2.0.

## 0.0.7
- **Two-voice messages:** a request can carry an `intro` clip (for example "Paul says" in its own voice). The OBS page requests both clips, waits until both are ready, then plays intro and message one after the other. If only the intro fails, the message is still read.
- **Chat lines (`kind: chat`):** when more than `maxQueue` chat lines are waiting, the oldest are dropped. Commands are never dropped.
- `GET /info` now also reports `protocol: 2`. **Extension 0.1.1 needs this relay (0.0.7 or newer) and refuses to work with an older one.**

## 0.0.6
- **Update check:** once a day the relay asks GitHub which version is the newest. Windows: a message at the tray icon and an
  "Update available" menu entry; all systems: a line in the log and a notice in the extension's settings. Nothing is installed
  automatically. Switch it off in the tray menu or with `UPDATECHECK=off` in `settings.txt`.
- **Open folder:** tray menu "Open relay folder", `--open-folder`, and a button in the extension's settings.
- `--check-update` and `--set-updates on|off`. macOS and Linux zips get a "check for updates" script.
- New `GET /info` (version and update state) and `POST /open-folder` (this computer only, needs a header a web page cannot send).

## 0.0.5
- First public release on GitHub. Same program as 0.0.4; copyright holder and links to the Chrome
  extension added.

## 0.0.4
- Released under GPL-3.0 (free and open source). License, notices and credit to Social Stream Ninja added.

## 0.0.3
- Name: VoiceStudio OBS Connector Relay (files are named VoiceStudio-OBS-Connector-Relay...).
- Change the port from the program: Windows tray menu "Change port..." (the relay restarts by
  itself); macOS "Change Port.command"; Linux `./change-port.sh PORT`; or `--set-port PORT`.
- Dropped Windows 7/8 support (Windows 10/11 only).

## 0.0.2
- Rewritten in Go as one native program per system: no Node.js and no install needed.
- Windows: silent, notification-area icon with menu, Stop Relay.vbs, optional start with Windows.
- macOS (Intel, Apple Silicon) and Linux (x64, ARM64): start/stop scripts, optional start at login.
- `--stop` closes a running relay (from this computer only).

## 0.0.1
First separate release (Node.js based).
