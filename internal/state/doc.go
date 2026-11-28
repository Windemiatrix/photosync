// Package state keeps what photosync knows between runs in the SQLite
// database state.db of the state directory. The directory and the database
// files are private to the user: they name the albums and files of the
// library. The schema only moves forward, one migration per transaction.
package state
