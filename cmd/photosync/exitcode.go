package main

// exitCode gives 1 for any error: codes 2 and 3 come with the commands that end
// so; 130 on Ctrl+C comes from Go itself while no signal handler is set.
func exitCode(err error) int {
	if err == nil {
		return 0
	}
	return 1
}
