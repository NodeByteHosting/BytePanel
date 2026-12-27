package mail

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

var converter = goldmark.New(
	goldmark.WithExtensions(extension.GFM),
	goldmark.WithRendererOptions(html.WithUnsafe(), html.WithXHTML()),
)

type strictRenderer struct {
	stripHTML bool
	safeLinks bool
}

func (s strictRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	if s.stripHTML {
		reg.Register(ast.KindHTMLBlock, func(w util.BufWriter, _ []byte, _ ast.Node, entering bool) (ast.WalkStatus, error) {
			if entering {
				_ = w.WriteByte('\n')
			}
			return ast.WalkSkipChildren, nil
		})
		reg.Register(ast.KindRawHTML, func(util.BufWriter, []byte, ast.Node, bool) (ast.WalkStatus, error) {
			return ast.WalkSkipChildren, nil
		})
	}
	if s.safeLinks {
		reg.Register(ast.KindLink, func(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
			n := node.(*ast.Link)
			if !entering {
				_, _ = w.WriteString("</a>")
				return ast.WalkContinue, nil
			}
			_, _ = w.WriteString("<a")
			if !html.IsDangerousURL(n.Destination) {
				_, _ = w.WriteString(` href="`)
				_, _ = w.Write(util.EscapeHTML(util.URLEscape(n.Destination, true)))
				_ = w.WriteByte('"')
			}
			if n.Title != nil {
				_, _ = w.WriteString(` title="`)
				html.DefaultWriter.Write(w, n.Title)
				_ = w.WriteByte('"')
			}
			if n.Attributes() != nil {
				html.RenderAttributes(w, n, html.LinkAttributeFilter)
			}
			_ = w.WriteByte('>')
			return ast.WalkContinue, nil
		})
	}
}

func finish(b *bytes.Buffer) string {
	if b.Len() > 0 && !bytes.HasSuffix(b.Bytes(), []byte("\n")) {
		b.WriteByte('\n')
	}
	return b.String()
}

func Markdown(src string) (string, error) {
	var b bytes.Buffer
	if err := converter.Convert([]byte(src), &b); err != nil {
		return "", err
	}
	return finish(&b), nil
}

func MarkdownStripped(src string, safeLinks bool) (string, error) {
	opts := []renderer.Option{html.WithXHTML(), renderer.WithNodeRenderers(util.Prioritized(strictRenderer{stripHTML: true, safeLinks: safeLinks}, 100))}
	if !safeLinks {
		opts = append(opts, html.WithUnsafe())
	}
	md := goldmark.New(goldmark.WithExtensions(extension.GFM), goldmark.WithRendererOptions(opts...))
	var b bytes.Buffer
	if err := md.Convert([]byte(src), &b); err != nil {
		return "", err
	}
	if strings.TrimLeft(b.String(), "\n") == "" {
		return "", nil
	}
	return finish(&b), nil
}
