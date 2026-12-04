package render

import (
	"regexp"
	"slices"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// Highlight is a group of patterns whose matches share a color. They are
// wrapped in <span class="katdown-highlight">, with a katdown-highlight-<Name>
// class added when Name is set; Name must be a CSS class-safe [a-z0-9-] word.
type Highlight struct {
	Name     string
	Patterns []*regexp.Regexp
}

// highlight wraps document text matching the configured patterns in
// highlight spans. Code, math, autolinks, image alt text and raw HTML are
// left alone, and a match preceded by a backslash (\{{x}}) is not highlighted.
type highlight struct{}

// highlightKey holds the []Highlight for one Render call.
var highlightKey = parser.NewContextKey()

var kindHighlight = ast.NewNodeKind("Highlight")

type highlightNode struct {
	ast.BaseInline
	name string // the group's Name
}

func (n *highlightNode) Kind() ast.NodeKind { return kindHighlight }

func (n *highlightNode) Dump(src []byte, level int) {
	ast.DumpHelper(n, src, level, nil, nil)
}

func (highlight) Extend(m goldmark.Markdown) {
	// After the other transformers (footnotes use 999), so the tree is final.
	m.Parser().AddOptions(parser.WithASTTransformers(util.Prioritized(highlight{}, 2000)))
	m.Renderer().AddOptions(renderer.WithNodeRenderers(util.Prioritized(highlight{}, 100)))
}

func (highlight) Transform(doc *ast.Document, reader text.Reader, pc parser.Context) {
	groups, _ := pc.Get(highlightKey).([]Highlight)
	if !slices.ContainsFunc(groups, func(g Highlight) bool { return len(g.Patterns) > 0 }) {
		return
	}
	var texts []*ast.Text
	ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n.Kind() {
		case ast.KindCodeSpan, ast.KindCodeBlock, ast.KindFencedCodeBlock,
			ast.KindHTMLBlock, ast.KindRawHTML, ast.KindAutoLink, ast.KindImage:
			return ast.WalkSkipChildren, nil
		case ast.KindText:
			texts = append(texts, n.(*ast.Text))
		}
		return ast.WalkContinue, nil
	})
	// goldmark splits text at characters like _ < &, so match over runs of
	// adjacent text nodes on the same line.
	src := reader.Source()
	for len(texts) > 0 {
		n := 1
		for n < len(texts) && texts[n].PreviousSibling() == texts[n-1] &&
			!texts[n-1].SoftLineBreak() && !texts[n-1].HardLineBreak() {
			n++
		}
		highlightRun(texts[:n], src, groups)
		texts = texts[n:]
	}
}

// match is one highlighted range of a run's text, from groups[group].
type match struct{ start, end, group int }

// highlightRun replaces adjacent text nodes with plain and highlighted pieces.
func highlightRun(run []*ast.Text, src []byte, groups []Highlight) {
	var value []byte
	starts := make([]int, len(run)) // offset of each node in value
	for i, t := range run {
		starts[i] = len(value)
		value = append(value, t.Segment.Value(src)...)
	}
	// srcPos maps an offset in value to its position in src.
	srcPos := func(off int) int {
		i := len(run) - 1
		for starts[i] > off {
			i--
		}
		return run[i].Segment.Start + off - starts[i]
	}

	// Match ranges from every pattern, merged where they overlap, or touch
	// within one group. A merged range takes the group of the match that
	// starts first, or of the earlier group when two start together.
	var ranges []match
	for g, h := range groups {
		for _, re := range h.Patterns {
			for _, m := range re.FindAllIndex(value, -1) {
				p := srcPos(m[0])
				if m[0] < m[1] && (p == 0 || src[p-1] != '\\') {
					ranges = append(ranges, match{m[0], m[1], g})
				}
			}
		}
	}
	if len(ranges) == 0 {
		return
	}
	slices.SortStableFunc(ranges, func(a, b match) int { return a.start - b.start })
	merged := ranges[:1]
	for _, r := range ranges[1:] {
		last := &merged[len(merged)-1]
		if r.start < last.end || (r.start == last.end && r.group == last.group) {
			last.end = max(last.end, r.end)
		} else {
			merged = append(merged, r)
		}
	}

	parent := run[0].Parent()
	var h *highlightNode // the span being filled, if any
	m := 0               // next range in merged
	for i, t := range run {
		lo, hi := starts[i], starts[i]+t.Segment.Len()
		for pos := lo; pos < hi; {
			for m < len(merged) && merged[m].end <= pos {
				m++
			}
			inside := m < len(merged) && merged[m].start <= pos
			stop := hi
			if m < len(merged) {
				if inside {
					stop = min(hi, merged[m].end)
				} else {
					stop = min(hi, merged[m].start)
				}
			}
			piece := newPiece(t, pos-lo, stop-lo)
			if inside {
				if h == nil {
					h = &highlightNode{name: groups[merged[m].group].Name}
					parent.InsertBefore(parent, t, h)
				}
				h.AppendChild(h, piece)
				if stop == merged[m].end {
					h = nil
				}
			} else {
				parent.InsertBefore(parent, t, piece)
			}
			pos = stop
		}
		// The node's line break goes after everything cut from it, outside any span.
		if t.SoftLineBreak() || t.HardLineBreak() {
			br := newPiece(t, hi-lo, hi-lo)
			br.SetSoftLineBreak(t.SoftLineBreak())
			br.SetHardLineBreak(t.HardLineBreak())
			parent.InsertBefore(parent, t, br)
		}
		parent.RemoveChild(parent, t)
	}
}

// newPiece returns the part of t from start to stop (offsets in its segment).
func newPiece(t *ast.Text, start, stop int) *ast.Text {
	p := ast.NewTextSegment(text.NewSegment(t.Segment.Start+start, t.Segment.Start+stop))
	p.SetRaw(t.IsRaw())
	return p
}

func (highlight) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(kindHighlight, func(w util.BufWriter, src []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
		switch name := n.(*highlightNode).name; {
		case !entering:
			w.WriteString("</span>")
		case name != "":
			w.WriteString(`<span class="katdown-highlight katdown-highlight-` + name + `">`)
		default:
			w.WriteString(`<span class="katdown-highlight">`)
		}
		return ast.WalkContinue, nil
	})
}
