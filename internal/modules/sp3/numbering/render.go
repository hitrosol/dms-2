// Package numbering renders document numbers from a workspace-configured
// pattern and allocates the per-(workspace, type, year) counter inside a
// transition transaction.
//
// Supported placeholders:
//
//	{TYPE}   doc type lowercased: sop | kebijakan | juknis
//	{DEPT}   workspace.dept_code (empty string if not set)
//	{YYYY}   4-digit year
//	{MM}     2-digit month (zero-padded)
//	{N}      counter, no padding
//	{NN}     counter, 2-digit zero-padded
//	{NNN}    counter, 3-digit zero-padded
//	{NNNN}   counter, 4-digit zero-padded
package numbering

import (
	"fmt"
	"regexp"
	"strings"
)

// Render substitutes placeholders in pattern with the given values. Unknown
// placeholders are left as-is so a typo in the pattern is visible to the user
// rather than silently dropped. {TYPE} is upper-cased to match the typical
// SP3 document numbering convention (SOP/HRD/2026/001, not sop/HRD/2026/001).
func Render(pattern, docType, deptCode string, year, month, counter int) string {
	r := strings.NewReplacer(
		"{TYPE}", strings.ToUpper(docType),
		"{DEPT}", deptCode,
		"{YYYY}", fmt.Sprintf("%04d", year),
		"{MM}", fmt.Sprintf("%02d", month),
		"{NNNN}", fmt.Sprintf("%04d", counter),
		"{NNN}", fmt.Sprintf("%03d", counter),
		"{NN}", fmt.Sprintf("%02d", counter),
		"{N}", fmt.Sprintf("%d", counter),
	)
	out := r.Replace(pattern)
	// Collapse double separators that arise from empty {DEPT} so a pattern
	// like "{TYPE}/{DEPT}/{YYYY}/{NNN}" with dept_code="" renders as
	// "SOP/2026/001" instead of "SOP//2026/001". Trim leading/trailing too.
	out = collapseSep(out, '/')
	out = collapseSep(out, '-')
	out = strings.Trim(out, "/-")
	return out
}

func collapseSep(s string, sep byte) string {
	target := string([]byte{sep, sep})
	for strings.Contains(s, target) {
		s = strings.ReplaceAll(s, target, string([]byte{sep}))
	}
	return s
}

// patternRE is permissive — pattern editing UI uses ValidatePattern to flag
// unknown placeholders. Validation is enforced at the API boundary, not on
// every render call.
var placeholderRE = regexp.MustCompile(`\{[A-Z]+\}`)

// Known placeholder tokens used by ValidatePattern.
var knownPlaceholders = map[string]struct{}{
	"{TYPE}": {}, "{DEPT}": {}, "{YYYY}": {}, "{MM}": {},
	"{N}": {}, "{NN}": {}, "{NNN}": {}, "{NNNN}": {},
}

// ValidatePattern returns nil if every placeholder in pattern is recognized.
// Empty pattern is invalid. Pattern must contain at least one of the counter
// placeholders so that successive numbers actually differ.
func ValidatePattern(pattern string) error {
	if strings.TrimSpace(pattern) == "" {
		return fmt.Errorf("pattern: empty")
	}
	tokens := placeholderRE.FindAllString(pattern, -1)
	for _, t := range tokens {
		if _, ok := knownPlaceholders[t]; !ok {
			return fmt.Errorf("pattern: unknown placeholder %s", t)
		}
	}
	hasCounter := false
	for _, c := range []string{"{N}", "{NN}", "{NNN}", "{NNNN}"} {
		if strings.Contains(pattern, c) {
			hasCounter = true
			break
		}
	}
	if !hasCounter {
		return fmt.Errorf("pattern: must contain a counter placeholder ({N}, {NN}, {NNN}, or {NNNN})")
	}
	return nil
}
