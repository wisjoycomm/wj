package main

import (
	"bytes"
	"strings"
	"testing"
)

// Every command in the table must be named in `wj help`, so a new command
// cannot ship undocumented.
func TestEveryCommandIsInHelp(t *testing.T) {
	var buf bytes.Buffer
	if err := printHelp(nil, strings.NewReader(""), &buf); err != nil {
		t.Fatal(err)
	}
	for _, name := range appCommandNames() {
		if name == "help" || name == "version" {
			continue
		}
		if !strings.Contains(buf.String(), name) {
			t.Errorf("command %q missing from wj help", name)
		}
	}
}
