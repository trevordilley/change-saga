package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRunExportDispatch(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"export", "--help"}, &stdout, &stderr); code != 0 || stderr.Len() != 0 {
		t.Fatal(code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "change-saga export --commit") {
		t.Fatal("native export help not dispatched", stdout.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"export", "--commit", "HEAD", "--output", "site", "--json", "missing.saga"}, &stdout, &stderr); code == 0 {
		t.Fatal("missing selected Saga succeeded")
	}
	if stdout.Len() != 0 || stderr.Len() == 0 {
		t.Fatal("failure falsely reported success", stdout.String(), stderr.String())
	}
}
