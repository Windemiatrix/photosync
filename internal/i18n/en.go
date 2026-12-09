package i18n

var en = map[string]string{ //nolint:gosec // G101: texts of messages about tokens, not credentials
	"err.config.album_template_removed":     "the key is gone",
	"err.config.album_template_removed.fix": "set the album in sync.templates.photos and the cloud folder in sync.templates.cloud",

	"err.config.albums_root_removed":     "the key is gone: there is no albums folder",
	"err.config.albums_root_removed.fix": "delete the line; sync.templates sets the layout",

	"err.config.burst_invalid":     "there is no such policy for burst shots",
	"err.config.burst_invalid.fix": "write “all” or “selected_only”",

	"err.config.cloud_template_char":     "the text of the cloud template holds a character or a name that the cloud cannot keep as it is, and the folder would not read back",
	"err.config.cloud_template_char.fix": `remove \ : * ? " < > | and control characters, a dot at the start of a level and a dot or space at its end; a level without fields must not be “CON”, “NUL” and the like`,

	"err.config.conflict_invalid":     "there is no such conflict policy",
	"err.config.conflict_invalid.fix": "write “remote_wins”, “icloud_wins”, “ask” or “skip”",

	"err.config.deletes_invalid":     "it is not chosen, or unknown, what to do with an item deleted on one side",
	"err.config.deletes_invalid.fix": "write “quarantine”, “none” or “propagate” (docs/config.md explains each)",

	"err.config.derived_copy_invalid":     "there is no such policy for a copy of a shot in the cloud, such as a JPEG made from a RAW",
	"err.config.derived_copy_invalid.fix": "write “replace_with_original”, “keep_both” or “keep_remote”",

	"err.config.duplicate_key":     "the key appears twice in one section",
	"err.config.duplicate_key.fix": "keep one of them",

	"err.config.edited_dirs_invalid":     "the cloud cannot keep this folder name as it is",
	"err.config.edited_dirs_invalid.fix": `remove \ / : * ? " < > | and control characters, a leading dot and a trailing dot or space; the name must not be empty, over 255 bytes, or “CON”, “NUL” and the like`,

	"err.config.edited_files_invalid":     "there is no such policy for edit files in the cloud (the folders of sync.edited_dirs)",
	"err.config.edited_files_invalid.fix": "write “ignore” or “quarantine”",

	"err.config.exclude_invalid":     "the exclusion pattern is empty or written wrongly",
	"err.config.exclude_invalid.fix": `write the path relative to the library folder in the cloud, with “/”, such as “_sync” or “*/*/*.tmp”: no two “/” in a row, no “.” or “..” parts and no invisible control characters (tab, line break); close each “[” with “]” in the same part, write brackets in a folder name as “\[” and “\]”, and do not end a part with “\”`,

	"err.config.file_mode_wide":     "other users of this Mac can change the configuration file, and it decides what photosync changes in Photos and in the cloud",
	"err.config.file_mode_wide.fix": "allow reading and writing to yourself only — run the command below in Terminal",

	"err.config.file_owner_foreign":     "the configuration file belongs to another user of this Mac, who can change it, and the file decides what photosync changes in Photos and in the cloud",
	"err.config.file_owner_foreign.fix": "make the default file your own: copy it, delete the original and put the copy in its place. If it cannot be read, delete it and write it again from docs/config.md. Copy a file set by --config or PHOTOSYNC_CONFIG to your home folder and name the copy with --config. If you run photosync with sudo, run it without sudo",

	"err.config.hidden_invalid":     "there is no such policy for items hidden in Photos",
	"err.config.hidden_invalid.fix": "write “sync” or “skip”",

	"err.config.lang_invalid":     "the interface language is missing or unknown",
	"err.config.lang_invalid.fix": "write “ru” or “en”",

	"err.config.library_invalid":     "the Photos library is not set by a full path",
	"err.config.library_invalid.fix": "write “auto” (the system library) or the full path of the library, starting with “/” or “~/”, such as “~/Pictures/Photos Library.photoslibrary”",

	"err.config.local_budget_gb_invalid":     "the space on the Mac for files waiting for transfer is out of range",
	"err.config.local_budget_gb_invalid.fix": "write a number of gigabytes from 1 to 1000000",

	"err.config.max_mbps_invalid":     "the speed limit for the cloud is out of range",
	"err.config.max_mbps_invalid.fix": "write a number of megabits per second from 0 to 100000; 0 means no limit",

	"err.config.min_free_gb_invalid":     "the space to keep free on the Mac is out of range",
	"err.config.min_free_gb_invalid.fix": "write a number of gigabytes from 0 to 1000000",

	"err.config.multi_album_invalid":     "there is no such policy for an item in several events",
	"err.config.multi_album_invalid.fix": "write “closest_date_remove_others” or “closest_date_keep_others”",

	"err.config.multiple_documents":     "the file holds more than one YAML document",
	"err.config.multiple_documents.fix": "keep one: delete the “---” line and everything after it",

	"err.config.names_invalid":     "the language of month and weekday names is missing while a template spells them out, or is unknown",
	"err.config.names_invalid.fix": "write “ru” or “en”",

	"err.config.nested_separator_removed":     "the key is gone: folders inside an event folder do not sync (the “Skipped” block)",
	"err.config.nested_separator_removed.fix": "delete the line",

	"err.config.not_boolean":     "it takes “true” or “false”",
	"err.config.not_boolean.fix": "write one of them, without quotes in the file",

	"err.config.not_integer":     "it takes a whole number",
	"err.config.not_integer.fix": "write it without quotes, units or a fraction, such as 20",

	"err.config.not_list":     "it takes a list of values, with no nested lists or sections",
	"err.config.not_list.fix": "list the values as “[a, b]” or as “- a” lines",

	"err.config.not_section":     "it takes a section of keys; for the whole file, this is not a configuration file",
	"err.config.not_section.fix": "write the keys indented under the key of the section, as in docs/config.md; for the whole file, check that --config or PHOTOSYNC_CONFIG names the configuration file",

	"err.config.not_string":     "it takes one value, not a list or a section",
	"err.config.not_string.fix": "write the value on the same line",

	"err.config.parallel_invalid":     "the number of simultaneous transfers to the cloud is out of range",
	"err.config.parallel_invalid.fix": "write a number from 1 to 1024; 256 usually fits",

	"err.config.path_template_mode":     "the file path template must put the file right in the event folder: start with “{event_path}/”, followed by the file name only, without “/”",
	"err.config.path_template_mode.fix": "keep “{event_path}/” at the start and remove the other “/”, such as “{event_path}/{original_name}”",

	"err.config.path_template_syntax":     "the file path template cannot be read",
	"err.config.path_template_syntax.fix": "check that each “{” has a pairing “}” and the braces hold a field name; write a comma and a question mark outside braces as “{comma}” and “{questionmark}”",

	"err.config.photokit_parallel_invalid":     "the number of simultaneous downloads of originals from Photos is out of range",
	"err.config.photokit_parallel_invalid.fix": "write a number from 1 to 1024; 2 usually fits",

	"err.config.quarantine_keep_days_invalid":     "the cloud quarantine term is out of range",
	"err.config.quarantine_keep_days_invalid.fix": "write a number of days from 1 to 36500",

	"err.config.remote_mode_invalid":     "the mode of the cloud is missing or unknown",
	"err.config.remote_mode_invalid.fix": "write “upload-only”, “two-way” or “download-only” (docs/config.md explains each)",

	"err.config.remote_name_duplicate":     "a cloud above in the file already has this name",
	"err.config.remote_name_duplicate.fix": "give each cloud its own name",

	"err.config.remote_name_invalid":     "the name of the cloud is missing or does not fit: it is part of the token file name and of the --remote flag",
	"err.config.remote_name_invalid.fix": "write a name of lowercase Latin letters, digits, “-” and “_”, a letter or a digit first, up to 64 characters, such as “yandex”",

	"err.config.remote_priority_invalid":     "the cloud priority list holds a name missing from remotes, or a name twice",
	"err.config.remote_priority_invalid.fix": "list the names of the clouds from remotes, each once, or delete the key",

	"err.config.remote_type_invalid":     "the type of the cloud is missing, or this version has no such type",
	"err.config.remote_type_invalid.fix": "write “yandex” in lowercase",

	"err.config.settle_minutes_invalid":     "the time a cloud file must stay unchanged is out of range",
	"err.config.settle_minutes_invalid.fix": "write a number of minutes from 0 to 525600 (a year)",

	"err.config.state_dir_invalid":     "the folder where photosync keeps its state and reports is not set by a full path",
	"err.config.state_dir_invalid.fix": "write a path starting with “/” or “~/”, or delete the key to use “~/Library/Application Support/photosync”",

	"err.config.strategy_invalid":     "there is no such action for low space on the Mac",
	"err.config.strategy_invalid.fix": "write “pause”, “pressure” or “rebuild_library” (docs/config.md explains each)",

	"err.config.syntax":     "the file is not valid YAML",
	"err.config.syntax.fix": "look for the fault on the line whose number follows the file name, or below it; if there is no number, in the whole file. Common causes: a tab instead of spaces in an indent, no colon and space after a key, a reference *name to an anchor &name that does not exist",

	"err.config.target_invalid":     "the path of the cloud folder is written wrongly",
	"err.config.target_invalid.fix": "write the path with “/”, such as “Photos/Personal”: no “/” at the end, no two “/” in a row, no “.” or “..” parts and no invisible control characters (tab, line break); a single “/” is the whole cloud, not a folder",

	"err.config.targets_missing":     "it is not set which cloud folder takes the library",
	"err.config.targets_missing.fix": "set targets.personal (the folder of the personal library), targets.shared (that of the shared one) or both",

	"err.config.targets_nested":     "the folders of the personal and the shared library are one, or one is inside the other, so the files of the two libraries would mix",
	"err.config.targets_nested.fix": "set two separate folders, such as “Photos/Personal” and “Photos/Shared”",

	"err.config.template_adjacent_fields":     "two fields in a row: it is unclear where the first one ends",
	"err.config.template_adjacent_fields.fix": "put text between them, such as “ - ”",

	"err.config.template_description_place":     "the description is out of place",
	"err.config.template_description_place.fix": "put it at the end of the last level, after the year, month or day of that level",

	"err.config.template_digit_after_number":     "a digit right after a number field",
	"err.config.template_digit_after_number.fix": "put another character before the digit, such as a space",

	"err.config.template_empty_level":     "a level of the template is empty (an empty line of the list)",
	"err.config.template_empty_level.fix": "delete it or put fields in it",

	"err.config.template_missing_field":     "the template lacks the year, month, day or description",
	"err.config.template_missing_field.fix": "add the field from the details to the template",

	"err.config.template_repeated_field":     "a field appears twice; spellings of one field, such as “{YYYY}” and “{year}”, are one field",
	"err.config.template_repeated_field.fix": "keep one",

	"err.config.template_slash":     "a “/” in the cloud template: each level is one folder",
	"err.config.template_slash.fix": "split the level in two or replace “/” with “-”",

	"err.config.template_unknown_field":     "the braces hold no template field, or a brace has no pair",
	"err.config.template_unknown_field.fix": "check the field name in docs/config.md, case included (“{YYYY}”, not “{yyyy}”); braces go only around fields",

	"err.config.too_large":     "the file is over %[1]s, while a configuration file takes kilobytes",
	"err.config.too_large.fix": "check that --config or PHOTOSYNC_CONFIG names the configuration file and not some other file",

	"err.config.unknown_key":     "this version has no such key",
	"err.config.unknown_key.fix": "check the spelling in docs/config.md or delete the line",

	"err.config.unsupported_formats_invalid":     "there is no such policy for a cloud video that Photos does not take",
	"err.config.unsupported_formats_invalid.fix": "write “convert_mp4” or “remote_only”",

	"err.config.untitled_event_removed":     "the key is gone: an event with no description is named by its date only, such as “05-01”",
	"err.config.untitled_event_removed.fix": "delete the line",

	"ui.unit.b":   "B",
	"ui.unit.kb":  "KB",
	"ui.unit.mb":  "MB",
	"ui.unit.gb":  "GB",
	"ui.unit.tb":  "TB",
	"ui.unit.h":   "h",
	"ui.unit.min": "min",
	"ui.unit.s":   "s",

	"ui.confirm.hint":             "[y/N]",
	"ui.progress.percent":         "%[1]s%%",
	"ui.progress.items.one":       "%[1]s of %[2]s" + nbsp + "item",
	"ui.progress.items.many":      "%[1]s of %[2]s" + nbsp + "items",
	"ui.progress.done_items.one":  "%[1]s" + nbsp + "item",
	"ui.progress.done_items.many": "%[1]s" + nbsp + "items",
	"ui.progress.bytes":           "%[1]s of %[2]s",
	"ui.progress.speed":           "%[1]s/s",
	"ui.progress.eta":             "~%[1]s left",

	"help.root.short": "sync Photos on a Mac with Yandex Disk",
	"help.root.long":  "photosync keeps the Photos library on a Mac in sync with Yandex Disk:\nthe cloud holds the shots in folders by year and date.",
	"help.root.usage": "photosync <command> [flags]",

	"help.version.short": "show the version and build settings",
	"help.version.long":  "Prints the photosync version, commit, Go version, system and\narchitecture on one line. Attach this line to a bug report.",
	"help.version.usage": "photosync version [flags]",

	"help.help.short": "show help for a command",
	"help.help.long":  "Shows help for a command, such as: photosync help version",
	"help.help.usage": "photosync help [command]",

	"help.usage":        "Usage:",
	"help.commands":     "Commands:",
	"help.flags":        "Flags:",
	"help.global_flags": "Flags for all commands:",
	"help.more":         "Help for a command: photosync help %[1]s<command>",

	"flag.help":     "show help",
	"flag.version":  "show the version (same as photosync version)",
	"flag.config":   "path to the configuration file (else PHOTOSYNC_CONFIG)",
	"flag.lang":     "UI language (else PHOTOSYNC_LANG, lang: in the file, ru)",
	"flag.no_color": "do not color the output (NO_COLOR does the same)",
	"flag.output":   "output format: text (default), table, json or yaml",

	"err.cli.unknown_command":     "this version has no command “%[1]s”",
	"err.cli.unknown_command.fix": "compare “%[1]s” with the list of commands: %[2]s --help",

	"err.cli.unknown_command_typo":     "this version has no command “%[1]s”",
	"err.cli.unknown_command_typo.fix": "you probably meant photosync %[2]s",

	"err.cli.extra_args":     "extra argument “%[2]s”: the %[1]s command does not take it",
	"err.cli.extra_args.fix": "remove it; see photosync help %[1]s",

	"err.cli.remote_missing":     "the %[1]s command needs the name of a cloud",
	"err.cli.remote_missing.fix": "write it after the command, such as photosync %[1]s yandex; the name must match the name of the cloud in the configuration file",

	"err.cli.remote_name_invalid":     "the cloud name does not fit: it is part of the token file name",
	"err.cli.remote_name_invalid.fix": "write a name of lowercase Latin letters, digits, “-” and “_”, a letter or a digit first, up to 64 characters, such as yandex",

	"err.cli.flag":     "a flag is unknown or its value does not fit",
	"err.cli.flag.fix": "check the flags against the help: %[1]s --help",

	"err.cli.lang_invalid":     "the language “%[1]s” in %[2]s is unknown",
	"err.cli.lang_invalid.fix": "set %[2]s to “ru” or “en”",

	"err.cli.output_format":     "the format “%[1]s” in %[2]s is unknown",
	"err.cli.output_format.fix": "set %[2]s to “text”, “table”, “json” or “yaml”",

	"err.unexpected":     "the command could not finish",
	"err.unexpected.fix": "run the command again; if the error stays, open an issue at github.com/Windemiatrix/photosync/issues with the output of photosync version and the “Details” line",

	"ui.msg.error":   "Error:",
	"ui.msg.fix":     "What to do:",
	"ui.msg.details": "Details:",
	"ui.msg.line":    "%[1]s %[2]s.",

	"help.config.short": "work with the configuration file",
	"help.config.long":  "Commands for the configuration file. docs/config.md describes its keys\nand their values.",
	"help.config.usage": "photosync config <command> [flags]",

	"help.config.validate.short": "check the configuration file",
	"help.config.validate.long":  "Checks the configuration file: the YAML, the key names and their values.\nSome errors show only once the others are fixed.\nThe file comes from --config, else from PHOTOSYNC_CONFIG, else it is\n~/.config/photosync/config.yaml.\nExit code 0: no errors; 1: errors, or the file is missing or unreadable.\ndocs/config.md describes the keys and their values.",
	"help.config.validate.usage": "photosync config validate [flags]",

	"help.remote.short": "sign in to a cloud or sign out",
	"help.remote.long":  "Commands to sign in to a cloud. Signing in gives photosync access to\nYandex Disk; signing out deletes the token file and revokes that access.",
	"help.remote.usage": "photosync remote <command> [flags]",

	"help.remote.auth.short": "sign in to Yandex Disk with a code",
	"help.remote.auth.long":  "Signs in to Yandex Disk without a password: it prints an address and a\ncode; you open the address in a browser, enter the code and allow\naccess. The token is saved to ~/.config/photosync/tokens/<name>.json,\nreadable by you only. The command changes nothing in Photos or in the\ncloud. <name> is the name of the cloud, as in remotes[].name of the\nconfiguration file.\nExit code 0: signed in; 1: not signed in.\nTo sign out: photosync remote logout <name>.",
	"help.remote.auth.usage": "photosync remote auth <name> [flags]",

	"help.remote.logout.short": "sign out: delete the token file and revoke access",
	"help.remote.logout.long":  "Deletes the token file of a cloud and revokes the access of photosync\nat Yandex. The file is deleted even if the access cannot be revoked;\nthe command then tells how to revoke it by hand. The command changes\nnothing in Photos or in the cloud.\nExit code 0: signed out, or there was no sign-in; 1: the access is\nnot revoked or the file is not deleted.",
	"help.remote.logout.usage": "photosync remote logout <name> [flags]",

	"err.auth.home_unknown":     "the home folder is unknown, and the token file is in it",
	"err.auth.home_unknown.fix": "run the command in a normal Terminal window; in a script or a scheduled job, set HOME to the full path of the home folder",

	"err.auth.no_client":     "this build of photosync has no credentials to sign in to Yandex, as with a build by go install or from the source",
	"err.auth.no_client.fix": "install a release build: github.com/Windemiatrix/photosync/releases",

	"err.auth.already":     "you are already signed in to “%[1]s”, and the token is still good",
	"err.auth.already.fix": "to sign in again, run photosync remote logout %[1]s, then photosync remote auth %[1]s",

	"err.auth.code_expired":     "the sign-in code for “%[1]s” expired before the sign-in was confirmed at Yandex",
	"err.auth.code_expired.fix": "run photosync remote auth %[1]s again and enter the new code before the time shown",

	"err.auth.denied":     "the sign-in to “%[1]s” was denied at Yandex",
	"err.auth.denied.fix": "run photosync remote auth %[1]s again and allow access; check that the browser is signed in to the right Yandex account",

	"err.auth.token_file_permissions":     "the token file of “%[1]s” or its folder is not protected: other users of this Mac could read or replace them, so photosync does not read the file",
	"err.auth.token_file_permissions.fix": "run photosync remote logout %[1]s, then photosync remote auth %[1]s; if the error comes back at either step, move the token folder aside with mv ~/.config/photosync/tokens ~/.config/photosync/tokens.old, revoke the old access by hand (id.yandex.ru → Security → Apps and sites, the photosync app), and only then run photosync remote auth %[1]s again",

	"err.auth.not_revoked":     "the token file of “%[1]s” is deleted, but the access at Yandex could not be revoked",
	"err.auth.not_revoked.fix": "revoke the access by hand in the Yandex account you signed in to for “%[1]s”: id.yandex.ru → Security → Apps and sites, the photosync app",

	"err.config_file.home_unknown":     "the home folder is unknown, and the default configuration file is in it",
	"err.config_file.home_unknown.fix": "give the full path of the file with --config or in PHOTOSYNC_CONFIG",

	"err.config_file.missing":     "the configuration file %[1]s does not exist",
	"err.config_file.missing.fix": "create %[1]s from the example in docs/config.md or name another file with --config",

	"err.config_file.unreadable":     "the configuration file %[1]s cannot be read",
	"err.config_file.unreadable.fix": "check that %[1]s is a file, not a folder, and that you may read it",

	"ui.config.value":           "“%[1]s”",
	"ui.config.ok":              "Configuration file %[1]s — no errors",
	"ui.config.failed":          "Configuration file %[1]s — errors: %[2]s",
	"ui.config.ok_warnings":     "Configuration file %[1]s — no errors, warnings: %[2]s",
	"ui.config.failed_warnings": "Configuration file %[1]s — errors: %[2]s, warnings: %[3]s",
	"ui.config.source":          "%[1]s (set by %[2]s)",
	"ui.config.whole_file":      "the whole file",
	"ui.config.remote_name":     "(cloud “%[1]s”)",
	"ui.config.more":            "Errors not shown: %[1]s",
	"ui.config.more_cap":        "Errors not shown: %[1]s or more",

	"ui.auth.title":              "Sign in to Yandex Disk (“%[1]s”)",
	"ui.auth.open":               "1. Open in a browser: %[1]s",
	"ui.auth.code":               "2. Enter the code: %[1]s",
	"ui.auth.allow":              "3. Sign in to the Yandex account whose Disk will keep the photos, and allow access.",
	"ui.auth.wait":               "Waiting for confirmation until %[1]s (%[2]s). Ctrl+C cancels; nothing is saved.",
	"ui.auth.done":               "Signed in to “%[1]s”; the token is good until %[2]s. Nothing in Photos or in the cloud has changed",
	"ui.auth.logout_done":        "Signed out of “%[1]s”: the access at Yandex is revoked, the token file is deleted. Nothing in Photos or in the cloud has changed",
	"ui.auth.logout_not_revoked": "The token file of “%[1]s” is deleted, but the access at Yandex is not revoked. Nothing in Photos or in the cloud has changed",
	"ui.auth.no_file":            "You are not signed in to “%[1]s”: there is no token file, nothing to sign out of",

	"ui.msg.warning": "Warning:",
}
