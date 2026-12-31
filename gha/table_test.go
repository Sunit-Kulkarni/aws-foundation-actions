package gha

import (
	"strings"
	"testing"
)

func TestTable(t *testing.T) {
	table := NewTable("Tried", "Expected", "Got")
	table.Row("a cluster by its name", "allowed", "allowed")
	table.Row("a cluster of another name", "refused")
	table.Row("one", "two", "three", "dropped")
	want := "| Tried | Expected | Got |\n" +
		"| --- | --- | --- |\n" +
		"| a cluster by its name | allowed | allowed |\n" +
		"| a cluster of another name | refused |  |\n" +
		"| one | two | three |\n"
	if got := table.Markdown(); got != want {
		t.Errorf("table =\n%s\nwant\n%s", got, want)
	}
}

// A cell holds text from outside, such as AWS's reason for a refusal. A bar
// or a line break in it must not make a new cell or a new row.
func TestACellCantBreakTheTable(t *testing.T) {
	table := NewTable("Tried", "Got")
	table.Row("a | b", " first\r\nsecond\nthird ")
	want := "| Tried | Got |\n| --- | --- |\n| a \\| b | first<br>second<br>third |\n"
	if got := table.Markdown(); got != want {
		t.Errorf("table = %q, want %q", got, want)
	}
}

// Markdown reads two backslashes as one backslash, and a backslash before a
// bar as the bar itself. So a cell that already holds a backslash before a
// bar needs three before it, or the bar would end the cell.
func TestABackslashCantUndoABarsEscape(t *testing.T) {
	for in, want := range map[string]string{
		`a \| b`:      `a \\\| b`,
		`a \\| b`:     `a \\\\\| b`,
		`C:\temp`:     `C:\\temp`,
		`ends with \`: `ends with \\`,
		`\`:           `\\`,
	} {
		table := NewTable("Got")
		table.Row(in)
		if got, wantTable := table.Markdown(), "| Got |\n| --- |\n| "+want+" |\n"; got != wantTable {
			t.Errorf("a cell %q is written %q, want %q", in, got, wantTable)
		}
		// Every bar that isn't the table's own has an odd number of
		// backslashes before it.
		inner := strings.TrimSuffix(strings.TrimPrefix(strings.Split(table.Markdown(), "\n")[2], "| "), " |")
		for i, c := range inner {
			if c != '|' {
				continue
			}
			slashes := len(inner[:i]) - len(strings.TrimRight(inner[:i], `\`))
			if slashes%2 == 0 {
				t.Errorf("in %q the bar at %d has %d backslashes before it", inner, i, slashes)
			}
		}
	}
}

func TestAnEmptyTableIsItsHeader(t *testing.T) {
	if got, want := NewTable("Tried").Markdown(), "| Tried |\n| --- |\n"; got != want {
		t.Errorf("table = %q, want %q", got, want)
	}
}
