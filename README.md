# DreamBuiltSim.com Installer

Add-ons for your flight simulator, in one place: it installs our liveries and tools and
keeps them up to date, without administrator rights. Our own games follow here later. For Windows; a Mac version is being
built and is not released yet.

![The installer: liveries by aircraft, MyCrew and free tools](docs/installer.png)

| Mode | Who | What |
|---|---|---|
| Guest | anyone, no account | our liveries and the SimConnect SDK tools, free for non-commercial use |
| MyCrew account | signed in (OpenID Connect) | MyCrew itself |

Status: early. Download it from the
[latest release](https://github.com/mycrew-online/installer/releases/latest).

- **Phase one:** guest mode.
- **Phase two:** sign-in with a MyCrew account (Microsoft Entra). The code is here,
  switched off until it is configured (see [Build](#build)).

## What it offers

The list is [`internal/catalog/catalog.json`](internal/catalog/catalog.json),
built into the program.

- **Airport Map**: a live map of the airport in your simulator, with AI traffic, the
  tower and the ATC game; opens in your browser
- **SimVar CLI**, from [mrlm-net/simconnect](https://github.com/mrlm-net/simconnect)
- **SimConnect MCP**, from [mrlm-net/simconnect-mcp](https://github.com/mrlm-net/simconnect-mcp)
- **MyCrew and KNKTR liveries** for the Cessna 172 in MSFS 2024, from
  [mycrew-online/liveries](https://github.com/mycrew-online/liveries); the artwork
  and logos belong to their owners, all rights reserved
- **MyCrew and WANTED liveries** for the Fenix A319/A320/A321, the FlyByWire A32NX
  and FSLTL traffic, picked one by one, from the same place. They are a test
  release. The MyCrew app and this installer see each other's.
- **MyCrew**, with an account

The two SDK tools are source-available under the Business Source License 1.1:
free for non-commercial use, and commercial use needs a licence from their
author. Each add-on keeps its own licence, linked in the installer.

## How it works

- The window is a page served on a loopback address, shown by Microsoft Edge
  without tabs, or by your browser when there is no Edge. Closing it ends the
  installer, after any installation under way. Its calls
  need a key made for each run.
- Applications go to `%LOCALAPPDATA%\MyCrew\installer\apps\<id>`.
- Liveries go into the simulator's Community folder, only while the simulator is
  closed. A package you put there yourself is never changed or removed.
- Every download is checked against the SHA-256 its source publishes. A mismatch,
  or a build without a checksum, is not installed.
- An update replaces the installed copy only once the new one is unpacked and
  checked. Close the application first.
- The installer says when a newer version of itself is out and links to it. It
  does not replace itself.
- The sign-in happens in your own browser (authorization code with PKCE). The
  token is kept in memory and is gone when the installer closes.

The checksum shows that a download is what its source published. From v0.5.1 the
installer itself is signed by WANTED.solutions s.r.o., for now with our own test
certificate: Windows does not know it, so it still warns on the first start.

## Around the installer

Tools, liveries and MyCrew each have a page. The first time, Captain Hale and First
Officer Berg offer a short tour; it is in Settings afterwards. Downloads can be
cancelled, and **Update all** takes every update at once. Starting the installer while
it is open shows the open window. Closing the window lets a running download finish.

## What is on your computer

The installer looks for what its entries work with: the simulator, the SimConnect SDK, AI
assistants and add-on aircraft. It then suggests what fits, or says what else you need.
This only reads files, and nothing about your computer is sent anywhere. Add-ons are read
with [pkg/addons](https://github.com/mrlm-net/simconnect) of our SimConnect SDK, which is
under its own licence (BSL 1.1).

## What you added yourself

Liveries of ours that you put into Community by hand are found and left alone.
**Manage it here** takes them over: only a small record is written, and they change when
you update or remove them. Another copy of a tool, or of MyCrew, on this computer is
shown before you install a second one.

## Keeping and updating it

The file runs as it is. **Install the installer** adds it to the Start menu, for your
user only; remove it in Windows Settings, under Apps. The tools and liveries you
installed stay, so remove those in the installer first if you do not want them.

Once installed, it updates itself when you open it. **Settings** turns that off, and
turns on the same for tools and liveries. An update is checked against its published
SHA-256 before it replaces anything.

### Branches

**Settings** also has the branch versions come from: one for everything, and another
for the installer or a single tool if you want.

| Branch | What you get | Tags |
|---|---|---|
| Stable | Tested releases | `v0.7.0` |
| Experimental | New things to try early | `v0.7.0-experimental.1` |
| Development | The newest work, which can break | `v0.7.0-development.1` |

A branch also gets what the steadier ones have when that is newer. Choosing a steadier
branch again offers the way back to its version. Livery packs and MyCrew have one
branch only.

In this repository the git branches `development`, `experimental` and `stable` hold the
same: work goes from the first to the last. `main` is kept equal to `stable`.

Settings also shows the simulators it found: Microsoft Flight Simulator 2024 and 2020,
Prepar3D v4 to v6 and Flight Simulator X. Everything here is made for the Microsoft
Flight Simulators of 2020 and 2024.

## Build

Go 1.27.5 or newer, on Windows. No other dependencies.

```bash
go test ./...
go build -o bin/mycrew-installer.exe .   # on a Mac: scripts/mac-app.sh
bin/mycrew-installer.exe
```

| Flag | Meaning |
|---|---|
| `-dir` | install into another folder |
| `-addr` | loopback address of the window (default: a free port) |
| `-no-browser` | print the address instead of opening the window |

Sign-in is off unless a build turns it on: `-ldflags "-X main.signIn=on -X main.issuer=… -X
main.clientID=… -X main.scopes=… -X main.apiBase=…"`. None of these is a secret.
The release workflow reads them from the repository variables `OIDC_ISSUER`,
`OIDC_CLIENT_ID`, `OIDC_SCOPES`, `MYCREW_API` and `SIGN_IN`.

## Licence

Copyright 2026–2027 WANTED.solutions s.r.o.

The installer's code is under the Apache License 2.0 ([LICENSE](LICENSE)). The
fonts are under the SIL Open Font License (`OFL.txt` beside each). The MyCrew
and DreamBuiltSim names and logos,
the crew characters in `internal/server/static/crew` and the livery pictures in
`internal/server/static/liveries` are not covered: all
rights reserved. Microsoft Flight Simulator belongs to Microsoft;
this project is not affiliated with it.
