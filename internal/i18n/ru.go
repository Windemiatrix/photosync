package i18n

var ru = map[string]string{ //nolint:gosec // G101: texts of messages about tokens, not credentials
	"err.config.album_template_removed":     "ключ снят",
	"err.config.album_template_removed.fix": "задайте вид альбома в sync.templates.photos, а вид папки в облаке — в sync.templates.cloud",

	"err.config.albums_root_removed":     "ключ снят: отдельной папки альбомов нет",
	"err.config.albums_root_removed.fix": "удалите строку; раскладку задаёт sync.templates",

	"err.config.burst_invalid":     "нет такой политики для серийной съёмки",
	"err.config.burst_invalid.fix": "напишите «all» или «selected_only»",

	"err.config.cloud_template_char":     "в тексте шаблона облака символ или имя, которые облако не сохранит как есть, — папка не прочтётся обратно",
	"err.config.cloud_template_char.fix": `уберите \ : * ? " < > | и управляющие символы, точку в начале уровня, точку или пробел в конце; уровень без полей — не «CON», «NUL» и подобные`,

	"err.config.conflict_invalid":     "нет такой политики конфликтов",
	"err.config.conflict_invalid.fix": "напишите «remote_wins», «icloud_wins», «ask» или «skip»",

	"err.config.deletes_invalid":     "не выбрано или неизвестно, что делать с объектом, удалённым на одной из сторон",
	"err.config.deletes_invalid.fix": "напишите «quarantine», «none» или «propagate» (что значит каждое — docs/config.md)",

	"err.config.derived_copy_invalid":     "нет такой политики для копии снимка в облаке (например, JPEG из RAW)",
	"err.config.derived_copy_invalid.fix": "напишите «replace_with_original», «keep_both» или «keep_remote»",

	"err.config.duplicate_key":     "ключ повторён в той же секции",
	"err.config.duplicate_key.fix": "оставьте одно вхождение",

	"err.config.edited_dirs_invalid":     "такое имя папки облако не сохранит как есть",
	"err.config.edited_dirs_invalid.fix": `уберите \ / : * ? " < > | и управляющие символы, точку в начале, точку или пробел в конце; имя не пустое, не длиннее 255 байт и не «CON», «NUL» и подобные`,

	"err.config.edited_files_invalid":     "нет такой политики для файлов правок в облаке (папки из sync.edited_dirs)",
	"err.config.edited_files_invalid.fix": "напишите «ignore» или «quarantine»",

	"err.config.exclude_invalid":     "шаблон исключения пуст или записан неверно",
	"err.config.exclude_invalid.fix": `напишите путь от папки медиатеки в облаке через «/», например «_sync» или «*/*/*.tmp»: без двух «/» подряд, без частей «.» и «..» и без невидимых управляющих символов (табуляция, перевод строки); у каждой «[» — пара «]» в той же части, квадратные скобки в имени папки пишите как «\[» и «\]», а «\» в конце части не ставьте`,

	"err.config.file_mode_wide":     "файл конфигурации могут менять другие пользователи этого Mac, а от него зависит, что photosync меняет в «Фото» и в облаке",
	"err.config.file_mode_wide.fix": "оставьте чтение и запись только себе — выполните в Терминале команду ниже",

	"err.config.file_owner_foreign":     "файл конфигурации принадлежит другому пользователю этого Mac, и тот может его менять, а от файла зависит, что photosync меняет в «Фото» и в облаке",
	"err.config.file_owner_foreign.fix": "файл по умолчанию сделайте своим: скопируйте его, удалите оригинал и поставьте копию на его место. Если он не читается, удалите его и напишите заново по docs/config.md. Файл, заданный --config или PHOTOSYNC_CONFIG, скопируйте в свою домашнюю папку и укажите копию флагом --config. Если запускаете photosync через sudo — запускайте без него",

	"err.config.hidden_invalid":     "нет такой политики для объектов, скрытых в «Фото»",
	"err.config.hidden_invalid.fix": "напишите «sync» или «skip»",

	"err.config.lang_invalid":     "язык интерфейса не задан или неизвестен",
	"err.config.lang_invalid.fix": "напишите «ru» или «en»",

	"err.config.library_invalid":     "медиатека «Фото» задана не полным путём",
	"err.config.library_invalid.fix": "напишите «auto» (системная медиатека) или полный путь к медиатеке, начиная с «/» или «~/», например «~/Pictures/Photos Library.photoslibrary»",

	"err.config.local_budget_gb_invalid":     "место на Mac под файлы, которые ждут передачи, вне допустимого",
	"err.config.local_budget_gb_invalid.fix": "напишите число гигабайт от 1 до 1000000",

	"err.config.max_mbps_invalid":     "предел скорости обмена с облаком вне допустимого",
	"err.config.max_mbps_invalid.fix": "напишите число мегабит в секунду от 0 до 100000; 0 — без предела",

	"err.config.min_free_gb_invalid":     "место, которое нужно оставить свободным на Mac, вне допустимого",
	"err.config.min_free_gb_invalid.fix": "напишите число гигабайт от 0 до 1000000",

	"err.config.multi_album_invalid":     "нет такой политики для объекта в нескольких событиях",
	"err.config.multi_album_invalid.fix": "напишите «closest_date_remove_others» или «closest_date_keep_others»",

	"err.config.multiple_documents":     "в файле больше одного документа YAML",
	"err.config.multiple_documents.fix": "оставьте один: удалите строку «---» и всё после неё",

	"err.config.names_invalid":     "язык названий месяцев и дней недели не задан, а шаблон пишет их словом, или такого языка нет",
	"err.config.names_invalid.fix": "напишите «ru» или «en»",

	"err.config.nested_separator_removed":     "ключ снят: папки внутри папки события не синхронизируются (блок «Пропущено»)",
	"err.config.nested_separator_removed.fix": "удалите строку",

	"err.config.not_boolean":     "нужно «true» или «false»",
	"err.config.not_boolean.fix": "напишите одно из них, в файле — без кавычек",

	"err.config.not_integer":     "нужно целое число",
	"err.config.not_integer.fix": "напишите число без кавычек, единиц и дробной части, например 20",

	"err.config.not_list":     "нужен список значений, без вложенных списков и секций",
	"err.config.not_list.fix": "перечислите значения в скобках «[a, b]» или строками «- a»",

	"err.config.not_section":     "нужна секция с ключами; если речь обо всём файле — это не файл конфигурации",
	"err.config.not_section.fix": "запишите ключи с отступом под ключом секции, как в docs/config.md; для всего файла проверьте, что --config или PHOTOSYNC_CONFIG указывает на файл конфигурации",

	"err.config.not_string":     "нужно одно значение, а не список или секция",
	"err.config.not_string.fix": "напишите значение в той же строке",

	"err.config.parallel_invalid":     "число одновременных передач в облако вне допустимого",
	"err.config.parallel_invalid.fix": "напишите число от 1 до 1024; обычно подходит 256",

	"err.config.path_template_mode":     "шаблон пути файла должен класть файл прямо в папку события: начинаться с «{event_path}/», а дальше — только имя файла, без «/»",
	"err.config.path_template_mode.fix": "оставьте «{event_path}/» в начале и уберите остальные «/», например «{event_path}/{original_name}»",

	"err.config.path_template_syntax":     "шаблон пути файла не читается",
	"err.config.path_template_syntax.fix": "проверьте, что у каждой «{» есть пара «}» и внутри скобок — имя поля; запятую и вопросительный знак вне скобок пишите как «{comma}» и «{questionmark}»",

	"err.config.photokit_parallel_invalid":     "число одновременных скачиваний оригиналов из «Фото» вне допустимого",
	"err.config.photokit_parallel_invalid.fix": "напишите число от 1 до 1024; обычно подходит 2",

	"err.config.quarantine_keep_days_invalid":     "срок хранения в карантине облака вне допустимого",
	"err.config.quarantine_keep_days_invalid.fix": "напишите число дней от 1 до 36500",

	"err.config.remote_mode_invalid":     "режим облака не задан или неизвестен",
	"err.config.remote_mode_invalid.fix": "напишите «upload-only», «two-way» или «download-only» (что значит каждый — docs/config.md)",

	"err.config.remote_name_duplicate":     "это имя уже есть у облака выше в файле",
	"err.config.remote_name_duplicate.fix": "дайте каждому облаку своё имя",

	"err.config.remote_name_invalid":     "имя облака не задано или не подходит: оно входит в имя файла токенов и в флаг --remote",
	"err.config.remote_name_invalid.fix": "напишите имя из строчных латинских букв, цифр, «-» и «_», первой — буква или цифра, не длиннее 64 символов, например «yandex»",

	"err.config.remote_priority_invalid":     "в списке приоритета облаков имя, которого нет в remotes, или имя повторено",
	"err.config.remote_priority_invalid.fix": "перечислите имена облаков из remotes, каждое один раз, или удалите ключ",

	"err.config.remote_type_invalid":     "тип облака не задан или такого типа нет в этой версии",
	"err.config.remote_type_invalid.fix": "напишите «yandex» строчными буквами",

	"err.config.settle_minutes_invalid":     "время, которое файл в облаке должен лежать без изменений, вне допустимого",
	"err.config.settle_minutes_invalid.fix": "напишите число минут от 0 до 525600 (год)",

	"err.config.state_dir_invalid":     "папка, где photosync хранит своё состояние и отчёты, задана не полным путём",
	"err.config.state_dir_invalid.fix": "напишите путь, начиная с «/» или «~/», или удалите ключ — тогда это «~/Library/Application Support/photosync»",

	"err.config.strategy_invalid":     "нет такого действия при нехватке места на Mac",
	"err.config.strategy_invalid.fix": "напишите «pause», «pressure» или «rebuild_library» (что значит каждое — docs/config.md)",

	"err.config.syntax":     "файл не читается как YAML",
	"err.config.syntax.fix": "ищите ошибку в строке, номер которой стоит после имени файла, или ниже; если номера нет — во всём файле. Частые причины: отступ табуляцией вместо пробелов, нет двоеточия и пробела после ключа, ссылка *name на якорь &name, которого нет",

	"err.config.target_invalid":     "путь папки в облаке записан неверно",
	"err.config.target_invalid.fix": "напишите путь через «/», например «Photos/Personal»: без «/» в конце, без двух «/» подряд, без частей «.» и «..» и без невидимых управляющих символов (табуляция, перевод строки); одна «/» — это всё облако, а не папка",

	"err.config.targets_missing":     "не задано, в какую папку облака класть медиатеку",
	"err.config.targets_missing.fix": "задайте targets.personal (папка личной медиатеки), targets.shared (папка общей) или обе",

	"err.config.targets_nested":     "папки личной и общей медиатеки совпадают или одна лежит внутри другой — файлы двух медиатек смешаются",
	"err.config.targets_nested.fix": "укажите две отдельные папки, например «Photos/Personal» и «Photos/Shared»",

	"err.config.template_adjacent_fields":     "два поля подряд: не понять, где кончается первое",
	"err.config.template_adjacent_fields.fix": "поставьте между ними текст, например « - »",

	"err.config.template_description_place":     "описание не на своём месте",
	"err.config.template_description_place.fix": "поставьте его в конец последнего уровня, после года, месяца или дня того же уровня",

	"err.config.template_digit_after_number":     "цифра сразу после числового поля",
	"err.config.template_digit_after_number.fix": "поставьте перед цифрой другой символ, например пробел",

	"err.config.template_empty_level":     "пустой уровень шаблона (пустая строка списка)",
	"err.config.template_empty_level.fix": "удалите её или впишите в неё поля",

	"err.config.template_missing_field":     "в шаблоне нет года, месяца, дня или описания",
	"err.config.template_missing_field.fix": "добавьте в шаблон поле из подробностей",

	"err.config.template_repeated_field":     "поле повторено; разные написания одного поля, например «{YYYY}» и «{year}», — одно поле",
	"err.config.template_repeated_field.fix": "оставьте одно",

	"err.config.template_slash":     "«/» в шаблоне облака: каждый уровень — одна папка",
	"err.config.template_slash.fix": "разбейте уровень на два или замените «/» на «-»",

	"err.config.template_unknown_field":     "в фигурных скобках не поле шаблона, или скобка без пары",
	"err.config.template_unknown_field.fix": "проверьте имя поля по docs/config.md, с учётом регистра («{YYYY}», а не «{yyyy}»); фигурные скобки — только вокруг полей",

	"err.config.too_large":     "файл больше %[1]s, а файл конфигурации занимает килобайты",
	"err.config.too_large.fix": "проверьте, что --config или PHOTOSYNC_CONFIG указывает на файл конфигурации, а не на другой файл",

	"err.config.unknown_key":     "такого ключа нет в этой версии",
	"err.config.unknown_key.fix": "проверьте написание по docs/config.md или удалите строку",

	"err.config.unsupported_formats_invalid":     "нет такой политики для видео в облаке, которое «Фото» не принимает",
	"err.config.unsupported_formats_invalid.fix": "напишите «convert_mp4» или «remote_only»",

	"err.config.untitled_event_removed":     "ключ снят: событие без описания называется только датой, например «05-01»",
	"err.config.untitled_event_removed.fix": "удалите строку",

	"ui.unit.b":   "Б",
	"ui.unit.kb":  "КБ",
	"ui.unit.mb":  "МБ",
	"ui.unit.gb":  "ГБ",
	"ui.unit.tb":  "ТБ",
	"ui.unit.h":   "ч",
	"ui.unit.min": "мин",
	"ui.unit.s":   "с",

	"ui.confirm.hint":             "[д/Н]",
	"ui.progress.percent":         "%[1]s" + nbsp + "%%",
	"ui.progress.items.one":       "%[1]s из %[2]s" + nbsp + "шт",
	"ui.progress.items.few":       "%[1]s из %[2]s" + nbsp + "шт",
	"ui.progress.items.many":      "%[1]s из %[2]s" + nbsp + "шт",
	"ui.progress.done_items.one":  "%[1]s" + nbsp + "шт",
	"ui.progress.done_items.few":  "%[1]s" + nbsp + "шт",
	"ui.progress.done_items.many": "%[1]s" + nbsp + "шт",
	"ui.progress.bytes":           "%[1]s из %[2]s",
	"ui.progress.speed":           "%[1]s/с",
	"ui.progress.eta":             "осталось ~%[1]s",

	"help.root.short": "синхронизация «Фото» на Mac с Яндекс Диском",
	"help.root.long":  "photosync синхронизирует медиатеку «Фото» на Mac с Яндекс Диском:\nснимки хранятся в облаке в папках по годам и датам.",
	"help.root.usage": "photosync <команда> [флаги]",

	"help.version.short": "показать версию и параметры сборки",
	"help.version.long":  "Печатает одной строкой версию photosync, коммит, версию Go, систему\nи архитектуру. Приложите эту строку к сообщению об ошибке.",
	"help.version.usage": "photosync version [флаги]",

	"help.help.short": "показать справку о команде",
	"help.help.long":  "Показывает справку о команде, например: photosync help version",
	"help.help.usage": "photosync help [команда]",

	"help.usage":        "Использование:",
	"help.commands":     "Команды:",
	"help.flags":        "Флаги:",
	"help.global_flags": "Флаги для всех команд:",
	"help.more":         "Справка о команде: photosync help %[1]s<команда>",

	"flag.help":     "показать справку",
	"flag.version":  "показать версию (то же, что photosync version)",
	"flag.config":   "путь к файлу конфигурации (иначе PHOTOSYNC_CONFIG)",
	"flag.lang":     "язык интерфейса (иначе PHOTOSYNC_LANG, lang: в файле, ru)",
	"flag.no_color": "не раскрашивать вывод (так же действует NO_COLOR)",
	"flag.output":   "формат вывода: text (по умолчанию), table, json или yaml",

	"err.cli.unknown_command":     "в этой версии нет команды «%[1]s»",
	"err.cli.unknown_command.fix": "сверьте «%[1]s» со списком команд: %[2]s --help",

	"err.cli.unknown_command_typo":     "в этой версии нет команды «%[1]s»",
	"err.cli.unknown_command_typo.fix": "вероятно, вы имели в виду photosync %[2]s",

	"err.cli.extra_args":     "лишний аргумент «%[2]s»: команда %[1]s его не ждёт",
	"err.cli.extra_args.fix": "уберите его; справка: photosync help %[1]s",

	"err.cli.remote_missing":     "команде %[1]s нужно имя облака",
	"err.cli.remote_missing.fix": "напишите его после команды, например photosync %[1]s yandex; имя должно совпадать с name облака в файле конфигурации",

	"err.cli.remote_name_invalid":     "имя облака не подходит: оно входит в имя файла токенов",
	"err.cli.remote_name_invalid.fix": "напишите имя из строчных латинских букв, цифр, «-» и «_», первой — буква или цифра, не длиннее 64 символов, например yandex",

	"err.cli.flag":     "флаг не распознан или его значение не подходит",
	"err.cli.flag.fix": "сверьте флаги со справкой: %[1]s --help",

	"err.cli.lang_invalid":     "язык «%[1]s» в %[2]s неизвестен",
	"err.cli.lang_invalid.fix": "укажите в %[2]s «ru» или «en»",

	"err.cli.output_format":     "формат «%[1]s» в %[2]s неизвестен",
	"err.cli.output_format.fix": "укажите в %[2]s «text», «table», «json» или «yaml»",

	"err.unexpected":     "не удалось завершить команду",
	"err.unexpected.fix": "повторите команду; если ошибка не уйдёт — сообщите об ошибке на github.com/Windemiatrix/photosync/issues и приложите вывод photosync version и строку «Подробности»",

	"ui.msg.error":   "Ошибка:",
	"ui.msg.fix":     "Что делать:",
	"ui.msg.details": "Подробности:",
	"ui.msg.line":    "%[1]s %[2]s.",

	"help.config.short": "работать с файлом конфигурации",
	"help.config.long":  "Команды для файла конфигурации. Ключи файла и их значения описаны\nв docs/config.md.",
	"help.config.usage": "photosync config <команда> [флаги]",

	"help.config.validate.short": "проверить файл конфигурации",
	"help.config.validate.long":  "Проверяет файл конфигурации: YAML, имена ключей и их значения.\nЧасть ошибок видна только после того, как исправлены остальные.\nФайл берётся из --config, иначе из PHOTOSYNC_CONFIG, иначе это\n~/.config/photosync/config.yaml.\nКод возврата 0 — ошибок нет; 1 — есть ошибки, файл не найден или не читается.\nКлючи и их значения описаны в docs/config.md.",
	"help.config.validate.usage": "photosync config validate [флаги]",

	"help.remote.short": "войти в облако или выйти из него",
	"help.remote.long":  "Команды входа в облако. Вход даёт photosync доступ к Яндекс Диску;\nвыход удаляет файл токенов и отзывает этот доступ.",
	"help.remote.usage": "photosync remote <команда> [флаги]",

	"help.remote.auth.short": "войти в Яндекс Диск по коду",
	"help.remote.auth.long":  "Входит в Яндекс Диск без пароля: печатает адрес и код, вы открываете\nадрес в браузере, вводите код и разрешаете доступ. Токен сохраняется\nв ~/.config/photosync/tokens/<имя>.json, читать его можете только вы.\nДанные в «Фото» и в облаке команда не меняет.\n<имя> — имя облака, как в remotes[].name файла конфигурации.\nКод возврата 0 — вход выполнен; 1 — вход не выполнен.\nВыйти: photosync remote logout <имя>.",
	"help.remote.auth.usage": "photosync remote auth <имя> [флаги]",

	"help.remote.logout.short": "выйти: удалить файл токенов и отозвать доступ",
	"help.remote.logout.long":  "Удаляет файл токенов облака и отзывает доступ photosync у Яндекса.\nФайл удаляется, даже если отозвать доступ не удалось; тогда команда\nподсказывает, как отозвать его вручную. Данные в «Фото» и в облаке\nкоманда не меняет.\nКод возврата 0 — выход выполнен или входа не было; 1 — доступ\nне отозван или файл не удалён.",
	"help.remote.logout.usage": "photosync remote logout <имя> [флаги]",

	"err.auth.home_unknown":     "не удалось узнать домашнюю папку, а файл токенов лежит в ней",
	"err.auth.home_unknown.fix": "запустите команду в обычном окне Терминала; в скрипте или задаче по расписанию задайте HOME — полный путь к домашней папке",

	"err.auth.no_client":     "в этой сборке photosync нет реквизитов входа в Яндекс: так бывает у сборки через go install или из исходников",
	"err.auth.no_client.fix": "установите релизную сборку: github.com/Windemiatrix/photosync/releases",

	"err.auth.already":     "вход в «%[1]s» уже выполнен, токен ещё действует",
	"err.auth.already.fix": "чтобы войти заново, выполните photosync remote logout %[1]s, затем photosync remote auth %[1]s",

	"err.auth.code_expired":     "код входа в «%[1]s» истёк, а вход на сайте Яндекса не подтверждён",
	"err.auth.code_expired.fix": "выполните photosync remote auth %[1]s ещё раз и введите новый код до указанного времени",

	"err.auth.denied":     "вход в «%[1]s» отклонён на сайте Яндекса",
	"err.auth.denied.fix": "выполните photosync remote auth %[1]s ещё раз и разрешите доступ; проверьте, что в браузере открыт нужный аккаунт Яндекса",

	"err.auth.token_file_permissions":     "файл токенов «%[1]s» или его папка не защищены: их могут прочитать или подменить другие пользователи этого Mac, поэтому photosync файл не читает",
	"err.auth.token_file_permissions.fix": "выполните photosync remote logout %[1]s, затем photosync remote auth %[1]s; если на любом из этих шагов ошибка повторится, отложите папку токенов командой mv ~/.config/photosync/tokens ~/.config/photosync/tokens.old, отзовите старый доступ вручную (id.yandex.ru → Безопасность → Приложения и сайты, приложение photosync) и только затем снова выполните photosync remote auth %[1]s",

	"err.auth.not_revoked":     "файл токенов «%[1]s» удалён, но отозвать доступ у Яндекса не удалось",
	"err.auth.not_revoked.fix": "отзовите доступ вручную в том аккаунте Яндекса, куда входили для «%[1]s»: id.yandex.ru → Безопасность → Приложения и сайты, приложение photosync",

	"err.config_file.home_unknown":     "не удалось узнать домашнюю папку, а файл конфигурации по умолчанию лежит в ней",
	"err.config_file.home_unknown.fix": "укажите полный путь к файлу флагом --config или в PHOTOSYNC_CONFIG",

	"err.config_file.missing":     "файл конфигурации %[1]s не найден",
	"err.config_file.missing.fix": "создайте %[1]s по образцу из docs/config.md или укажите другой файл флагом --config",

	"err.config_file.unreadable":     "файл конфигурации %[1]s не читается",
	"err.config_file.unreadable.fix": "проверьте, что %[1]s — файл, а не папка, и что у вас есть право его читать",

	"ui.config.value":           "«%[1]s»",
	"ui.config.ok":              "Файл конфигурации %[1]s — ошибок нет",
	"ui.config.failed":          "Файл конфигурации %[1]s — ошибок: %[2]s",
	"ui.config.ok_warnings":     "Файл конфигурации %[1]s — ошибок нет, предупреждений: %[2]s",
	"ui.config.failed_warnings": "Файл конфигурации %[1]s — ошибок: %[2]s, предупреждений: %[3]s",
	"ui.config.source":          "%[1]s (задан %[2]s)",
	"ui.config.whole_file":      "весь файл",
	"ui.config.remote_name":     "(облако «%[1]s»)",
	"ui.config.more":            "Не показано ошибок: %[1]s",
	"ui.config.more_cap":        "Не показано ошибок: %[1]s или больше",

	"ui.auth.title":              "Вход в Яндекс Диск («%[1]s»)",
	"ui.auth.open":               "1. Откройте в браузере: %[1]s",
	"ui.auth.code":               "2. Введите код: %[1]s",
	"ui.auth.allow":              "3. Войдите в аккаунт Яндекса, на чьём Диске будут снимки, и разрешите доступ.",
	"ui.auth.wait":               "Ждём подтверждения до %[1]s (%[2]s). Ctrl+C — отменить, ничего не сохранится.",
	"ui.auth.done":               "Вход в «%[1]s» выполнен, токен действует до %[2]s. Данные в «Фото» и в облаке не изменены",
	"ui.auth.logout_done":        "Выход из «%[1]s» выполнен: доступ у Яндекса отозван, файл токенов удалён. Данные в «Фото» и в облаке не изменены",
	"ui.auth.logout_not_revoked": "Файл токенов «%[1]s» удалён, но доступ у Яндекса не отозван. Данные в «Фото» и в облаке не изменены",
	"ui.auth.no_file":            "Входа в «%[1]s» нет: файла токенов нет, выходить не из чего",

	"ui.msg.warning": "Предупреждение:",
}
