// SPDX-License-Identifier: GPL-2.0-only

package desktopentry

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// parseFixture parses testdata/name.
func parseFixture(t *testing.T, name string) (*Entry, error) {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if cerr := f.Close(); cerr != nil {
			t.Error(cerr)
		}
	}()
	return Parse(f)
}

// mustParse parses text and fails the test on an error.
func mustParse(t *testing.T, text string) *Entry {
	t.Helper()
	e, err := Parse(strings.NewReader(text))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return e
}

// mustWrite writes e to a string and fails the test on an error.
func mustWrite(t *testing.T, e *Entry) string {
	t.Helper()
	var b strings.Builder
	if err := Write(&b, e); err != nil {
		t.Fatalf("Write: %v", err)
	}
	return b.String()
}
