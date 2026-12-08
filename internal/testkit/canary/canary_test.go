package canary_test

import (
	"encoding/base64"
	"encoding/hex"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Windemiatrix/photosync/internal/testkit/canary"
)

func TestLeaks(t *testing.T) {
	t.Parallel()
	m := canary.Marker()
	// Index 10 lies inside every base64 piece and far from both ends, so a
	// pattern cut down to a part of the marker still matches the near miss.
	off := m[:10] + "_" + m[11:]
	basic := func(prefix, secret string) []byte {
		return []byte("Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte(prefix+secret)))
	}
	one := func(name string, b []byte) map[string][]byte { return map[string][]byte{name: b} }
	clean := map[string][]byte{"log": []byte("nothing here"), "out": []byte("abc")}
	tests := []struct {
		name   string
		marker string
		places map[string][]byte
		want   []string
	}{
		{"middle", m, one("log", []byte("token="+m+"&x=1")), []string{"log"}},
		{"start", m, one("log", []byte(m+" was sent")), []string{"log"}},
		{"end", m, one("log", []byte("sent "+m)), []string{"log"}},
		{"lower case", m, one("log", []byte(strings.ToLower(m))), []string{"log"}},
		{"hex lower", m, one("dump", []byte("x "+hex.EncodeToString([]byte(m))+" y")), []string{"dump"}},
		{"hex upper", m, one("dump", []byte(strings.ToUpper(hex.EncodeToString([]byte(m))))), []string{"dump"}},
		{"basic, marker at offset 0 mod 3", m, one("req", basic("id:", m)), []string{"req"}},
		{"basic, marker at offset 1 mod 3", m, one("req", basic(":", m)), []string{"req"}},
		{"basic, marker at offset 2 mod 3", m, one("req", basic("i:", m)), []string{"req"}},
		{"near miss", m, one("log", []byte(off)), nil},
		{"near miss in hex", m, one("dump", []byte(hex.EncodeToString([]byte(off)))), nil},
		{"near miss in basic, offset 0", m, one("req", basic("id:", off)), nil},
		{"near miss in basic, offset 1", m, one("req", basic(":", off)), nil},
		{"near miss in basic, offset 2", m, one("req", basic("i:", off)), nil},
		{"empty marker", "", one("log", []byte("anything")), nil},
		{"nil places", m, nil, nil},
		{"short Q", "Q", clean, nil},
		{"short QZ", "QZ", clean, nil},
		{"short QZX", "QZX", clean, nil},
		{"short QZXW", "QZXW", clean, nil},
		{"sorted", m, map[string][]byte{
			"g": []byte(m), "c": []byte(m), "h": []byte(m), "a": []byte(m),
			"e": []byte(m), "b": []byte(m), "f": []byte(m), "d": []byte(m), "z": []byte("clean"),
		}, []string{"a", "b", "c", "d", "e", "f", "g", "h"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := canary.Leaks(tt.marker, tt.places)
			if tt.want == nil {
				if got != nil {
					t.Fatalf("Leaks() = %q, want nil", got)
				}
				return
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("Leaks() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestMarker(t *testing.T) {
	t.Parallel()
	a, b := canary.Marker(), canary.Marker()
	if a == b {
		t.Fatalf("Marker() returned %q twice", a)
	}
	for _, m := range []string{a, b} {
		if !regexp.MustCompile(`^[A-Z0-9]{26,}$`).MatchString(m) {
			t.Fatalf("Marker() = %q, want 26 or more of A-Z and 0-9", m)
		}
	}
}
