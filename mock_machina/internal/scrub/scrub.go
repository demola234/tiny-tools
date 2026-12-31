// Package scrub swaps personal data in recorded responses for fakes before
// anything is kept (Phase 12, P12-2): emails, phone numbers, card numbers,
// JWTs, long tokens, and the values of fields named like secrets. Credential
// headers are dropped. Each swap is reported, so people see what changed.
package scrub

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Swap is one value replaced, or one header dropped.
type Swap struct {
	Kind  string // email, phone, card, jwt, token, secret, header
	Where string // a JSON path like users[0].email, "body", or a header name
}

// Scrubber swaps values consistently: within one Scrubber, the same value
// always becomes the same fake.
type Scrubber struct {
	fakes map[string]string
	count map[string]int
	swaps []Swap
}

// New returns a Scrubber with no swaps yet.
func New() *Scrubber {
	return &Scrubber{fakes: map[string]string{}, count: map[string]int{}}
}

// Swaps lists what was swapped, in the order it was found.
func (s *Scrubber) Swaps() []Swap { return slices.Clone(s.swaps) }

var (
	emailPattern = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}`)
	jwtPattern   = regexp.MustCompile(`eyJ[A-Za-z0-9_-]{5,}\.[A-Za-z0-9_-]{5,}\.[A-Za-z0-9_-]*`)
	cardPattern  = regexp.MustCompile(`\b\d(?:[ -]?\d){12,18}\b`)
	phonePattern = regexp.MustCompile(`\+\d[\d ().-]{6,18}\d|\(?\d{2,4}\)?[ .-]\d{3,4}[ .-]\d{3,4}(?:[ .-]\d{2,4})?`)
	tokenPattern = regexp.MustCompile(`[A-Za-z0-9_\-]{32,}`)
	ipPattern    = regexp.MustCompile(`^\d{1,3}(?:\.\d{1,3}){3}$`)
	uuidPattern  = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
)

// secretWords mark a field whose whole value is a secret.
var (
	secretParts = []string{"password", "passwd", "secret", "token", "apikey", "privatekey", "credential", "authorization", "cookie"}
	secretNames = []string{"pin", "cvv", "cvc", "ssn", "otp", "pass"}
)

// SecretField reports whether a field's name says its value is a secret.
func SecretField(name string) bool {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	n := b.String()
	if slices.Contains(secretNames, n) {
		return true
	}
	return slices.ContainsFunc(secretParts, func(p string) bool { return strings.Contains(n, p) })
}

// dropped are headers a recording never keeps.
var dropped = []string{"Set-Cookie", "Cookie", "Authorization", "Proxy-Authorization", "X-Api-Key", "X-Auth-Token", "X-Csrf-Token", "X-Xsrf-Token"}

// Headers returns h without credential headers, and with personal data in
// the rest swapped.
func (s *Scrubber) Headers(h http.Header) http.Header {
	out := http.Header{}
	for _, name := range slices.Sorted(func(yield func(string) bool) {
		for k := range h {
			if !yield(k) {
				return
			}
		}
	}) {
		canonical := http.CanonicalHeaderKey(name)
		if slices.Contains(dropped, canonical) || SecretField(canonical) {
			s.swaps = append(s.swaps, Swap{Kind: "header", Where: canonical})
			continue
		}
		for _, v := range h[name] {
			out.Add(canonical, s.text(v, "header "+canonical))
		}
	}
	return out
}

// Body swaps personal data in a body: JSON field by field, keeping its key
// order, or as text otherwise. Other bodies are returned unchanged.
func (s *Scrubber) Body(contentType string, body []byte) []byte {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') && json.Valid(trimmed) {
		var b bytes.Buffer
		s.value(json.NewDecoder(bytes.NewReader(trimmed)), &b, "")
		return b.Bytes()
	}
	if strings.HasPrefix(contentType, "text/") || strings.Contains(contentType, "xml") || strings.Contains(contentType, "json") {
		return []byte(s.text(string(body), "body"))
	}
	return body
}

// value copies one JSON value from dec to b, swapping as it goes.
func (s *Scrubber) value(dec *json.Decoder, b *bytes.Buffer, path string) {
	dec.UseNumber()
	t, err := dec.Token()
	if err != nil {
		return
	}
	s.token(dec, b, t, path, false)
}

func (s *Scrubber) token(dec *json.Decoder, b *bytes.Buffer, t json.Token, path string, secret bool) {
	switch v := t.(type) {
	case json.Delim:
		switch v {
		case '{':
			s.object(dec, b, path)
		case '[':
			s.array(dec, b, path)
		}
	case string:
		var out string
		if secret && v != "" {
			out = s.fake("secret", v)
			s.swaps = append(s.swaps, Swap{Kind: "secret", Where: path})
		} else {
			out = s.text(v, path)
		}
		data, _ := json.Marshal(out)
		b.Write(data)
	case json.Number:
		b.WriteString(v.String())
	case bool:
		b.WriteString(strconv.FormatBool(v))
	case nil:
		b.WriteString("null")
	}
}

func (s *Scrubber) object(dec *json.Decoder, b *bytes.Buffer, path string) {
	b.WriteByte('{')
	for i := 0; dec.More(); i++ {
		kt, err := dec.Token()
		if err != nil {
			return
		}
		key, _ := kt.(string)
		if i > 0 {
			b.WriteByte(',')
		}
		k, _ := json.Marshal(key)
		b.Write(k)
		b.WriteByte(':')
		t, err := dec.Token()
		if err != nil {
			return
		}
		child := key
		if path != "" {
			child = path + "." + key
		}
		s.token(dec, b, t, child, SecretField(key))
	}
	_, _ = dec.Token()
	b.WriteByte('}')
}

func (s *Scrubber) array(dec *json.Decoder, b *bytes.Buffer, path string) {
	b.WriteByte('[')
	for i := 0; dec.More(); i++ {
		if i > 0 {
			b.WriteByte(',')
		}
		t, err := dec.Token()
		if err != nil {
			return
		}
		s.token(dec, b, t, fmt.Sprintf("%s[%d]", path, i), false)
	}
	_, _ = dec.Token()
	b.WriteByte(']')
}

// text swaps personal data inside a string.
func (s *Scrubber) text(v, where string) string {
	out := v
	for _, kind := range []struct {
		name string
		re   *regexp.Regexp
		ok   func(string) bool
	}{
		{"jwt", jwtPattern, nil},
		{"email", emailPattern, nil},
		{"card", cardPattern, luhn},
		{"phone", phonePattern, phoneLike},
		{"token", tokenPattern, tokenLike},
	} {
		out = kind.re.ReplaceAllStringFunc(out, func(m string) string {
			if kind.ok != nil && !kind.ok(m) {
				return m
			}
			if s.isFake(m) {
				return m
			}
			s.swaps = append(s.swaps, Swap{Kind: kind.name, Where: cmpWhere(where)})
			return s.fake(kind.name, m)
		})
	}
	return out
}

func cmpWhere(where string) string {
	if where == "" {
		return "body"
	}
	return where
}

// isFake reports whether m is one of this scrubber's own fakes.
func (s *Scrubber) isFake(m string) bool {
	for _, f := range s.fakes {
		if f == m {
			return true
		}
	}
	return false
}

// fake returns the stand-in for value, the same each time it's asked.
func (s *Scrubber) fake(kind, value string) string {
	key := kind + "\x00" + value
	if f, ok := s.fakes[key]; ok {
		return f
	}
	s.count[kind]++
	n := s.count[kind]
	var f string
	switch kind {
	case "email":
		f = fmt.Sprintf("user%d@example.com", n)
	case "phone":
		f = fmt.Sprintf("+1 555 01%02d", n%100)
	case "card":
		f = "4242424242424242"
	case "jwt":
		f = fmt.Sprintf("eyJhbGciOiJub25lIn0.eyJzdWIiOiJ1c2VyJTEifQ.fake%d", n)
	case "token":
		f = fmt.Sprintf("tok_fake_%d_%s", n, strings.Repeat("x", max(0, min(len(value), 40)-12)))
	default:
		f = fmt.Sprintf("secret_%d", n)
	}
	s.fakes[key] = f
	return f
}

// luhn reports whether the digits in s pass the card-number check.
func luhn(s string) bool {
	var digits []int
	for _, r := range s {
		if r >= '0' && r <= '9' {
			digits = append(digits, int(r-'0'))
		}
	}
	if len(digits) < 13 || len(digits) > 19 {
		return false
	}
	sum := 0
	for i := range digits {
		d := digits[len(digits)-1-i]
		if i%2 == 1 {
			if d *= 2; d > 9 {
				d -= 9
			}
		}
		sum += d
	}
	return sum%10 == 0
}

// phoneLike keeps numbers with a phone's digit count that aren't IP
// addresses.
func phoneLike(s string) bool {
	if ipPattern.MatchString(s) {
		return false
	}
	n := 0
	for _, r := range s {
		if r >= '0' && r <= '9' {
			n++
		}
	}
	return n >= 9 && n <= 15
}

// tokenLike keeps long strings that mix letters and digits and aren't UUIDs.
func tokenLike(s string) bool {
	if uuidPattern.MatchString(s) {
		return false
	}
	var letter, digit bool
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			digit = true
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z'):
			letter = true
		}
	}
	return letter && digit
}
