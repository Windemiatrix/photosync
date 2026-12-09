# photosync architecture

**English** | [Русский](architecture.md) | [← README](../README.en.md)

Contents: [Terms](#terms) · [1. The application and the library](#1-the-application-and-the-library) · [2. Components](#2-components) · [3. Data and state](#3-data-and-state) · [4. How synchronization works](#4-how-synchronization-works) · [5. Protection against data loss](#5-protection-against-data-loss) · [6. Testing](#6-testing) · [7. Build](#7-build) · [8. Release](#8-release) · [9. Installation and updates](#9-installation-and-updates)

This document is for readers who want to see how the tool is built; to learn what it does, the [README](../README.en.md) is enough. There is no sync yet: this document describes the intended behavior. Points that depend on facts about macOS, PhotoKit and iCloud that are not yet verified are marked as unconfirmed. The `R-*` (plan rules) and `INV-*` (invariants) identifiers and the configuration keys (`targets.*`, `remote_priority`, `sync.*`, the `conflict` and `deletes` policies and others) are working names. A reference for them will appear together with the code.

In short: the tool reads a copy of the Photos database, walks the chosen directories on the Disk and compares three states: what was there at the previous run, what is in Photos now and what is on the Disk. The plan is built from the difference: `sync` applies it after confirmation, `sync --dry-run` only shows it.

```mermaid
flowchart LR
  photos["Photos"] -->|snapshot| compare["three-state comparison"]
  disk["Yandex Disk"] -->|scan| compare
  last["previous run"] --> compare
  compare --> plan["plan"] -->|"sync"| ops["operations"]
```

## Terms

- **Storage** (remote): the cloud the tool works with. In the first version it is Yandex Disk through its REST API; the storage contract is neutral and does not depend on the protocol. "Cloud" in the text means the same thing.
- **Item**: a Photos entry, that is a photo, a video, a Live Photo or a RAW pair.
- **Snapshot**: the state of the Photos library (items and albums) read into memory for the duration of a run.
- **Link**: a record that an item corresponds to a file in a storage (path, size, hashes).
- **Event**: a Photos album whose path matches the Photos template (section 4); it corresponds to a directory built by the cloud template. **Thematic album**: an album outside the template; it is not synchronized.
- **Quarantine**: the `.photosync/quarantine` directory in the cloud; instead of being deleted, a file is moved there.

## 1. The application and the library

The [osxphotos](https://github.com/Windemiatrix/go-libs/tree/main/osxphotos) library knows nothing about synchronization: it reads a copy of `Photos.sqlite`; path templates (`template`), export file names (`export`) and the PhotoKit bridge (`photokit`) are planned. The application will reach the library's I/O (`photosdb`, `photokit`) through a single adapter; the domain will import the pure `template` and `export` packages directly (section 2). The application depends on published library tags, and `replace` in `go.mod` is forbidden. Principle: of two solutions, take the simpler one until it is shown not to cope.

## 2. Components

```mermaid
flowchart LR
  cmd --> app --> domain
  cmd --> adapters --> domain
  cmd --> concrete["state, report, clock"]
  app --> concrete
  cmd --> setup["config, i18n"]
```

`app` does not import the adapters, and the adapters do not import `app`. `state`, `report`, `clock`, `config` and `i18n` are concrete packages, with no interfaces.

The code layout follows [bxcodec/go-clean-arch](https://github.com/bxcodec/go-clean-arch): `app` is the service layer, `adapters` the repository layer, `cmd` the delivery layer; interfaces are declared by their consumer, there is no separate interfaces package, and dependencies point inward, to `domain`.

- **`domain`**: pure rules with no I/O (the only external imports are `x/text` and the pure `template` and `export` packages of the osxphotos library): file names, dates, layout into folders and albums, matching, the plan. The plan is a pure function, so it is checked with table tests per `R-*` rule and with property tests.
- **`app`**: use cases (`init`, `doctor`, `plan`, `sync`, `conflicts`, `albums diff`, `undo`, `explain`, `relink`, `import-state`, ...) that drive I/O through their own interfaces; worker pools.
- **`adapters`**: implementations of the interfaces that `app` declares; they make no decisions.
- **Concrete packages** (no interfaces: tests use the real ones, including SQLite; `clock` has a controllable test implementation): `state` (SQLite), `report` (`json/md/csv`), `clock`, `config`, `i18n` (ru/en).

`app` interfaces: `PhotoLibrary` (snapshot through `photosdb`; download, import, albums and deletion through `photokit`); `Remote` (a neutral storage contract; the first-version adapter is the Yandex Disk REST API; the cloud is scanned by a recursive parallel walk of folders, with no flat listing); `MediaProbe` (own EXIF/ISOBMFF/QuickTime parsing over Range requests); `Converter` (`ffmpeg`); `SpaceManager`, `NetworkMonitor`; `UI` (no full-screen interface). A linter enforces layer boundaries. Every cgo adapter has a stub for other platforms; CI builds and tests on macOS only.

Main commands:

| Command | What it does |
|---|---|
| `init` | setup wizard: storages, Yandex sign-in by code, policies |
| `remote auth`, `remote logout` | sign-in by a code for https://ya.ru/device; sign-out deletes the token file and revokes access |
| `doctor` | checks the environment, permissions and storage reachability |
| `status` | shows the current synchronization state |
| `plan` | builds and shows the plan without changing any data; the same as `sync --dry-run` |
| `sync` | builds the plan and carries it out after confirmation; with `--dry-run` only shows it |
| `conflicts` | lists open conflicts; `conflicts resolve` records a decision |
| `albums diff` | differences between Photos albums and cloud directories |
| `undo` | rolls back the last applied run after confirmation; with `--dry-run` only shows it |
| `explain` | shows which `R-*` rule produced a decision |
| `relink` | manually fixes the link between an item and a file |
| `import-state` | loads links from the materials of a previous manual sync after confirmation; with `--dry-run` only shows them; the plan then contains no transfers for files that are already linked |

Utility commands (configuration check, viewing storages and the log, version) are not listed here: their list will appear with the reference.

## 3. Data and state

`state_dir` holds `state.db` (SQLite), `lock`, `tmp/` and per-run reports in `runs/<run_id>/` (plan, journal, result; kept for 90 days). Migrations only go forward; a copy `state.db.bak-<version>` is made before one, and a database newer than the binary is refused. Configuration lives in `~/.config/photosync/config.yaml`; access tokens in `~/.config/photosync/tokens/<name>.json` (a `0600` file in a `0700` directory).

- `assets`, `asset_resources`, `asset_history`: a copy of the snapshot from the last applied run and the previous identifiers after replacements.
- `albums`, `asset_albums`, `album_map`: albums, folders, membership, and "album or folder <-> directory" pairs that are never recomputed.
- **`links` is the base of the three-way comparison:** for an "item, storage" pair it holds the path, size, hashes, `etag`, role, match level and status (`active`, `quarantined_*`, `detached`).
- `conflicts`, `runs`, `journal` (with prior values for undo), `probe_cache`.

Only five commands change the state tables other than `runs` and `probe_cache`: `sync`, `undo` and `import-state` without `--dry-run`, `relink` and `conflicts resolve`; `plan`, `status`, `explain`, `doctor` and `albums diff` write only a `runs` row, report files and the cloud-metadata cache `probe_cache`. The cloud scan is not stored in the state: it lives in memory for one run. Whatever is derived from the snapshot is written in phase 0 of applying `sync` in a single transaction (the phases are described in section 4). Exception: an item the state does not hold yet enters it together with its first link. In `sync`, a link is written in phase 0 or right after a file transfer (section 5). An item is identified by its cloud GUID (present on every item and unique; whether it survives re-creation is still to be checked with iCloud), then its UUID, then the replacement history; an album by its cloud GUID (present and unique), otherwise by `PHCloudIdentifier` or path plus title.

## 4. How synchronization works

Two templates set the layout: the Photos template names an event's folders and album, the cloud template its directories. By default an event is the album `MM/DD Title` in a year folder and the cloud directory `Year/MM-DD - Title`. Each template holds the year, month and day once each, and the title once, last. Without a title, the separator before it is dropped too (`05-01`); "/" in a title is written to the directory as "∕" (U+2215, a look-alike division sign). Skipped: thematic albums (outside the Photos template), items without an event, cloud directories outside the template and event subdirectories. The plan report lists what was skipped separately. A separate template names the file; changing any template does not move items already synchronized, only new ones follow the new template. The Shared Library and the personal library go under different storage roots; direct import into the Shared Library is unconfirmed. On failure the item lands in the personal library and waits for a manual move based on the report.

A single `plan` or `sync` run has seven steps:

1. **Photos snapshot** in memory. Shared albums (not to be confused with the Shared Library) and unsaved items from "Shared with You" are dropped; hidden items and non-selected burst frames follow policies; non-selected frames go to the event of the burst's key frame (its album and directory). Whether PhotoKit can fetch hidden items and non-selected burst frames is still unconfirmed.
2. **Cloud scan** across all storages: on every run the configured folders are walked recursively and in parallel. Any traversal error is fatal: a partial scan is never read as "files were deleted". Files younger than `sync.settle_minutes` minutes are left alone. Directories listed in `sync.edited_dirs` and files matching `*_edited.*` count as edits and follow the `edited_files` policy.
3. **Enrichment:** dates of unlinked files are read via Range requests; if the storage provides no hash, the file is downloaded and hashed.
4. **Matching new items.** Levels from strong to weak: `exact`, `same_shot`, `same_shot_weak`, `same_time_size`, `probable`, `pair_component` (a Live or RAW pair component). Assignment is one-to-one, greedy, with a total order of candidates; a name alone never creates a link. A pair with different content (a recompressed copy, an export to another format) becomes a `derived_copy`: the better file has more pixels, then RAW over non-RAW, then the larger size in bytes.
5. **Three-way comparison** of base, Photos and cloud. Identical changes on both sides are not a conflict, and "modified versus deleted" is resolved in favor of the modification. Changes from all storages are merged into one target state for Photos (when storages disagree, the one with higher priority in `remote_priority` wins), then operations are built per storage. The `conflict` policy resolves conflicts (`remote_wins` is recommended; `ask` and `skip` exclude the item and give exit code 2). Rules carry `R-*` identifiers for `explain`.
6. **Report:** a summary, plan files, `plan_digest` in `runs`. The snapshot and links are not modified.
7. **Apply** (except under `--dry-run`): the plan is rebuilt and compared by `plan_digest` with the one that was reviewed. It runs in phases 0-6.

Apply phases: **0** write the snapshot and links, `owner.json` in the cloud; **1** directories, moves, copies, quarantine, deleting files and empty directories in the cloud (under `deletes: propagate`; files go to the Yandex Disk trash), folders and albums in Photos; **2** Photos to cloud (original to disk, hash, atomic upload to each storage; transfers run in parallel, the number of parallel transfers in both directions is set by `limits.parallel` (256 by default; lower it for a slow link; the cloud scan is not bounded by it)); **3** cloud to Photos (download, parse, convert if needed, import with albums; the MP4 produced by the `convert_mp4` policy, which converts unsupported video formats with `ffmpeg`, also goes to the other storages); **4** album membership, item updates; **5** deleting Photos items in one batch through the macOS system dialog, replacements; **6** cleanup.

**First sync** of populated libraries: album pairs are matched by name, then by contents, and the rest are created; membership differences are settled by the `conflict` policy, and `photosync albums diff` shows the outcome before anything is applied. Files already in the cloud are linked to items rather than uploaded again.

Retries: up to 6 attempts with exponential backoff; after three consecutive failed operations a storage is skipped for that run. Exit codes: 0 success, 1 error or refusal, 2 open conflicts, 3 out of space, 130 Ctrl+C.

## 5. Protection against data loss

- **`--yes` is not accepted** (without a terminal: exit code 1 naming what is required, a flag or a terminal) when:
  - there is no reviewed plan or it changed: manual confirmation in a terminal is needed;
  - the plan has irreversible operations (cloud deletion under `deletes: propagate`): you must type how many such operations there are in a terminal;
  - deletions, quarantines and replacements exceed the threshold (50 items or 5%): `--allow-mass-changes` or typing in a terminal how many such operations there are is required;
  - on a first sync more than 1% of pairs are probable matches (`same_time_size`, `probable`): you must review a sample and confirm separately, or pass `--confirm-probable`.
- **Deletions.** The `deletes` policy is mandatory and has no default: `none` (do not propagate), `quarantine` (recommended) or `propagate`. Cloud quarantine is `.photosync/quarantine/<date>`, kept 90 days by default (`sync.quarantine_keep_days`). Under `propagate`, a cloud deletion is irreversible as far as photosync is concerned: the file goes to the Yandex Disk trash, `undo` does not bring it back from there, it can be restored by hand until the trash is emptied, and until then it counts against the quota. Expired quarantine and `.photosync/tmp` are deleted permanently, bypassing the trash. A deletion in Photos goes to Recently Deleted and is confirmed by the system dialog.
- **Cloud.** Moves and copies never overwrite an occupied destination, except for moves into quarantine inside `.photosync/`. The REST API has no conditional operations, so before deleting, quarantining or replacing, `Stat` checks size and `etag` against the link record in `links`. Directories outside `.photosync/` are never deleted recursively, and the storage root is untouchable. Paths from the cloud are untrusted: `path.Clean`, prefix check, NFC. Uploads are atomic: write to `.photosync/tmp`, then move without overwrite.
- **Undo.** `undo` rolls back only the last applied run, strictly in order, from a journal of prior values; a target that changed after the run is skipped and reported. `undo` lists what cannot be undone before confirmation.
- **Resuming.** Operations are idempotent, a link is written right after each transfer, and before retrying an import the item is looked up by the traits recorded in the journal. A failure at any boundary cannot cause a double import.
- **One run, one Mac.** Mutating commands take the `state_dir/lock` lock; `<root>/.photosync/owner.json` ties the cloud to one state, and a foreign state is refused. Several Macs against one cloud are not supported. Apply refuses if the library is not the system one or not the recorded one.
- **Secrets, network, input.** There are no passwords: sign-in uses a device code. OAuth tokens live in the file `~/.config/photosync/tokens/<name>.json` (`0600` in a `0700` directory, written atomically; a file wider than `0600`, a symlink or a file of another owner is not read; a directory wider than `0700`, a symlink or a foreign owner is refused; the error says how to fix it), not in the Keychain, and never reach arguments, output or logs. Only the `yandexrest` adapter writes the file; it records the issuing API; a token from another API's file is never sent. `remote logout` revokes the access at Yandex and deletes the file even when the revocation fails; with an unsafe token directory the command deletes and sends nothing. The OAuth application credentials are embedded in release builds and are public (extractable from the binary); only the user's tokens are secret. A build without the credentials (`go build`, `go install`) cannot sign in to Yandex and says so; a build with your own credentials is in [CONTRIBUTING.en.md](../CONTRIBUTING.en.md#a-build-that-can-sign-in-to-yandex). Only `https://` (`http://` is allowed solely for loopback addresses in tests; certificate checks cannot be disabled). Network connections go only to the Yandex Disk API, its file-transfer hosts (the token is not sent to them) and Yandex OAuth. Response sizes are bounded, `ffmpeg` runs with an allowlist of demuxers, and cloud names are escaped in the terminal and CSV.

## 6. Testing

- **Domain:** tables per `R-*` rule; property tests of `INV-*` invariants (after apply the plan is empty, order is deterministic, the last original never disappears, operations stay inside the root, no double import).
- **Matching:** a world generator with known ground truth; fixtures from real materials are allowed only as the output of `tools/anonymize`: a leak scanner checks them, an automatic comparison with the source materials (`make fixtures-verify`) confirms that none of the input words got in, and the maintainer reads the summary of that comparison; the expected result is verified by a human.
- **`app` scenarios:** a real `state` package (SQLite); the Yandex Disk adapter against a REST API emulator with failures (429, 503, dropped connection, lost response); fakes for Photos, disk space and network. A failure at any operation boundary must end in the same outcome as a run without it.
- **Contracts:** one set of checks for all `Remote` implementations (a REST API emulator; integration tests on a separate Yandex test account in GitHub Actions) and for `PhotoLibrary`.
- **Other:** parser fuzzing; ru and en key parity; with `--output json`, stdout is exactly one valid JSON document.
- **PhotoKit:** tests tagged `photokit_live` (import, deletion, albums on a real library) run only by hand under a separate macOS account with its own Apple ID and a test library, never on a primary library. In CI, on a disposable runner with its own library, only a smoke run of import, download and albums runs; deletion needs a system dialog and is not checked in CI.

Coverage: at least 80% in total over all packages and at least 95% in each domain package from its own tests (`make cover`). Tests run with the race detector, in random order and at `GOMAXPROCS` 1 and 4; the domain tests also run in the +14:00, -3:30 and +5:45 time zones (`make test-tz`).

## 7. Build

The cgo binary (PhotoKit, network monitoring, disk space) is built on macOS only: `MACOSX_DEPLOYMENT_TARGET=13.0`, `-trimpath`. The arm64 and amd64 slices are merged with `lipo` into a universal binary, then a mandatory ad-hoc signature `codesign -s - --identifier io.github.windemiatrix.photosync` is applied (without the identifier macOS sees the binary as `a.out`; not an Apple signature and no notarization; no certificates needed); the archive and checksums are computed after it. The `Info.plist` with the Photos usage description is embedded through a directive in `cmd/photosync`. One config describes the build: `make release-snapshot` locally (part of `make test`), `goreleaser release` with the release-notes header `docs/release-notes-header.md` in the release job after a merge; bit-for-bit reproducibility is not promised, and provenance is covered by an attestation.

**Unverified:** compatibility of the ad-hoc signature with the hardened runtime (currently off); running on macOS 13 (to be checked by the release checklist).

## 8. Release

**Branches and PRs.** Work happens on `<type>/<topic>` branches; every change reaches `main` through a pull request with no required approvals: the owner squash-merges it after green CI. The PR title becomes the `main` commit title (Conventional Commits, English, at most 70 characters; GitHub appends the PR number). Force-pushes to and deletion of `main` are forbidden, tags are immutable; outside contributors follow the same path.

Versions: semver without pre-releases, computed by svu from PR titles (`!` after the scope is an incompatible change, `feat` is minor, anything else is patch; before `v1.0.0` an incompatible change bumps minor); `v1.0.0` is set explicitly, by a manual run. A release's `go.mod` points at a published library tag, with no pseudo-version and no `replace`. A release comes out after every PR merged into `main`: once CI is green, the `release` job computes the version, builds the release and publishes the GitHub Release with the tag on that commit.

Contents: `photosync_<version>_darwin_universal.tar.gz` (the binary, `LICENSE`, README), `checksums.txt` and a build provenance attestation. There are no per-architecture archives, SBOM or Homebrew in the first version. Release notes carry verification instructions in two languages and an English-only changelog built from PR titles (the squash commits between tags). Starting with the first working version, a manual checklist on a clean account (arm64 on Apple Silicon, amd64 on Intel or under Rosetta; macOS 13 and the latest) runs on the published release; a fault it finds is fixed by the next release.

## 9. Installation and updates

Installation and verification are described in the release notes, and macOS permissions in "Requirements (planned)" in the [README](../README.en.md#requirements-planned).

**Updates** are manual, through the same channels: there is no self-update and no network version check. A binary older than the state database refuses to run; rolling the binary back is possible while no migration has been applied, or from the database backup copy.

**Signature.** The binary carries only an ad-hoc signature and is not notarized by Apple, which requires a paid developer account. So macOS may ask for confirmation on first run. That the archive was built from this repository by the release workflow is confirmed by `gh attestation verify`. The Photos permission of a LaunchAgent process is tied to the binary (an ad-hoc signature ties it to the code hash), so macOS may ask for it again after an update; when run from a terminal, the terminal's permission applies, shared by everything launched from that terminal. The release binary is signed with the identifier `io.github.windemiatrix.photosync`; `go install` gives the linker's signature with the name `a.out`, and macOS shows "a.out" in the access prompt and in settings, so installing that way is not recommended. A build from source signs in to Yandex only with your own OAuth application credentials embedded ([CONTRIBUTING.en.md](../CONTRIBUTING.en.md#a-build-that-can-sign-in-to-yandex)).

**Uninstall.** First run `photosync remote logout <name>` for each storage: it deletes the token file `~/.config/photosync/tokens/<name>.json` and revokes access at Yandex. Then these are removed separately:

- the binary;
- the state directory `state_dir` (by default `~/Library/Application Support/photosync`) and the configuration `~/.config/photosync/`;
- in the cloud: the `.photosync/` directory (quarantine and `owner.json`), if the cloud is no longer synchronized. While `owner.json` is in place, another photosync installation (with a different `state_dir`) cannot work with that cloud.
