package domain

import (
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// blockAtoms are the elements that start or end a line.
var blockAtoms = map[atom.Atom]bool{
	atom.Address: true, atom.Article: true, atom.Aside: true, atom.Blockquote: true, atom.Br: true,
	atom.Dd: true, atom.Details: true, atom.Div: true, atom.Dl: true, atom.Dt: true, atom.Fieldset: true,
	atom.Figcaption: true, atom.Figure: true, atom.Footer: true, atom.Form: true, atom.H1: true, atom.H2: true,
	atom.H3: true, atom.H4: true, atom.H5: true, atom.H6: true, atom.Header: true, atom.Hr: true, atom.Li: true,
	atom.Main: true, atom.Nav: true, atom.Ol: true, atom.P: true, atom.Pre: true, atom.Section: true,
	atom.Table: true, atom.Tbody: true, atom.Td: true, atom.Tfoot: true, atom.Th: true, atom.Thead: true,
	atom.Tr: true, atom.Ul: true,
}

// skipAtoms are the elements whose content is not text for a reader.
var skipAtoms = map[atom.Atom]bool{
	atom.Script: true, atom.Style: true, atom.Head: true, atom.Title: true, atom.Noscript: true,
	atom.Template: true, atom.Iframe: true, atom.Object: true, atom.Embed: true, atom.Svg: true,
}

// HTMLToText converts the HTML part of an email to plain text. It drops the
// active and hidden elements (script, style, and others), gives a line break
// for a block element, and decodes the entities. The result has no markup, so a
// reader cannot run content of the sender (plan 033 D12). Empty lines and extra
// spaces are removed.
func HTMLToText(src string) string {
	z := html.NewTokenizer(strings.NewReader(src))
	var (
		out   strings.Builder
		skip  atom.Atom
		depth int
	)
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			break
		}
		switch tt {
		case html.StartTagToken, html.SelfClosingTagToken:
			tok := z.Token()
			if skip != 0 {
				if tok.DataAtom == skip && tt == html.StartTagToken {
					depth++
				}
				continue
			}
			if skipAtoms[tok.DataAtom] && tt == html.StartTagToken {
				skip, depth = tok.DataAtom, 1
				continue
			}
			if blockAtoms[tok.DataAtom] {
				out.WriteString(lineBreak)
			}
		case html.EndTagToken:
			tok := z.Token()
			if skip != 0 {
				if tok.DataAtom == skip {
					depth--
					if depth == 0 {
						skip = 0
					}
				}
				continue
			}
			if blockAtoms[tok.DataAtom] {
				out.WriteString(lineBreak)
			}
		case html.TextToken:
			if skip == 0 {
				out.WriteString(z.Token().Data)
			}
		}
	}
	lines := strings.Split(out.String(), lineBreak)
	kept := lines[:0]
	for _, l := range lines {
		if l = strings.Join(strings.Fields(l), " "); l != "" {
			kept = append(kept, l)
		}
	}
	return strings.Join(kept, lineBreak)
}

// lineBreak is the line feed character.
const lineBreak = "\n"
