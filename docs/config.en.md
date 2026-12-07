# Configuration file

**English** | [Русский](config.md) | [← README](../README.en.md)

A reference for photosync users: how to write the configuration file and check it with `photosync config validate`.

**This version only checks the file.** There is no sync yet: photosync changes neither Photos nor the cloud.

Terms:
- **Cloud** — the storage photosync works with. In this version it is Yandex Disk only.
- **Item** — a Photos entry: a photo, a video, a Live Photo or a RAW pair.
- **Event** — a Photos album whose path fits the `sync.templates.photos` template. In the cloud it maps to a folder by the `sync.templates.cloud` template.
- **Quarantine** — the `.photosync/quarantine` folder in the cloud. photosync moves a file there instead of deleting it.

## Quick start

You need photosync installed: see [README, “Installation”](../README.en.md#installation). Then `photosync version` prints a version line.

1. In the Terminal app, create the file, allow access to it for yourself only, and open it in TextEdit. In TextEdit, turn off Edit → Substitutions → Smart Quotes: curly quotes break YAML.

   ```text
   mkdir -p ~/.config/photosync
   touch ~/.config/photosync/config.yaml
   chmod 600 ~/.config/photosync/config.yaml
   open -e ~/.config/photosync/config.yaml
   ```

2. Paste the example below into the file and save it. The example has one cloud, `yandex`; files go to the `Photos/Personal` folder on the Disk.

   ```yaml
   sync:
     policies:
       deletes: quarantine
   remotes:
     - name: yandex
       type: yandex
       mode: upload-only
       targets:
         personal: Photos/Personal
   ```

3. Check the file with `photosync --lang en config validate`. With no errors, it prints `Configuration file <path to the file> — no errors` and ends with exit code 0. The exit code is the number by which a command reports how it ended: 0 means success. Without the flag the output is in Russian; `lang: en` in the file also gives English. Errors are covered in “Checking the file”. You may leave the other keys out: photosync takes the default. A key with no value after the colon takes the default too.

## Where photosync looks for the file

Search order: the `--config <path>` flag, then the `PHOTOSYNC_CONFIG` environment variable, then `~/.config/photosync/config.yaml`. The `--config` flag may come before or after the command: `photosync --config <path> config validate` and `photosync config validate --config <path>` are the same. A relative path starts from the current folder.

- The shell expands `~` in a path, and only without quotes: `--config ~/Pictures/example/config.yaml` works, `--config "~/Pictures/example/config.yaml"` does not.
- `--config` names a regular file. photosync reads a stream such as `/dev/stdin` or `<(…)` twice, and the second read gets an empty file.

## Output language

photosync picks the language in this order: `--lang`, `PHOTOSYNC_LANG`, the `lang` key of the file, Russian. `lang: en` works even when other keys of the file have errors. It does not work when the file is not read in full: it is missing or cannot be read. The same goes for a YAML error, a second document in the file and a file over 1 MiB. Then set the language with the flag: `photosync --lang en config validate`.

## File permissions

The file decides what photosync will change in Photos and in the cloud. Only you should be able to change it: `chmod 600 ~/.config/photosync/config.yaml`. Permissions 600 mean that only the owner can read and change the file. `config validate` warns when the group or other users of the Mac can change the file: for example, with 0664 and 0666, but not 0644. It shows the permissions in “Details” and prints the ready command `chmod 600 <path>`. If the file name holds invisible characters, the command is printed in escaped form; better rename such a file.

The owner of the file is the user who runs photosync. To see the owner: `ls -l ~/.config/photosync/config.yaml`, the third column. If the owner is not you, make the file at the default place your own: copy it, delete the original and rename the copy. `rm` may ask for confirmation; answer `y`:

```text
cd ~/.config/photosync
cp config.yaml config.yaml.new
rm config.yaml
mv config.yaml.new config.yaml
chmod 600 config.yaml
photosync config validate
```

Copy someone else's file set by `--config` or `PHOTOSYNC_CONFIG` to your folder: `mkdir -p ~/.config/photosync`, then `cp <path> ~/.config/photosync/config.yaml` and `chmod 600 ~/.config/photosync/config.yaml`. Check the copy: `photosync config validate --config ~/.config/photosync/config.yaml`. If the `~/.config/photosync` folder is someone else's too and the original cannot be deleted, create your own file elsewhere in your home folder and name it with `--config`. If someone else's file cannot be read, delete it and write it again from the example in “Quick start”. Do not run photosync with `sudo`.

## Keys

This version only checks the values: none of them changes anything yet. The file is YAML: a key, a colon, a space, a value. A nested key goes under its section, indented with spaces: `sync.policies.deletes` is `deletes` inside `policies` inside `sync`. Indent with spaces only: a tab is an error. Add keys to the section that already exists: a second `sync:` line is a “key appears twice” error. Put a value that starts with `{` or `*` in quotes: otherwise YAML reads it its own way.

### Top level

| Key | Default | What it sets |
|---|---|---|
| `library` | `auto` | the Photos library: `auto` for the system one, or a full path starting with `/` or `~/` |
| `lang` | `ru` | the interface language: `ru` or `en` |
| `state_dir` | `~/Library/Application Support/photosync` | the folder where photosync keeps its state and reports; a path starting with `/` or `~/` |

### sync

| Key | Default | What it sets |
|---|---|---|
| `sync.path_template` | `{event_path}/{original_name}` | the path of a file in the cloud, see Templates |
| `sync.exclude` | empty | what not to sync in the cloud, see Exclusions |
| `sync.remote_priority` | the order of `remotes` | cloud names from `remotes`, each once; when clouds change an item in different ways, the first one wins |
| `sync.settle_minutes` | `10` | how many minutes a cloud file stays unchanged before photosync touches it; 0 to 525600 |
| `sync.quarantine_keep_days` | `90` | how many days a file stays in quarantine; 1 to 36500 |
| `sync.edited_dirs` | `[отредактировано, edited]` | names of cloud folders that hold edits; the default is two folders, a Russian name and an English one |
| `sync.templates.photos`, `sync.templates.cloud`, `sync.templates.names` | see Templates | the layout of events |

### sync.policies

| Key | Default | What it sets |
|---|---|---|
| `deletes` | none, the key is required | what to do with an item deleted on one side; values below |
| `conflict` | `remote_wins` | an item changed in different ways in Photos and in the cloud. `remote_wins` — the cloud wins, `icloud_wins` — Photos wins, `ask` — ask, `skip` — skip |
| `derived_copy` | `replace_with_original` | the cloud holds another copy of a shot, such as a JPEG made from a RAW. `replace_with_original` — replace it with the original, `keep_both` — keep both, `keep_remote` — keep the cloud copy |
| `multi_album` | `closest_date_remove_others` | an item in several events stays in the event with the closest date. It leaves the others (`closest_date_remove_others`) or stays in them (`closest_date_keep_others`) |
| `unsupported_formats` | `convert_mp4` | a cloud video that Photos does not take. `convert_mp4` — convert it to MP4 (needs `ffmpeg`), `remote_only` — keep it in the cloud only |
| `edited_files` | `ignore` | edit files in the `sync.edited_dirs` folders: `ignore` or `quarantine` |
| `hidden` | `sync` | items hidden in Photos: `sync` — sync them, `skip` — skip them |
| `burst` | `all` | burst shots: `all` — every frame, `selected_only` — the selected frames only |
| `delete_empty_albums` | `false` | `true` or `false` |
| `albums_for_personal` | `true` | `true` or `false` |

Values of `deletes`:
- `none` — deletions are not carried over.
- `quarantine` — the cloud file goes to quarantine for `sync.quarantine_keep_days` days, the Photos item to Recently Deleted.
- `propagate` — the cloud file goes straight to the Disk trash, the Photos item to Recently Deleted.

### space, network, photokit

| Key | Default | What it sets |
|---|---|---|
| `space.min_free_gb` | `20` | how many gigabytes (10⁹ bytes) to keep free on the Mac; 0 to 1000000 |
| `space.local_budget_gb` | `30` | how many gigabytes on the Mac the files waiting for transfer may take; 1 to 1000000 |
| `space.strategy` | `pause` | what to do when the Mac runs low on space: `pause` — pause transfers. `pressure` and `rebuild_library` are reserved: the check accepts them, sync does not work with them |
| `network.avoid_expensive` | `true` | `true` — do not transfer files over an expensive network, such as a phone hotspot |
| `photokit.parallel` | `2` | how many originals to download from Photos at once; 1 to 1024 |

### remotes

`remotes` is a list of clouds. Each item of the list starts with `- ` and describes one cloud.

| Key | Default | What it sets |
|---|---|---|
| `name` | none, the key is required | the name of the cloud: lowercase Latin letters, digits, `-` and `_`. A letter or a digit comes first, up to 64 characters in all. Each cloud has its own name |
| `type` | none, the key is required | `yandex` — Yandex Disk |
| `mode` | none, the key is required | `upload-only` — from Photos to the cloud. `two-way` (both ways) and `download-only` (from the cloud to Photos) are reserved. The check accepts them, sync does not work with them |
| `targets.personal` | none | the cloud folder for the personal library, such as `Photos/Personal` |
| `targets.shared` | none | the cloud folder for the iCloud Shared Library |
| `limits.parallel` | `256` | how many transfers to this cloud run at once; 1 to 1024 |
| `limits.max_mbps` | `0` | the speed limit in megabits per second; 0 to 100000, `0` means no limit |

At least one `targets` folder is required. Write the path with `/`, without `/` at the end and without `.` or `..` parts. The folders of the personal and the shared library differ, and neither lies inside the other.

## Exclusions

`sync.exclude` is a list of path patterns from the library folder in the cloud (`targets.personal` or `targets.shared`). The list applies to all clouds.
- `*` — any characters within one name, `?` — one character, `[abc]` — one of the listed characters.
- A pattern of several parts joined by `/` is compared with the start of a path. When a folder matches, everything inside it is excluded.
- A `/` at the start or end of a pattern changes nothing. Letter case matters.
- Write brackets in a folder name as `\[` and `\]`, and put the pattern itself in single quotes.
- Names starting with a dot, `desktop.ini` and `Thumbs.db` are always excluded.

The example excludes the `_sync` folder at the root, `.tmp` files in event folders and the `example [1]` folder:

```yaml
sync:
  exclude:
    - _sync
    - "*/*/*.tmp"
    - 'example \[1\]'
```

## Templates

`sync.templates.photos` and `sync.templates.cloud` are lists of levels, one string per level. In Photos the levels are folders, and the last level is the album of the event. In the cloud each level is one folder. Defaults: `photos: ["{YYYY}", "{MM}/{DD} {Description}"]`, `cloud: ["{YYYY}", "{MM}-{DD} - {Description}"]`, `names` empty.

| Field | What it writes |
|---|---|
| `{YYYY}` or `{year}` | the year: `2024` |
| `{YY}` | the year in two digits: `24` |
| `{MM}`, `{M}` | the month: `05`, `5` |
| `{month}`, `{Month}`, `{mon}` | the month as a word, with `names: en`: `january`, `January`, `Jan` |
| `{DD}`, `{D}` | the day: `01`, `1` |
| `{dow}` | the day of the week as a word, with `names: en`: `Monday` |
| `{Description}` or `{title}` | the description of the event: the text of the album title after the date |

- The year, month, day and description each appear exactly once in a template.
- The description comes last in the last level, after a date field of that level.
- Text stands between two fields. Text after a number field does not start with a digit.
- A cloud template has no `/`: each level is one folder.
- `sync.templates.names` sets the language of words in `{month}`, `{Month}`, `{mon}` and `{dow}`: `ru` or `en`. Without it, these fields are an error.
- When an event has no description, the text before it is not written either: the folder is named by the date, such as `05-01`.

`sync.path_template` sets the path of a file in the cloud. Fields:
- `{event_path}` — the path of the event folder by the cloud template;
- `{event}` — the last level of that path;
- `{original_name}` — the file name in Photos;
- `{comma}` and `{questionmark}` — a comma and a question mark. Outside braces, write them only with these fields.

The template starts with `{event_path}/`, with no `/` after it. The `config validate` command checks the syntax of the template and the `{event_path}/` rule at the start. It does not check field names: `photosync plan`, which this version does not have yet, will name an unknown field.

## Removed keys

photosync no longer takes these keys. Each one gives an error with a hint:
- `sync.untitled_event` — an event with no description is named by its date only, such as `05-01`; delete the line.
- `sync.albums_root` — there is no albums folder; `sync.templates` sets the layout.
- `sync.album_template` — `sync.templates.photos` sets the album, `sync.templates.cloud` the cloud folder.
- `sync.nested_separator` — folders inside an event folder do not sync; delete the line.

## Checking the file

`photosync config validate` checks the file in two stages: first the YAML and the key names, then the values. Value errors show only once the first stage passes. So a new batch of errors may come after your fixes. The command finds up to 100 errors. As text it shows the first 20, then the line “Errors not shown: N”. The line “Errors not shown: N or more” means there may be more than 100 errors. JSON and YAML hold every error found. Exit code 0 means no errors. Exit code 1 means errors in the file, a missing or unreadable file, or a mistyped command.

photosync writes to two streams: stdout for the result, stderr for messages; Terminal shows both. Each error is a block of lines “Error”, “What to do” and sometimes “Details” with the value from the file. Blocks go to stderr, the summary line to stdout. Permission warnings also go to stderr, before the errors, and do not change the exit code. The place of an error is the file name, the line number and the key; value errors have no line number. A value error of a cloud has “(cloud “name”)” after the key. An error of the whole file without a line number has “the whole file” instead of the key. The examples use files from the test folder of the repository; you will see the path to your file. The summary marks a path from `--config` or `PHOTOSYNC_CONFIG` with “(set by …)”. When the file is missing or cannot be read (no right to read it, or a folder at the path), the command says so in stderr with a hint; code 1. Below are a file with no errors (code 0), an unknown key (code 1), a file others can change (code 0) and no file at the default path (code 1). The third example shows `<path to the file>` instead of the temporary path of the test. In the last one `/Users/example` is the home folder; yours will differ:

```text
$ photosync --lang en --config cmd/photosync/testdata/config/valid.yaml config validate
Configuration file cmd/photosync/testdata/config/valid.yaml (set by --config) — no errors
$ photosync --lang en --config cmd/photosync/testdata/config/unknown-key.yaml config validate
Error: unknown-key.yaml:2, sync.polices: this version has no such key.
  What to do: check the spelling in docs/config.md or delete the line.
Configuration file cmd/photosync/testdata/config/unknown-key.yaml (set by --config) — errors: 1
$ photosync --lang en config validate --config <path to the file>
Warning: other users of this Mac can change the configuration file, and it decides what photosync changes in Photos and in the cloud.
  What to do: allow reading and writing to yourself only — run the command below in Terminal.
    chmod 600 <path to the file>
  Details: “0666”.
Configuration file <path to the file> (set by --config) — no errors, warnings: 1
$ photosync --lang en config validate
Error: the configuration file /Users/example/.config/photosync/config.yaml does not exist.
  What to do: create /Users/example/.config/photosync/config.yaml from the example in docs/config.md or name another file with --config.
```

### Output for scripts

With `--output json` or `--output yaml`, stdout gets one document, and error blocks still go to stderr. A wrong value, code 1; the first three lines are stderr, the document is stdout:

```text
$ photosync --lang en --config cmd/photosync/testdata/config/bad-value.yaml config validate --output json
Error: bad-value.yaml, sync.policies.conflict: there is no such conflict policy.
  What to do: write “remote_wins”, “icloud_wins”, “ask” or “skip”.
  Details: “remote_win”.
{
  "file": "cmd/photosync/testdata/config/bad-value.yaml",
  "errors": [
    {
      "code": "config.conflict_invalid",
      "params": {
        "key": "sync.policies.conflict",
        "value": "remote_win",
        "line": 0
      },
      "message": "there is no such conflict policy",
      "fix": "write “remote_wins”, “icloud_wins”, “ask” or “skip”"
    }
  ],
  "warnings": []
}
```

With no errors, `errors` is an empty list `[]`. `warnings` holds warnings with the same fields; with none, it is `[]`. A permissions warning also has `fix_command`, the ready fix command; an owner warning has none. `code` does not depend on the output language; `message` and `fix` are in the output language. `params.line` is 0 when the line number is unknown. A script checks the exit code first, then reads the `errors` key. Errors before the file is read, a missing or unreadable file, come as text in stderr.
