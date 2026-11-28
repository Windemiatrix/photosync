package config

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
)

// Hash returns the SHA-256 of c after the defaults, in 64 lowercase hex
// digits. Comments, the order of keys and a default written out do not change
// it; any value does, and so do the order of remotes and an empty list in place
// of a missing one. It is meaningful for a Config that Parse or Load returns,
// before ExpandHome.
func (c Config) Hash() string {
	// Marshal fails only on a channel, a function, a complex number or a cycle,
	// which Config cannot hold; struct fields keep their order and map keys are
	// sorted, so equal values give equal bytes.
	b, _ := json.Marshal(c)
	return fmt.Sprintf("%x", sha256.Sum256(b))
}
