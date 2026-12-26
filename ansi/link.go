package ansi

import (
	"bytes"
	"fmt"
	"hash/fnv"
	"io"
	"net/url"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// A LinkElement is used to render hyperlinks.
type LinkElement struct {
	BaseURL  string
	URL      string
	Children []ElementRenderer
	SkipText bool
	SkipHref bool

	hyperlink, resetHyperlink string
}

// Render renders a LinkElement.
func (e *LinkElement) Render(w io.Writer, ctx RenderContext) error {
	resolvedURL := ""
	if !strings.HasPrefix(e.URL, "#") {
		resolvedURL = safeSourceText(resolveRelativeURL(e.BaseURL, e.URL))
	}
	// Make OSC 8 hyperlink token.
	e.hyperlink, e.resetHyperlink = makeHyperlink(resolvedURL)

	if !e.SkipText {
		if err := e.renderTextPart(w, ctx); err != nil {
			return err
		}
	}
	if !e.SkipHref && resolvedURL != "" {
		if err := e.renderHrefPart(w, ctx, resolvedURL); err != nil {
			return err
		}
	}
	return nil
}

func (e *LinkElement) renderTextPart(w io.Writer, ctx RenderContext) error {
	for _, child := range e.Children {
		if r, ok := child.(StyleOverriderElementRenderer); ok { //nolint:nestif
			var b bytes.Buffer
			st := ctx.options.Styles.LinkText
			if err := r.StyleOverrideRender(&b, ctx, st); err != nil {
				return fmt.Errorf("glamour: error rendering with style: %w", err)
			}

			token := e.hyperlink + b.String() + e.resetHyperlink
			if _, err := io.WriteString(w, token); err != nil {
				return fmt.Errorf("glamour: error writing hyperlink: %w", err)
			}
		} else {
			var b bytes.Buffer
			if err := child.Render(&b, ctx); err != nil {
				return fmt.Errorf("glamour: error rendering: %w", err)
			}
			token := e.hyperlink + b.String() + e.resetHyperlink
			el := &BaseElement{
				Token: token,
				Style: ctx.options.Styles.LinkText,
			}
			if err := el.Render(w, ctx); err != nil {
				return fmt.Errorf("glamour: error rendering: %w", err)
			}
		}
	}
	return nil
}

func (e *LinkElement) renderHrefPart(w io.Writer, ctx RenderContext, resolvedURL string) error {
	prefix := ""
	if !e.SkipText {
		prefix = " "
	}

	token := e.hyperlink + resolvedURL + e.resetHyperlink
	el := &BaseElement{
		Token:  token,
		Prefix: prefix,
		Style:  ctx.options.Styles.Link,
	}
	return el.Render(w, ctx)
}

// makeHyperlink takes a URL and returns an OSC 8 hyperlink token.
func makeHyperlink(link string) (string, string) {
	if link == "" || strings.HasPrefix(link, "#") {
		return "", ""
	}
	if _, err := url.Parse(link); err != nil {
		return "", ""
	}
	h := fnv.New32a()
	_, _ = io.WriteString(h, link)
	urlID := fmt.Sprintf("id=%d", h.Sum32())
	return ansi.SetHyperlink(link, urlID), ansi.ResetHyperlink()
}
