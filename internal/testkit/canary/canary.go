// Package canary finds a secret of a test in what the code under test left:
// its output, logs, files and requests.
package canary

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"slices"
	"strings"
)

// Marker returns a stand-in for a secret, new on each call, of capital letters
// and digits only, which JSON, URLs and HTTP headers carry unescaped.
func Marker() string {
	// Made at run time: a token written in the repository would trip the
	// secret scanners.
	return "CANARY" + rand.Text()
}

// Leaks names, sorted, the places whose bytes hold marker as it is or in hex,
// either case, or in standard base64 at any offset of the encoded text, as a
// client secret in a Basic authorization header is. Marker is one from
// [Marker]: other characters may take a form that is not searched. It returns
// nil when no place holds marker and for an empty marker.
func Leaks(marker string, places map[string][]byte) []string {
	if marker == "" {
		return nil
	}
	upper := [][]byte{
		[]byte(strings.ToUpper(marker)),
		[]byte(strings.ToUpper(hex.EncodeToString([]byte(marker)))),
	}
	// Base64 of the marker depends on where it starts inside the encoded text;
	// one of the three alignments matches, and its whole groups carry no padding.
	var encoded [][]byte
	for k := range 3 {
		n := (len(marker) - k) / 3
		if n > 0 {
			encoded = append(encoded, []byte(base64.StdEncoding.EncodeToString([]byte(marker[k:k+3*n]))))
		}
	}
	var names []string
	for name, b := range places {
		up := bytes.ToUpper(b)
		if slices.ContainsFunc(upper, func(f []byte) bool { return bytes.Contains(up, f) }) ||
			slices.ContainsFunc(encoded, func(f []byte) bool { return bytes.Contains(b, f) }) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}
