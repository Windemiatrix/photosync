package config

import (
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"github.com/Windemiatrix/photosync/internal/domain"
	"github.com/Windemiatrix/photosync/internal/domain/eventtpl"
	"github.com/Windemiatrix/photosync/internal/domain/naming"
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

// Validate returns nil, or an errors.Join of an *Error, with Line 0, for each
// value of the section sync that photosync does not take, in this order: the
// policies in the order of their fields, settle_minutes over 525600,
// quarantine_keep_days over 36500, edited_dirs, the templates photos and cloud
// and their names, and the text of the cloud template. Code is "<key>_invalid"
// for a value, such as "conflict_invalid" for sync.policies.conflict,
// "template_<rule>" for a template, with Key "sync.templates.cloud[1]" for its
// second level, and "cloud_template_char" for text that a cloud name cannot
// hold.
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
	return errors.Join(errs...)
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
