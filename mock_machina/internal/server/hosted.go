package server

import (
	"bytes"
	"net/http"
	"strings"
)

// refuseActive reports whether a response would be a page a browser runs.
// Without a Content-Type it sniffs the body, as Go and browsers would, and
// sets the type it found, with nosniff, so the browser doesn't guess again.
func refuseActive(h http.Header, body []byte) bool {
	ct := h.Get("Content-Type")
	if ct == "" {
		ct = http.DetectContentType(body)
		h.Set("Content-Type", ct)
	}
	h.Set("X-Content-Type-Options", "nosniff")
	mt := strings.ToLower(strings.TrimSpace(strings.Split(ct, ";")[0]))
	return mt == "text/html" || mt == "application/xhtml+xml" || mt == "image/svg+xml" || mt == "text/xml" && bytes.Contains(bytes.ToLower(body), []byte("<svg"))
}
