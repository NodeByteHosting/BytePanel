package richtext

import (
	"bytes"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/util"
)

var ticketMarkdown = goldmark.New(
	goldmark.WithExtensions(extension.Table, extension.Strikethrough, extension.Linkify, extension.TaskList),
	goldmark.WithRendererOptions(html.WithXHTML()),
	goldmark.WithRendererOptions(renderer.WithNodeRenderers(
		util.Prioritized(&leagueRenderer{}, 100),
		util.Prioritized(&escapingRenderer{}, 100),
	)),
)

var xmlEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

func TicketHTML(message string) string {
	var out bytes.Buffer
	if err := ticketMarkdown.Convert([]byte(message), &out); err != nil {
		return xmlEscaper.Replace(message)
	}
	return out.String()
}

type escapingRenderer struct{}

func (r *escapingRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(ast.KindRawHTML, r.rawHTML)
	reg.Register(ast.KindHTMLBlock, r.htmlBlock)
	reg.Register(ast.KindText, r.text)
}

func (r *escapingRenderer) rawHTML(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkSkipChildren, nil
	}
	n := node.(*ast.RawHTML)
	for i := 0; i < n.Segments.Len(); i++ {
		segment := n.Segments.At(i)
		w.WriteString(xmlEscaper.Replace(string(segment.Value(source))))
	}
	return ast.WalkSkipChildren, nil
}

func (r *escapingRenderer) htmlBlock(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	n := node.(*ast.HTMLBlock)
	if entering {
		var block strings.Builder
		for i := 0; i < n.Lines().Len(); i++ {
			line := n.Lines().At(i)
			block.Write(line.Value(source))
		}
		if n.HasClosure() {
			block.Write(n.ClosureLine.Value(source))
		}
		w.WriteString(xmlEscaper.Replace(strings.TrimRight(block.String(), "\n")))
		w.WriteByte('\n')
	}
	return ast.WalkContinue, nil
}

func (r *escapingRenderer) text(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	n := node.(*ast.Text)
	value := n.Segment.Value(source)
	if n.IsRaw() {
		html.DefaultWriter.RawWrite(w, value)
		return ast.WalkContinue, nil
	}
	html.DefaultWriter.Write(w, value)
	switch {
	case n.HardLineBreak():
		w.WriteString("<br />\n")
	case n.SoftLineBreak():
		w.WriteString("<br>")
	}
	return ast.WalkContinue, nil
}
