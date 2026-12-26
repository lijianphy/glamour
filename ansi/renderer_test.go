package ansi

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	xansi "github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/yuin/goldmark"
	emoji "github.com/yuin/goldmark-emoji"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/util"
)

const (
	examplesDir = "../styles/examples/"
	issuesDir   = "../testdata/issues/"
)

func TestRenderer(t *testing.T) {
	files, err := filepath.Glob(examplesDir + "*.md")
	if err != nil {
		t.Fatal(err)
	}

	for _, f := range files {
		bn := strings.TrimSuffix(filepath.Base(f), ".md")
		t.Run(bn, func(t *testing.T) {
			sn := filepath.Join(examplesDir, bn+".style")

			in, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			b, err := os.ReadFile(sn)
			if err != nil {
				t.Fatal(err)
			}

			options := Options{
				WordWrap: 80,
			}
			err = json.Unmarshal(b, &options.Styles)
			if err != nil {
				t.Fatal(err)
			}

			switch bn {
			case "table_wrap":
				tableWrap := true
				options.TableWrap = &tableWrap
			case "table_truncate":
				tableWrap := false
				options.TableWrap = &tableWrap
			case "table_with_inline_links":
				options.InlineTableLinks = true
			case "table_with_footer_links", "table_with_footer_links_no_color":
				options.InlineTableLinks = false
			}

			md := goldmark.New(
				goldmark.WithExtensions(
					extension.GFM,
					extension.DefinitionList,
					emoji.Emoji,
				),
				goldmark.WithParserOptions(
					parser.WithAutoHeadingID(),
				),
			)

			ar := NewRenderer(options)
			md.SetRenderer(
				renderer.NewRenderer(
					renderer.WithNodeRenderers(util.Prioritized(ar, 1000))))

			var buf bytes.Buffer
			if err := md.Convert(in, &buf); err != nil {
				t.Error(err)
			}

			golden.RequireEqual(t, buf.Bytes())
		})
	}
}

func TestRendererListItemsUseHangingIndent(t *testing.T) {
	indent := uint(2)
	options := Options{
		WordWrap: 54,
		Styles: StyleConfig{
			List: StyleList{
				StyleBlock: StyleBlock{
					Indent: &indent,
				},
				LevelIndent: 2,
			},
			Item:        StylePrimitive{BlockPrefix: "• "},
			Enumeration: StylePrimitive{BlockPrefix: ". "},
			Task: StyleTask{
				Ticked:   "[x] ",
				Unticked: "[ ] ",
			},
		},
	}
	source := strings.Join([]string{
		"1. Capture: Both stdout and stderr are written to a single temp file.",
		"2. Truncation: Output is read back and truncated to 2000 lines or 50000 Unicode code points, whichever is hit first. If truncated, the full output is saved to `.sciagent/batch_shell_output_timestamp_rand.txt` and a system message points you to it.",
		"3. Streaming deltas: During execution, output is batched.",
		"",
		"- Prepare `run.in`",
		"  - Capture stdout",
		"  - Save stderr",
	}, "\n")

	got := renderMarkdownForTest(t, source, options)
	stripped := xansi.Strip(got)
	for _, want := range []string{"  1. Capture", "  2. Truncation", "  3. Streaming", "  • Prepare", "      • Capture", "      • Save"} {
		if !strings.Contains(stripped, want) {
			t.Fatalf("rendered list missing %q:\n%s", want, stripped)
		}
	}

	inSecondItem := false
	continuations := 0
	for line := range strings.SplitSeq(stripped, "\n") {
		if width := xansi.StringWidth(line); width > options.WordWrap {
			t.Fatalf("rendered line width = %d, want <= %d: %q\n%s", width, options.WordWrap, line, stripped)
		}
		switch {
		case strings.HasPrefix(line, "  2. "):
			inSecondItem = true
			continue
		case strings.HasPrefix(line, "  3. "):
			inSecondItem = false
			continue
		}
		if !inSecondItem || strings.TrimSpace(line) == "" {
			continue
		}
		if !strings.HasPrefix(line, "     ") {
			t.Fatalf("list continuation line is not aligned under item text: %q\n%s", line, stripped)
		}
		continuations++
	}
	if continuations == 0 {
		t.Fatalf("test did not produce list continuation lines:\n%s", stripped)
	}
}

func TestRendererListItemParagraphStartsAtContentColumn(t *testing.T) {
	options := Options{
		WordWrap: 80,
		Styles: StyleConfig{
			List:        StyleList{},
			Item:        StylePrimitive{BlockPrefix: "- "},
			Enumeration: StylePrimitive{BlockPrefix: ". "},
		},
	}
	source := "1. **item title**\n\n   Item content."

	stripped := xansi.Strip(renderMarkdownForTest(t, source, options))
	lines := strings.Split(stripped, "\n")
	var titleLine, contentLine string
	for _, line := range lines {
		switch {
		case strings.Contains(line, "item title"):
			titleLine = line
		case strings.Contains(line, "Item content."):
			contentLine = line
		}
	}
	if titleLine == "" || contentLine == "" {
		t.Fatalf("rendered list item paragraphs are missing:\n%s", stripped)
	}
	if titleLine == contentLine {
		t.Fatalf("list item paragraphs rendered on the same line:\n%s", stripped)
	}
	if got := leadingSpaceWidth(contentLine); got != 3 {
		t.Fatalf("list item content indent = %d, want 3:\n%s", got, stripped)
	}
}

func TestRendererStrongWritesBoldBeforeForeground(t *testing.T) {
	bold := true
	foreground := "231"
	options := Options{
		WordWrap: 80,
		Styles: StyleConfig{
			Strong: StylePrimitive{
				Color: &foreground,
				Bold:  &bold,
			},
		},
	}

	got := renderMarkdownForTest(t, "**bold**", options)
	if !strings.Contains(got, "\x1b[1;38;5;231mbold") {
		t.Fatalf("strong style does not match Lip Gloss attribute ordering:\n%q", got)
	}
}

func TestRendererWrappedListContinuationStaysWithinWidth(t *testing.T) {
	options := Options{
		WordWrap: 70,
		Styles: StyleConfig{
			List:        StyleList{},
			Item:        StylePrimitive{BlockPrefix: "- "},
			Enumeration: StylePrimitive{BlockPrefix: ". "},
		},
	}
	source := strings.Join([]string{
		"2. **High — A tool panic terminates the entire process** (`core/scheduler.go:682–692`)  ",
		"   `CapabilityBundle.Execute` runs in a goroutine without panic recovery. Since capability bundles are extensible, any tool panic bypasses loop settlement and scheduler cleanup and crashes the process. Convert recovered panics into error tool results.",
	}, "\n")

	stripped := xansi.Strip(renderMarkdownForTest(t, source, options))
	for line := range strings.SplitSeq(stripped, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if width := xansi.StringWidth(line); width > options.WordWrap {
			t.Fatalf("rendered line width = %d, want <= %d: %q\n%s", width, options.WordWrap, line, stripped)
		}
		if !strings.HasPrefix(line, "2. ") && !strings.HasPrefix(line, "   ") {
			t.Fatalf("list continuation escaped its hanging indent: %q\n%s", line, stripped)
		}
	}
}

func TestRendererNestedListsAlignToParentContentColumn(t *testing.T) {
	indent := uint(2)
	options := Options{
		WordWrap: 80,
		Styles: StyleConfig{
			List: StyleList{
				StyleBlock: StyleBlock{
					Indent: &indent,
				},
				LevelIndent: 0,
			},
			Item:        StylePrimitive{BlockPrefix: "• "},
			Enumeration: StylePrimitive{BlockPrefix: ". "},
			Task: StyleTask{
				Ticked:   "[x] ",
				Unticked: "[ ] ",
			},
		},
	}
	source := strings.Join([]string{
		"- [ ] Prepare simulation inputs",
		"  - create `run.in`",
		"  - create `nep.in`",
		"- [x] Validate output",
		"  - check `thermo.out`",
		"",
		"9. Nine parent",
		"   - child nine",
		"10. Ten parent",
		"    - child ten",
	}, "\n")

	got := renderMarkdownForTest(t, source, options)
	stripped := xansi.Strip(got)
	for _, want := range []string{
		"  [ ] Prepare simulation inputs",
		"      • create run.in",
		"      • create nep.in",
		"  [x] Validate output",
		"      • check thermo.out",
		"  9. Nine parent",
		"     • child nine",
		"  10. Ten parent",
		"      • child ten",
	} {
		if !strings.Contains(stripped, want) {
			t.Fatalf("rendered nested list missing %q:\n%s", want, stripped)
		}
	}
}

func TestRendererNestedListBlocksUseListLevelIndent(t *testing.T) {
	indent := uint(2)
	codeMargin := uint(5)
	levelIndent := uint(0)
	tableMargin := uint(0)
	quoteIndent := uint(1)
	quoteToken := "> "
	options := Options{
		WordWrap: 60,
		Styles: StyleConfig{
			BlockQuote: StyleBlock{
				Indent:      &quoteIndent,
				IndentToken: &quoteToken,
			},
			List: StyleList{
				StyleBlock: StyleBlock{
					Indent: &indent,
				},
				LevelIndent: levelIndent,
			},
			Item:        StylePrimitive{BlockPrefix: "- "},
			Enumeration: StylePrimitive{BlockPrefix: ". "},
			Task: StyleTask{
				Ticked:   "[x] ",
				Unticked: "[ ] ",
			},
			CodeBlock: StyleCodeBlock{
				StyleBlock: StyleBlock{
					Margin: &codeMargin,
				},
			},
			Table: StyleTable{
				StyleBlock: StyleBlock{
					Margin: &tableMargin,
				},
			},
		},
	}
	source := strings.Join([]string{
		"- [ ] Parent",
		"  - Child",
		"",
		"    ```sh",
		"    echo hi",
		"    ```",
		"",
		"    | A | B |",
		"    | - | - |",
		"    | x | y |",
		"",
		"    > Quote",
	}, "\n")

	got := renderMarkdownForTest(t, source, options)
	stripped := xansi.Strip(got)
	for _, want := range []string{
		"  [ ] Parent",
		"      - Child",
	} {
		if !strings.Contains(stripped, want) {
			t.Fatalf("rendered nested block fixture missing %q:\n%s", want, stripped)
		}
	}
	for line := range strings.SplitSeq(stripped, "\n") {
		if width := xansi.StringWidth(line); width > options.WordWrap {
			t.Fatalf("rendered line width = %d, want <= %d: %q\n%s", width, options.WordWrap, line, stripped)
		}
	}

	assertLineIndent := func(contains string, want int) {
		t.Helper()
		for line := range strings.SplitSeq(stripped, "\n") {
			if strings.Contains(line, contains) {
				if got := leadingSpaceWidth(line); got != want {
					t.Fatalf("line %q indent = %d, want %d\n%s", contains, got, want, stripped)
				}
				return
			}
		}
		t.Fatalf("rendered nested block fixture missing line containing %q:\n%s", contains, stripped)
	}
	assertLineIndent("echo hi", 8)
	assertLineIndent("┼", 8)
	assertLineIndent("> Quote", 8)
}

func TestRendererBlockquoteFaintPreservesDescendantStyles(t *testing.T) {
	quoteIndent := uint(1)
	quoteToken := "│ "
	faint := true
	bold := true
	italic := true
	underline := true
	codeColor := "cyan"
	linkColor := "blue"
	codeBackground := "black"
	options := Options{
		WordWrap: 80,
		Styles: StyleConfig{
			BlockQuote: StyleBlock{
				StylePrimitive:   StylePrimitive{Faint: &faint},
				Indent:           &quoteIndent,
				IndentToken:      &quoteToken,
				IndentTokenStyle: &StylePrimitive{Faint: &faint},
			},
			Strong:   StylePrimitive{Bold: &bold},
			Emph:     StylePrimitive{Italic: &italic},
			Code:     StyleBlock{StylePrimitive: StylePrimitive{Color: &codeColor, BackgroundColor: &codeBackground}},
			Link:     StylePrimitive{Color: &linkColor, Underline: &underline},
			LinkText: StylePrimitive{Color: &linkColor},
		},
	}
	source := "> quote **bold** _emph_ `code` [link](https://example.com)"

	got := renderMarkdownForTest(t, source, options)
	stripped := xansi.Strip(got)
	if !strings.Contains(stripped, "│ quote bold emph code link https://example.com") {
		t.Fatalf("blockquote rendered unexpected text:\n%s", stripped)
	}
	if !strings.Contains(got, "\x1b[2m│ ") {
		t.Fatalf("blockquote prefix is not faint-styled:\n%q", got)
	}
	for _, want := range []string{"2", "1", "3", "4", "38", "48"} {
		if !containsSGRField(got, want) {
			t.Fatalf("blockquote render is missing SGR field %q:\n%q", want, got)
		}
	}
	if !strings.Contains(got, "\x1b]8;") {
		t.Fatalf("blockquote render lost hyperlink formatting:\n%q", got)
	}
}

func TestRendererNestedListBlocksHonorNonzeroListLevelIndent(t *testing.T) {
	indent := uint(2)
	codeMargin := uint(5)
	levelIndent := uint(2)
	tableMargin := uint(0)
	quoteIndent := uint(1)
	quoteToken := "> "
	options := Options{
		WordWrap: 80,
		Styles: StyleConfig{
			BlockQuote: StyleBlock{
				Indent:      &quoteIndent,
				IndentToken: &quoteToken,
			},
			List: StyleList{
				StyleBlock: StyleBlock{
					Indent: &indent,
				},
				LevelIndent: levelIndent,
			},
			Item: StylePrimitive{BlockPrefix: "- "},
			Task: StyleTask{
				Ticked:   "[x] ",
				Unticked: "[ ] ",
			},
			CodeBlock: StyleCodeBlock{
				StyleBlock: StyleBlock{
					Margin: &codeMargin,
				},
			},
			Table: StyleTable{
				StyleBlock: StyleBlock{
					Margin: &tableMargin,
				},
			},
		},
	}
	source := strings.Join([]string{
		"- [ ] Parent",
		"  - Child",
		"",
		"    ```sh",
		"    echo hi",
		"    ```",
		"",
		"    | A | B |",
		"    | - | - |",
		"    | x | y |",
		"",
		"    > Quote",
	}, "\n")

	got := renderMarkdownForTest(t, source, options)
	stripped := xansi.Strip(got)
	if !strings.Contains(stripped, "        - Child") {
		t.Fatalf("rendered child list did not honor level indent:\n%s", stripped)
	}
	for line := range strings.SplitSeq(stripped, "\n") {
		if width := xansi.StringWidth(line); width > options.WordWrap {
			t.Fatalf("rendered line width = %d, want <= %d: %q\n%s", width, options.WordWrap, line, stripped)
		}
	}

	assertLineIndent := func(contains string, want int) {
		t.Helper()
		for line := range strings.SplitSeq(stripped, "\n") {
			if strings.Contains(line, contains) {
				if got := leadingSpaceWidth(line); got != want {
					t.Fatalf("line %q indent = %d, want %d\n%s", contains, got, want, stripped)
				}
				return
			}
		}
		t.Fatalf("rendered nested block fixture missing line containing %q:\n%s", contains, stripped)
	}
	assertLineIndent("echo hi", 12)
	assertLineIndent("┼", 12)
	assertLineIndent("> Quote", 12)
}

func TestRendererCodeBlockLongLinesWrapInsideBlockIndent(t *testing.T) {
	margin := uint(2)
	background := "#272822"
	options := Options{
		WordWrap: 30,
		Styles: StyleConfig{
			CodeBlock: StyleCodeBlock{
				StyleBlock: StyleBlock{
					StylePrimitive: StylePrimitive{
						BackgroundColor: &background,
					},
					Margin: &margin,
				},
				Theme: "monokai",
			},
		},
	}
	source := "```python\nprint(\"" + strings.Repeat("x", 60) + "\")\n```"

	got := renderMarkdownForTest(t, source, options)
	stripped := xansi.Strip(got)
	nonBlank := 0
	for line := range strings.SplitSeq(stripped, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		nonBlank++
		if width := xansi.StringWidth(line); width > options.WordWrap {
			t.Fatalf("code block line width = %d, want <= %d: %q\n%s", width, options.WordWrap, line, stripped)
		}
		if !strings.HasPrefix(line, "  ") {
			t.Fatalf("wrapped code block line lost block indent: %q\n%s", line, stripped)
		}
	}
	if nonBlank < 2 {
		t.Fatalf("test did not produce wrapped code rows:\n%s", stripped)
	}
}

func TestRendererCodeBlockLongLinesHardWrap(t *testing.T) {
	options := Options{
		WordWrap: 20,
		Styles: StyleConfig{
			CodeBlock: StyleCodeBlock{
				Theme: "monokai",
			},
		},
	}
	source := "```sh\necho alpha beta gamma delta\n```"

	stripped := xansi.Strip(renderMarkdownForTest(t, source, options))
	for line := range strings.SplitSeq(stripped, "\n") {
		if strings.Contains(line, "echo alpha") {
			if got := strings.TrimRight(line, " "); got != "echo alpha beta gamm" {
				t.Fatalf("first code row = %q, want hard wrap:\n%s", got, stripped)
			}
			return
		}
	}
	t.Fatalf("rendered code is missing first row:\n%s", stripped)
}

func TestRendererCodeBlockExpandsTabsBeforeRendering(t *testing.T) {
	options := Options{
		WordWrap: 56,
		Styles: StyleConfig{
			CodeBlock: StyleCodeBlock{
				Theme: "monokai",
			},
		},
	}
	source := "```go\nfunc main() {\n\tfmt.Println(\"ok\")\n}\n```"

	stripped := xansi.Strip(renderMarkdownForTest(t, source, options))
	if strings.Contains(stripped, "\t") {
		t.Fatalf("rendered code block kept tab:\n%q", stripped)
	}
	if !strings.Contains(stripped, "    fmt.Println(\"ok\")") {
		t.Fatalf("rendered code block did not expand tab to spaces:\n%s", stripped)
	}
}

func TestCodeBlockLexerUsesPlainTextForEmptyLanguage(t *testing.T) {
	source := "package main\nfunc main() {\n    fmt.Println(1)\n}\n"
	for _, language := range []string{"", " \t "} {
		lexer := codeBlockLexer(language, source)
		if got := lexer.Config().Name; got != "plaintext" {
			t.Fatalf("codeBlockLexer(%q) = %q, want plaintext", language, got)
		}
	}
}

func TestRendererListCodeBlockAfterNestedListKeepsBackgroundPadding(t *testing.T) {
	background := "#272822"
	margin := uint(0)
	options := Options{
		WordWrap: 96,
		Styles: StyleConfig{
			CodeBlock: StyleCodeBlock{
				StyleBlock: StyleBlock{
					StylePrimitive: StylePrimitive{
						BackgroundColor: &background,
					},
					Margin: &margin,
				},
				Theme: "monokai",
			},
			Item:        StylePrimitive{BlockPrefix: "- "},
			Enumeration: StylePrimitive{BlockPrefix: ". "},
		},
	}
	source := strings.Join([]string{
		"2. Load tools and capabilities",
		"    - Bash tool for shell execution",
		"    - Read tool for file reading",
		"    - Write tool for file writing",
		"",
		"    ```go",
		"    registry := registry.New()",
		"    registry.Register(bash.New())",
		"    registry.Register(read.New())",
		"    registry.Register(write.New())",
		"    ```",
	}, "\n")

	got := renderMarkdownForTest(t, source, options)
	stripped := xansi.Strip(got)
	var line string
	for candidate := range strings.SplitSeq(stripped, "\n") {
		if strings.Contains(candidate, "registry := registry.New()") {
			line = candidate
			break
		}
	}
	if line == "" {
		t.Fatalf("rendered code block missing registry line:\n%s", stripped)
	}
	if got := leadingSpaceWidth(line); got != 3 {
		t.Fatalf("code block line indent = %d, want parent list content column:\n%s", got, stripped)
	}
	for rawLine := range strings.SplitSeq(got, "\n") {
		if !strings.Contains(xansi.Strip(rawLine), "registry") {
			continue
		}
		if strings.HasSuffix(rawLine, " ") {
			t.Fatalf("code block line has unpainted trailing spaces:\n%q", rawLine)
		}
		if width := xansi.StringWidth(rawLine); width != options.WordWrap {
			t.Fatalf("code block line width = %d, want %d:\n%s", width, options.WordWrap, stripped)
		}
	}
}

func TestRendererListBlockquoteCodeBlockKeepsBackgroundPadding(t *testing.T) {
	background := "#272822"
	margin := uint(0)
	quoteIndent := uint(1)
	quoteToken := "▌ "
	quoteColor := "magenta"
	options := Options{
		WordWrap: 50,
		Styles: StyleConfig{
			BlockQuote: StyleBlock{
				StylePrimitive: StylePrimitive{
					Color: &quoteColor,
				},
				Indent:      &quoteIndent,
				IndentToken: &quoteToken,
			},
			CodeBlock: StyleCodeBlock{
				StyleBlock: StyleBlock{
					StylePrimitive: StylePrimitive{
						BackgroundColor: &background,
					},
					Margin: &margin,
				},
				Theme: "monokai",
			},
			Item: StylePrimitive{BlockPrefix: "- "},
		},
	}
	source := strings.Join([]string{
		"- item",
		"",
		"  > quote",
		"  >",
		"  > ```python",
		"  > def x():",
		"  >     return 1",
		"  > ```",
	}, "\n")

	got := renderMarkdownForTest(t, source, options)
	rawLine := ""
	for line := range strings.SplitSeq(got, "\n") {
		if strings.Contains(xansi.Strip(line), "def x():") {
			rawLine = line
			break
		}
	}
	if rawLine == "" {
		t.Fatalf("rendered code block missing def line:\n%s", xansi.Strip(got))
	}
	const monokaiBackground = "\x1b[48;2;39;40;34m"
	index := strings.LastIndex(rawLine, monokaiBackground)
	if index < 0 {
		t.Fatalf("nested blockquote code line is missing code background:\n%q", rawLine)
	}
	if tail := rawLine[index+len(monokaiBackground):]; !strings.Contains(tail, strings.Repeat(" ", 10)) {
		t.Fatalf("nested blockquote code line lost background padding:\n%q", rawLine)
	}
}

func TestRendererBlockquoteNestedBlockElementsKeepPrefixes(t *testing.T) {
	background := "#272822"
	margin := uint(0)
	quoteIndent := uint(1)
	quoteToken := "│ "
	centerSeparator := "┼"
	columnSeparator := "│"
	rowSeparator := "─"
	options := Options{
		WordWrap: 80,
		Styles: StyleConfig{
			BlockQuote: StyleBlock{
				Indent:      &quoteIndent,
				IndentToken: &quoteToken,
			},
			CodeBlock: StyleCodeBlock{
				StyleBlock: StyleBlock{
					StylePrimitive: StylePrimitive{
						BackgroundColor: &background,
					},
					Margin: &margin,
				},
				Theme: "monokai",
			},
			Table: StyleTable{
				CenterSeparator: &centerSeparator,
				ColumnSeparator: &columnSeparator,
				RowSeparator:    &rowSeparator,
			},
			Item:        StylePrimitive{BlockPrefix: "- "},
			Enumeration: StylePrimitive{BlockPrefix: ". "},
		},
	}
	source := strings.Join([]string{
		"> | Left | Center | Right |",
		"> |:-----|:------:|------:|",
		"> | a    |   b    |     c |",
		">",
		"> ```go",
		"> func main() {",
		">     fmt.Println(\"hello from blockquote\")",
		"> }",
		"> ```",
		"",
		"1. Top-level ordered item.",
		"",
		"   > > Double-quoted inside the list item.",
		"   > >",
		"   > > ```python",
		"   > > def deep():",
		"   > >     return \"deeply nested\"",
		"   > > ```",
		"   > >",
		"   > > | Col1 | Col2 |",
		"   > > |------|------|",
		"   > > |  1   |  2   |",
		"   >",
		"   > Back to single-quote level inside list.",
	}, "\n")

	got := renderMarkdownForTest(t, source, options)
	stripped := xansi.Strip(got)
	for line := range strings.SplitSeq(stripped, "\n") {
		if width := xansi.StringWidth(line); width > options.WordWrap {
			t.Fatalf("blockquote child line width = %d, want <= %d: %q\n%s", width, options.WordWrap, line, stripped)
		}
	}

	var separators []string
	for line := range strings.SplitSeq(stripped, "\n") {
		if strings.Contains(line, "┼") {
			separators = append(separators, line)
		}
	}
	if len(separators) != 2 {
		t.Fatalf("table separator count = %d, want 2:\n%s", len(separators), stripped)
	}
	if !strings.HasPrefix(separators[0], "│ ") {
		t.Fatalf("top-level quoted table separator lost quote prefix:\n%s", stripped)
	}
	if !strings.HasPrefix(separators[1], "   │ │ ") {
		t.Fatalf("nested quoted table separator lost list/quote prefixes:\n%s", stripped)
	}
	for _, want := range []string{
		"│ func main()",
		"   │ │ def deep():",
		"   │ Back to single-quote level inside list.",
	} {
		if !strings.Contains(stripped, want) {
			t.Fatalf("blockquote child render missing %q:\n%s", want, stripped)
		}
	}

	const monokaiBackground = "\x1b[48;2;39;40;34m"
	rawLine := ""
	for line := range strings.SplitSeq(got, "\n") {
		if strings.Contains(xansi.Strip(line), "def deep():") {
			rawLine = line
			break
		}
	}
	if rawLine == "" {
		t.Fatalf("rendered code block missing def line:\n%s", stripped)
	}
	if !strings.Contains(rawLine, monokaiBackground) {
		t.Fatalf("nested quoted code line lost code background:\n%q", rawLine)
	}
}

func TestRendererListChildBlockPrefixIsOpaque(t *testing.T) {
	listIndent := uint(0)
	quoteIndent := uint(1)
	quoteToken := "> "
	options := Options{
		WordWrap: 40,
		Styles: StyleConfig{
			List: StyleList{
				StyleBlock: StyleBlock{
					Indent: &listIndent,
				},
			},
			BlockQuote: StyleBlock{
				StylePrimitive: StylePrimitive{
					BlockPrefix: "- ",
				},
				Indent:      &quoteIndent,
				IndentToken: &quoteToken,
			},
			Item:        StylePrimitive{BlockPrefix: "- "},
			Enumeration: StylePrimitive{BlockPrefix: ". "},
		},
	}
	source := strings.Join([]string{
		"1. parent",
		"",
		"   > quote",
		"",
		"   after blockquote text that should align to parent marker",
	}, "\n")

	stripped := xansi.Strip(renderMarkdownForTest(t, source, options))
	if strings.Contains(stripped, "glamour-list-opaque") {
		t.Fatalf("list child block prefix exposed opaque marker:\n%s", stripped)
	}
	for line := range strings.SplitSeq(stripped, "\n") {
		if !strings.Contains(line, "quote") {
			continue
		}
		if leadingSpaceWidth(line) < 3 {
			t.Fatalf("list child block prefix was not owned by parent list indent:\n%s", stripped)
		}
		return
	}
	t.Fatalf("rendered blockquote missing quote line:\n%s", stripped)
}

func TestRendererListTableAvoidsSilentRightEdgeClipping(t *testing.T) {
	options := listTableOptions(50)
	source := strings.Join([]string{
		"2. **Step 2: Convergence tests**",
		"",
		"   | Parameter  | Test range      | Chosen value |",
		"   |------------|-----------------|-------------:|",
		"   | ENCUT      | 400-800 eV      |       520 eV |",
		"   | KPOINTS    | 2x2x2 - 12x12x12 |      8x8x8  |",
		"   | SIGMA      | 0.01-0.2 eV     |       0.05 eV |",
	}, "\n")

	stripped := xansi.Strip(renderMarkdownForTest(t, source, options))
	for _, unwanted := range []string{"Chosen valu\n", "520 e\n", "8x8x\n", "0.05 e\n"} {
		if strings.Contains(stripped, unwanted) {
			t.Fatalf("list table silently clipped %q:\n%s", unwanted, stripped)
		}
	}
	for _, want := range []string{"Chosen value", "520 eV", "8x8x8", "12x12x12", "0.05 eV"} {
		if !strings.Contains(stripped, want) {
			t.Fatalf("list table render missing %q:\n%s", want, stripped)
		}
	}
}

func TestRendererListTableFooterLinksUseListContentWidth(t *testing.T) {
	options := listTableOptions(50)
	source := strings.Join([]string{
		"- item",
		"",
		"  | Name | Link |",
		"  | --- | --- |",
		"  | A | [very very long link label](https://example.com/abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxyz) |",
	}, "\n")

	stripped := xansi.Strip(renderMarkdownForTest(t, source, options))
	foundFooter := false
	for line := range strings.SplitSeq(stripped, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if width := xansi.StringWidth(line); width > options.WordWrap {
			t.Fatalf("list table footer/link line width = %d, want <= %d:\n%q\n%s", width, options.WordWrap, line, stripped)
		}
		if strings.Contains(line, "[1]:") {
			foundFooter = true
		}
		if strings.Contains(line, "…") && leadingSpaceWidth(line) < 2 {
			t.Fatalf("list table footer link wrapped outside the list indent:\n%s", stripped)
		}
	}
	if !foundFooter {
		t.Fatalf("rendered table footer link missing:\n%s", stripped)
	}
}

func TestOpaqueListRowEndsBeforeTrailingReset(t *testing.T) {
	const reset = "\x1b[0m"
	got := markListOpaqueLines("grid\n"+reset, 3) + "following prose"
	row, prose, _ := strings.Cut(got, "\n")
	if indent, content, ok := parseListOpaqueLine(row); !ok || indent != 3 || content != "grid" ||
		prose != reset+"following prose" {
		t.Errorf("unexpected marked rows: %q", got)
	}
}

func TestRendererWideListTablesDoNotInsertBlankRows(t *testing.T) {
	options := listTableOptions(120)
	source := strings.Join([]string{
		"- **MD Run #1 (NVT equilibration)**",
		"  ",
		"  | Phase | Steps | Ensemble |",
		"  |-------|-------|----------|",
		"  | Heat | 10000 | NVT |",
		"  | Equil | 50000 | NVT |",
		"  | Sample | 100000 | NVE |",
		"",
		"- **MD Run #2 (NPT production)**",
		"  ",
		"  | Phase | Steps | Ensemble |",
		"  |-------|-------|----------|",
		"  | Press | 50000 | NPT |",
		"  | Sample | 200000 | NPT |",
	}, "\n")

	stripped := xansi.Strip(renderMarkdownForTest(t, source, options))
	if strings.Contains(stripped, "Ensemble\n\n") {
		t.Fatalf("wide list table inserted a blank row between header and separator:\n%s", stripped)
	}
	for _, want := range []string{"Sample", "100000", "200000", "NVE", "NPT"} {
		if !strings.Contains(stripped, want) {
			t.Fatalf("wide list table render missing %q:\n%s", want, stripped)
		}
	}
}

func TestResolveRelativeURLPreservesReadableUnicode(t *testing.T) {
	for _, tc := range []struct {
		name    string
		baseURL string
		rel     string
		want    string
	}{
		{
			name: "relative dot path without base URL",
			rel:  "./md-img-cn/测试资源/中文图片/渲染测试图.png",
			want: "./md-img-cn/测试资源/中文图片/渲染测试图.png",
		},
		{
			name: "parent relative path without base URL",
			rel:  "../测试/说明.md",
			want: "../测试/说明.md",
		},
		{
			name: "bare relative path without base URL",
			rel:  "测试/说明.md",
			want: "测试/说明.md",
		},
		{
			name: "root absolute path without base URL",
			rel:  "/tmp/测试/说明.md",
			want: "/tmp/测试/说明.md",
		},
		{
			name: "relative path with spaces without base URL",
			rel:  "./测试 目录/图 1.png",
			want: "./测试 目录/图 1.png",
		},
		{
			name: "protocol relative URL without base URL",
			rel:  "//example.com/测试/图.png",
			want: "//example.com/测试/图.png",
		},
		{
			name: "query and fragment without base URL",
			rel:  "./docs/测试.md?k=值#中文章节",
			want: "./docs/测试.md?k=值#中文章节",
		},
		{
			name: "literal percent without base URL",
			rel:  "./报告100%.md",
			want: "./报告100%.md",
		},
		{
			name: "absolute URL with percent encoding preserved",
			rel:  "https://zh.wikipedia.org/wiki/%E6%B5%8B%E8%AF%95",
			want: "https://zh.wikipedia.org/wiki/%E6%B5%8B%E8%AF%95",
		},
		{
			name:    "relative Chinese path with base URL",
			baseURL: "https://example.com/文档/",
			rel:     "./测试资源/图.png",
			want:    "https://example.com/文档/测试资源/图.png",
		},
		{
			name:    "parent path query and fragment with base URL",
			baseURL: "https://example.com/文档/子目录/",
			rel:     "../测试/说明.md?k=a%2Bb#中文章节",
			want:    "https://example.com/文档/测试/说明.md?k=a%2Bb#中文章节",
		},
		{
			name:    "ASCII percent escapes kept with base URL",
			baseURL: "https://example.com/docs/",
			rel:     "a%20b/测试%25.png",
			want:    "https://example.com/docs/a%20b/测试%25.png",
		},
		{
			name:    "C1 control escape not unescaped with base URL",
			baseURL: "https://example.com/docs/",
			rel:     "bad/%C2%9B31m/测试.png",
			want:    "https://example.com/docs/bad/%C2%9B31m/测试.png",
		},
		{
			name:    "invalid UTF-8 escape not corrupted with base URL",
			baseURL: "https://example.com/docs/",
			rel:     "bad/%FF/测试.png",
			want:    "https://example.com/docs/bad/%FF/测试.png",
		},
		{
			name:    "absolute URL ignores base URL",
			baseURL: "https://example.com/docs/",
			rel:     "https://other.test/绝对/图.png",
			want:    "https://other.test/绝对/图.png",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := resolveRelativeURL(tc.baseURL, tc.rel); got != tc.want {
				t.Fatalf("resolveRelativeURL(%q, %q) = %q, want %q", tc.baseURL, tc.rel, got, tc.want)
			}
		})
	}
}

func TestRendererRelativeUnicodeLinksAndImagesDoNotPercentEncode(t *testing.T) {
	options := Options{
		WordWrap: 120,
		Styles: StyleConfig{
			ImageText: StylePrimitive{Format: "Image: {{.text}} →"},
		},
	}
	source := strings.Join([]string{
		"![中文路径本地图片](./md-img-cn/测试资源/中文图片/渲染测试图.png)",
		"",
		"[中文文档](./docs/测试说明.md)",
		"",
		"[上级文档](../测试/README.md)",
		"",
		"[绝对路径](/tmp/测试.txt)",
		"",
		"[带空格](<./测试 目录/说明.md>)",
		"",
		"[带锚点](./docs/测试.md#中文章节)",
		"",
		"[百分号](./报告100%.md)",
		"",
		"[纯锚点](#中文章节)",
		"",
		"[参考链接][ref]",
		"",
		"[ref]: ./参考/中文文档.md",
	}, "\n")

	stripped := xansi.Strip(renderMarkdownForTest(t, source, options))
	for _, want := range []string{
		"Image: 中文路径本地图片 → ./md-img-cn/测试资源/中文图片/渲染测试图.png",
		"中文文档 ./docs/测试说明.md",
		"上级文档 ../测试/README.md",
		"绝对路径 /tmp/测试.txt",
		"带空格 ./测试 目录/说明.md",
		"带锚点 ./docs/测试.md#中文章节",
		"百分号 ./报告100%.md",
		"参考链接 ./参考/中文文档.md",
	} {
		if !strings.Contains(stripped, want) {
			t.Fatalf("rendered output missing %q:\n%s", want, stripped)
		}
	}
	if strings.Contains(stripped, "#中文章节\n") || strings.Contains(stripped, "纯锚点 #中文章节") {
		t.Fatalf("anchor-only link unexpectedly rendered fragment:\n%s", stripped)
	}
	for _, unwanted := range []string{"%E6", "%E4", "%20"} {
		if strings.Contains(stripped, unwanted) {
			t.Fatalf("rendered output contains unexpected URL escape %q:\n%s", unwanted, stripped)
		}
	}
}

func TestRendererMarkdownImages(t *testing.T) {
	muted := "243"
	link := "39"
	underline := true
	options := Options{
		WordWrap: 120,
		Styles: StyleConfig{
			MarkdownImages: true,
			ImageText:      StylePrimitive{Color: &muted},
			Image:          StylePrimitive{Color: &link, Underline: &underline},
		},
	}

	source := strings.Join([]string{
		"![中文路径本地图片](./md-img-cn/测试资源/中文图片/渲染测试图.png)",
		"",
		"![](./md-img-cn/测试.png)",
		"",
		"![仅说明]()",
		"",
		"![]()",
		"",
		"见 ![参考图][img] 说明。",
		"",
		"[![徽章](./badges/测试.svg)](./docs/测试.md)",
		"",
		"[img]: ./md-img-cn/参考图.png",
	}, "\n")

	got := renderMarkdownForTest(t, source, options)
	stripped := xansi.Strip(got)
	for _, want := range []string{
		"![中文路径本地图片](./md-img-cn/测试资源/中文图片/渲染测试图.png)",
		"![](./md-img-cn/测试.png)",
		"![仅说明]()",
		"![]()",
		"见 ![参考图](./md-img-cn/参考图.png) 说明。",
		"![徽章](./badges/测试.svg) ./docs/测试.md",
	} {
		if !strings.Contains(stripped, want) {
			t.Fatalf("markdown image render missing %q:\n%s", want, stripped)
		}
	}
	if !strings.Contains(got, "\x1b[38;5;243m![") {
		t.Fatalf("markdown image alt delimiter missing muted style:\n%q", got)
	}
	if !strings.Contains(got, "\x1b[38;5;39;4m") {
		t.Fatalf("markdown image path missing link underline style:\n%q", got)
	}
	if !strings.Contains(got, "\x1b]8;") {
		t.Fatalf("markdown image missing OSC 8 hyperlink:\n%q", got)
	}
	if strings.Contains(stripped, "%E6") {
		t.Fatalf("markdown image path was percent-encoded:\n%s", stripped)
	}
}

func TestRendererMarkdownImagesInTable(t *testing.T) {
	muted := "243"
	link := "39"
	underline := true
	source := strings.Join([]string{
		"| 名称 | 图片 |",
		"| --- | --- |",
		"| 完整 | ![中文路径本地图片](./md-img-cn/测试资源/中文图片/渲染测试图.png) |",
		"| 空文本 | ![](./md-img-cn/测试.png) |",
	}, "\n")

	wide := xansi.Strip(renderMarkdownForTest(t, source, Options{
		WordWrap: 120,
		Styles: StyleConfig{
			MarkdownImages: true,
			ImageText:      StylePrimitive{Color: &muted},
			Image:          StylePrimitive{Color: &link, Underline: &underline},
		},
	}))
	for _, want := range []string{
		"![中文路径本地图片][1]",
		"![][2]",
		"[1]: ![中文路径本地图片](./md-img-cn/测试资源/中文图片/渲染测试图.png)",
		"[2]: ![](./md-img-cn/测试.png)",
	} {
		if !strings.Contains(wide, want) {
			t.Fatalf("table markdown image render missing %q:\n%s", want, wide)
		}
	}

	const narrowWidth = 44
	narrow := xansi.Strip(renderMarkdownForTest(t, source, Options{
		WordWrap: narrowWidth,
		Styles: StyleConfig{
			MarkdownImages: true,
			ImageText:      StylePrimitive{Color: &muted},
			Image:          StylePrimitive{Color: &link, Underline: &underline},
		},
	}))
	for line := range strings.SplitSeq(narrow, "\n") {
		if width := xansi.StringWidth(line); width > narrowWidth {
			t.Fatalf("narrow table markdown image line exceeds %d: %q\n%s", narrowWidth, line, narrow)
		}
	}
	if !strings.Contains(narrow, "…)") {
		t.Fatalf("narrow table footer image did not truncate cleanly:\n%s", narrow)
	}
}

func listTableOptions(width int) Options {
	return Options{
		WordWrap: width,
		Styles: StyleConfig{
			Item:        StylePrimitive{BlockPrefix: "• "},
			Enumeration: StylePrimitive{BlockPrefix: ". "},
			Task: StyleTask{
				Ticked:   "[x] ",
				Unticked: "[ ] ",
			},
		},
	}
}

func renderMarkdownForTest(t *testing.T, source string, options Options) string {
	t.Helper()

	md := goldmark.New(
		goldmark.WithExtensions(
			extension.GFM,
			extension.DefinitionList,
			emoji.Emoji,
		),
		goldmark.WithParserOptions(
			parser.WithAutoHeadingID(),
		),
	)

	ar := NewRenderer(options)
	md.SetRenderer(
		renderer.NewRenderer(
			renderer.WithNodeRenderers(util.Prioritized(ar, 1000))))

	var buf bytes.Buffer
	if err := md.Convert([]byte(source), &buf); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func containsSGRField(value, want string) bool {
	for {
		start := strings.Index(value, "\x1b[")
		if start < 0 {
			return false
		}
		value = value[start+2:]
		end := strings.IndexByte(value, 'm')
		if end < 0 {
			return false
		}
		for _, field := range strings.FieldsFunc(value[:end], func(r rune) bool {
			return r == ';' || r == ':'
		}) {
			if field == want {
				return true
			}
		}
		value = value[end+1:]
	}
}

func TestRendererIssues(t *testing.T) {
	files, err := filepath.Glob(issuesDir + "*.md")
	if err != nil {
		t.Fatal(err)
	}

	for _, f := range files {
		bn := strings.TrimSuffix(filepath.Base(f), ".md")
		t.Run(bn, func(t *testing.T) {
			in, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			b, err := os.ReadFile("../styles/dark.json")
			if err != nil {
				t.Fatal(err)
			}

			options := Options{
				WordWrap: 80,
			}
			err = json.Unmarshal(b, &options.Styles)
			if err != nil {
				t.Fatal(err)
			}
			if bn == "493" {
				tableWrap := false
				options.TableWrap = &tableWrap
			}

			md := goldmark.New(
				goldmark.WithExtensions(
					extension.GFM,
					extension.DefinitionList,
					emoji.Emoji,
				),
				goldmark.WithParserOptions(
					parser.WithAutoHeadingID(),
				),
			)

			ar := NewRenderer(options)
			md.SetRenderer(
				renderer.NewRenderer(
					renderer.WithNodeRenderers(util.Prioritized(ar, 1000))))

			var buf bytes.Buffer
			if err := md.Convert(in, &buf); err != nil {
				t.Error(err)
			}

			golden.RequireEqual(t, buf.Bytes())
		})
	}
}
