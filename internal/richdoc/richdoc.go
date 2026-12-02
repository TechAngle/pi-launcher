// Package richdoc turns project descriptions (Modrinth Markdown with inline
// HTML, CurseForge HTML) into a flat list of blocks the GUI can lay out:
// headings, paragraphs, list items, quotes, code, rules and images.
//
// Markdown is first converted to simple HTML and then everything goes through
// the same HTML walker, because Modrinth bodies freely mix both.
package richdoc

import (
	"fmt"
	"html"
	"regexp"
	"strings"

	xhtml "golang.org/x/net/html"
)

// Kind of a block.
type Kind int

const (
	Para Kind = iota
	Heading
	Bullet
	Quote
	Code
	Rule
	Image
)

// Block is one laid-out element of a description.
type Block struct {
	Kind  Kind
	Level int    // heading level 1–6, list nesting depth from 0
	Text  string // may contain '\n' for hard line breaks
	URL   string // image source
	Alt   string // image alt text
}

// FromHTML parses an HTML description (CurseForge).
func FromHTML(src string) []Block {
	p := &walker{}
	p.walk(src)
	return tidy(p.out)
}

// FromMarkdown parses a Markdown description that may contain inline HTML (Modrinth).
func FromMarkdown(src string) []Block {
	return FromHTML(markdownToHTML(src))
}

// ---- HTML walker ----

type walker struct {
	out     []Block
	text    strings.Builder
	kind    Kind
	level   int
	listLvl int // current <ul>/<ol> depth
	pre     int
	skip    int // inside <script>/<style>/<head>
	quote   int
}

func (p *walker) flush() {
	t := p.text.String()
	p.text.Reset()
	if p.kind != Code {
		t = strings.TrimSpace(collapseSpaces(t))
	} else {
		t = strings.Trim(t, "\n")
	}
	if t != "" {
		k := p.kind
		if k == Para && p.quote > 0 {
			k = Quote
		}
		p.out = append(p.out, Block{Kind: k, Level: p.level, Text: t})
	}
	p.kind, p.level = Para, 0
	if p.pre > 0 {
		p.kind = Code
	}
}

func (p *walker) walk(src string) {
	z := xhtml.NewTokenizer(strings.NewReader(src))
	for {
		tt := z.Next()
		switch tt {
		case xhtml.ErrorToken:
			p.flush()
			return
		case xhtml.TextToken:
			if p.skip > 0 {
				continue
			}
			t := string(z.Text()) // already unescaped by the tokenizer
			if p.pre == 0 {
				t = strings.ReplaceAll(t, "\n", " ")
			}
			p.text.WriteString(t)
		case xhtml.StartTagToken, xhtml.SelfClosingTagToken, xhtml.EndTagToken:
			name, hasAttr := z.TagName()
			attrs := map[string]string{}
			for hasAttr {
				var k, v []byte
				k, v, hasAttr = z.TagAttr()
				attrs[string(k)] = string(v)
			}
			p.tag(string(name), tt == xhtml.EndTagToken, tt == xhtml.SelfClosingTagToken, attrs)
		}
	}
}

func (p *walker) tag(name string, end, selfClosing bool, attrs map[string]string) {
	switch name {
	case "script", "style", "head", "title", "noscript":
		if end {
			if p.skip > 0 {
				p.skip--
			}
		} else if !selfClosing {
			p.skip++
		}
	case "h1", "h2", "h3", "h4", "h5", "h6":
		p.flush()
		if !end {
			p.kind, p.level = Heading, int(name[1]-'0')
		}
	case "li":
		p.flush()
		if !end {
			p.kind, p.level = Bullet, max(p.listLvl-1, 0)
		}
	case "ul", "ol":
		p.flush()
		if end {
			p.listLvl = max(p.listLvl-1, 0)
		} else {
			p.listLvl++
		}
	case "blockquote":
		p.flush()
		if end {
			p.quote = max(p.quote-1, 0)
		} else {
			p.quote++
		}
	case "pre":
		p.flush()
		if end {
			p.pre = max(p.pre-1, 0)
			p.kind = Para
		} else {
			p.pre++
			p.kind = Code
		}
	case "br":
		p.text.WriteString("\n")
	case "hr":
		p.flush()
		p.out = append(p.out, Block{Kind: Rule})
	case "img":
		if end {
			return
		}
		src := attrs["src"]
		if src == "" || strings.HasPrefix(src, "data:") {
			src = attrs["data-src"]
		}
		if src == "" {
			return
		}
		// images inside a list item or a line of text become their own block
		kind, level := p.kind, p.level
		p.flush()
		p.out = append(p.out, Block{Kind: Image, URL: absURL(src), Alt: attrs["alt"]})
		p.kind, p.level = kind, level
	case "p", "div", "center", "section", "article", "table", "tr", "details", "summary", "figure", "figcaption", "dl", "dt", "dd":
		p.flush()
	case "td", "th":
		if !end && p.text.Len() > 0 {
			p.text.WriteString(" · ")
		}
	case "iframe":
		if !end && strings.Contains(attrs["src"], "youtube") {
			p.flush()
			p.out = append(p.out, Block{Kind: Para, Text: "▶ Video: " + absURL(attrs["src"])})
		}
	}
}

// tidy merges consecutive duplicate rules and drops empty text.
func tidy(in []Block) []Block {
	var out []Block
	for _, b := range in {
		if b.Kind == Rule && (len(out) == 0 || out[len(out)-1].Kind == Rule) {
			continue
		}
		out = append(out, b)
	}
	for len(out) > 0 && out[len(out)-1].Kind == Rule {
		out = out[:len(out)-1]
	}
	return out
}

var spaceRe = regexp.MustCompile(`[ \t\r\f\v\x{00a0}]+`)

// collapseSpaces collapses runs of spaces but keeps hard line breaks.
func collapseSpaces(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(spaceRe.ReplaceAllString(l, " "))
	}
	return strings.Join(lines, "\n")
}

func absURL(u string) string {
	u = strings.TrimSpace(u)
	if strings.HasPrefix(u, "//") {
		return "https:" + u
	}
	return u
}

// ---- Markdown → HTML ----

var (
	mdHeading   = regexp.MustCompile(`^\s{0,3}(#{1,6})\s+(.*?)\s*#*\s*$`)
	mdRule      = regexp.MustCompile(`^\s{0,3}([-*_])(\s*[-*_]){2,}\s*$`)
	mdBullet    = regexp.MustCompile(`^(\s*)(?:[-*+]|\d{1,3}[.)])\s+(.*)$`)
	mdQuote     = regexp.MustCompile(`^\s{0,3}>\s?(.*)$`)
	mdFence     = regexp.MustCompile("^\\s{0,3}(```|~~~)")
	mdRefDef    = regexp.MustCompile(`^\s{0,3}\[([^\]]+)\]:\s*<?(\S+?)>?(?:\s+["'(].*)?\s*$`)
	mdTableSep  = regexp.MustCompile(`^\s*\|?\s*:?-{2,}:?\s*(\|\s*:?-{2,}:?\s*)*\|?\s*$`)
	mdSetextH1  = regexp.MustCompile(`^\s{0,3}=+\s*$`)
	mdSetextH2  = regexp.MustCompile(`^\s{0,3}-+\s*$`)
	mdImgLink   = regexp.MustCompile(`\[!\[([^\]]*)\]\(\s*<?([^)\s>]+)>?(?:\s+"[^"]*")?\s*\)\]\(\s*[^)]*\)`)
	mdImg       = regexp.MustCompile(`!\[([^\]]*)\]\(\s*<?([^)\s>]+)>?(?:\s+"[^"]*")?\s*\)`)
	mdRefImg    = regexp.MustCompile(`!\[([^\]]*)\]\[([^\]]*)\]`)
	mdLink      = regexp.MustCompile(`\[([^\]]*)\]\(\s*[^)\s]*(?:\s+"[^"]*")?\s*\)`)
	mdRefLink   = regexp.MustCompile(`\[([^\]]+)\]\[[^\]]*\]`)
	mdAutoLink  = regexp.MustCompile(`<((?:https?|mailto):[^>\s]+)>`)
	mdBold      = regexp.MustCompile(`\*\*(\S(?:.*?\S)?)\*\*|__(\S(?:.*?\S)?)__`)
	mdItalic    = regexp.MustCompile(`(^|[^\w*])\*(\S(?:[^*]*?\S)?)\*|(^|[^\w])_(\S(?:[^_]*?\S)?)_($|[^\w])`)
	mdStrike    = regexp.MustCompile(`~~(.+?)~~`)
	mdCode      = regexp.MustCompile("`+([^`]+?)`+")
	mdEscape    = regexp.MustCompile("\\\\([\\\\`*_{}\\[\\]()#+\\-.!|>~])")
	mdHardBreak = regexp.MustCompile(`( {2,}|\\)$`)
)

func markdownToHTML(src string) string {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	lines := strings.Split(src, "\n")

	refs := map[string]string{}
	for _, l := range lines {
		if m := mdRefDef.FindStringSubmatch(l); m != nil {
			refs[strings.ToLower(m[1])] = m[2]
		}
	}

	var out strings.Builder
	var para []string
	inFence := false
	flushPara := func() {
		if len(para) == 0 {
			return
		}
		var sb strings.Builder
		for i, l := range para {
			hard := mdHardBreak.MatchString(l)
			l = strings.TrimSpace(strings.TrimSuffix(l, "\\"))
			sb.WriteString(inline(l, refs))
			if i < len(para)-1 {
				if hard {
					sb.WriteString("<br>")
				} else {
					sb.WriteString(" ")
				}
			}
		}
		out.WriteString("<p>" + sb.String() + "</p>\n")
		para = para[:0]
	}

	for i := 0; i < len(lines); i++ {
		l := lines[i]
		if mdFence.MatchString(l) {
			flushPara()
			if inFence {
				out.WriteString("</pre>\n")
			} else {
				out.WriteString("<pre>")
			}
			inFence = !inFence
			continue
		}
		if inFence {
			out.WriteString(html.EscapeString(l) + "\n")
			continue
		}
		if strings.TrimSpace(l) == "" {
			flushPara()
			continue
		}
		if mdRefDef.MatchString(l) {
			continue
		}
		// setext headings: "Title" followed by "====" / "----"
		if len(para) == 1 && (mdSetextH1.MatchString(l) || (mdSetextH2.MatchString(l) && !mdBullet.MatchString(para[0]))) {
			lvl := "1"
			if mdSetextH2.MatchString(l) {
				lvl = "2"
			}
			out.WriteString("<h" + lvl + ">" + inline(strings.TrimSpace(para[0]), refs) + "</h" + lvl + ">\n")
			para = para[:0]
			continue
		}
		if m := mdHeading.FindStringSubmatch(l); m != nil {
			flushPara()
			n := fmt.Sprint(len(m[1]))
			out.WriteString("<h" + n + ">" + inline(m[2], refs) + "</h" + n + ">\n")
			continue
		}
		if mdRule.MatchString(l) && len(para) == 0 {
			out.WriteString("<hr>\n")
			continue
		}
		if m := mdBullet.FindStringSubmatch(l); m != nil {
			flushPara()
			depth := len(strings.ReplaceAll(m[1], "\t", "  ")) / 2
			open := strings.Repeat("<ul>", depth+1)
			cls := strings.Repeat("</ul>", depth+1)
			out.WriteString(open + "<li>" + inline(m[2], refs) + "</li>" + cls + "\n")
			continue
		}
		if m := mdQuote.FindStringSubmatch(l); m != nil {
			flushPara()
			out.WriteString("<blockquote>" + inline(m[1], refs) + "</blockquote>\n")
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(l), "|") || (strings.Count(l, "|") >= 2 && i+1 < len(lines) && mdTableSep.MatchString(lines[i+1])) {
			flushPara()
			if mdTableSep.MatchString(l) {
				continue
			}
			cells := strings.Split(strings.Trim(strings.TrimSpace(l), "|"), "|")
			for k := range cells {
				cells[k] = inline(strings.TrimSpace(cells[k]), refs)
			}
			out.WriteString("<p>" + strings.Join(cells, " · ") + "</p>\n")
			continue
		}
		para = append(para, l)
	}
	flushPara()
	if inFence {
		out.WriteString("</pre>\n")
	}
	return out.String()
}

// inline converts Markdown inline syntax to HTML (images) or plain text.
// Raw HTML in the line is passed through for the HTML walker.
func inline(s string, refs map[string]string) string {
	s = mdImgLink.ReplaceAllString(s, `<img alt="$1" src="$2">`)
	s = mdImg.ReplaceAllString(s, `<img alt="$1" src="$2">`)
	s = mdRefImg.ReplaceAllStringFunc(s, func(m string) string {
		sub := mdRefImg.FindStringSubmatch(m)
		key := sub[2]
		if key == "" {
			key = sub[1]
		}
		if u, ok := refs[strings.ToLower(key)]; ok {
			return `<img alt="` + html.EscapeString(sub[1]) + `" src="` + html.EscapeString(u) + `">`
		}
		return sub[1]
	})
	s = mdLink.ReplaceAllString(s, "$1")
	s = mdRefLink.ReplaceAllString(s, "$1")
	s = mdAutoLink.ReplaceAllString(s, "$1")
	s = mdCode.ReplaceAllString(s, "$1")
	s = mdBold.ReplaceAllString(s, "$1$2")
	s = mdItalic.ReplaceAllString(s, "$1$2$3$4$5")
	s = mdStrike.ReplaceAllString(s, "$1")
	s = mdEscape.ReplaceAllString(s, "$1")
	return s
}
