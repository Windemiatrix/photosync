package i18n

import (
	"strings"
	"testing"
	"unicode"
)

func bs(s string) string { return strings.ReplaceAll(s, "|", "\\") }

func rs(r ...rune) string { return string(r) }

func TestEscape(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "IMG_0001.HEIC", "IMG_0001.HEIC"},
		{"path", "2024/05-01 - Майские", "2024/05-01 - Майские"},
		{"empty", "", ""},
		{"nbsp", "4" + rs(0x00a0) + "210", "4" + rs(0x00a0) + "210"},
		{"zero width space", rs(0x200b), rs(0x200b)},
		{"bom", rs(0xfeff), rs(0xfeff)},
		{"soft hyphen", rs(0x00ad), rs(0x00ad)},
		{"emoji family", rs(0x1f468, 0x200d, 0x1f469, 0x200d, 0x1f467), rs(0x1f468, 0x200d, 0x1f469, 0x200d, 0x1f467)},
		{"emoji variation", rs(0x2764, 0xfe0f), rs(0x2764, 0xfe0f)},
		{"backslash text", bs("|u001b"), bs("|u001b")},
		{"escape sequence", "a" + rs(0x1b) + "[31mb", bs("a|u001b[31mb")},
		{"tab", rs(0x09), bs("|u0009")},
		{"line feed", rs(0x0a), bs("|u000a")},
		{"carriage return", rs(0x0d), bs("|u000d")},
		{"nul", rs(0x00), bs("|u0000")},
		{"del", rs(0x7f), bs("|u007f")},
		{"c1 first", rs(0x80), bs("|u0080")},
		{"c1 csi", rs(0x9b), bs("|u009b")},
		{"embedding", rs(0x202a), bs("|u202a")},
		{"override", rs(0x202e), bs("|u202e")},
		{"isolate", rs(0x2066), bs("|u2066")},
		{"pop isolate", rs(0x2069), bs("|u2069")},
		{"left-to-right mark", rs(0x200e), bs("|u200e")},
		{"right-to-left mark", rs(0x200f), bs("|u200f")},
		{"arabic letter mark", rs(0x061c), bs("|u061c")},
		{"line separator", rs(0x2028), bs("|u2028")},
		{"paragraph separator", rs(0x2029), bs("|u2029")},
		{"raw escape byte", string([]byte{0x1b}), bs("|u001b")},
		{"raw csi byte", string([]byte{0x9b}), rs(0xfffd)},
		{"raw 0xff byte", string([]byte{0xff}), rs(0xfffd)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := Escape(tt.in)
			if got != tt.want {
				t.Errorf("Escape(%q) = %q, want %q", tt.in, got, tt.want)
			}
			if again := Escape(got); again != got {
				t.Errorf("Escape(Escape(%q)) = %q, want %q", tt.in, again, got)
			}
			for _, r := range got {
				if unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control, unicode.Zl, unicode.Zp) {
					t.Errorf("Escape(%q) = %q keeps %U", tt.in, got, r)
				}
			}
			for _, b := range []byte(got) {
				if b == 0x1b || b == 0x9b || b == 0xff {
					t.Errorf("Escape(%q) = %q keeps byte 0x%02x", tt.in, got, b)
				}
			}
		})
	}
}
