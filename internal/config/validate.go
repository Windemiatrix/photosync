package config

import (
	"errors"
	"fmt"
	"path"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/Windemiatrix/photosync/internal/domain"
	"github.com/Windemiatrix/photosync/internal/domain/eventtpl"
	"github.com/Windemiatrix/photosync/internal/domain/naming"
	"github.com/Windemiatrix/photosync/internal/domain/pathtemplate"
)

// Minutes and days become a time.Duration, which holds about 292 years; beyond
// that the term would change its sign.
const (
	maxSettleMinutes = 525600
	maxKeepDays      = 36500
)

var templateCodes = map[error]string{
	eventtpl.ErrUnknownField:     "template_unknown_field",
	eventtpl.ErrEmptyLevel:       "template_empty_level",
	eventtpl.ErrMissingField:     "template_missing_field",
	eventtpl.ErrRepeatedField:    "template_repeated_field",
	eventtpl.ErrAdjacentFields:   "template_adjacent_fields",
	eventtpl.ErrDigitAfterNumber: "template_digit_after_number",
	eventtpl.ErrDescriptionPlace: "template_description_place",
	eventtpl.ErrSlash:            "template_slash",
}

// Validate returns nil, or an errors.Join of at most 100 *Error, with Line 0,
// for the values that photosync does not take, in this order: the section
// sync — the policies in the order of their fields, settle_minutes over
// 525600, quarantine_keep_days over 36500, edited_dirs, the templates photos
// and cloud and their names, the text of the cloud template, then
// path_template, remote_priority and exclude — then library, lang,
// state_dir, space, photokit.parallel, and each remote in the order of the
// file: name, type, mode, targets, limits. Code names the rule:
// "<key>_invalid" for a value out of its set or range, where <key> is the
// last element of Key, such as "conflict_invalid", but
// "photokit_parallel_invalid" and "remote_name_invalid",
// "remote_type_invalid", "remote_mode_invalid" for a remote; "template_<rule>"
// for a template, with Key "sync.templates.cloud[1]" for its second level;
// "cloud_template_char" for text that a cloud name cannot hold;
// "path_template_syntax" and "path_template_mode"; "remote_name_duplicate",
// "targets_missing", "target_invalid" and "targets_nested". The path template
// is checked against each known mode that a remote has, and a fault gives one
// error.
func (c Config) Validate() error {
	p := c.Policies()
	errs := fromDomain(p.Validate())
	if p.SettleMinutes > maxSettleMinutes {
		errs = append(errs, &Error{Key: "sync.settle_minutes", Code: "settle_minutes_invalid", Value: strconv.Itoa(p.SettleMinutes)})
	}
	if p.QuarantineKeepDays > maxKeepDays {
		errs = append(errs, &Error{Key: "sync.quarantine_keep_days", Code: "quarantine_keep_days_invalid", Value: strconv.Itoa(p.QuarantineKeepDays)})
	}
	for i, d := range p.EditedDirs {
		if !naming.IsValidPart(d) {
			errs = append(errs, &Error{Key: fmt.Sprintf("sync.edited_dirs[%d]", i), Code: "edited_dirs_invalid", Value: d})
		}
	}
	errs = append(errs, fromDomain(eventtpl.Validate(p.Templates))...)
	// eventtpl.Validate reported the error of Parse; on it the template has no levels.
	t, _ := eventtpl.Parse(p.Templates.Cloud, eventtpl.Cloud, p.Templates.Names)
	for i, parts := range t.Levels {
		for j, part := range parts {
			// A field next to the text keeps that side of it off the edge of the
			// name, where a dot or a space would change.
			name := part.Literal
			if j > 0 {
				name = "_" + name
			}
			if j < len(parts)-1 {
				name += "_"
			}
			if part.Literal != "" && !naming.IsValidPart(name) {
				errs = append(errs, &Error{Key: fmt.Sprintf("sync.templates.cloud[%d]", i), Code: "cloud_template_char", Value: part.Literal})
			}
		}
	}
	fail := func(key, code, value string) {
		if len(errs) < maxErrors {
			errs = append(errs, &Error{Key: key, Code: code, Value: value})
		}
	}
	names, used := map[string]bool{}, map[domain.Mode]bool{}
	for _, r := range c.Remotes {
		names[r.Name], used[r.Mode] = true, true
	}
	if t, err := c.Template(); err != nil {
		fail("sync.path_template", "path_template_syntax", c.Sync.PathTemplate)
	} else if slices.ContainsFunc(modes, func(m domain.Mode) bool { return used[m] && pathtemplate.Compatible(t, m) != nil }) {
		fail("sync.path_template", "path_template_mode", c.Sync.PathTemplate)
	}
	listed := map[string]bool{}
	for i, name := range c.Sync.RemotePriority {
		if listed[name] || !names[name] {
			fail(fmt.Sprintf("sync.remote_priority[%d]", i), "remote_priority_invalid", name)
		}
		listed[name] = true
	}
	for i, p := range c.Sync.Exclude {
		if badPattern(p) {
			fail(fmt.Sprintf("sync.exclude[%d]", i), "exclude_invalid", p)
		}
	}
	if c.Library != "auto" && !absolute(c.Library) {
		fail("library", "library_invalid", c.Library)
	}
	if !slices.Contains(langs, c.Lang) {
		fail("lang", "lang_invalid", c.Lang)
	}
	if !absolute(c.StateDir) {
		fail("state_dir", "state_dir_invalid", c.StateDir)
	}
	if c.Space.MinFreeGB < 0 || c.Space.MinFreeGB > maxGB {
		fail("space.min_free_gb", "min_free_gb_invalid", strconv.Itoa(c.Space.MinFreeGB))
	}
	if c.Space.LocalBudgetGB < 1 || c.Space.LocalBudgetGB > maxGB {
		fail("space.local_budget_gb", "local_budget_gb_invalid", strconv.Itoa(c.Space.LocalBudgetGB))
	}
	if !slices.Contains(strategies, c.Space.Strategy) {
		fail("space.strategy", "strategy_invalid", c.Space.Strategy)
	}
	if c.PhotoKit.Parallel < 1 || c.PhotoKit.Parallel > maxParallel {
		fail("photokit.parallel", "photokit_parallel_invalid", strconv.Itoa(c.PhotoKit.Parallel))
	}
	errs = append(errs, c.validateRemotes()...)
	return errors.Join(errs[:min(len(errs), maxErrors)]...)
}

var (
	langs      = []string{"ru", "en"}
	strategies = []string{"pause", "pressure", "rebuild_library"}
)

// A pattern matches a path element by element once one "/" is dropped at
// each end, so an element must parse alone and obey the rule of a root.
func badPattern(p string) bool {
	q, ok := root(strings.TrimSuffix(p, "/"))
	if !ok {
		return true
	}
	for part := range strings.SplitSeq(q, "/") {
		if _, err := path.Match(part, ""); err != nil {
			return true
		}
	}
	return false
}

// The caller expands "~/" by the home directory.
func absolute(p string) bool {
	return strings.HasPrefix(p, "/") || strings.HasPrefix(p, "~/")
}

// The domain names a key without its section and a template by its side.
func fromDomain(err error) []error {
	if err == nil {
		return nil
	}
	list := []error{err}
	var joined interface{ Unwrap() []error }
	if errors.As(err, &joined) {
		list = joined.Unwrap()
	}
	var errs []error
	for _, e := range list {
		var pe *domain.PolicyError
		var te *eventtpl.Error
		switch {
		case errors.As(e, &pe):
			key := "sync." + pe.Key
			if field(reflect.ValueOf(Policies{}), pe.Key).IsValid() {
				key = "sync.policies." + pe.Key
			}
			name := pe.Key[strings.LastIndexByte(pe.Key, '.')+1:]
			errs = append(errs, &Error{Key: key, Code: name + "_invalid", Value: pe.Value})
		case errors.As(e, &te):
			key := "sync.templates." + string(te.Side)
			if te.Level > 0 {
				key += fmt.Sprintf("[%d]", te.Level-1)
			}
			errs = append(errs, &Error{Key: key, Code: templateCodes[te.Err], Value: te.Part})
		default:
			errs = append(errs, e)
		}
	}
	return errs
}
