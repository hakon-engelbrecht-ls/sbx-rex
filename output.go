package main

import (
	"fmt"
	"os"
	"strings"
	"unicode/utf8"
)

// jfield/jobj keep insertion order so the encoder can mirror json.dumps.
type jfield struct {
	key string
	val any
}

type jobj []jfield

// encodeJSON writes stable JSON: insertion order, compact separators when
// indent is negative, two-space indentation otherwise, and ASCII escaping.
func encodeJSON(v any, indent int) string {
	switch t := v.(type) {
	case nil:
		return "null"
	case string:
		return jsonQuote(t)
	case bool:
		if t {
			return "true"
		}
		return "false"
	case int:
		return fmt.Sprintf("%d", t)
	case jobj:
		if len(t) == 0 {
			return "{}"
		}
		var b strings.Builder
		b.WriteByte('{')
		for i, field := range t {
			writeItemPrefix(&b, i, indent)
			b.WriteString(jsonQuote(field.key))
			b.WriteString(": ")
			b.WriteString(encodeJSON(field.val, nestedIndent(indent)))
		}
		writeClose(&b, indent)
		b.WriteByte('}')
		return b.String()
	case []any:
		if len(t) == 0 {
			return "[]"
		}
		var b strings.Builder
		b.WriteByte('[')
		for i, item := range t {
			writeItemPrefix(&b, i, indent)
			b.WriteString(encodeJSON(item, nestedIndent(indent)))
		}
		writeClose(&b, indent)
		b.WriteByte(']')
		return b.String()
	}
	return "null"
}

func nestedIndent(indent int) int {
	if indent < 0 {
		return indent
	}
	return indent + 2
}

func writeItemPrefix(b *strings.Builder, index, indent int) {
	if index > 0 {
		b.WriteByte(',')
	}
	if indent < 0 {
		if index > 0 {
			b.WriteByte(' ')
		}
		return
	}
	b.WriteByte('\n')
	b.WriteString(strings.Repeat(" ", indent+2))
}

func writeClose(b *strings.Builder, indent int) {
	if indent < 0 {
		return
	}
	b.WriteByte('\n')
	b.WriteString(strings.Repeat(" ", indent))
}

func jsonQuote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		default:
			switch {
			case r < 0x20:
				fmt.Fprintf(&b, `\u%04x`, r)
			case r < 0x7f:
				b.WriteRune(r)
			case r > 0xffff:
				code := r - 0x10000
				fmt.Fprintf(&b, `\u%04x\u%04x`, 0xd800+(code>>10), 0xdc00+(code&0x3ff))
			default:
				fmt.Fprintf(&b, `\u%04x`, r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

func strOrNil(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

// printTable writes the ls table: two spaces between columns, cells left
// padded to their column width, trailing whitespace stripped.
func printTable(header [5]string, rows [][5]string) {
	widths := [5]int{}
	widthsOf := func(cells [5]string) {
		for i, cell := range cells {
			if n := utf8.RuneCountInString(cell); n > widths[i] {
				widths[i] = n
			}
		}
	}
	widthsOf(header)
	for _, row := range rows {
		widthsOf(row)
	}
	write := func(cells [5]string) {
		parts := make([]string, len(cells))
		for i, cell := range cells {
			pad := widths[i] - utf8.RuneCountInString(cell)
			if pad < 0 {
				pad = 0
			}
			parts[i] = cell + strings.Repeat(" ", pad)
		}
		fmt.Fprintln(os.Stdout, strings.TrimRight(strings.Join(parts, "  "), " \t\n\r"))
	}
	write(header)
	for _, row := range rows {
		write(row)
	}
}
