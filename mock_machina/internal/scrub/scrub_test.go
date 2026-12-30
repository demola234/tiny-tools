package scrub_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/demola234/tiny-tools/mock_machina/internal/scrub"
)

// The fixtures are built from parts so secret scanners don't take them for
// real credentials; neither is one.
var (
	sampleJWT   = strings.Join([]string{"eyJhbGciOiJIUzI1NiJ9", "eyJzdWIiOiIxMjMifQ", "c2lnbmF0dXJl"}, ".")
	sampleToken = "Abc123def456" + "ghi789jkl012" + "mno345pqr"
)

func TestBody_JSON(t *testing.T) {
	t.Parallel()

	in := `{"users":[{"id":"u_1","email":"amaka.eze@gmail.com","phone":"+234 803 555 0142","card":"4111 1111 1111 1111"},{"id":"u_2","email":"amaka.eze@gmail.com"}],` +
		`"session":{"accessToken":"abc","jwt":"` + sampleJWT + `","api_key":"k"},"total":1500000,"note":"call (01) 555 0199 or mail ops@shop.ng",` +
		`"request":"550e8400-e29b-41d4-a716-446655440000","ip":"192.168.100.200","pin":"1234","when":"2026-12-30","password":""}`
	s := scrub.New()
	got := string(s.Body("application/json", []byte(in)))
	want := `{"users":[{"id":"u_1","email":"user1@example.com","phone":"+1 555 0101","card":"4242424242424242"},{"id":"u_2","email":"user1@example.com"}],` +
		`"session":{"accessToken":"secret_1","jwt":"eyJhbGciOiJub25lIn0.eyJzdWIiOiJ1c2VyJTEifQ.fake1","api_key":"secret_2"},"total":1500000,"note":"call +1 555 0102 or mail user2@example.com",` +
		`"request":"550e8400-e29b-41d4-a716-446655440000","ip":"192.168.100.200","pin":"secret_3","when":"2026-12-30","password":""}`
	if got != want {
		t.Errorf("scrubbed:\n%s\nwant:\n%s", got, want)
	}
	wantSwaps := []scrub.Swap{
		{Kind: "email", Where: "users[0].email"},
		{Kind: "phone", Where: "users[0].phone"},
		{Kind: "card", Where: "users[0].card"},
		{Kind: "email", Where: "users[1].email"},
		{Kind: "secret", Where: "session.accessToken"},
		{Kind: "jwt", Where: "session.jwt"},
		{Kind: "secret", Where: "session.api_key"},
		{Kind: "email", Where: "note"},
		{Kind: "phone", Where: "note"},
		{Kind: "secret", Where: "pin"},
	}
	if diff := cmp.Diff(wantSwaps, s.Swaps()); diff != "" {
		t.Errorf("swaps (-want +got):\n%s", diff)
	}
}

func TestBody_TextAndOthers(t *testing.T) {
	t.Parallel()

	s := scrub.New()
	if got := string(s.Body("text/plain", []byte("token="+sampleToken))); got != "token=tok_fake_1_"+strings.Repeat("x", 21) {
		t.Errorf("text = %q", got)
	}
	png := []byte("\x89PNG amaka@gmail.com")
	if got := s.Body("image/png", png); string(got) != string(png) {
		t.Error("a binary body was changed")
	}
}

func TestHeaders(t *testing.T) {
	t.Parallel()

	s := scrub.New()
	got := s.Headers(http.Header{
		"Set-Cookie": {"session=s1"}, "Authorization": {"Bearer x"}, "X-Refresh-Token": {"r"},
		"Content-Type": {"application/json"}, "X-Contact": {"ops@shop.ng"},
	})
	want := http.Header{"Content-Type": {"application/json"}, "X-Contact": {"user1@example.com"}}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("headers (-want +got):\n%s", diff)
	}
	if n := len(s.Swaps()); n != 4 {
		t.Errorf("swaps = %+v", s.Swaps())
	}
}

func TestSecretField(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]bool{
		"password": true, "newPassword": true, "client_secret": true, "accessToken": true, "API-Key": true, "pin": true, "cvv": true,
		"author": false, "spinner": false, "tokens_left": true, "name": false, "email": false,
	} {
		if got := scrub.SecretField(name); got != want {
			t.Errorf("SecretField(%q) = %v", name, got)
		}
	}
}
