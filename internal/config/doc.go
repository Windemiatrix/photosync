// Package config reads the configuration file of photosync. The parse is
// strict: a key that the file misspells, repeats or keeps from an earlier
// design is an error with its path and line rather than a key that is
// silently ignored. Each key that the file leaves out or leaves empty takes
// its default. Parse checks no value; Validate does.
package config
