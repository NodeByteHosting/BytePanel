package richcontent

import (
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"nodebytehosting/bytepay-backend/internal/richtext"
)

const maxInput = 500000

var (
	linkSchemes  = []string{"https", "http", "mailto"}
	mediaSchemes = []string{"https", "http", "data"}
	urlAttrs     = map[string]bool{"src": true, "href": true, "lowsrc": true, "background": true, "ping": true, "action": true, "formaction": true, "poster": true, "cite": true}
	voidElements = map[string]bool{"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true, "img": true, "input": true, "keygen": true, "link": true, "meta": true, "param": true, "source": true, "track": true, "wbr": true}
	entities     = strings.NewReplacer("&quot;", "&#34;", "+", "&#43;", "=", "&#61;", "@", "&#64;", "`", "&#96;",
		"＜", "&#xFF1C;", "＞", "&#xFF1E;", "＋", "&#xFF0B;", "＝", "&#xFF1D;", "＠", "&#xFF20;", "｀", "&#xFF40;")
	special = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#039;")
)

func SafeHTML(content string) string {
	rendered := richtext.ToHTML(&content)
	if rendered == nil {
		return ""
	}
	return Sanitize(*rendered)
}

func encode(s string) string {
	return entities.Replace(special.Replace(strings.ToValidUTF8(s, "�")))
}

func Sanitize(input string) string {
	if len(input) > maxInput {
		input = input[:maxInput]
	}
	if !utf8.ValidString(input) {
		return ""
	}
	input = strings.NewReplacer("\x00", "�", "&#0;", "�", "&#x00;", "�", "&#X00;", "�", "&#000;", "�").Replace(input)
	if strings.TrimSpace(input) == "" {
		return ""
	}
	nodes, err := html.ParseFragment(strings.NewReader(input), &html.Node{Type: html.ElementNode, Data: "body", DataAtom: atom.Body})
	if err != nil {
		return ""
	}
	implicitBody := !strings.Contains(strings.ToLower(input), "<tbody")
	var b strings.Builder
	for _, n := range nodes {
		visit(&b, n, implicitBody)
	}
	return b.String()
}

func visit(b *strings.Builder, n *html.Node, implicitBody bool) {
	switch n.Type {
	case html.TextNode:
		b.WriteString(encode(n.Data))
		return
	case html.ElementNode:
	default:
		return
	}
	name := strings.ToLower(n.Data)
	if n.Namespace != "" || !allowedElements[name] {
		return
	}
	if name == "tbody" && implicitBody {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			visit(b, c, implicitBody)
		}
		return
	}
	b.WriteString("<" + name)
	seen := map[string]bool{}
	var attrs []string
	for _, a := range n.Attr {
		key := strings.ToLower(a.Key)
		if a.Namespace != "" || !allowedAttributes[key] || seen[key] {
			continue
		}
		value := a.Val
		if urlAttrs[key] {
			schemes, link := mediaSchemes, name == "a" || name == "area" || key == "action" || key == "formaction" || key == "cite"
			if link {
				schemes = linkSchemes
			}
			sanitized, ok := sanitizeURL(value, schemes)
			if !ok {
				continue
			}
			value = sanitized
		}
		seen[key] = true
		attrs = append(attrs, attribute(key, value))
	}
	if name == "a" {
		forced := attribute("rel", "noopener noreferrer")
		replaced := false
		for i, a := range attrs {
			if strings.HasPrefix(a, "rel=") || a == "rel" {
				attrs[i], replaced = forced, true
				break
			}
		}
		if !replaced {
			attrs = append(attrs, forced)
		}
	}
	if len(attrs) > 0 {
		b.WriteString(" " + strings.Join(attrs, " "))
	}
	if voidElements[name] {
		b.WriteString(" />")
		return
	}
	b.WriteString(">")
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		visit(b, c, implicitBody)
	}
	b.WriteString("</" + name + ">")
}

func attribute(name, value string) string {
	attr := encode(name)
	if value == "" {
		return attr
	}
	if strings.Contains(value, "`") {
		value += " "
	}
	return attr + `="` + encode(value) + `"`
}
