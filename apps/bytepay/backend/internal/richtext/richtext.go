package richtext

import (
	"bytes"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/util"
)

var (
	htmlStart  = regexp.MustCompile(`(?i)^\s*<(?:!--|[a-z][a-z0-9]*\b[^>]*>)`)
	disallowed = regexp.MustCompile(`(?i)<(/?(?:title|textarea|style|xmp|iframe|noembed|noframes|script|plaintext))([\s/>]|$)`)
	unsafeURL  = regexp.MustCompile(`(?i)^(?:javascript|vbscript|file|data):`)
	safeData   = regexp.MustCompile(`(?i)^data:image/(?:png|gif|jpeg|webp)`)
)

var markdown = goldmark.New(
	goldmark.WithExtensions(extension.Table, extension.Strikethrough, extension.Linkify, extension.TaskList),
	goldmark.WithRendererOptions(html.WithUnsafe(), html.WithXHTML()),
	goldmark.WithRendererOptions(renderer.WithNodeRenderers(util.Prioritized(&leagueRenderer{}, 100))),
)

func IsHTML(content string) bool {
	return htmlStart.MatchString(content)
}

func ToHTML(content *string) *string {
	if content == nil {
		return nil
	}
	trimmed := phpTrim(*content)
	if trimmed == "" {
		return nil
	}
	if IsHTML(trimmed) {
		return &trimmed
	}

	var out bytes.Buffer
	if err := markdown.Convert([]byte(trimmed), &out); err != nil {
		return &trimmed
	}
	rendered := disallowed.ReplaceAllString(out.String(), "&lt;$1$2")
	rendered = phpTrim(rendered)
	return &rendered
}

func phpTrim(value string) string {
	return strings.Trim(value, " \t\n\r\x00\x0B")
}

func isUnsafe(url []byte) bool {
	return unsafeURL.Match(url) && !safeData.Match(url)
}

type leagueRenderer struct{}

func (r *leagueRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(ast.KindLink, r.link)
	reg.Register(ast.KindImage, r.image)
	reg.Register(ast.KindAutoLink, r.autoLink)
	reg.Register(east.KindTaskCheckBox, r.checkBox)
}

func (r *leagueRenderer) link(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	n := node.(*ast.Link)
	if !entering {
		w.WriteString("</a>")
		return ast.WalkContinue, nil
	}
	w.WriteString("<a")
	if !isUnsafe(n.Destination) {
		w.WriteString(` href="`)
		w.Write(util.EscapeHTML(util.URLEscape(n.Destination, true)))
		w.WriteByte('"')
	}
	if n.Title != nil {
		w.WriteString(` title="`)
		w.Write(util.EscapeHTML(n.Title))
		w.WriteByte('"')
	}
	w.WriteByte('>')
	return ast.WalkContinue, nil
}

func (r *leagueRenderer) image(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	n := node.(*ast.Image)
	w.WriteString(`<img src="`)
	if !isUnsafe(n.Destination) {
		w.Write(util.EscapeHTML(util.URLEscape(n.Destination, true)))
	}
	w.WriteString(`" alt="`)
	w.Write(util.EscapeHTML(plainText(n, source)))
	w.WriteByte('"')
	if n.Title != nil {
		w.WriteString(` title="`)
		w.Write(util.EscapeHTML(n.Title))
		w.WriteByte('"')
	}
	w.WriteString(" />")
	return ast.WalkSkipChildren, nil
}

func (r *leagueRenderer) autoLink(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	n := node.(*ast.AutoLink)
	url := n.URL(source)
	label := n.Label(source)
	if n.AutoLinkType == ast.AutoLinkEmail && !bytes.HasPrefix(bytes.ToLower(url), []byte("mailto:")) {
		url = append([]byte("mailto:"), url...)
	}
	w.WriteString("<a")
	if !isUnsafe(url) {
		w.WriteString(` href="`)
		w.Write(util.EscapeHTML(util.URLEscape(url, false)))
		w.WriteByte('"')
	}
	w.WriteByte('>')
	w.Write(util.EscapeHTML(label))
	w.WriteString("</a>")
	return ast.WalkContinue, nil
}

func (r *leagueRenderer) checkBox(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	if node.(*east.TaskCheckBox).IsChecked {
		w.WriteString(`<input checked="" disabled="" type="checkbox"> `)
	} else {
		w.WriteString(`<input disabled="" type="checkbox"> `)
	}
	return ast.WalkContinue, nil
}

func plainText(node ast.Node, source []byte) []byte {
	var out bytes.Buffer
	for child := node.FirstChild(); child != nil; child = child.NextSibling() {
		switch c := child.(type) {
		case *ast.Text:
			out.Write(c.Segment.Value(source))
		case *ast.String:
			out.Write(c.Value)
		default:
			out.Write(plainText(child, source))
		}
	}
	return out.Bytes()
}
