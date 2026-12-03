package text

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// en_us.json holds the English translations of the messages the server
// sends, from vanilla's language file, so logs and remote consoles can show
// them as text.
//
//go:embed en_us.json
var englishJSON []byte

var english = sync.OnceValue(func() map[string]string {
	var m map[string]string

	if err := json.Unmarshal(englishJSON, &m); err != nil {
		panic(fmt.Errorf("text: decoding en_us.json: %w", err))
	}

	return m
})

// formatSpecifier matches an argument in a translation, like vanilla's
// TranslatableContents.FORMAT_PATTERN: %s, %1$s or %%.
var formatSpecifier = regexp.MustCompile(`%(?:(\d+)\$)?([A-Za-z%]|$)`)

// translate returns the English translation of key with its arguments, like
// vanilla's TranslatableContents.decompose. Keys without a translation stay
// as they are, and translations with arguments that don't fit are shown
// without them.
func translate(key string, args []Component) string {
	template, ok := english()[key]

	if !ok {
		return key
	}

	var out strings.Builder
	next, last := 0, 0

	for _, m := range formatSpecifier.FindAllStringSubmatchIndex(template, -1) {
		literal := template[last:m[0]]

		if strings.Contains(literal, "%") {
			return template
		}

		out.WriteString(literal)

		switch typ := template[m[4]:m[5]]; {
		case template[m[0]:m[1]] == "%%":
			out.WriteByte('%')
		case typ == "s":
			index := next

			if m[2] >= 0 {
				n, _ := strconv.Atoi(template[m[2]:m[3]])
				index = n - 1
			} else {
				next++
			}

			if index < 0 || index >= len(args) {
				return template
			}

			out.WriteString(args[index].PlainText())
		default:
			return template
		}

		last = m[1]
	}

	rest := template[last:]

	if strings.Contains(rest, "%") {
		return template
	}

	out.WriteString(rest)

	return out.String()
}
