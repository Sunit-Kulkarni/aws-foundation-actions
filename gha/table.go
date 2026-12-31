package gha

import "strings"

// Table is a table for a job's summary, built a row at a time. It is how a
// run says what it tried, what was expected and what happened.
type Table struct {
	header []string
	rows   [][]string
}

// NewTable returns a table with the given column headings.
func NewTable(header ...string) *Table {
	return &Table{header: header}
}

// Row adds a row. A row shorter than the header is filled with empty cells,
// and what is beyond the header's width is dropped.
func (t *Table) Row(cells ...string) {
	row := make([]string, len(t.header))
	copy(row, cells)
	t.rows = append(t.rows, row)
}

// Markdown returns the table. A cell can't break it: a bar and a line break
// inside one are written so that they stay inside it. A backslash is
// doubled first, or one that stood before a bar would undo the bar's own.
func (t *Table) Markdown() string {
	var b strings.Builder
	line := func(cells []string) {
		b.WriteString("|")
		for _, c := range cells {
			b.WriteString(" " + cell(c) + " |")
		}
		b.WriteString("\n")
	}
	line(t.header)
	rule := make([]string, len(t.header))
	for i := range rule {
		rule[i] = "---"
	}
	line(rule)
	for _, row := range t.rows {
		line(row)
	}
	return b.String()
}

func cell(text string) string {
	text = strings.ReplaceAll(strings.TrimSpace(text), "\r\n", "\n")
	return strings.NewReplacer(`\`, `\\`, "|", `\|`, "\n", "<br>", "\r", "<br>").Replace(text)
}
