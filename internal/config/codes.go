package config

// Codes returns every Code of an *Error that Parse, Load, Validate and
// CheckFile give, sorted, in a new slice on each call.
func Codes() []string {
	return []string{
		"album_template_removed", "albums_root_removed", "burst_invalid",
		"cloud_template_char", "conflict_invalid", "deletes_invalid",
		"derived_copy_invalid", "duplicate_key", "edited_dirs_invalid",
		"edited_files_invalid", "exclude_invalid", "file_mode_wide",
		"file_owner_foreign", "hidden_invalid", "lang_invalid",
		"library_invalid", "local_budget_gb_invalid", "max_mbps_invalid",
		"min_free_gb_invalid",
		"multi_album_invalid", "multiple_documents", "names_invalid",
		"nested_separator_removed", "not_boolean", "not_integer", "not_list",
		"not_section", "not_string", "parallel_invalid", "path_template_mode",
		"path_template_syntax", "photokit_parallel_invalid",
		"quarantine_keep_days_invalid", "remote_mode_invalid",
		"remote_name_duplicate", "remote_name_invalid", "remote_priority_invalid",
		"remote_type_invalid", "settle_minutes_invalid", "state_dir_invalid",
		"strategy_invalid", "syntax", "target_invalid", "targets_missing",
		"targets_nested", "template_adjacent_fields",
		"template_description_place", "template_digit_after_number",
		"template_empty_level", "template_missing_field",
		"template_repeated_field", "template_slash", "template_unknown_field",
		"too_large", "unknown_key", "unsupported_formats_invalid",
		"untitled_event_removed",
	}
}
