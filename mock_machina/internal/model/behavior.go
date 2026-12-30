package model

import "time"

// Behaviors a route or state can add to its answers (Phase 10b): paging,
// per-route rate limits, file downloads and uploads.

// PageStyle is how a paginated route takes and gives its position.
type PageStyle string

const (
	// PageCursor takes ?cursor= and answers with nextCursor.
	PageCursor PageStyle = "cursor"
	// PagePage takes ?page= and ?perPage= and answers with X-Total-Count and
	// a Link header.
	PagePage PageStyle = "page"
)

// Paginate slices a route's JSON array, or its CRUD collection, into pages.
type Paginate struct {
	Style PageStyle
	// Size is the page size; for the page style, ?perPage= can change it.
	Size int
	// Total repeats the sample items until there are this many; 0 keeps the
	// items as they are.
	Total int
	// Items names the array field of an object body; "" means the body
	// itself, or its only array field.
	Items  string
	Params PageParams
	Src    Source
}

// PageParams names the query parameters a paginated route reads.
type PageParams struct {
	Cursor  string
	Page    string
	PerPage string
}

// DefaultPageParams are the names used when a route doesn't set its own.
func DefaultPageParams() PageParams {
	return PageParams{Cursor: "cursor", Page: "page", PerPage: "perPage"}
}

// RateScope is who shares one rate-limit counter.
type RateScope string

const (
	// RateByClient counts each client address on its own.
	RateByClient RateScope = "client"
	// RateByToken counts each Authorization header on its own, falling back
	// to the client address.
	RateByToken RateScope = "token"
	// RateByAll counts every request together.
	RateByAll RateScope = "all"
)

// RateLimit answers 429 once a caller has made Limit requests in a window
// of Per.
type RateLimit struct {
	Limit int
	Per   time.Duration
	By    RateScope
	// State is the state whose answer a limited request gets; "" answers
	// {"error": "rate_limited"}.
	State string
	Src   Source
}

// Upload checks an upload before rules run.
type Upload struct {
	// Max is the largest upload in bytes; 0 means no limit beyond --max-body.
	Max int64
	// Types lists the accepted media types; empty accepts any.
	Types []string
	// Field is the multipart field holding the file; "" checks every file.
	Field string
	Src   Source
}

// UploadSpeed is how a state reads the request body.
type UploadSpeed struct {
	// Rate is bytes a second; 0 reads at full speed.
	Rate int64
	// Stall reads part of the upload, then drops the connection.
	Stall bool
}
