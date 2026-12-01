package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
)

func TestDefaultSettingsFileMatchesDefaults(t *testing.T) {
	// Decode into zero values so a key missing from default.toml shows up.
	var s Settings
	if _, err := toml.Decode(DefaultSettingsFile, &s); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(s, Defaults()) {
		t.Errorf("default.toml = %+v\nDefaults() = %+v", s, Defaults())
	}
}

func TestLoadSettingsMissingFile(t *testing.T) {
	useTempConfig(t)
	s, err := LoadSettings()
	if err != nil || !reflect.DeepEqual(s, Defaults()) {
		t.Errorf("LoadSettings() = %+v, %v; want defaults, nil", s, err)
	}
}

func TestLoadSettingsPartial(t *testing.T) {
	writeSettings(t, "theme = \"light\"\n[font]\nsize = 18\n")
	s, err := LoadSettings()
	if err != nil {
		t.Fatal(err)
	}
	want := Defaults()
	want.Theme = "light"
	want.Font.Size = 18
	if !reflect.DeepEqual(s, want) {
		t.Errorf("LoadSettings() = %+v; want %+v", s, want)
	}
}

func TestParseSettingsHTMLUnsafe(t *testing.T) {
	if Defaults().HTML.Unsafe {
		t.Error("html.unsafe should default to false")
	}
	s, err := ParseSettings("[html]\nunsafe = true\n")
	if err != nil {
		t.Fatal(err)
	}
	if !s.HTML.Unsafe {
		t.Error("html.unsafe = true was not applied")
	}
}

func TestParseSettingsInvalidValues(t *testing.T) {
	s, err := ParseSettings(`
theme = "purple"
bogus = 1
[font]
body = "Evil\"; } body { color: red"
size = 2
[layout]
width = "calc(100% - 1px)"
[code]
dark = "no-such-style"
light = "monokai"
`)
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, want := range []string{"theme", "bogus", "font.body", "font.size", "layout.width", "code.dark"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error does not mention %s: %v", want, err)
		}
	}
	want := Defaults()
	want.Code.Light = "monokai" // the one valid setting still applies
	if !reflect.DeepEqual(s, want) {
		t.Errorf("ParseSettings() = %+v; want %+v", s, want)
	}
}

func TestParseSettingsSyntaxError(t *testing.T) {
	s, err := ParseSettings("theme = \"light\"\n[font\n")
	if err == nil || !strings.Contains(err.Error(), SettingsFile) {
		t.Errorf("expected a %s syntax error, got %v", SettingsFile, err)
	}
	if !reflect.DeepEqual(s, Defaults()) {
		t.Errorf("expected defaults on a syntax error, got %+v", s)
	}
}

func TestCSSVars(t *testing.T) {
	css := Defaults().CSSVars()
	for _, want := range []string{`--font-body: "Inter Variable", `, "--font-size: 16px;", "--content-width: 46rem;"} {
		if !strings.Contains(css, want) {
			t.Errorf("CSSVars() missing %q:\n%s", want, css)
		}
	}
}

func TestCodeCSS(t *testing.T) {
	dark, light := Defaults().CodeCSS()
	for _, css := range []string{dark, light} {
		if !strings.Contains(css, ".chroma .k") {
			t.Errorf("CodeCSS() missing token rules:\n%.200s", css)
		}
	}
	if dark == light {
		t.Error("dark and light code CSS are identical")
	}
}

func TestMakeSettingsKeepsExisting(t *testing.T) {
	useTempConfig(t)
	path, created, err := MakeSettings()
	if err != nil || !created {
		t.Fatalf("MakeSettings() = %q, %v, %v", path, created, err)
	}
	if data, _ := os.ReadFile(path); string(data) != DefaultSettingsFile {
		t.Error("config.toml does not match DefaultSettingsFile")
	}
	if err := os.WriteFile(path, []byte("theme = \"light\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, created, err := MakeSettings(); err != nil || created {
		t.Errorf("second MakeSettings() created = %v, err = %v", created, err)
	}
	if data, _ := os.ReadFile(path); string(data) != "theme = \"light\"\n" {
		t.Errorf("existing config.toml was overwritten: %q", data)
	}
}

func writeSettings(t *testing.T, data string) {
	t.Helper()
	path := filepath.Join(filepath.Dir(useTempConfig(t)), SettingsFile)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestHighlightSettings(t *testing.T) {
	if res := Defaults().HighlightPatterns(); len(res) != 2 || !res[0].MatchString("say {hello}") ||
		!res[1].MatchString("ping @alice") || res[1].MatchString("me@example.com") {
		t.Errorf("default highlight patterns = %v; want {hello} and @alice but not emails", res)
	}

	s, err := ParseSettings("[highlight]\npatterns = []\n")
	if err != nil || len(s.HighlightPatterns()) != 0 {
		t.Errorf("patterns = [] gave %v, %v; want none", s.Highlight.Patterns, err)
	}

	s, err = ParseSettings("[highlight]\npatterns = ['TODO', '(unclosed']\ncolor = \"orange\"\n")
	if err == nil || !strings.Contains(err.Error(), "highlight.patterns") {
		t.Errorf("expected an error for the bad pattern, got %v", err)
	}
	if !reflect.DeepEqual(s.Highlight.Patterns, []string{"TODO"}) {
		t.Errorf("patterns = %q; want only the valid one", s.Highlight.Patterns)
	}
	if css := s.CSSVars(); !strings.Contains(css, "--highlight: orange;") {
		t.Errorf("CSSVars() missing the highlight color:\n%s", css)
	}

	s, err = ParseSettings("[highlight]\ncolor = \"red; } body { display: none\"\n")
	if err == nil || s.Highlight.Color != "" {
		t.Errorf("unsafe color accepted: %q, %v", s.Highlight.Color, err)
	}
}

func TestParseSettingsTOCStyle(t *testing.T) {
	if got := Defaults().TOC.Style; got != "overlay" {
		t.Errorf("toc.style defaults to %q; want overlay", got)
	}
	s, err := ParseSettings("[toc]\nstyle = \"sidebar\"\n")
	if err != nil {
		t.Fatal(err)
	}
	if s.TOC.Style != "sidebar" {
		t.Errorf("toc.style = %q; want sidebar", s.TOC.Style)
	}
	s, err = ParseSettings("[toc]\nstyle = \"left\"\n")
	if err == nil || !strings.Contains(err.Error(), "toc.style") {
		t.Errorf("bad toc.style: err = %v; want a toc.style error", err)
	}
	if s.TOC.Style != "overlay" {
		t.Errorf("bad toc.style kept %q; want the default", s.TOC.Style)
	}
}

func TestCalloutSettings(t *testing.T) {
	s, err := ParseSettings(`
[callouts.Idea]
color = "#e0af68"
icon = "🧠"

[callouts.note]
color = "orange"

[callouts.nocolor]
icon = "x"

[callouts.bad]
color = "red; x"
`)
	if err == nil || !strings.Contains(err.Error(), "nocolor") || !strings.Contains(err.Error(), "callouts.bad.color") {
		t.Errorf("err = %v", err)
	}
	if len(s.Callouts) != 2 || s.Callouts["idea"].Color != "#e0af68" {
		t.Errorf("callouts = %+v", s.Callouts)
	}
	css := s.CalloutCSS()
	for _, want := range []string{
		":root[data-theme] .callout-idea { --callout-color: #e0af68; }",
		":root[data-theme] .callout-note { --callout-color: orange; }",
		`:root[data-theme="light"] .callout-tip { --callout-color: #1a7f37; }`,
	} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS missing %q:\n%s", want, css)
		}
	}
	if s.CalloutTypes()["idea"].Icon != "🧠" || s.CalloutTypes()["warning"].Title != "Warning" {
		t.Errorf("types = %+v", s.CalloutTypes())
	}
}
