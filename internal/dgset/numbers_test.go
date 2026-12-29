package dgset

import "testing"

func TestParseIntGrouped(t *testing.T) {
	cases := []struct {
		in      string
		want    int
		wantErr bool
	}{
		{"", 0, false},
		{"50000", 50000, false},
		{"50,000", 50000, false},      // international grouping
		{"1,00,000", 100000, false},   // Indian grouping
		{"12,34,567", 1234567, false}, // Indian grouping, longer
		{"1,234,567", 1234567, false}, // international grouping, longer
		{" 800 ", 800, false},         // surrounding space trimmed
		{"0", 0, false},
		{"5,0000", 0, true},    // misplaced group — a slip, must be refused
		{"50,00", 0, true},     // last group not three digits
		{"1,2,3", 0, true},     // malformed
		{"50.000", 0, true},    // a decimal is not a whole number
		{"1,00,00,0", 0, true}, // trailing malformed group
		{"-5", 0, true},        // negative refused
		{"12,345,67", 0, true}, // last group two digits
		{"abc", 0, true},
		{"1,00,000x", 0, true},
	}
	for _, c := range cases {
		got, err := ParseIntGrouped(c.in)
		if c.wantErr {
			if err == nil {
				t.Errorf("ParseIntGrouped(%q) = %d, wanted an error", c.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseIntGrouped(%q) errored: %v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("ParseIntGrouped(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestParseCentiL(t *testing.T) {
	cases := []struct {
		in      string
		want    int
		wantErr bool
	}{
		{"", 0, false},
		{"1234.50", 123450, false},
		{"1234.5", 123450, false},
		{"1234", 123400, false},
		{"1,234.50", 123450, false},      // grouped
		{"1,00,000.25", 10000025, false}, // Indian grouping with decimals
		{"0.01", 1, false},
		{"80,50", 0, true},    // a decimal comma, NOT eight thousand and fifty
		{"1.2.3", 0, true},    // two decimal points
		{"1234.567", 0, true}, // more than two decimals
		{"-5.00", 0, true},
		{".5", 0, true},        // no whole part
		{"5.", 0, true},        // no fractional part after the dot
		{"5,0000.00", 0, true}, // misplaced group
	}
	for _, c := range cases {
		got, err := ParseCentiL(c.in)
		if c.wantErr {
			if err == nil {
				t.Errorf("ParseCentiL(%q) = %d, wanted an error", c.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseCentiL(%q) errored: %v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("ParseCentiL(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

// TestRoundTrip is the trap from 28 December: a figure the tool writes into a
// form must read straight back through the same parser. The tool pre-fills
// ungrouped, so every value it emits must parse.
func TestRoundTrip(t *testing.T) {
	for _, hours := range []int{0, 7, 500, 50000, 1234567} {
		back, err := ParseIntGrouped(itoa(hours))
		if err != nil || back != hours {
			t.Errorf("hours %d round-tripped to %d (err %v)", hours, back, err)
		}
	}
	for _, cL := range []int{0, 1, 50, 123450, 10000025} {
		s := FormatCentiL(cL)
		back, err := ParseCentiL(s)
		if err != nil || back != cL {
			t.Errorf("centilitres %d formatted as %q round-tripped to %d (err %v)", cL, s, back, err)
		}
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
