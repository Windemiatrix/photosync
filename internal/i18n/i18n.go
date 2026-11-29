// Package i18n holds the messages that photosync shows to people, in Russian
// and English. Each key of one language is a key of the other, and a message
// takes its values by index, such as %[1]s, since the order of words differs
// between the languages. The catalogs are map literals rather than files so
// that the compiler rejects a repeated key.
package i18n

import "fmt"

// Catalog is the messages of one language. The zero Catalog has none.
type Catalog struct {
	msgs map[string]string
}

// New returns the catalog of lang: English for "en", Russian for any other
// value, "" included, since messages are needed before the configuration that
// names the language is known to be valid.
func New(lang string) Catalog {
	if lang == "en" {
		return Catalog{en}
	}
	return Catalog{ru}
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
