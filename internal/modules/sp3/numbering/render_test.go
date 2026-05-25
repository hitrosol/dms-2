package numbering

import "testing"

func TestRender(t *testing.T) {
	cases := []struct {
		name, pattern, docType, dept string
		year, month, counter         int
		want                         string
	}{
		{"basic", "{TYPE}/{YYYY}/{NNN}", "sop", "", 2026, 5, 1, "sop/2026/001"},
		{"with_dept", "{TYPE}/{DEPT}/{YYYY}/{NNN}", "kebijakan", "HRD", 2026, 5, 42, "kebijakan/HRD/2026/042"},
		{"empty_dept_collapses_slash", "{TYPE}/{DEPT}/{YYYY}/{NNN}", "sop", "", 2026, 5, 1, "sop/2026/001"},
		{"counter_padding_NNNN", "{NNNN}", "sop", "", 2026, 5, 7, "0007"},
		{"counter_no_padding_N", "X{N}", "sop", "", 2026, 5, 12, "X12"},
		{"month_placeholder", "{TYPE}-{YYYY}{MM}-{NNN}", "juknis", "", 2026, 3, 5, "juknis-202603-005"},
		{"unknown_left_intact", "{TYPE}/{FOO}/{NNN}", "sop", "", 2026, 5, 1, "sop/{FOO}/001"},
		{"dash_separator_collapse", "{TYPE}-{DEPT}-{YYYY}-{NNN}", "sop", "", 2026, 5, 1, "sop-2026-001"},
		{"leading_trailing_trim", "/{TYPE}/{DEPT}/{NNN}/", "sop", "", 2026, 5, 1, "sop/001"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Render(c.pattern, c.docType, c.dept, c.year, c.month, c.counter)
			if got != c.want {
				t.Fatalf("Render(%q, %q, %q, %d, %d, %d) = %q; want %q",
					c.pattern, c.docType, c.dept, c.year, c.month, c.counter, got, c.want)
			}
		})
	}
}

func TestValidatePattern(t *testing.T) {
	ok := []string{
		"{TYPE}/{YYYY}/{NNN}",
		"{N}",
		"{TYPE}-{DEPT}-{YYYY}{MM}-{NNNN}",
	}
	for _, p := range ok {
		if err := ValidatePattern(p); err != nil {
			t.Errorf("ValidatePattern(%q) unexpected err: %v", p, err)
		}
	}
	bad := []string{
		"",
		"   ",
		"{TYPE}/{YYYY}",             // missing counter
		"{TYPE}/{BOGUS}/{NNN}",      // unknown placeholder
		"{TYPE}/{DEPT}/{YYYY}/{ZZ}", // unknown {ZZ}
	}
	for _, p := range bad {
		if err := ValidatePattern(p); err == nil {
			t.Errorf("ValidatePattern(%q) expected err, got nil", p)
		}
	}
}
