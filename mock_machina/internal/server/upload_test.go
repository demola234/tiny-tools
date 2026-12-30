package server_test

import (
	"bytes"
	"mime/multipart"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"
	"time"

	"github.com/demola234/tiny-tools/mock_machina/internal/model"
	"github.com/demola234/tiny-tools/mock_machina/internal/seed"
	"github.com/demola234/tiny-tools/mock_machina/internal/server"
)

var pngHeader = []byte("\x89PNG\r\n\x1a\n")

func avatarProject() *model.Project {
	return &model.Project{Routes: []*model.Route{{
		ID: "users.avatar", Method: model.MethodPost, Path: "/avatar", Active: "ok",
		Request: &model.Request{Upload: &model.Upload{Max: 1000, Types: []string{"image/png", "image/jpeg"}, Field: "file"}},
		States: model.States{
			{Name: "ok", State: &model.State{Status: 204}},
			{Name: "slow", State: &model.State{Status: 204, UploadSpeed: model.UploadSpeed{Rate: 1000}}},
			{Name: "stall", State: &model.State{Status: 204, UploadSpeed: model.UploadSpeed{Stall: true}}},
		},
	}}}
}

type part struct {
	field, file, contentType string
	data                     []byte
}

func multipartBody(t *testing.T, parts ...part) (string, string) {
	t.Helper()
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	for _, p := range parts {
		h := textproto.MIMEHeader{}
		disposition := `form-data; name="` + p.field + `"`
		if p.file != "" {
			disposition += `; filename="` + p.file + `"`
		}
		h.Set("Content-Disposition", disposition)
		if p.contentType != "" {
			h.Set("Content-Type", p.contentType)
		}
		w, err := mw.CreatePart(h)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(p.data)
	}
	_ = mw.Close()
	return b.String(), mw.FormDataContentType()
}

func postAvatar(t *testing.T, body, contentType, state string) (*httptest.ResponseRecorder, *sleepClock, server.Request) {
	t.Helper()
	clk := &sleepClock{}
	var last server.Request
	h, err := server.New(avatarProject(), server.Options{Clock: clk, Seed: seed.New(1), Report: func(r server.Request) { last = r }})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequestWithContext(t.Context(), "POST", "/avatar", strings.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	if state != "" {
		req.Header.Set("X-Mock-State", state)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec, clk, last
}

func TestUpload_Checks(t *testing.T) {
	t.Parallel()

	png := append(append([]byte{}, pngHeader...), "rest"...)
	tests := []struct {
		name  string
		parts []part
		code  int
		want  string
	}{
		{"accepted", []part{{field: "file", file: "me.png", contentType: "image/png", data: png}}, 204, ""},
		{"sniffed when undeclared", []part{{field: "file", file: "me.png", data: png}}, 204, ""},
		{
			"too large",
			[]part{{field: "file", file: "big.png", contentType: "image/png", data: bytes.Repeat([]byte("x"), 1500)}},
			413,
			`{"error":"too_large","message":"\"big.png\" is 1.5 KB, over the 1 KB limit"}`,
		},
		{
			"wrong type",
			[]part{{field: "file", file: "a.gif", contentType: "image/gif", data: []byte("GIF89a")}},
			415,
			`{"error":"wrong_type","message":"\"a.gif\" is image/gif; send image/png or image/jpeg"}`,
		},
		{"other fields aren't checked", []part{{field: "caption", data: bytes.Repeat([]byte("x"), 1500)}, {field: "file", file: "me.png", data: png}}, 204, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			body, ct := multipartBody(t, tc.parts...)
			rec, _, _ := postAvatar(t, body, ct, "")
			if rec.Code != tc.code || strings.TrimSpace(rec.Body.String()) != tc.want {
				t.Errorf("= %d %s, want %d %s", rec.Code, rec.Body, tc.code, tc.want)
			}
		})
	}
	rec, _, _ := postAvatar(t, "plain text", "text/plain", "")
	if rec.Code != 415 {
		t.Errorf("a raw text upload = %d %s", rec.Code, rec.Body)
	}
}

func TestUpload_Speeds(t *testing.T) {
	t.Parallel()

	body, ct := multipartBody(t, part{field: "file", file: "me.png", data: append(append([]byte{}, pngHeader...), bytes.Repeat([]byte("x"), 492)...)})
	rec, clk, _ := postAvatar(t, body, ct, "slow")
	if rec.Code != 204 {
		t.Fatalf("slow upload = %d %s", rec.Code, rec.Body)
	}
	if got, want := clk.total(), time.Duration(len(body))*time.Millisecond; got != want {
		t.Errorf("%d bytes at 1 KB/s slept %v, want %v", len(body), got, want)
	}

	rec, clk, last := postAvatar(t, body, ct, "stall")
	if last.Problem != server.ProblemUploadStalled || clk.total() != 5*time.Second || rec.Body.Len() != 0 {
		t.Errorf("stall: problem %q, slept %v, answered %d %q", last.Problem, clk.total(), rec.Code, rec.Body)
	}
}
