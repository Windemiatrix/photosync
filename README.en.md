# photosync

**English** | [Русский](README.md)

[![CI](https://github.com/Windemiatrix/photosync/actions/workflows/ci.yml/badge.svg)](https://github.com/Windemiatrix/photosync/actions/workflows/ci.yml) [![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

**Your Mac Photos albums as plain folders on Yandex Disk, and back.**

For people who keep their photos in Photos on a Mac (iCloud Photos included) and want a second copy they can open without Apple: in a browser, or in the Disk app on Windows or Android. photosync is a macOS command-line tool. It will lay photos and videos from event albums out as folders such as `2024/05-01 - Holidays/IMG_0001.HEIC` and carry new items both ways: new items from the Mac go to the Disk, items added to the Disk go into Photos. Files already on the Disk are not uploaded again. The tool shows a plan first and deletes nothing without your consent.

**Early development: sync does not work yet** (see Status).

## Status

**Work in progress, not usable yet.** There is no sync, and the tool does not touch your photos. `v0.x` releases come out automatically after every merge. For now they hold a skeleton: help (`photosync --help`), the `photosync version` command and the configuration file check `photosync config validate`. They can also sign in to Yandex Disk (`photosync remote auth <name>`) and sign out (`photosync remote logout <name>`). How to sign in: [Signing in to Yandex Disk](#signing-in-to-yandex-disk). Attach the line `photosync version` prints to any error report. [docs/config.en.md](docs/config.en.md) describes the keys of the configuration file and how to check it. Everything below describes the intended behavior.

Already in place:
- research into the behavior of macOS, Photos and Yandex Disk, on which the design is built;
- the program skeleton and automatic releases: an archive for Mac, checksums and a provenance attestation;
- CI on macOS: tests with the race detector, a coverage threshold, a linter;
- in the [osxphotos](https://github.com/Windemiatrix/go-libs/tree/main/osxphotos) library: detecting the Photos schema and reading photos and albums from a copy of the Photos database (`photosdb.Open`); folders and filters come next.

Next: reading the Photos library → scanning the Disk → the plan → upload and import → the first working version.

Questions and ideas go to [Discussions](https://github.com/Windemiatrix/photosync/discussions).

## How the tool protects your photos (as designed)

- **Plan first.** `photosync plan` shows the plan and changes nothing; `sync` carries it out after confirmation.
- **The Photos database is read from a copy**, read-only. The tool will change the library only through the system Photos interface.
- **Deletions are your choice.** You pick a policy during setup (`init`); until you do, the tool changes nothing. `none` — deletions are not carried over; `quarantine` (recommended) — a Disk file goes to `.photosync/quarantine` for 90 days, a Photos item to Recently Deleted; `propagate` — straight to the Disk trash. Deletions from Photos are confirmed in a macOS system dialog (one per batch).
- **A human confirms risky changes.** Before irreversible operations you type how many there are in the terminal; bulk changes (over 50 items or 5%) need the same or the `--allow-mass-changes` flag. `--yes` does not work here.
- **Undo.** Every run writes a journal; `photosync undo` rolls back the last run after confirmation, except irreversible operations, which the plan lists up front.
- **Originals are synchronized**, Live Photos and RAW pairs included.
- **Disk access and privacy.** The tool never sees your Yandex password: you sign in with a code at https://ya.ru/device. The app gets permission to read and write files on your Disk (`cloud_api:disk.read`, `cloud_api:disk.write`). Network access goes only to the Yandex Disk API, its file-transfer hosts and Yandex sign-in: no telemetry, update checks or crash reports. The token is a `0600` file in `~/.config/photosync/tokens/`; programs running under your account can read it. Revoke access with `photosync remote logout <name>` or in Yandex ID settings.
- **Open source (MIT).** Test data is anonymized and checked by a leak scanner; tests that modify Photos run only under a separate macOS test account.
- A repeated run with no changes does nothing; one Mac per cloud; the interface is in Russian and English: choose the language with the `--lang en` flag, the `PHOTOSYNC_LANG=en` variable or the `lang: en` key in the configuration file (in this order); Russian is the default.

Details: [Data-loss protection](docs/architecture.en.md#5-protection-against-data-loss).

## What you get on the Disk

```text
<your Disk folder>/
  2024/
    05-01 - Holidays/       ← the album "05/01 Holidays" in the "2024" folder in Photos
      IMG_0001.HEIC
```

Only items from event albums reach the Disk: albums of the form "MM/DD Title" in a year folder; the folder layout is configurable. An item added to such a folder on the Disk goes into that album. Everything else the tool skips and lists in the plan report.

## What it will look like

These commands do not exist yet; this is the plan:

```text
photosync init           # setup: the Disk folder, Yandex sign-in by code, what to do with deletions
photosync plan           # what would be done — changes nothing
photosync sync           # carry out the plan
```

The output of `plan` will appear together with the command: it will show what is going to be uploaded to the Disk, imported into Photos, moved and deleted, and the totals.

Scheduled runs use the standard macOS mechanism (a LaunchAgent); a ready-made configuration file will come with the first working version.

## Why

A library can be exported once (`osxphotos export`, the export from Photos, a data request to Apple), but the result is a one-way copy that is out of date at once. photosync keeps the folders on the Disk and Photos in agreement.

- **A copy a person can read.** Files sit on the Disk as plain folders and open without Photos.
- **No starting from scratch.** Photos already uploaded to the Disk by hand are matched with Photos and not uploaded again.
- **The personal and the Shared iCloud libraries** are laid out in different Disk folders.
- **The first storage is Yandex Disk;** the storage contract does not depend on it, so other clouds can be added later.

## How it differs

- **rclone, Syncthing** sync files but do not see the Photos library: albums, Live Photos and RAW pairs are just files inside an opaque package to them.
- **[osxphotos](https://github.com/RhetTbull/osxphotos)** can export from Photos and import into Photos, but each direction is a separate command; it does not merge the changes of two sides or carry deletions over.
- **photosync** compares three states (the previous run, Photos, the Disk), builds one plan for both directions with albums and deletions, and rolls back the last run.

## Not yet

- Shared albums are not synchronized.
- Importing directly into the Shared Library is not verified; if it does not work, the item lands in the personal library and the report flags it for a manual move.
- Several Macs against one cloud are not supported.
- There is no schedule command: a sample LaunchAgent will be provided.
- macOS and Yandex Disk only.

## Requirements (planned)

- A Mac with macOS 13 or newer, Apple Silicon or Intel. Running on macOS 13 is not verified yet.
- Access to Photos: macOS asks for it on first run. Full Disk Access may be needed too: to read the library database, the tool copies it and reads the copy read-only. It will change the library (import, albums, deletion) only through the system Photos interface. `photosync doctor` will show which permissions are missing.
- `ffmpeg` — only if you enable converting unsupported videos to MP4.

New macOS versions are supported once verified on them.

## Installation

There is no sync yet, but the `v0.x` releases can already check the configuration file with `photosync config validate` ([docs/config.en.md](docs/config.en.md)) and sign in to Yandex Disk. Every release is one archive for Macs (Apple Silicon and Intel) on the [releases page](https://github.com/Windemiatrix/photosync/releases). The release notes describe how to install the archive: see “How to verify and run” at the top of the [latest release](https://github.com/Windemiatrix/photosync/releases/latest). The steps there: download the archive, verify the checksum and the attestation, put the binary in `~/bin`, lift a macOS block if there is one (`xattr`) and check `photosync version`. The attestation (`gh attestation verify`) proves that the archive was built from this repository.

Updates are manual too: the tool does not go online for updates by itself. How to remove the tool and its data: [docs/architecture.en.md](docs/architecture.en.md#9-installation-and-updates).

From source (macOS and Go 1.27 are required): `go build ./cmd/photosync`. A copy built with `go build` or `go install` cannot sign in to Yandex: it has no app key for Yandex. How to build a copy with your own key: [CONTRIBUTING.en.md](CONTRIBUTING.en.md#a-build-that-can-sign-in-to-yandex).

## Signing in to Yandex Disk

For now, signing in only saves access to the Disk: there is no sync yet (see Status). You need a browser, the Yandex account whose Disk will keep the photos, and photosync installed from the releases page (see Installation). Run `photosync remote auth <name>` in Terminal. `<name>` is any short name photosync will remember this Disk by, for example `yandex`; lowercase Latin letters, digits, `-` and `_`. If you are not sure which to pick, use `yandex`. If you already have a configuration file, take the name from it: the `name` key in `remotes` ([docs/config.en.md](docs/config.en.md)). The tool shows:

```text
Sign in to Yandex Disk (“yandex”)
  1. Open in a browser: https://ya.ru/device
  2. Enter the code: <code>
  3. Sign in to the Yandex account whose Disk will keep the photos, and allow access.
  Waiting for confirmation until <time> (<time left>). Ctrl+C cancels; nothing is saved.
```

Yandex issues the `<code>`; `<time>` is when the code expires, and the brackets show the time left. Do the three steps before that time. Do not close the Terminal window while the tool is waiting.

After you sign in, the tool prints `Signed in to “yandex”; the token is good until <date>. Nothing in Photos or in the cloud has changed`. A token is the pass photosync uses to reach the Disk; `<date>` is the last day it is good, and Yandex sets the term. The token is kept in the token file `~/.config/photosync/tokens/<name>.json`. Only your macOS user account can read and change this file: its permissions are `0600`, the token folder's are `0700`.

If signing in fails, the tool prints an error and a “What to do” tip:
- “already signed in” means the token is still good. To sign in again, run `photosync remote logout <name>`, then `photosync remote auth <name>`.
- “the sign-in code … expired” means the sign-in was not confirmed in time. Run the command again and enter the new code.
- “the sign-in … was denied” means access was not allowed on the Yandex site. Run the command again, check that the browser is signed in to the right account, and allow access.
- “no credentials to sign in to Yandex” means this copy of photosync was built from source (`go build`, `go install`) and has no app key for Yandex. Install the tool from the releases page.
- “the home folder is unknown” means the command was not run from a normal Terminal window, but, for example, from a script or a schedule. Run it in Terminal.
- “the token file … or its folder is not protected” means other users of this Mac could read or replace them. Run `photosync remote logout <name>`, then `photosync remote auth <name>`. If the error comes back, move the token folder aside: `mv ~/.config/photosync/tokens ~/.config/photosync/tokens.old`. Then revoke access by hand: Yandex ID (id.yandex.ru) → Security → Apps and sites, the photosync app. After that, sign in again.

To sign out, run `photosync remote logout <name>`: it deletes the token file and revokes the access at Yandex. The tool prints `Signed out of “yandex”: the access at Yandex is revoked, the token file is deleted. Nothing in Photos or in the cloud has changed`. If revoking fails, the tool warns you and tells you to revoke access by hand. Do it in the Yandex account you signed in to: Yandex ID (id.yandex.ru) → Security → Apps and sites, the photosync app.

## How to help

- Tell us in [Discussions](https://github.com/Windemiatrix/photosync/discussions) about your use case: roughly how big your library is, your macOS version, what you use now. Do not post personal names or paths.
- Help with code is welcome already: checks on different macOS versions, Photos database schemas, documentation review. How to build and check: [CONTRIBUTING.en.md](CONTRIBUTING.en.md).

## Links

- [How it works](docs/architecture.en.md): components, the sync algorithm, data-loss protection, testing, build and release.
- [Contributing](CONTRIBUTING.en.md) · [Security](SECURITY.en.md) · [Discussions](https://github.com/Windemiatrix/photosync/discussions)
- Reading Photos (PhotoKit is planned): [go-libs/osxphotos](https://github.com/Windemiatrix/go-libs/tree/main/osxphotos), a Go port of parts of the Python project [osxphotos](https://github.com/RhetTbull/osxphotos) (Rhet Turnbull, MIT).

## License

[MIT](LICENSE), © 2026 Windemiatrix.
