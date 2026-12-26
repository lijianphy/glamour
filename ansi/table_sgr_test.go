package ansi

import (
	"strings"
	"testing"

	uv "github.com/charmbracelet/ultraviolet"
	xansi "github.com/charmbracelet/x/ansi"
)

func TestTableSGRSlimmingRulesAndCoalescedEmptyCells(t *testing.T) {
	primary := "#d4d4d4"
	muted := "#787c84"
	boldFalse := false
	colSep := "│"
	rowSep := "─"
	centerSep := "┼"

	options := Options{
		WordWrap: 48,
		Styles: StyleConfig{
			Document: StyleBlock{
				StylePrimitive: StylePrimitive{Color: &primary},
			},
			Table: StyleTable{
				FullGrid:        true,
				ColumnSeparator: &colSep,
				RowSeparator:    &rowSep,
				CenterSeparator: &centerSep,
				Border:          StylePrimitive{Color: &muted},
				Header:          StylePrimitive{Bold: &boldFalse},
			},
		},
	}

	source := strings.Join([]string{
		"| ColA | ColB | ColC | ColD |",
		"|:-----|:----:|-----:|------|",
		"| a | long wrapped description spanning lines | c | d |",
	}, "\n")

	got := renderMarkdownForTest(t, source, options)
	const borderSGR = "\x1b[38;2;120;124;132m"

	var ruleLines, continuationLines int
	for line := range strings.SplitSeq(got, "\n") {
		plain := strings.TrimSpace(xansi.Strip(line))
		if plain == "" {
			continue
		}
		if strings.HasPrefix(plain, "┌") || strings.HasPrefix(plain, "├") || strings.HasPrefix(plain, "└") {
			ruleLines++
			if c := strings.Count(line, borderSGR); c != 1 {
				t.Fatalf("rule line emitted %d border SGR sequences, want 1:\n%q", c, line)
			}
			continue
		}
		// Continuation row has only ColB populated while ColA, ColC, ColD are empty.
		if strings.Contains(plain, "spanning") || strings.Contains(plain, "lines") {
			continuationLines++
			// Only 2 border runs needed around the single populated column:
			// [│ ColA │ ] + ColB + [ │ ColC │ ColD │].
			if c := strings.Count(line, borderSGR); c != 2 {
				t.Fatalf("continuation line emitted %d border SGR sequences, want 2:\n%q", c, line)
			}
		}
		// No unstyled reset-then-space gap between border and adjacent cell content.
		if strings.Contains(line, "\x1b[m ") {
			t.Fatalf("row emitted unstyled space after reset:\n%q", line)
		}
	}
	if ruleLines != 3 {
		t.Fatalf("rule line count = %d, want 3:\n%s", ruleLines, xansi.Strip(got))
	}
	if continuationLines == 0 {
		t.Fatalf("test did not produce wrapped continuation lines:\n%s", xansi.Strip(got))
	}
}

func TestTableSGRPreservesVisibleSpaceAttrsOnSpaceSeparator(t *testing.T) {
	underline := true
	reverse := true
	spaceSep := " "
	rowSep := "─"
	centerSep := " "

	for _, tc := range []struct {
		name   string
		border StylePrimitive
		want   string
	}{
		{"underline", StylePrimitive{Underline: &underline}, "\x1b[4m \x1b[m"},
		{"reverse", StylePrimitive{Inverse: &reverse}, "\x1b[7m \x1b[m"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := renderMarkdownForTest(t, "| A | B |\n| - | - |\n| x | y |", Options{
				WordWrap: 24,
				Styles: StyleConfig{
					Table: StyleTable{
						ColumnSeparator: &spaceSep,
						RowSeparator:    &rowSep,
						CenterSeparator: &centerSep,
						Border:          tc.border,
					},
				},
			})
			if !strings.Contains(got, tc.want) {
				t.Fatalf("space separator lost %s border styling %q:\n%q", tc.name, tc.want, got)
			}
		})
	}
}

func TestTableSGRFallbackPreservesDistinctCellBackgroundAndAlignment(t *testing.T) {
	borderColor := "#787c84"
	cellBg := "#223344"
	colSep := "│"
	rowSep := "─"
	centerSep := "┼"
	margin := uint(1)

	options := Options{
		WordWrap: 46,
		Styles: StyleConfig{
			Table: StyleTable{
				StyleBlock: StyleBlock{
					Margin: &margin,
				},
				FullGrid:        true,
				ColumnSeparator: &colSep,
				RowSeparator:    &rowSep,
				CenterSeparator: &centerSep,
				Border:          StylePrimitive{Color: &borderColor},
				Cell:            StylePrimitive{BackgroundColor: &cellBg},
			},
		},
	}

	source := strings.Join([]string{
		"| Left | Center | Right |",
		"|:-----|:------:|------:|",
		"| a | b | c |",
	}, "\n")

	got := renderMarkdownForTest(t, source, options)
	if !strings.Contains(got, "\x1b[48;2;34;51;68m") {
		t.Fatalf("distinct cell background was lost:\n%q", got)
	}

	lines := strings.Split(strings.Trim(got, "\n"), "\n")
	sb := uv.NewScreenBuffer(46, len(lines))
	uv.NewStyledString(strings.Join(lines, "\n")).Draw(&sb, sb.Bounds())
	dataRow := -1
	for y, l := range lines {
		if strings.Contains(xansi.Strip(l), " a ") {
			dataRow = y
			break
		}
	}
	if dataRow < 0 {
		t.Fatalf("missing data row in:\n%s", xansi.Strip(got))
	}
	borderCell := sb.CellAt(0, dataRow)
	if borderCell == nil || borderCell.Content != "│" || borderCell.Style.Bg != nil {
		t.Fatalf("left border cell = %+v, want │ with nil Bg", borderCell)
	}
	var aPos, bPos, cPos int
	var seps []int
	for x := range sb.Width() {
		c := sb.CellAt(x, dataRow)
		if c == nil {
			continue
		}
		switch c.Content {
		case "│":
			seps = append(seps, x)
		case "a":
			aPos = x
			if c.Style.Bg == nil {
				t.Fatalf("cell content 'a' lost its distinct background: %+v", c)
			}
		case "b":
			bPos = x
		case "c":
			cPos = x
		}
	}
	if len(seps) != 4 {
		t.Fatalf("separators = %v, want 4", seps)
	}
	// Left-aligned 'a' sits near the left edge (margin 1 + padding 1 = 2 cells right of border).
	if got := aPos - seps[0]; got != 3 {
		t.Fatalf("left-aligned 'a' offset = %d, want 3 (row: %q)", got, xansi.Strip(lines[dataRow]))
	}
	// Center-aligned 'b' sits centered between seps[1] and seps[2] (odd remainder on right).
	centerLeft := bPos - seps[1] - 1
	centerRight := seps[2] - bPos - 1
	if centerRight-centerLeft != 0 && centerRight-centerLeft != 1 {
		t.Fatalf("center-aligned 'b' padding left=%d right=%d (row: %q)", centerLeft, centerRight, xansi.Strip(lines[dataRow]))
	}
	// Right-aligned 'c' sits near the right edge (margin 1 + padding 1 = 2 cells left of border).
	if got := seps[3] - cPos; got != 3 {
		t.Fatalf("right-aligned 'c' offset = %d, want 3 (row: %q)", got, xansi.Strip(lines[dataRow]))
	}
}

func TestTableSGRCoalescedAlignmentsHeaderBoldAndRecords(t *testing.T) {
	borderColor := "#787c84"
	docBg := "#102030"
	boldTrue := true
	faintTrue := true
	colSep := "│"
	rowSep := "─"
	centerSep := "┼"
	margin := uint(1)
	quoteIndent := uint(1)
	quoteToken := "│ "

	// 1. Coalesced table with Document.BackgroundColor, Table.Margin > 0,
	//    Table.Header.Bold = true, and all 4 alignments (including odd center gap).
	got := renderMarkdownForTest(t, strings.Join([]string{
		"| L | Center | R | N |",
		"|:--|:------:|--:|---|",
		"| a | x | c | d |",
	}, "\n"), Options{
		WordWrap: 48,
		Styles: StyleConfig{
			Document: StyleBlock{
				StylePrimitive: StylePrimitive{BackgroundColor: &docBg},
			},
			Table: StyleTable{
				StyleBlock: StyleBlock{
					Margin: &margin,
				},
				FullGrid:        true,
				ColumnSeparator: &colSep,
				RowSeparator:    &rowSep,
				CenterSeparator: &centerSep,
				Border:          StylePrimitive{Color: &borderColor},
				Header:          StylePrimitive{Bold: &boldTrue},
			},
		},
	})
	plainLines := strings.Split(strings.Trim(xansi.Strip(got), "\n"), "\n")
	rawLines := strings.Split(strings.Trim(got, "\n"), "\n")
	headerRow, dataRow := -1, -1
	for i, pl := range plainLines {
		if strings.Contains(pl, "Center") {
			headerRow = i
		}
		if strings.Contains(pl, " a ") {
			dataRow = i
		}
	}
	if headerRow < 0 || dataRow < 0 {
		t.Fatalf("missing header (%d) or data (%d) row:\n%s", headerRow, dataRow, xansi.Strip(got))
	}
	// Header row must keep bold styling and document background.
	if !containsSGRField(rawLines[headerRow], "1") {
		t.Fatalf("header row lost Bold SGR:\n%q", rawLines[headerRow])
	}
	// Verify every cell on the data row keeps Document.BackgroundColor (16,32,48).
	sb := uv.NewScreenBuffer(48, len(rawLines))
	uv.NewStyledString(strings.Join(rawLines, "\n")).Draw(&sb, sb.Bounds())
	for x := range xansi.StringWidth(plainLines[dataRow]) {
		c := sb.CellAt(x, dataRow)
		if c == nil || c.Style.Bg == nil {
			t.Fatalf("cell (%d,%d) lost Document.BackgroundColor: %+v", x, dataRow, c)
		}
	}
	// Verify Left, Center (odd gap -> remainder on right), Right alignments.
	dataPlain := plainLines[dataRow]
	parts := strings.Split(strings.Trim(dataPlain, "│"), "│")
	if len(parts) != 4 {
		t.Fatalf("expected 4 columns, got %q", dataPlain)
	}
	if !strings.HasPrefix(parts[0], "  a") {
		t.Fatalf("Left column misaligned: %q", parts[0])
	}
	cLeft := len(parts[1]) - len(strings.TrimLeft(parts[1], " "))
	cRight := len(parts[1]) - len(strings.TrimRight(parts[1], " "))
	if cRight-cLeft != 0 && cRight-cLeft != 1 {
		t.Fatalf("Center column misaligned (left=%d right=%d): %q", cLeft, cRight, parts[1])
	}
	if !strings.HasSuffix(parts[2], "c  ") {
		t.Fatalf("Right column misaligned: %q", parts[2])
	}

	// 2. Faint blockquote table keeps Faint SGR on cell content and borders.
	quoted := renderMarkdownForTest(t, "> | A | B |\n> | - | - |\n> | x | y |", Options{
		WordWrap: 40,
		Styles: StyleConfig{
			BlockQuote: StyleBlock{
				StylePrimitive:   StylePrimitive{Faint: &faintTrue},
				Indent:           &quoteIndent,
				IndentToken:      &quoteToken,
				IndentTokenStyle: &StylePrimitive{Faint: &faintTrue},
			},
			Table: StyleTable{
				FullGrid:        true,
				ColumnSeparator: &colSep,
				RowSeparator:    &rowSep,
				CenterSeparator: &centerSep,
				Border:          StylePrimitive{Color: &borderColor},
			},
		},
	})
	if !containsSGRField(quoted, "2") {
		t.Fatalf("faint blockquote table lost Faint SGR:\n%q", quoted)
	}

	// 3. Narrow paintRecords fallback (width 8 leaves budget < 2 for a 2-col
	//    FullGrid table) keeps border styling and wrapped record shape.
	records := renderMarkdownForTest(t, "| H | I |\n| --- | --- |\n| val1 | val2 |", Options{
		WordWrap: 8,
		Styles: StyleConfig{
			Table: StyleTable{
				FullGrid:        true,
				ColumnSeparator: &colSep,
				RowSeparator:    &rowSep,
				CenterSeparator: &centerSep,
				Border:          StylePrimitive{Color: &borderColor},
			},
		},
	})
	if strings.Contains(xansi.Strip(records), "┌") {
		t.Fatalf("width 8 did not fall back to paintRecords:\n%s", xansi.Strip(records))
	}
	if !strings.Contains(records, "\x1b[38;2;120;124;132m │ \x1b[m") || !strings.Contains(xansi.Strip(records), "val1") {
		t.Fatalf("narrow paintRecords fallback corrupted output:\n%q", records)
	}
}
