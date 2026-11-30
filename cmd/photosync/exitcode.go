package main

// exitCode gives 1 for any error: codes 2 (open conflicts) and 3 (a stop for
// space) come with the commands that end so. 130 on Ctrl+C needs no code
// here: with no signal handler set, Go itself ends the process on SIGINT.
func exitCode(err error) int {
	if err == nil {
		return 0
	}
	return 1
}
