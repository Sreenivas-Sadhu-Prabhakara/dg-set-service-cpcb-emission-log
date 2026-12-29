package dgset

import (
	"fmt"
	"strings"
)

// This is the one place a typed number is read, so a comma is understood the
// same way everywhere and a figure the tool writes back into a form reads back
// through the very same parser. A hand-held number like a fifty-thousand-hour
// meter reading is written "50,000" or "50000" or, in India, "50,000" either
// way; "5,0000" is a slip and must be refused, not silently turned into a
// different number.
//
// A comma is accepted ONLY as a well-formed thousands separator, in the Indian
// grouping (the first group of three from the right, then groups of two:
// 1,00,000) or the international grouping (groups of three: 100,000). Anything
// else — a decimal comma, a misplaced group — is refused with a message that
// repeats what was typed. The tool itself always writes figures back ungrouped,
// which both groupings accept.

// ParseIntGrouped reads a non-negative whole number that may carry thousands
// grouping. It refuses a decimal point, a sign and any malformed grouping.
func ParseIntGrouped(raw string) (int, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, nil
	}
	if strings.ContainsAny(s, ".+-") {
		return 0, fmt.Errorf("%q is not a whole number", raw)
	}
	digits, err := ungroup(s)
	if err != nil {
		return 0, err
	}
	var n int
	for _, r := range digits {
		n = n*10 + int(r-'0')
		if n > MaxHourMeter*100 { // a generous upper guard against an absurd paste
			return 0, fmt.Errorf("%q is too large a number for this tool", raw)
		}
	}
	return n, nil
}

// ParseCentiL reads a quantity of litres that may carry thousands grouping and
// up to two decimal places, and returns it in centilitres (hundredths of a
// litre) so no binary float ever touches a fuel figure. "1,234.50" and
// "1234.5" both return 123450.
func ParseCentiL(raw string) (int, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, nil
	}
	if strings.ContainsAny(s, "+-") {
		return 0, fmt.Errorf("%q is not a quantity of litres", raw)
	}
	whole, frac, hasDot := s, "", false
	if i := strings.IndexByte(s, '.'); i >= 0 {
		if strings.IndexByte(s[i+1:], '.') >= 0 {
			return 0, fmt.Errorf("%q has more than one decimal point", raw)
		}
		whole, frac, hasDot = s[:i], s[i+1:], true
	}
	if hasDot && (frac == "" || whole == "") {
		return 0, fmt.Errorf("%q is not a quantity of litres", raw)
	}
	wholeDigits, err := ungroup(whole)
	if err != nil {
		return 0, err
	}
	// Pad or refuse the fractional part to exactly two places.
	for _, r := range frac {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("%q is not a quantity of litres", raw)
		}
	}
	switch len(frac) {
	case 0:
		frac = "00"
	case 1:
		frac = frac + "0"
	case 2:
	default:
		return 0, fmt.Errorf("%q has more than two decimal places; litres are kept to 0.01", raw)
	}
	var n int
	for _, r := range wholeDigits + frac {
		n = n*10 + int(r-'0')
		if n > MaxFuelCentiL {
			return 0, fmt.Errorf("%q is too large a quantity for this tool", raw)
		}
	}
	return n, nil
}

// FormatCentiL writes a centilitre count back as plain ungrouped litres with
// two decimals, which is what the tool pre-fills into an input and what
// ParseCentiL reads straight back.
func FormatCentiL(cL int) string {
	if cL < 0 {
		cL = 0
	}
	return fmt.Sprintf("%d.%02d", cL/100, cL%100)
}

// ungroup strips thousands separators from a string of digits, refusing any
// grouping that is not well formed in either the Indian or the international
// style. A string with no comma passes straight through after a digit check.
func ungroup(s string) (string, error) {
	if s == "" {
		return "", fmt.Errorf("an empty number")
	}
	if !strings.Contains(s, ",") {
		for _, r := range s {
			if r < '0' || r > '9' {
				return "", fmt.Errorf("%q is not a number", s)
			}
		}
		return s, nil
	}
	parts := strings.Split(s, ",")
	// The first group is 1 to 3 digits; the last group is exactly 3 digits; any
	// middle group is exactly 2 digits (Indian) or exactly 3 (international),
	// and the style must be consistent across the middle groups.
	if len(parts) < 2 {
		return "", fmt.Errorf("%q is not grouped correctly", s)
	}
	first := parts[0]
	if len(first) < 1 || len(first) > 3 {
		return "", fmt.Errorf("%q is not grouped correctly", s)
	}
	last := parts[len(parts)-1]
	if len(last) != 3 {
		return "", fmt.Errorf("%q is not grouped correctly", s)
	}
	middles := parts[1 : len(parts)-1]
	style := 0 // 0 unknown, 2 Indian, 3 international
	for _, m := range middles {
		switch len(m) {
		case 2:
			if style == 3 {
				return "", fmt.Errorf("%q mixes grouping styles", s)
			}
			style = 2
		case 3:
			if style == 2 {
				return "", fmt.Errorf("%q mixes grouping styles", s)
			}
			style = 3
		default:
			return "", fmt.Errorf("%q is not grouped correctly", s)
		}
	}
	joined := strings.Join(parts, "")
	for _, r := range joined {
		if r < '0' || r > '9' {
			return "", fmt.Errorf("%q is not a number", s)
		}
	}
	return joined, nil
}
