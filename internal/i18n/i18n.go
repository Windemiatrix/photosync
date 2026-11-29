// Package i18n holds the messages that photosync shows to people, in Russian
// and English. Each key of one language is a key of the other, and a message
// takes its values by index, such as %[1]s, since the order of words differs
// between the languages. The catalogs are map literals rather than files so
// that the compiler rejects a repeated key.
package i18n

import (
	"fmt"
	"strconv"
	"time"
)

const nbsp = string(rune(0x00a0))

// Catalog is the messages of one language. The zero Catalog has none, formats
// by the rules of Russian and prints the keys in place of the unit words.
type Catalog struct {
	msgs    map[string]string
	english bool
}

// New returns the catalog of lang: English for "en", Russian for any other
// value, "" included, since messages are needed before the configuration that
// names the language is known to be valid.
func New(lang string) Catalog {
	if lang == "en" {
		return Catalog{msgs: en, english: true}
	}
	return Catalog{msgs: ru}
}

// N returns the message of key in the form that the language picks for n; n
// itself is not put into the text, args are. A key without that form comes
// back with the form as a suffix, such as "ui.items.few".
func (c Catalog) N(key string, n int64, args ...any) string {
	form := "many"
	switch {
	case c.english:
		if n == 1 {
			form = "one"
		}
	case n%10 == 1 && n%100 != 11:
		form = "one"
	case n%10 >= 2 && n%10 <= 4 && (n%100 < 12 || n%100 > 14):
		form = "few"
	}
	return c.T(key+"."+form, args...)
}

// Num returns n with the thousands separated by the separator of the language.
func (c Catalog) Num(n int64) string {
	sep, _ := c.marks()
	s := strconv.FormatInt(n, 10)
	start := 0
	if n < 0 {
		start = 1
	}
	for i := len(s) - 3; i > start; i -= 3 {
		s = s[:i] + sep + s[i:]
	}
	return s
}

// Size returns b bytes in decimal units with one digit after the decimal mark;
// less than 1000 and negative values are in bytes.
func (c Catalog) Size(b int64) string {
	if b < 1000 {
		return c.amount(b, "b")
	}
	steps := [...]struct {
		step int64
		unit string
	}{{1e2, "kb"}, {1e5, "mb"}, {1e8, "gb"}, {1e11, "tb"}}
	i := 0
	t := roundDiv(b, steps[0].step)
	for t >= 10000 && i < len(steps)-1 {
		i++
		t = roundDiv(b, steps[i].step)
	}
	_, mark := c.marks()
	return c.Num(t/10) + mark + strconv.FormatInt(t%10, 10) + nbsp + c.T("ui.unit."+steps[i].unit)
}

// Duration returns d rounded to seconds in at most two parts, hours and
// minutes, minutes and seconds, or seconds; a negative d is 0.
func (c Catalog) Duration(d time.Duration) string {
	d = max(d, 0).Round(time.Second)
	h, m, s := int64(d/time.Hour), int64(d%time.Hour/time.Minute), int64(d%time.Minute/time.Second)
	switch {
	case h > 0:
		return c.pair(h, "h", m, "min")
	case m > 0:
		return c.pair(m, "min", s, "s")
	}
	return c.amount(s, "s")
}

func (c Catalog) marks() (thousands, decimal string) {
	if c.english {
		return ",", "."
	}
	return nbsp, ","
}

func (c Catalog) amount(v int64, unit string) string {
	return c.Num(v) + nbsp + c.T("ui.unit."+unit)
}

func (c Catalog) pair(a int64, aUnit string, b int64, bUnit string) string {
	if b == 0 {
		return c.amount(a, aUnit)
	}
	return c.amount(a, aUnit) + nbsp + c.amount(b, bUnit)
}

// roundDiv rounds half up without b+step/2, which overflows near the top of
// int64; it needs b >= 0 and an even step.
func roundDiv(b, step int64) int64 {
	return b/step + b%step/(step/2)
}

// T returns the message of key with args in place of its verbs %[1]s, %[2]s
// and so on; a key that the catalog lacks comes back as it is. args are not
// escaped: a value from a file or the cloud must pass the escaping of the
// terminal output first.
func (c Catalog) T(key string, args ...any) string {
	msg, ok := c.msgs[key]
	if !ok {
		return key
	}
	return fmt.Sprintf(msg, args...)
}
