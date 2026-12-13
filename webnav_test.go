package main

import (
	"strings"
	"testing"
)

func TestWebNavScript(t *testing.T) {
	js := webNavScript(`wails://localhost/"x`)
	if !strings.Contains(js, `const home = "wails://localhost/\"x";`) {
		t.Errorf("home not quoted as a JS string:\n%s", js)
	}
	if strings.Contains(js, "HOME") {
		t.Error("placeholder left in script")
	}
	if !strings.Contains(js, "location.origin === new URL(home).origin") {
		t.Error("script lacks the own-page guard")
	}
}
