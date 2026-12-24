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

func TestParseSettingsWrongTypes(t *testing.T) {
	s, err := ParseSettings(`
theme = "light"
bogus = 1
toc = "sidebar"
[font]
body = "Georgia"
size = "18"
[window]
width = 800.5
height = 700
[highlight]
patterns = ["TODO"]
[callouts.recipe]
color = "orange"
icon = 3
[code]
light = ["github"]
`)
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, want := range []string{"bogus", `toc = "sidebar": want a table`, `font.size = "18"`, "window.width = 800.5", "callouts.recipe.icon", "code.light"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error does not mention %q: %v", want, err)
		}
	}
	want := Defaults()
	want.Theme = "light"
	want.Font.Body = "Georgia"
	want.Window.Height = 700
	want.Highlight.Patterns = []string{"TODO"}
	want.Callouts = map[string]CalloutSettings{"recipe": {Color: "orange"}}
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
	hs := Defaults().Highlights()
	if len(hs) != 2 || hs[0].Name != "" || !hs[0].Patterns[0].MatchString("say {hello}") ||
		hs[1].Name != "tags" || !hs[1].Patterns[0].MatchString("ping @alice") ||
		hs[1].Patterns[0].MatchString("me@example.com") {
		t.Errorf("default highlights = %+v; want {hello}, then tags matching @alice but not emails", hs)
	}

	s, err := ParseSettings("[highlight]\npatterns = []\n")
	if hs := s.Highlights(); err != nil || len(hs) != 1 || hs[0].Name != "tags" {
		t.Errorf("patterns = [] gave %+v, %v; want only the tags group", hs, err)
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

func TestHighlightGroups(t *testing.T) {
	css := Defaults().HighlightCSS()
	for _, want := range []string{
		":root .katdown-highlight-tags { --highlight: #7dcfff; }",
		`:root[data-theme="light"] .katdown-highlight-tags { --highlight: #0277bd; }`,
	} {
		if !strings.Contains(css, want) {
			t.Errorf("default HighlightCSS() missing %q:\n%s", want, css)
		}
	}

	// A color alone keeps the built-in tag pattern; a new group adds one.
	s, err := ParseSettings("[highlight.tags]\ncolor = \"pink\"\n\n[highlight.TODO]\npatterns = ['\\bTODO\\b']\ncolor = \"orange\"\n")
	if err != nil {
		t.Fatal(err)
	}
	hs := s.Highlights()
	if len(hs) != 3 || hs[1].Name != "tags" || !hs[1].Patterns[0].MatchString("@a") || hs[2].Name != "todo" {
		t.Errorf("highlights = %+v; want main, tags, todo", hs)
	}
	css = s.HighlightCSS()
	for _, want := range []string{
		":root[data-theme] .katdown-highlight-tags { --highlight: pink; }",
		":root[data-theme] .katdown-highlight-todo { --highlight: orange; }",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("HighlightCSS() missing %q:\n%s", want, css)
		}
	}

	s, err = ParseSettings("[highlight.tags]\npatterns = []\n")
	if hs := s.Highlights(); err != nil || len(hs) != 1 {
		t.Errorf("tags patterns = [] gave %+v, %v; want tags off", hs, err)
	}

	// Bad entries are reported and dropped; the rest still applies.
	s, err = ParseSettings(`[highlight]
patterns = ['x']
oops = 1

[highlight."bad name"]
patterns = ['y']

[highlight.ok]
patterns = ['(unclosed', 'z']
color = "red; }"
extra = true

[highlight.list]
patterns = 'not a list'
`)
	for _, want := range []string{`"highlight.oops"`, "highlight.bad name", "highlight.ok.patterns", "highlight.ok.color", `"highlight.ok.extra"`, "highlight.list.patterns"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("error %v; want it to mention %s", err, want)
		}
	}
	if !reflect.DeepEqual(s.Highlight.Patterns, []string{"x"}) || s.Highlight.Groups["ok"].Color != "" ||
		!reflect.DeepEqual(s.Highlight.Groups["ok"].Patterns, []string{"z"}) {
		t.Errorf("highlight = %+v; want the valid parts kept", s.Highlight)
	}
	if _, ok := s.Highlight.Groups["bad name"]; ok {
		t.Errorf("bad group name kept")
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
