// Package cli holds the cobra plumbing shared by term-based CLIs: the root
// command, the process exit-code contract, the build-version flag, and the
// --output/-o flag with the formatter a command renders through.
//
// A binary builds its tree with [NewRoot], adds its verbs, and calls [Main];
// the process then reports an error once, maps it to a stable exit code with
// [ExitCode], and prints the same --version line as every other CLI.
package cli
