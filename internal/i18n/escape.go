package i18n

import (
	"fmt"
	"strings"
	"unicode"
)

// Escape returns s with each control character (C0, DEL, C1), Unicode bidi
// control and line or paragraph separator written as a backslash, "u" and four
// lowercase hex digits, so that a name cannot move the cursor, recolor the
// terminal or reorder the text around it. A backslash in s stays as it is.
// Invalid UTF-8 becomes U+FFFD. Escape(Escape(s)) is Escape(s).
func Escape(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control, unicode.Zl, unicode.Zp) {
			fmt.Fprintf(&b, `\u%04x`, r)
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}
