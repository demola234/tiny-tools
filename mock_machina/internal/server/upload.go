package server

import (
	"bytes"
	"context"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/demola234/tiny-tools/mock_machina/internal/clock"
	"github.com/demola234/tiny-tools/mock_machina/internal/model"
)

// Uploads (P10b-5): the request body is read after the state is picked, at
// the state's uploadSpeed, then checked against the route's request.upload.
// A failed check answers instead of the state.

const (
	// stallShare is how much of an upload a stalling state reads.
	stallShare = 0.6
	// stallHold is how long a stalled upload hangs before the connection
	// drops.
	stallHold = 5 * time.Second
	// stallUnknown is how much a stall reads when the length isn't known.
	stallUnknown = 64 << 10
	sniffLen     = 512
)

// pacedReader reads at most rate bytes a second, in pieces of up to a tenth
// of a second, pausing after each for as long as its bytes take at rate. A
// socket often returns less than a piece, so the pause follows what was read.
type pacedReader struct {
	ctx  context.Context
	r    io.Reader
	rate int64
	clk  clock.Clock
}

func (p *pacedReader) Read(b []byte) (int, error) {
	piece := int(max(p.rate*int64(tick)/int64(time.Second), 1))
	n, err := p.r.Read(b[:min(len(b), piece)])
	if n > 0 && err == nil {
		if serr := p.clk.Sleep(p.ctx, time.Duration(int64(n)*int64(time.Second)/p.rate)); serr != nil {
			return n, serr
		}
	}
	return n, err
}

// receive reads the request body as the state says, then checks it as an
// upload. It returns false when it has answered, or hung up, instead.
func (x *exchange) receive(ctx context.Context, w http.ResponseWriter, st *model.State, rec *Request) bool {
	if x.read || x.req.Body == nil || x.req.Body == http.NoBody {
		return x.checkUpload(w, rec)
	}
	speed := st.UploadSpeed
	if speed.Stall {
		x.stall(ctx, w, rec)
		return false
	}
	var r io.Reader = x.req.Body
	if speed.Rate > 0 {
		r = &pacedReader{ctx: ctx, r: r, rate: speed.Rate, clk: x.opts.Clock}
	}
	x.raw, _ = io.ReadAll(io.LimitReader(r, maxBody))
	x.read = true
	if ctx.Err() != nil {
		rec.Status, rec.Problem = clientClosedRequest, ProblemClientLeft
		return false
	}
	return x.checkUpload(w, rec)
}

// stall reads part of the upload, waits, then drops the connection.
func (x *exchange) stall(ctx context.Context, w http.ResponseWriter, rec *Request) {
	share := int64(stallUnknown)
	if x.req.ContentLength > 0 {
		share = int64(float64(x.req.ContentLength) * stallShare)
	}
	_, _ = io.CopyN(io.Discard, x.req.Body, share)
	rec.Status, rec.Problem = 0, ProblemUploadStalled
	if x.opts.Clock.Sleep(ctx, stallHold) != nil {
		return
	}
	hangUp(w, true)
}

// checkUpload answers 413 or 415 when the body breaks request.upload.
func (x *exchange) checkUpload(w http.ResponseWriter, rec *Request) bool {
	if x.rt.Request == nil || x.rt.Request.Upload == nil {
		return true
	}
	u := x.rt.Request.Upload
	for _, f := range uploadedFiles(x.req.Header.Get("Content-Type"), x.raw, u.Field) {
		if u.Max > 0 && int64(len(f.data)) > u.Max {
			rec.Status, rec.Problem = http.StatusRequestEntityTooLarge, ProblemUploadRefused
			writeJSON(w, rec.Status, map[string]string{"error": "too_large", "message": f.what() + " is " + sizeText(int64(len(f.data))) + ", over the " + sizeText(u.Max) + " limit"})
			return false
		}
		if len(u.Types) > 0 && !acceptsType(u.Types, f.mediaType()) {
			rec.Status, rec.Problem = http.StatusUnsupportedMediaType, ProblemUploadRefused
			writeJSON(w, rec.Status, map[string]string{"error": "wrong_type", "message": f.what() + " is " + f.mediaType() + "; send " + strings.Join(u.Types, " or ")})
			return false
		}
	}
	return true
}

// upload is one file in a request: a multipart file part, or the whole body.
type upload struct {
	name, declared string
	data           []byte
}

func (f upload) what() string {
	if f.name == "" {
		return "the upload"
	}
	return strconv.Quote(f.name)
}

// mediaType is the type the client declared, or what the first bytes look
// like when it declared none or only application/octet-stream.
func (f upload) mediaType() string {
	t, _, _ := mime.ParseMediaType(f.declared)
	if t != "" && t != "application/octet-stream" {
		return t
	}
	sniffed, _, _ := mime.ParseMediaType(http.DetectContentType(f.data[:min(len(f.data), sniffLen)]))
	return sniffed
}

func uploadedFiles(contentType string, body []byte, field string) []upload {
	mt, params, _ := mime.ParseMediaType(contentType)
	if mt != "multipart/form-data" || params["boundary"] == "" {
		if len(body) == 0 {
			return nil
		}
		return []upload{{declared: contentType, data: body}}
	}
	var files []upload
	mr := multipart.NewReader(bytes.NewReader(body), params["boundary"])
	for {
		part, err := mr.NextPart()
		if err != nil {
			return files
		}
		if part.FileName() == "" || (field != "" && part.FormName() != field) {
			continue
		}
		data, _ := io.ReadAll(part)
		files = append(files, upload{name: part.FileName(), declared: part.Header.Get("Content-Type"), data: data})
	}
}

// acceptsType matches a media type against a list that may hold image/*.
func acceptsType(types []string, got string) bool {
	for _, t := range types {
		t, _, _ = mime.ParseMediaType(t)
		if t == got || (strings.HasSuffix(t, "/*") && strings.HasPrefix(got, strings.TrimSuffix(t, "*"))) {
			return true
		}
	}
	return false
}

func sizeText(n int64) string {
	switch {
	case n >= 1_000_000:
		return strconv.FormatFloat(float64(n)/1_000_000, 'f', -1, 64) + " MB"
	case n >= 1000:
		return strconv.FormatFloat(float64(n)/1000, 'f', -1, 64) + " KB"
	}
	return strconv.FormatInt(n, 10) + " bytes"
}
