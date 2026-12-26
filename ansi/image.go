package ansi

import (
	"fmt"
	"io"
	"strings"
)

// An ImageElement is used to render images elements.
type ImageElement struct {
	Text      string
	BaseURL   string
	URL       string
	Child     ElementRenderer
	TextOnly  bool
	FooterRef int
}

// Render renders an ImageElement.
func (e *ImageElement) Render(w io.Writer, ctx RenderContext) error {
	if ctx.options.Styles.MarkdownImages {
		return e.renderMarkdown(w, ctx)
	}

	resolvedURL := safeSourceText(resolveRelativeURL(e.BaseURL, e.URL))
	// Make OSC 8 hyperlink token.
	hyperlink, resetHyperlink := makeHyperlink(resolvedURL)

	style := ctx.options.Styles.ImageText
	if e.TextOnly {
		style.Format = strings.TrimSuffix(style.Format, " →")
	}

	if len(e.Text) > 0 {
		token := hyperlink + e.Text + resetHyperlink
		el := &BaseElement{
			Token: token,
			Style: style,
		}
		err := el.Render(w, ctx)
		if err != nil {
			return err
		}
	}

	if e.TextOnly {
		return nil
	}

	if len(resolvedURL) > 0 {
		token := hyperlink + resolvedURL + resetHyperlink
		el := &BaseElement{
			Token:  token,
			Prefix: " ",
			Style:  ctx.options.Styles.Image,
		}
		err := el.Render(w, ctx)
		if err != nil {
			return err
		}
	}

	return nil
}

func (e *ImageElement) renderMarkdown(w io.Writer, ctx RenderContext) error {
	resolvedURL := escapeReplacer.Replace(safeSourceText(resolveRelativeURL(e.BaseURL, e.URL)))
	hyperlink, resetHyperlink := makeHyperlink(resolvedURL)
	altStyle := markdownImageTextStyle(ctx.options.Styles.ImageText)
	alt := escapeReplacer.Replace(e.Text)
	renderRaw := func(token string, style StylePrimitive) error {
		return (&BaseElement{Token: token, Style: style, Raw: true}).Render(w, ctx)
	}

	label := "!["
	if alt != "" {
		label += hyperlink + alt + resetHyperlink
	}
	label += "]"

	if e.TextOnly {
		if e.FooterRef > 0 {
			ref := fmt.Sprintf("[%d]", e.FooterRef)
			if alt == "" {
				ref = hyperlink + ref + resetHyperlink
			}
			label += ref
		}
		return renderRaw(label, altStyle)
	}
	if resolvedURL == "" {
		return renderRaw(label+"()", altStyle)
	}
	if err := renderRaw(label+"(", altStyle); err != nil {
		return err
	}
	if err := renderRaw(hyperlink+resolvedURL+resetHyperlink, ctx.options.Styles.Image); err != nil {
		return err
	}
	return renderRaw(")", altStyle)
}

func markdownImageTextStyle(style StylePrimitive) StylePrimitive {
	style.BlockPrefix = ""
	style.BlockSuffix = ""
	style.Prefix = ""
	style.Suffix = ""
	style.Format = ""
	return style
}
