package control_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var moving = regexp.MustCompile(`\b(transition|animation)\s*:|@keyframes`)

// Motion must sit inside the prefers-reduced-motion block, so it switches off
// for people who ask for less of it.
func TestStyle_MotionRespectsReducedMotion(t *testing.T) {
	t.Parallel()

	data, err := os.ReadFile(filepath.Join("ui", "static", "style.css"))
	if err != nil {
		t.Fatal(err)
	}
	css := string(data)
	const block = "@media (prefers-reduced-motion: no-preference) {"
	start := strings.Index(css, block)
	if start < 0 {
		t.Fatal("style.css has no reduced-motion block")
	}
	end := closingBrace(css, start+len(block)-1)
	if end < 0 {
		t.Fatal("the reduced-motion block isn't closed")
	}
	outside := css[:start] + css[end+1:]
	if loc := moving.FindStringIndex(outside); loc != nil {
		at := loc[0]
		if at >= start {
			at += end + 1 - start
		}
		line := strings.Count(css[:at], "\n") + 1
		t.Errorf("style.css line %d animates outside the prefers-reduced-motion block: %q", line, outside[loc[0]:min(len(outside), loc[0]+40)])
	}
}

// closingBrace returns the index of the brace that closes the one at open.
func closingBrace(s string, open int) int {
	depth := 0
	for i := open; i < len(s); i++ {
		switch s[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}
