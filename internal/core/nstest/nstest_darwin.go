// SPDX-License-Identifier: GPL-2.0-only

// Package nstest runs a function of a test inside a new user and network namespace. macOS has
// no such namespaces: Require and Run skip the test, and Main only runs the tests.
package nstest

import (
	"os"
	"testing"
)

// skipText says why a test that needs a namespace is skipped.
const skipText = "macOS has no user and network namespaces"

// Main is the TestMain of a package whose tests run functions inside a namespace: on macOS it
// only runs the tests.
func Main(m *testing.M, funcs map[string]func() error) {
	os.Exit(m.Run())
}

// Require skips the test.
func Require(t testing.TB) {
	t.Helper()
	t.Skip(skipText)
}

// Run skips the test.
func Run(t testing.TB, name string, env ...string) string {
	t.Helper()
	t.Skip(skipText)
	return ""
}
