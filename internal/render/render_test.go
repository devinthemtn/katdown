package render

import (
	"regexp"
	"strings"
	"testing"
	"time"
)

func render(t *testing.T, src string) string {
	t.Helper()
	out, err := Render([]byte(src), Options{})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestRenderGFM(t *testing.T) {
	out := render(t, "| a | b |\n|---|---|\n| 1 | 2 |\n\n- [x] done\n- [ ] todo\n")
	for _, want := range []string{"<table>", "<td>1</td>", `type="checkbox"`, "checked"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestRenderHighlighting(t *testing.T) {
	out := render(t, "```go\nfunc main() {}\n```\n")
	if !strings.Contains(out, `class="chroma"`) {
		t.Errorf("expected chroma classes:\n%s", out)
	}
	if strings.Contains(out, "style=") {
		t.Errorf("expected class-based highlighting, got inline styles:\n%s", out)
	}
}

func TestRenderSanitizesRawHTML(t *testing.T) {
	tests := []struct {
		name, src string
		want      []string
		not       []string
	}{
		{"script", "hi\n\n<script>alert(1)</script>\n", []string{"<p>hi</p>"}, []string{"<script", "alert"}},
		{"event handler", `<img src="a.png" onerror="alert(1)">`, []string{`<img src="a.png">`}, []string{"onerror"}},
		{"html js link", `<a href="javascript:alert(1)">x</a>`, nil, []string{"javascript:"}},
		{"markdown js link", "[x](javascript:alert(1))", nil, []string{"javascript:"}},
		{"style", "<style>body{display:none}</style>\n\n<p style=\"color:red\">x</p>", nil, []string{"<style", "style="}},
		{"iframe", `<iframe src="https://example.com"></iframe>`, nil, []string{"<iframe"}},
		{"kept", "hi <kbd>Ctrl</kbd> H<sub>2</sub>O\n\n<details><summary>more</summary>\n\nbody\n\n</details>\n\n<p align=\"center\"><img src=\"logo.png\" width=\"80\" alt=\"logo\"></p>\n", []string{
			"<kbd>Ctrl</kbd>", "<sub>2</sub>", "<details>", "<summary>more</summary>", "<p>body</p>",
			`<p align="center">`, `<img src="logo.png" width="80" alt="logo">`,
		}, nil},
		{"links", "[a](other.md#x) [b](https://example.com) <https://example.org>", []string{
			`<a href="other.md#x">a</a>`, `<a href="https://example.com">b</a>`, `<a href="https://example.org">`,
		}, nil},
		{"table alignment", "| a | b |\n|:--|--:|\n| 1 | 2 |\n", []string{`<th style="text-align: left">a</th>`, `<td style="text-align: right">2</td>`}, nil},
		{"style on other elements", `<td style="text-align: left; background: url(x)">x</td>`, nil, []string{"background"}},
		{"task list", "- [x] done\n", []string{`<input checked="" disabled="" type="checkbox">`}, nil},
		{"footnote", "a[^1]\n\n[^1]: note\n", []string{`id="fnref:1"`, `href="#fn:1"`, `class="footnote-ref"`}, nil},
		{"heading id", "## Hello there\n", []string{`<h2 id="hello-there">`}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := render(t, tt.src)
			for _, w := range tt.want {
				if !strings.Contains(out, w) {
					t.Errorf("output missing %q:\n%s", w, out)
				}
			}
			for _, n := range tt.not {
				if strings.Contains(out, n) {
					t.Errorf("output should not contain %q:\n%s", n, out)
				}
			}
		})
	}
}

func TestRenderRawHTML(t *testing.T) {
	out, err := Render([]byte("hi <kbd>Ctrl</kbd>\n\n<details><summary>more</summary>\n\nbody\n\n</details>\n"), Options{RawHTML: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<kbd>Ctrl</kbd>", "<details>", "<summary>more</summary>", "<p>body</p>"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestRenderFrontMatter(t *testing.T) {
	tests := []struct {
		name, src string
		want      []string
		not       []string
	}{
		{"table", "---\ntitle: Notes <1>\ntags: [go, md]\ndate: 2026-10-30\n---\n# Hi\n", []string{
			`<details class="katdown-frontmatter"><summary>Front matter</summary>`,
			"<tr><th>title</th><td>Notes &lt;1&gt;</td></tr>\n<tr><th>tags</th><td>go, md</td></tr>\n<tr><th>date</th><td>2026-10-30</td></tr>",
			`<h1 id="hi">Hi</h1>`,
		}, []string{"<hr", "<h2"}},
		{"nested", "---\nauthor:\n  name: A\n---\nx\n", []string{"<th>author</th><td><pre><code>name: A</code></pre></td>"}, nil},
		{"dots close", "---\na: 1\n...\nx\n", []string{"<th>a</th><td>1</td>", "<p>x</p>"}, nil},
		{"crlf", "---\r\na: 1\r\n---\r\nx\r\n", []string{"<th>a</th><td>1</td>", "<p>x</p>"}, nil},
		{"invalid yaml", "---\na: [1\n---\nx\n", []string{"<summary>Front matter (yaml:", "<pre><code>a: [1\n</code></pre>", "<p>x</p>"}, []string{"<table"}},
		{"not a mapping", "---\n- a\n---\nx\n", []string{"<summary>Front matter (not a list of keys)</summary>"}, []string{"<table"}},
		{"empty", "---\n---\nx\n", []string{"<p>x</p>"}, []string{"katdown-frontmatter", "<hr"}},
		{"unclosed is a rule", "---\n\ntext\n", []string{"<hr>", "<p>text</p>"}, []string{"katdown-frontmatter"}},
		{"not at start", "x\n\n---\na: 1\n---\n", []string{"<hr>"}, []string{"katdown-frontmatter"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := render(t, tt.src)
			for _, w := range tt.want {
				if !strings.Contains(out, w) {
					t.Errorf("output missing %q:\n%s", w, out)
				}
			}
			for _, n := range tt.not {
				if strings.Contains(out, n) {
					t.Errorf("output should not contain %q:\n%s", n, out)
				}
			}
		})
	}
}

func TestRenderMermaid(t *testing.T) {
	out := render(t, "```mermaid\ngraph TD\n  A --> B\n```\n")
	if !strings.Contains(out, `<pre class="mermaid">`) {
		t.Errorf("expected mermaid container:\n%s", out)
	}
	if !strings.Contains(out, "A --&gt; B") {
		t.Errorf("expected escaped diagram source:\n%s", out)
	}
	if strings.Contains(out, "chroma") || strings.Contains(out, "<script") {
		t.Errorf("mermaid block should have no highlighting or script:\n%s", out)
	}
}

func TestRenderMath(t *testing.T) {
	tests := []struct {
		name, src string
		want      []string
		not       []string
	}{
		{"inline", "Energy $E = mc^2$ here.", []string{`<span class="math inline">E = mc^2</span>`}, nil},
		{"no emphasis", "$a_1 b_1$ and $x*y*z$", []string{`<span class="math inline">a_1 b_1</span>`, `<span class="math inline">x*y*z</span>`}, []string{"<em>"}},
		{"inline display", "so $$\\sum_i x_i$$ ok", []string{`<span class="math display">\sum_i x_i</span>`}, nil},
		{"block", "$$\n\\int_0^1 x\\,dx \\\\\ny\n$$\n", []string{"<div class=\"math display\">\\int_0^1 x\\,dx \\\\\ny</div>"}, []string{"<p>"}},
		{"one-line block", "$$ a + b $$\n\nafter", []string{`<div class="math display"> a + b </div>`, "<p>after</p>"}, nil},
		{"no closing line", "$$ is the shell PID.\n\n# Next\n\ntext\n", []string{"$$ is the shell PID.", "Next</h1>", "<p>text</p>"}, []string{"math"}},
		{"no closing line, bare", "$$\nx\n\n# Next\n", []string{"Next</h1>"}, []string{"math"}},
		{"text then a real block", "$$ is the PID.\n\n# Next\n\n$$\nx\n$$\n\nend\n", []string{"$$ is the PID.", "Next</h1>", `<div class="math display">x</div>`, "<p>end</p>"}, nil},
		{"text after the opener", "$$ a +\nb $$\n\nend", []string{"<div class=\"math display\"> a +\nb </div>", "<p>end</p>"}, nil},
		{"blank line in a block", "$$\na\n\nb\n$$\n\nend", []string{`<div class="math display">`, "<p>end</p>"}, []string{"<p>b"}},
		{"in a blockquote", "> $$ is it\n>\n> more\n>\n> $$\n> x\n> $$\n", []string{"$$ is it", "<p>more</p>", `<div class="math display">x</div>`}, nil},
		{"escaped", "$a<b$", []string{`<span class="math inline">a&lt;b</span>`}, []string{"<b"}},
		{"prices", "It costs $5 and $10.", []string{"It costs $5 and $10."}, []string{"math"}},
		{"space after opener", "a $ b$ c", nil, []string{"math"}},
		{"unclosed", "only $x here", []string{"only $x here"}, []string{"math"}},
		{"code span", "`$x$`", []string{"<code>$x$</code>"}, []string{"math"}},
		{"escaped dollar", `\$x$ y`, []string{"$x$ y"}, []string{"math"}},
		{"escaped dollar in math", `$\$5$`, []string{`<span class="math inline">\$5</span>`}, nil},
		{"code fence", "```\n$$\nx\n$$\n```\n", []string{"$$\nx\n$$"}, []string{"math"}},
		// An unclosed $ in one paragraph, or of the other kind, doesn't stop math elsewhere.
		{"unclosed then next paragraph", "$5 here\n\n$x$", []string{"$5 here", `<span class="math inline">x</span>`}, nil},
		{"unclosed display then inline", "a $$ b $c$ d $5 e", []string{"a $$ b ", `<span class="math inline">c</span>`, " d $5 e"}, nil},
		{"unclosed in a table cell", "| a | b |\n|---|---|\n| $5 | $x$ |\n", []string{"<td>$5</td>", `<span class="math inline">x</span>`}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := render(t, tt.src)
			for _, w := range tt.want {
				if !strings.Contains(out, w) {
					t.Errorf("output missing %q:\n%s", w, out)
				}
			}
			for _, n := range tt.not {
				if strings.Contains(out, n) {
					t.Errorf("output should not contain %q:\n%s", n, out)
				}
			}
		})
	}
}

func TestRenderHighlight(t *testing.T) {
	braces := []Highlight{{Patterns: []*regexp.Regexp{regexp.MustCompile(`\{[^{}]+\}`)}}}
	tests := []struct {
		name, src string
		want      []string
		not       []string
	}{
		{"words", "Fill in {name} and {date}.", []string{
			`Fill in <span class="katdown-highlight">{name}</span> and <span class="katdown-highlight">{date}</span>.`,
		}, nil},
		{"in emphasis and links", "*see {this}* and [a {link}](x.md)", []string{
			`<em>see <span class="katdown-highlight">{this}</span></em>`,
			`<a href="x.md">a <span class="katdown-highlight">{link}</span></a>`,
		}, nil},
		{"line breaks kept", "one {a}\ntwo", []string{"<span class=\"katdown-highlight\">{a}</span>\ntwo"}, nil},
		{"split text nodes", "Hi {user_name}, {a < b}", []string{
			`<span class="katdown-highlight">{user_name}</span>`,
			`<span class="katdown-highlight">{a &lt; b}</span>`,
		}, nil},
		{"hard break", "{a}  \nb", []string{`<span class="katdown-highlight">{a}</span><br>`}, nil},
		{"escaped", `not \{this}`, []string{"not {this}"}, []string{"katdown-highlight"}},
		{"code span", "`{x}`", []string{"<code>{x}</code>"}, []string{"katdown-highlight"}},
		{"code block", "```\n{x}\n```\n", nil, []string{"katdown-highlight"}},
		{"math", `$\frac{1}{2}$`, nil, []string{"katdown-highlight"}},
		{"empty braces", "a {} b", nil, []string{"katdown-highlight"}},
		{"escapes html", "{a < b & c}", []string{`<span class="katdown-highlight">{a &lt; b &amp; c}</span>`}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := Render([]byte(tt.src), Options{Highlights: braces})
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range tt.want {
				if !strings.Contains(out, w) {
					t.Errorf("output missing %q:\n%s", w, out)
				}
			}
			for _, n := range tt.not {
				if strings.Contains(out, n) {
					t.Errorf("output should not contain %q:\n%s", n, out)
				}
			}
		})
	}
}

func TestRenderHighlightTags(t *testing.T) {
	// The default tags group from config.Defaults.
	tags := []Highlight{{Name: "tags", Patterns: []*regexp.Regexp{regexp.MustCompile(`\B@\w+(?:-\w+)*`)}}}
	tests := []struct {
		name, src string
		want      []string
		not       []string
	}{
		{"tags", "ping @alice and @needs-review.", []string{
			`ping <span class="katdown-highlight katdown-highlight-tags">@alice</span> and <span class="katdown-highlight katdown-highlight-tags">@needs-review</span>.`,
		}, nil},
		{"start of line", "@bob hi", []string{`<span class="katdown-highlight katdown-highlight-tags">@bob</span> hi`}, nil},
		{"in parens", "(@carol)", []string{`(<span class="katdown-highlight katdown-highlight-tags">@carol</span>)`}, nil},
		{"trailing hyphen", "@dave-", []string{`<span class="katdown-highlight katdown-highlight-tags">@dave</span>-`}, nil},
		{"email", "mail someone@example.com", nil, []string{"katdown-highlight"}},
		{"bare at", "a @ b", nil, []string{"katdown-highlight"}},
		{"word before", "foo@bar", nil, []string{"katdown-highlight"}},
		{"escaped", `not \@this`, []string{"not @this"}, []string{"katdown-highlight"}},
		{"code span", "`@x`", []string{"<code>@x</code>"}, []string{"katdown-highlight"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := Render([]byte(tt.src), Options{Highlights: tags})
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range tt.want {
				if !strings.Contains(out, w) {
					t.Errorf("output missing %q:\n%s", w, out)
				}
			}
			for _, n := range tt.not {
				if strings.Contains(out, n) {
					t.Errorf("output should not contain %q:\n%s", n, out)
				}
			}
		})
	}
}

func TestRenderHighlightOverlapping(t *testing.T) {
	res := []Highlight{{Patterns: []*regexp.Regexp{regexp.MustCompile(`TODO`), regexp.MustCompile(`TODO:? \w+`)}}}
	out, err := Render([]byte("x TODO: fix y"), Options{Highlights: res})
	if err != nil {
		t.Fatal(err)
	}
	if want := `x <span class="katdown-highlight">TODO: fix</span> y`; !strings.Contains(out, want) {
		t.Errorf("output missing %q:\n%s", want, out)
	}
}

func TestRenderHighlightGroups(t *testing.T) {
	groups := []Highlight{
		{Patterns: []*regexp.Regexp{regexp.MustCompile(`\{[^{}]+\}`)}},
		{Name: "tags", Patterns: []*regexp.Regexp{regexp.MustCompile(`\B@\w+`)}},
		{Name: "todo", Patterns: []*regexp.Regexp{regexp.MustCompile(`TODO`), regexp.MustCompile(`\{TODO`)}},
	}
	tests := []struct{ name, src, want string }{
		{"each group its class", "{a} @b TODO",
			`<span class="katdown-highlight">{a}</span> <span class="katdown-highlight katdown-highlight-tags">@b</span> <span class="katdown-highlight katdown-highlight-todo">TODO</span>`},
		{"overlap: first start wins", "x{@y}",
			`x<span class="katdown-highlight">{@y}</span>`},
		{"overlap: same start, earlier group wins", "{TODO}",
			`<span class="katdown-highlight">{TODO}</span>`},
		{"adjacent groups stay apart", "@a{b}",
			`<span class="katdown-highlight katdown-highlight-tags">@a</span><span class="katdown-highlight">{b}</span>`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := Render([]byte(tt.src), Options{Highlights: groups})
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out, tt.want) {
				t.Errorf("output missing %q:\n%s", tt.want, out)
			}
		})
	}
}

// A long paragraph of unmatched dollar signs used to take quadratic time:
// about 2.5s for this many before, a few milliseconds now.
func TestRenderMathManyDollarsIsFast(t *testing.T) {
	src := strings.Repeat("$a ", 32000)
	start := time.Now()
	out := render(t, src)
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("took %v", d)
	}
	if strings.Contains(out, "math") {
		t.Error("unmatched dollars rendered as math")
	}
}

func TestRenderMathManyUnclosedBlocksIsFast(t *testing.T) {
	start := time.Now()
	render(t, strings.Repeat("$$ x\n\n", 40000))
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("took %v", d)
	}
}

func TestRenderNamedAnchor(t *testing.T) {
	if out := render(t, "<a name=\"install\"></a>\n\n[Install](#install)\n"); !strings.Contains(out, `<a name="install"></a>`) {
		t.Errorf("anchor removed:\n%s", out)
	}
}
