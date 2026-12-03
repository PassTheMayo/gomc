package text

import "regexp"

// formattingCode matches a legacy formatting code: a section sign followed
// by the color or style it selects.
var formattingCode = regexp.MustCompile(`(?i)§[0-9A-FK-OR]`)

// StripFormatting removes legacy formatting codes from s, like vanilla's
// ChatFormatting.stripFormatting.
func StripFormatting(s string) string {
	return formattingCode.ReplaceAllString(s, "")
}
