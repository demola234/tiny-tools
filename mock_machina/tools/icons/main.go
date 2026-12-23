// Command icons builds the dashboard's icon sprite from a pinned
// lucide-static release: just icons 0.460.0
//
// It reads the icon names in internal/control/ui/icons.txt, downloads each
// one, and writes internal/control/ui/icons.html (one hidden <svg> with a
// <symbol> per icon, as a template the layout includes once) and
// ICONS-LICENSE next to it.
package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const base = "https://unpkg.com/lucide-static@"

var (
	opening = regexp.MustCompile(`(?s)<svg\b[^>]*>`)
	comment = regexp.MustCompile(`(?s)<!--.*?-->`)
	space   = regexp.MustCompile(`>\s+<`)
	name    = regexp.MustCompile(`^[a-z0-9-]+$`)
)

func main() {
	version := flag.String("version", "", "lucide-static version, like 0.460.0")
	dir := flag.String("dir", "internal/control/ui", "folder with icons.txt; the sprite is written here")
	flag.Parse()
	if err := run(*version, *dir); err != nil {
		fmt.Fprintln(os.Stderr, "icons:", err)
		os.Exit(1)
	}
}

func run(version, dir string) error {
	if version == "" {
		return errors.New("pass -version")
	}
	names, err := readNames(filepath.Join(dir, "icons.txt"))
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 30 * time.Second}
	var sprite bytes.Buffer
	// SVG ignores the hidden attribute, so the sprite is sized to nothing and
	// taken out of the flow; .sprite in style.css does the rest.
	sprite.WriteString("{{define \"icons\"}}<svg xmlns=\"http://www.w3.org/2000/svg\" class=\"sprite\" width=\"0\" height=\"0\" aria-hidden=\"true\" focusable=\"false\">")
	sum := sha256.New()
	for _, n := range names {
		body, err := fetch(client, base+version+"/icons/"+n+".svg")
		if err != nil {
			return err
		}
		sum.Write(body)
		inner, err := contents(body)
		if err != nil {
			return fmt.Errorf("%s: %w", n, err)
		}
		fmt.Fprintf(&sprite, `<symbol id="i-%s" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">%s</symbol>`, n, inner)
	}
	sprite.WriteString("</svg>{{end}}\n")
	license, err := fetch(client, base+version+"/LICENSE")
	if err != nil {
		return err
	}
	header := fmt.Sprintf("{{/* lucide-static %s from %s%s/ (ISC, see ICONS-LICENSE). %d icons, sha256 of the sources %x. Rebuild with: just icons VERSION */}}\n", version, base, version, len(names), sum.Sum(nil))
	if err := os.WriteFile(filepath.Join(dir, "icons.html"), append([]byte(header), sprite.Bytes()...), 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "ICONS-LICENSE"), license, 0o644)
}

func readNames(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var names []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if !name.MatchString(line) {
			return nil, fmt.Errorf("%s: %q isn't an icon name", path, line)
		}
		names = append(names, line)
	}
	return names, sc.Err()
}

func fetch(client *http.Client, url string) ([]byte, error) {
	resp, err := client.Get(url) //nolint:noctx // a one-off build tool
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	return io.ReadAll(resp.Body)
}

// contents returns the shapes inside an icon's <svg> element, on one line.
func contents(svg []byte) (string, error) {
	s := comment.ReplaceAllString(string(svg), "")
	loc := opening.FindStringIndex(s)
	end := strings.LastIndex(s, "</svg>")
	if loc == nil || end < loc[1] {
		return "", errors.New("no <svg> element")
	}
	inner := strings.TrimSpace(s[loc[1]:end])
	return space.ReplaceAllString(inner, "><"), nil
}
