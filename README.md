# VoiceStudio OBS Connector Relay

[![License: GPL v3](https://img.shields.io/badge/license-GPLv3-blue.svg)](LICENSE)

A small background program that connects the **[VoiceStudio+SimpleVoice OBS Connector](https://github.com/eikira/VoiceStudio-SimpleVoice-OBS-Connector)** browser
extension (Chrome and Firefox) to **OBS Studio**. It is the second half of a pair: the extension reads your stream chat,
this relay carries the speech request to OBS, where an invisible Browser Source plays it.

> **You need both.** This relay does nothing on its own. Get the browser extension here:
> **[VoiceStudio-SimpleVoice-OBS-Connector](https://github.com/eikira/VoiceStudio-SimpleVoice-OBS-Connector)**

## What it does

    browser extension  --->  this relay  --->  OBS Browser Source
    (reads !commands         (127.0.0.1:8787)    (plays the audio)
     from your chat)              |                    |
                                  +---- VoiceStudio ---+   (voices, models and speech are passed
                                        (your voices)       through the relay)

- Gives every user an OBS Browser Source URL with their own unique ID.
- Plays requests one after another, in order, through OBS.
- **Passes VoiceStudio through.** The extension and the OBS page only talk to the relay; the relay asks
  VoiceStudio for the voice list, the model list and the speech (VoiceStudio refuses requests that come
  straight from a web page). Where VoiceStudio is, is a setting of the relay, so VoiceStudio can run on
  another computer without a second address anywhere.
- **Listening address.** By default only this computer can reach the relay. For OBS or the extension on
  another computer you choose your real network address on a page of the relay (adapter names shown,
  VPN adapters flagged). See "Another computer" below.
- **Mandatory pairing.** The relay makes a secret the first time it starts and shows it (and a pairing code that also holds the address) on its page
  (`/network`, Windows tray menu "Pairing secret..."; `--show-secret`, `--new-secret`). Paste one of them once into the extension, section
  "Pairing with Speechrelay". The extension can never read or reset it. The OBS page needs only its ID.
- **Rumble API (optional, highly recommended).** On the relay's small settings page (Windows tray menu *Settings: Rumble API, backup...*, or `/settings` on this computer) you paste your Rumble Live Stream API key. When the badges in the chat are not enough, the extension then asks the relay whether a chat name is a subscriber or the channel's own account. It only adds rights: a badge in the chat is accepted without asking. The key stays in the relay (a file only your user can read) and is never given to the extension, OBS or a web page.
- **Backup and restore.** The same page makes one password-protected zip (AES-256) with the pairing secret, the Rumble key, the platform logins and keys, and the few settings, and restores it. Password: 10 or more characters, a capital letter, a digit and a special character. Without the password the file cannot be opened; there is no recovery.
- **VoiceStudio only.** SimpleVoice OBS has its own relay. Both use port 8787, so one runs at a time; each says so when the other holds the port.
- One file, nothing to install. Runs silently in the background (Windows: notification-area icon
  with a Stop button).

## Requirements

| | |
|---|---|
| **System** | Windows 10 / 11, macOS (Intel or Apple Silicon), or Linux (x64 or ARM64) |
| **OBS Studio** | with a Browser Source (included in OBS) |
| **VoiceStudio** | running on the same computer as the relay, or on another one that the relay can reach (default `http://127.0.0.1:3900`; set on the relay, see below) |
| **Browser extension** | [VoiceStudio+SimpleVoice OBS Connector](https://github.com/eikira/VoiceStudio-SimpleVoice-OBS-Connector) 0.3.5 or newer, 0.4.5 recommended (needed for the chat overlay) (Chrome, a Chromium-based browser, or Firefox) |

No Node.js, Go or any other install is needed.

## Download

Get the zip for your system from the **[latest release](https://github.com/eikira/VoiceStudio-OBS-Connector-Relay/releases/latest)**:

| System | File |
|---|---|
| Windows 10 / 11 | `VoiceStudio-OBS-Connector-Relay-<version>-Windows.zip` |
| macOS | `VoiceStudio-OBS-Connector-Relay-<version>-macOS.zip` |
| Linux | `VoiceStudio-OBS-Connector-Relay-<version>-Linux.zip` |

Unzip it. You get a folder named `VoiceStudio-OBS-Connector-Relay` (the same name for every version; put it somewhere permanent). Then:

- **Windows:** double-click `VoiceStudio-OBS-Connector-Relay.exe`. Stop it with `Stop Relay.vbs` or
  the tray icon menu. Windows SmartScreen may warn about an unsigned program: *More info -> Run anyway*.
- **macOS:** right-click `Start Relay.command` -> Open (first time only). Stop with `Stop Relay.command`.
- **Linux:** `./start.sh`, stop with `./stop.sh`.

Each zip has a short README with the details (changing the port, starting at login).
The default port is **8787**; use `http://127.0.0.1:8787` as "Relay address" in the extension.

## Another computer: listening address, VoiceStudio address, firewall

**Listening address.** The relay answers on `127.0.0.1` (this computer only) until you choose otherwise. To reach it from another
computer in your network, open the page where you choose the address: Windows tray menu *Listening address (network)...*,
macOS `Network Address.command`, Linux `network.sh`, or `--open-network`. The page (it opens only on this computer):

- lists the addresses of this computer with the **adapter name** beside each one;
- offers private ranges only (192.168.x.x, 10.x.x.x, 172.16-31.x.x). Adapters that look like a VPN or a virtual adapter and the
  100.64.x.x range are marked in red. Other addresses sit in a separate red-warned section and need a confirmation;
- shows two notices: **choose your real home or office network, not a VPN adapter**, and **the extension reaches the relay at the Relay address you set there, so set the new address after a change**;
- shows the address to enter in the extension (*Relay address*), with a Copy button.

Saving restarts the relay. Without a browser: `--list-addresses`, then `--set-host ADDRESS`. Everything the extension does needs the pairing
secret and the OBS page needs only its ID, so use a network address only on a network you trust.

**Firewall.** Right after the relay starts on a network address it makes one short connection attempt from that address to the
gateway of that network, so that Windows Firewall, simplewall or similar can ask about this program. Allow it for your private
network. The answer to the attempt does not matter and nothing is sent to the internet. To test from the other computer, set the
Relay address in the extension and click *Check now*.

**VoiceStudio address.** The relay looks for VoiceStudio at `http://127.0.0.1:3900` (VoiceStudio on the same computer). If VoiceStudio
runs on another computer, enter its address on the same page (section *VoiceStudio address*, with a check), in the tray menu
*VoiceStudio address...*, with `--set-voicestudio http://ADDRESS:3900`, or as `VOICESTUDIO=` in `settings.txt`. VoiceStudio itself
must accept connections from the network in that case.

## Updating

The relay tells you when a new version is out, but **never installs anything by itself**. You update by hand:

1. Stop the relay (Windows: tray icon -> *Stop relay and exit*; macOS/Linux: the stop script).
2. Download the new zip from the [latest release](https://github.com/eikira/VoiceStudio-OBS-Connector-Relay/releases/latest) and unzip it.
3. Copy **everything inside** the unzipped folder (not the folder itself) over the old files in the folder where the relay lives. **Keep your own `settings.txt`** if you changed the port.
4. Start the relay again.

**Where is the relay's folder?** Windows: tray icon -> *Open relay folder*. Any system: in the extension's
settings click *Open relay folder* (the relay must be running), or run the program with `--open-folder`.

**How you are told:** Windows shows a message at the tray icon and adds *Update available* to its menu.
On every system the relay writes it to its log and the extension's settings show the relay's version
and whether a newer one exists. `--check-update` (or the *check-update* script in the macOS and Linux zips) asks right away.
The daily check can be switched off in the tray menu, or with `UPDATECHECK=off` in `settings.txt`.

## Build from source

    ./build.sh          # needs Go 1.24+ and zip (or 7-Zip); writes the download zips to ./dist (each zip is built from the windows/, macos/ and linux/ folders and common/settings.txt)
    ./build.sh windows  # one system only (also: mac, linux)
    go build .          # just the program for this machine

One Go program using only the standard library, plus one small vendored copy of an AES zip library (`internal/aeszip`, MIT and BSD licences, see THIRD-PARTY-NOTICES.txt) for the encrypted backup. Nothing is downloaded when you build. The Windows notification-area
icon is made with direct Win32 calls. The icon on the .exe comes from `rsrc_windows_*.syso`
(regenerate with `python3 tools/mkico.py && python3 tools/mksyso.py`, needs `pip install pillow`).

Tests: `go vet ./... && go test -race ./...` (no extras), and with Node 18+: `go build -o relay-test . && node --test tests/*.test.js`

### Build on GitHub (Actions)

Under *Actions* in the repository there are two workflows: `VoiceStudio OBS Connector Relay build (self-hosted runner)` (runs on a machine of your own that you registered as a runner with the default label) and `... (GitHub-hosted runner)`. **Neither starts by itself** (no push, tag or schedule starts anything, and nothing is pre-selected); open one in the left list and press *Run workflow*. One run builds all three downloads (Windows, macOS, Linux) from the source in the repository and attaches them to the run (*Artifacts*). Then a **draft** release `v<version>` appears on the *Releases* page (or is filled, if a draft of that version exists; a zip of the same name is replaced) with the matching entry of `CHANGELOG.md` as its description; nothing is published until you press *Publish release*. The tick box *Run the tests before building* is off until you tick it. If a run fails, the log of the failed step says why.

## Command line

    --port N        listen on port N (default 8787)
    --host H        listen address (default 127.0.0.1 = this computer only)
    --list-addresses     list the addresses of this computer with their adapters
    --set-host ADDRESS   save the listening address (an address from --list-addresses, or 127.0.0.1)
    --yes-not-private    with --set-host: confirm an address that is not in a private range
    --open-network       open the page where the listening address and the VoiceStudio address are set
    --set-voicestudio URL  save where this relay finds VoiceStudio (default http://127.0.0.1:3900)
    --set-port N    save the port to settings.txt (1024-65535)
    --stop          close a running relay (this computer only)
    --open-folder   open the folder the program runs from
    --show-secret   print the pairing secret and the pairing code
    --new-secret    make a new pairing secret and print the pairing code (the extension must get the new one)
    --check-update  ask GitHub whether a newer version exists and print the answer
    --set-updates on|off   switch the daily update check on or off (saved to settings.txt)
    --version

Settings live in `settings.txt` next to the program (`PORT`, `HOST`, `VOICESTUDIO`, `UPDATECHECK`). Command line beats
environment variables (`PORT`, `HOST`, `VOICESTUDIO`) beats the file.

## HTTP interface

| Route | Use |
|-------|-----|
| `GET /` | a short text page: the program's name, version and where the OBS source and the network page are |
| `GET /overlay.html?id=ID`, `/overlay.js` | the OBS browser source page (embedded in the program) |
| `GET /poll?id=ID&k=KEY` | what the OBS pages ask ten times a second: the events for that ID since the last call (they do not stay connected, so any number of Browser Sources works) |
| `GET /events?id=ID` | the same events as Server-Sent Events, for other programs and tests; no page uses it, because an open connection counts against the six a browser allows to one address |
| `POST /send?id=ID` (signed with the secret: `Authorization: SV4 ...`) | the extension posts a speech request (validated, then sent to every OBS page with that ID). Optional fields (0.0.7): `intro` (a second clip `{text, voice}` that is played first), `kind` (`chat` for read-all lines) and `maxQueue` (1-100, waiting chat lines before the oldest are dropped). |
| `GET /status?id=ID` (signed) | `{ok, listeners}`; this is also the extension's secret check (wrong secret: 500 ms delay, then 401) |
| `GET /vs/health`, `/vs/v1/audio/voices`, `/vs/v1/models`; `POST /vs/v1/audio/speech?id=ID` (the voice list, models and health are signed with the secret; the speech call is the OBS page's and needs only the ID) | passed through to VoiceStudio at the address set in the relay (`VOICESTUDIO`). Nothing else under `/vs/` is passed. |
| `GET /info` (open, no secret) | `{ok, name, kind: "voicestudio", version, protocol, listening, adapter, voicestudio, updateCheck, latest, updateAvailable, downloadUrl}`: the program's name and version, the protocol number (4 since 0.1.5: signed calls; 5 since 0.2.0: the role check; 6: chat overlay; extension 0.3.5 needs 4), where it listens (and the adapter), where it looks for VoiceStudio, and what the update check found |
| `GET /api/secret`, `POST /api/secret/new` | the pairing secret and pairing code for the `/network` page, and a new secret. This computer only; the POST also needs the header `X-Relay-Open: 1`. |
| `GET /network`, `GET /api/network`, `POST /api/network/host`, `GET/POST /api/voicestudio` | the page and calls for the listening address and the VoiceStudio address. This computer only (it counts the PC's own addresses too); the POSTs also need the header `X-Relay-Open: 1`. |
| `POST /v1/roles/check` (signed) | body `{"platform":"rumble|twitch|youtube|kick","user":"name"}`; answer `{ok, known, subscriber, owner}`. `known` is false when that platform is not connected or could not be asked. Rumble and Twitch know the owner and subscribers; YouTube and Kick only the owner. No key or login is ever part of an answer. |
| `GET /chat/chat.html?id=` | Protocol 6: the chat overlay page (with `chat.css`, `chat.js`, `chatmaker.js`); chat lines arrive through `/send` as `chatline` |
| `GET /chat/control.html?id=&k=`, `POST /chat/control` (this computer or the relay's own network, with the control key) | Pin, unpin and delete chat messages on every open overlay (OBS dock or browser tab) |
| `GET /emoji/emoji.html?id=`, `/emoji/look?id=` | The emoji overlay page and its look |
| `POST /v1/emoji/add`, `look`, `do` (signed) | Emojis seen in chat, the look, test and clear |
| `GET /credits/credits.html?id=`, `/credits/data?id=` | The credits roll page and its list |
| `POST /v1/credits/add`, `look`, `reset`, `roll` (signed) | The credits list, fed by the extension |
| `POST /v1/chat/style` (signed) | The look of the chat overlay, up to 32 KB |
| `GET /settings`, `GET/POST /api/rumble`, `POST /api/rumble/disconnect`, `GET /api/platform`, `POST /api/platform/connect`, `POST /api/platform/disconnect`, `POST /api/backup/create`, `POST /api/backup/restore`, `GET /kick/callback` | the settings page (Rumble API key, Twitch, YouTube and Kick logins, backup and restore). This computer only; changes also need the header `X-Relay-Open: 1`. The backup password travels in the header `X-Backup-Password` (percent-encoded). |
| `POST /open-folder` | opens the relay's own folder in the file manager. Only from this computer and only with the header `X-Relay-Open: 1`. |
| `POST /shutdown` | closes the relay. Only from this computer and only with the header `X-Relay-Stop: 1`. |

The ID is the secret: 8-64 characters `[A-Za-z0-9_-]`, generated by the extension. The relay listens on
`127.0.0.1` by default. To use it from another computer, choose the address of your real home or office network (not a VPN adapter) on the `/network` page (tray menu, `Network Address.command` or `network.sh`). Sending anything to your OBS page still needs the pairing secret; without it, anyone on that network can have speech made for themselves (with any ID of the right form), and someone who knows your ID can see what is sent to your OBS page. `HOST=0.0.0.0` (all adapters) still works but is not recommended.

## Support the project

This project is free and always will be. If it is useful to you and you would like to say thanks, you can:

- Follow the channel and like the videos. It costs nothing and helps a lot.
- Donate via [Ko-fi](https://ko-fi.com/V7V6175QA3), [Streamlabs](https://switzerlandplayit.com/tips) or [PayPal](https://www.paypal.com/donate?business=switzerland.playit@gmail.com&currency_code=USD)
- Send something from the wishlists: [Amazon](https://www.amazon.de/hz/wishlist/ls/3HC3NSU1P8V0Q?ref_=wl_share) or [Steam](https://store.steampowered.com/wishlist/id/eikira/)

Donations are optional and do not unlock anything. Every feature stays free for everybody.

## Privacy

The relay talks to your own computer (or your network), to your VoiceStudio and, once when it starts on a network address, to the gateway of that network (the firewall connection attempt, see above). Besides that it makes these outgoing connections, and only these:

- **Update check** (once a day): `api.github.com` is asked which release is the newest (a public page). Switch it off with `UPDATECHECK=off` in `settings.txt` or in the tray menu.
- **Rumble** (`rumble.com`), only after you pasted your Rumble Live Stream API key: the relay reads your channel's name and its recent subscribers with it.
- **Twitch** (`id.twitch.tv`, `api.twitch.tv`), **YouTube** (`oauth2.googleapis.com`, `www.googleapis.com`) and **Kick** (`id.kick.com`, `api.kick.com`), only after you connected that platform on the settings page: the relay asks who is a subscriber or the owner.

Nothing about your chat is sent to any of them. Each of these sees your IP address, like any website you visit. Keys and logins stay in the relay (a file only your user can read) and leave it only inside an encrypted backup you make yourself.

## Free and open source

Free to use, share and modify, under the **GNU General Public License v3.0 or any later version** (GPL-3.0-or-later, see [LICENSE](LICENSE)).
This software comes with no warranty. Copyright (C) 2026 eikira.

Inspired by [Social Stream Ninja](https://github.com/steveseguin/social_stream) (also GPL-3.0); no
SSN code is included. Not affiliated with or endorsed by VoiceStudio, OBS Project, Social Stream
Ninja, Twitch, YouTube, Rumble or Kick. Those names belong to their owners.
