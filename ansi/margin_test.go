package ansi

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/alecthomas/chroma/v2"
	xansi "github.com/charmbracelet/x/ansi"
)

// TestIndentWriterCloseOrder guards against a use-after-close crash in the
// writer chain. IndentWriter.pw wraps IndentWriter.w, so closing w before pw
// used to tear down the writer that pw's closing style/link reset flushes
// through, panicking on a nil ANSI parser. Closing pw first avoids that.
func TestIndentWriterCloseOrder(t *testing.T) {
	var buf bytes.Buffer

	// pw stands in for the downstream PaddingWriter: a passthrough whose own
	// underlying WrapWriter gets closed when pw is closed.
	pw := newWrapCloser(&buf)
	iw := NewIndentWriter(pw, 2, nil)

	// Write content carrying an open SGR style so closing flushes a reset.
	if _, err := io.WriteString(iw, "\x1b[1mhello\n"); err != nil {
		t.Fatalf("write: %v", err)
	}

	// Must not panic.
	if err := iw.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
}

// wrapCloser models glamour's PaddingWriter: it forwards writes through an
// inner lipgloss WrapWriter and closes that writer on Close.
type wrapCloser struct {
	w *lipgloss.WrapWriter
}

func newWrapCloser(w *bytes.Buffer) *wrapCloser {
	return &wrapCloser{w: lipgloss.NewWrapWriter(w)}
}

func (c *wrapCloser) Write(p []byte) (int, error) { return c.w.Write(p) }

func (c *wrapCloser) Close() error { return c.w.Close() }

func TestPaddingWriterUnicodeAndANSIWidth(t *testing.T) {
	var buf bytes.Buffer
	pw := NewPaddingWriter(&buf, 6, nil)
	if _, err := io.WriteString(pw, "\x1b[31mA界e\u0301\x1b[m\n"); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := pw.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	line := strings.TrimSuffix(xansi.Strip(buf.String()), "\n")
	if width := xansi.StringWidth(line); width != 6 {
		t.Fatalf("width = %d, want 6 in %q", width, line)
	}
}

func TestPaddingWriterHandlesSplitANSISequences(t *testing.T) {
	var buf bytes.Buffer
	pw := NewPaddingWriter(&buf, 6, nil)
	for _, chunk := range []string{"\x1b[", "31mred", "\x1b[", "0m\n"} {
		if _, err := io.WriteString(pw, chunk); err != nil {
			t.Fatalf("write %q: %v", chunk, err)
		}
	}
	if err := pw.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	line := strings.TrimSuffix(xansi.Strip(buf.String()), "\n")
	if width := xansi.StringWidth(line); width != 6 {
		t.Fatalf("width = %d, want 6 in %q", width, line)
	}
}

func TestIndentWriterRestoresStyleAndHyperlinkAcrossLines(t *testing.T) {
	var buf bytes.Buffer
	iw := NewIndentWriter(&buf, 2, nil)
	link := "\x1b]8;;https://example.com\a"
	resetLink := "\x1b]8;;\a"
	if _, err := io.WriteString(iw, link+"\x1b[31mred\nnext\x1b[0m"+resetLink); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := iw.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	got := buf.String()
	if !strings.Contains(got, "  \x1b[31m"+link+"next") {
		t.Fatalf("style/link were not restored after newline: %q", got)
	}
}

func TestCodeBlockRenderCacheBounds(t *testing.T) {
	cache := newCodeBlockRenderCache()
	for i := range codeBlockRenderCacheMaxEntries + 32 {
		key := newCodeBlockCacheKey(
			string(rune('a'+i%26)),
			"go",
			"terminal256",
			"monokai",
			"",
			nil,
			80,
			false,
		)
		key.length = i
		cache.Add(key, strings.Repeat("x", 128))
	}
	if len(cache.entries) > codeBlockRenderCacheMaxEntries {
		t.Fatalf("cache entries = %d, want <= %d", len(cache.entries), codeBlockRenderCacheMaxEntries)
	}
	if cache.bytes > codeBlockRenderCacheMaxBytes {
		t.Fatalf("cache bytes = %d, want <= %d", cache.bytes, codeBlockRenderCacheMaxBytes)
	}
}

func TestCodeBlockRenderCacheKeyIncludesConcreteStyleIdentity(t *testing.T) {
	first := chroma.MustNewStyle("same-name", chroma.StyleEntries{chroma.Text: "#010203"})
	second := chroma.MustNewStyle("same-name", chroma.StyleEntries{chroma.Text: "#040506"})
	firstKey := newCodeBlockCacheKey("source", "go", "terminal16m", "same-name", "", first, 80, false)
	secondKey := newCodeBlockCacheKey("source", "go", "terminal16m", "same-name", "", second, 80, false)
	if firstKey == secondKey {
		t.Fatal("cache key ignored concrete Chroma style identity")
	}
}

func TestMarginWriterAvoidsForegroundOnlyPaddingSGR(t *testing.T) {
	fg := "#d4d4d4"
	got := renderMarkdownForTest(t, "hello\n\nworld", Options{
		WordWrap: 24,
		Styles: StyleConfig{
			Document: StyleBlock{
				StylePrimitive: StylePrimitive{Color: &fg},
			},
		},
	})
	lines := strings.Split(strings.TrimSuffix(got, "\n"), "\n")
	if len(lines) < 3 {
		t.Fatalf("expected at least 3 lines, got %q", got)
	}
	if strings.Contains(lines[1], "\x1b[") {
		t.Fatalf("blank line with foreground-only document style should not emit SGR: %q", lines[1])
	}
	if !strings.HasSuffix(lines[0], strings.Repeat(" ", 19)) {
		t.Fatalf("line 0 lost plain space padding: %q", lines[0])
	}
}

func TestMarginWriterBatchesBackgroundPaddingIntoSingleSpan(t *testing.T) {
	fg := "#ffffff"
	bg := "#112233"
	got := renderMarkdownForTest(t, "hi", Options{
		WordWrap: 20,
		Styles: StyleConfig{
			Document: StyleBlock{
				StylePrimitive: StylePrimitive{
					Color:           &fg,
					BackgroundColor: &bg,
				},
			},
		},
	})
	line := strings.Split(got, "\n")[0]
	// One span for "hi", one span for the 18 trailing background spaces.
	if count := strings.Count(line, "\x1b[38;2;255;255;255;48;2;17;34;51m"); count != 2 {
		t.Fatalf("expected 2 styled spans (text + batched padding), got %d in %q", count, line)
	}
	if !strings.Contains(line, strings.Repeat(" ", 18)) {
		t.Fatalf("expected 18 contiguous padded spaces in %q", line)
	}
}

func TestPaddingWriterResetsOpenStyleBeforePadding(t *testing.T) {
	var buf bytes.Buffer
	pw := NewPaddingWriter(&buf, 8, nil)
	if _, err := io.WriteString(pw, "\x1b[4mhi\nnext\x1b[m\n"); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := pw.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	lines := strings.Split(buf.String(), "\n")
	if !strings.HasPrefix(lines[0], "\x1b[4mhi\x1b[m      ") {
		t.Fatalf("open underline bled into trailing padding: %q", lines[0])
	}
	if !strings.HasPrefix(lines[1], "\x1b[4mnext\x1b[m") {
		t.Fatalf("open underline was not restored on next line: %q", lines[1])
	}
}

func TestPaddingWriterStyledBatchPadPreservesOpenStyleAndHyperlink(t *testing.T) {
	var buf bytes.Buffer
	pw := NewPaddingWriterWithBatchPadding(&buf, 8, nil, func(dst io.Writer, count int) {
		_, _ = io.WriteString(dst, "\x1b[48;5;18m"+strings.Repeat(" ", count)+"\x1b[m")
	})
	link := "\x1b]8;;https://example.com\a"
	resetLink := "\x1b]8;;\a"
	if _, err := io.WriteString(pw, link+"\x1b[31mhi\nnext\x1b[m"+resetLink+"\n"); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := pw.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	lines := strings.Split(buf.String(), "\n")
	wantLine0 := link + "\x1b[31mhi\x1b[m" + resetLink + "\x1b[48;5;18m      \x1b[m"
	if lines[0] != wantLine0 {
		t.Fatalf("line 0 = %q, want %q", lines[0], wantLine0)
	}
	if !strings.HasPrefix(lines[1], link+"\x1b[31mnext\x1b[m"+resetLink) {
		t.Fatalf("styled BatchPadFunc clobbered next-line style/hyperlink restore: %q", lines[1])
	}
}

func TestMarginWriterSpaceIndentStylesOnlyVisibleAttrs(t *testing.T) {
	fg := "#d4d4d4"
	indent := uint(2)
	underline := true

	fgOnly := renderMarkdownForTest(t, "> quoted", Options{
		WordWrap: 24,
		Styles: StyleConfig{
			Document: StyleBlock{
				StylePrimitive: StylePrimitive{Color: &fg},
			},
			BlockQuote: StyleBlock{
				Indent: &indent,
			},
		},
	})
	if !strings.Contains(fgOnly, "\n  \x1b[38;2;212;212;212mquoted") {
		t.Fatalf("foreground-only space indent emitted SGR: %q", fgOnly)
	}

	underlined := renderMarkdownForTest(t, "> quoted", Options{
		WordWrap: 24,
		Styles: StyleConfig{
			Document: StyleBlock{
				StylePrimitive: StylePrimitive{Color: &fg},
			},
			BlockQuote: StyleBlock{
				Indent:           &indent,
				IndentTokenStyle: &StylePrimitive{Underline: &underline},
			},
		},
	})
	if !strings.Contains(underlined, "\x1b[38;2;212;212;212;4m \x1b[m") {
		t.Fatalf("underlined space indent lost underline SGR: %q", underlined)
	}
}
