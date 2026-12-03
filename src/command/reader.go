package command

import (
	"strings"

	"main/src/text"
)

// Reader reads a command line word by word. Arguments read as much input as
// they need from it.
type Reader struct {
	input string
	pos   int
}

// NewReader returns a reader at the start of input.
func NewReader(input string) *Reader {
	return &Reader{input: input}
}

// AtEnd reports whether only whitespace is left.
func (r *Reader) AtEnd() bool {
	return strings.TrimSpace(r.input[r.pos:]) == ""
}

// PeekWord returns the next space-separated word without consuming it.
func (r *Reader) PeekWord() string {
	rest := strings.TrimLeft(r.input[r.pos:], " ")
	word, _, _ := strings.Cut(rest, " ")

	return word
}

// ReadWord consumes and returns the next space-separated word.
func (r *Reader) ReadWord() string {
	rest := r.input[r.pos:]
	trimmed := strings.TrimLeft(rest, " ")
	word, _, _ := strings.Cut(trimmed, " ")
	r.pos += len(rest) - len(trimmed) + len(word)

	return word
}

// ReadRest consumes and returns the rest of the line, without the spaces
// that separate it from what came before.
func (r *Reader) ReadRest() string {
	rest := strings.TrimLeft(r.input[r.pos:], " ")
	r.pos = len(r.input)

	return rest
}

// ReadQuotable consumes a word, or a phrase in double or single quotes
// in which a backslash escapes the quote or itself, like brigadier's
// readString. On failure it returns the message for whoever ran the command.
func (r *Reader) ReadQuotable() (string, *text.Component) {
	r.pos += len(r.input[r.pos:]) - len(strings.TrimLeft(r.input[r.pos:], " "))

	if r.pos == len(r.input) || (r.input[r.pos] != '"' && r.input[r.pos] != '\'') {
		return r.ReadWord(), nil
	}

	quote := r.input[r.pos]
	r.pos++

	var out strings.Builder

	for escaped := false; r.pos < len(r.input); r.pos++ {
		c := r.input[r.pos]

		switch {
		case escaped && (c == quote || c == '\\'):
			out.WriteByte(c)
			escaped = false
		case escaped:
			msg := text.Translatable("parsing.quote.escape", text.Text(string(c)))
			return "", &msg
		case c == '\\':
			escaped = true
		case c == quote:
			r.pos++
			return out.String(), nil
		default:
			out.WriteByte(c)
		}
	}

	msg := text.Translatable("parsing.quote.expected.end")

	return "", &msg
}
