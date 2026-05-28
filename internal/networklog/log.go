package networklog

import (
	"encoding/base64"
	"strings"
	"sync"
	"time"

	"github.com/go-rod/rod/lib/proto"
)

const (
	DefaultMaxEntries = 500
	MaxBodyBytes      = 64 * 1024
)

// Entry is a captured HTTP request/response pair.
type Entry struct {
	ID              string            `json:"id"`
	Method          string            `json:"method"`
	URL             string            `json:"url"`
	Status          int               `json:"status,omitempty"`
	StatusText      string            `json:"statusText,omitempty"`
	ResourceType    string            `json:"resourceType,omitempty"`
	RequestHeaders  map[string]string `json:"requestHeaders,omitempty"`
	ResponseHeaders map[string]string `json:"responseHeaders,omitempty"`
	RequestBody     string            `json:"requestBody,omitempty"`
	ResponseBody    string            `json:"responseBody,omitempty"`
	StartedAt       int64             `json:"startedAt"`
	DurationMs      int64             `json:"durationMs,omitempty"`
	Failed          bool              `json:"failed,omitempty"`
	ErrorText       string            `json:"errorText,omitempty"`
}

// Buffer stores captured network entries with idle tracking for page-ready waits.
type Buffer struct {
	mu       sync.RWMutex
	entries  []Entry
	pending  map[proto.NetworkRequestID]*Entry
	inflight map[proto.NetworkRequestID]struct{}
	lastIdle time.Time
	max      int
	seq      int
}

// NewBuffer creates a network log buffer.
func NewBuffer() *Buffer {
	return &Buffer{
		pending:  make(map[proto.NetworkRequestID]*Entry),
		inflight: make(map[proto.NetworkRequestID]struct{}),
		lastIdle: time.Now(),
		max:      DefaultMaxEntries,
	}
}

// OnRequest records an outgoing request.
func (b *Buffer) OnRequest(id proto.NetworkRequestID, req *proto.NetworkRequest, resourceType proto.NetworkResourceType, ts proto.TimeSinceEpoch) {
	if shouldSkip(resourceType, reqURL(req)) {
		return
	}

	startedAt := time.Now().UnixMilli()
	if ts > 0 {
		startedAt = time.Unix(0, int64(ts*1000)).UnixMilli()
	}

	entry := &Entry{
		ID:             string(id),
		Method:         reqMethod(req),
		URL:            reqURL(req),
		ResourceType:   string(resourceType),
		RequestHeaders: headersToMap(reqHeaders(req)),
		StartedAt:      startedAt,
	}
	if body := reqPostData(req); body != "" {
		entry.RequestBody = truncate(body)
	}

	b.mu.Lock()
	defer b.mu.Unlock()
	b.seq++
	b.pending[id] = entry
	b.inflight[id] = struct{}{}
}

// OnResponse records response metadata.
func (b *Buffer) OnResponse(id proto.NetworkRequestID, resp *proto.NetworkResponse) {
	if resp == nil {
		return
	}

	b.mu.Lock()
	defer b.mu.Unlock()
	entry, ok := b.pending[id]
	if !ok {
		return
	}
	entry.Status = resp.Status
	entry.StatusText = resp.StatusText
	entry.ResponseHeaders = headersToMap(resp.Headers)
}

// OnFinished completes a request and optionally fetches the response body.
func (b *Buffer) OnFinished(id proto.NetworkRequestID, fetchBody func(id proto.NetworkRequestID) (body string, truncated bool)) {
	b.mu.Lock()
	entry, ok := b.pending[id]
	if ok {
		entry.DurationMs = time.Now().UnixMilli() - entry.StartedAt
	}
	delete(b.inflight, id)
	if len(b.inflight) == 0 {
		b.lastIdle = time.Now()
	}
	b.mu.Unlock()

	if !ok || entry == nil {
		return
	}

	if fetchBody != nil && shouldFetchBody(entry) {
		if body, truncated := fetchBody(id); body != "" {
			entry.ResponseBody = body
			if truncated {
				entry.ResponseBody += "\n… (truncated)"
			}
		}
	}

	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.pending, id)
	b.appendLocked(*entry)
}

// OnFailed records a failed request.
func (b *Buffer) OnFailed(id proto.NetworkRequestID, errorText string) {
	b.mu.Lock()
	defer b.mu.Unlock()

	entry, ok := b.pending[id]
	if ok {
		entry.Failed = true
		entry.ErrorText = errorText
		entry.DurationMs = time.Now().UnixMilli() - entry.StartedAt
		delete(b.pending, id)
		b.appendLocked(*entry)
	}

	delete(b.inflight, id)
	if len(b.inflight) == 0 {
		b.lastIdle = time.Now()
	}
}

// WaitForIdle waits until no network requests are in-flight for quietPeriod.
func (b *Buffer) WaitForIdle(timeout, quietPeriod time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		b.mu.Lock()
		idle := len(b.inflight) == 0
		idleSince := b.lastIdle
		b.mu.Unlock()
		if idle && time.Since(idleSince) >= quietPeriod {
			return true
		}
		time.Sleep(50 * time.Millisecond)
	}
	return false
}

// Snapshot returns all completed entries.
func (b *Buffer) Snapshot() []Entry {
	b.mu.RLock()
	defer b.mu.RUnlock()
	out := make([]Entry, len(b.entries))
	copy(out, b.entries)
	return out
}

// SnapshotSince returns entries with index >= since.
func (b *Buffer) SnapshotSince(since int) ([]Entry, int) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	if since < 0 {
		since = 0
	}
	if since >= len(b.entries) {
		return nil, len(b.entries)
	}
	out := make([]Entry, len(b.entries)-since)
	copy(out, b.entries[since:])
	return out, len(b.entries)
}

// Clear removes all entries.
func (b *Buffer) Clear() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.entries = nil
	b.pending = make(map[proto.NetworkRequestID]*Entry)
	b.inflight = make(map[proto.NetworkRequestID]struct{})
	b.lastIdle = time.Now()
	b.seq = 0
}

// Append adds a completed entry (used by the MITM proxy).
func (b *Buffer) Append(entry Entry) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.appendLocked(entry)
}

func (b *Buffer) appendLocked(entry Entry) {
	b.entries = append(b.entries, entry)
	if len(b.entries) > b.max {
		b.entries = b.entries[len(b.entries)-b.max:]
	}
}

func shouldSkip(resourceType proto.NetworkResourceType, url string) bool {
	return resourceType == proto.NetworkResourceTypeWebSocket ||
		resourceType == proto.NetworkResourceTypeEventSource ||
		strings.HasPrefix(url, "data:")
}

func shouldFetchBody(entry *Entry) bool {
	if entry.Failed || entry.Status == 0 {
		return false
	}
	rt := strings.ToLower(entry.ResourceType)
	if rt == "image" || rt == "font" || rt == "media" {
		return false
	}
	ct := strings.ToLower(entry.ResponseHeaders["content-type"])
	if strings.HasPrefix(ct, "image/") || strings.HasPrefix(ct, "font/") ||
		strings.HasPrefix(ct, "video/") || strings.HasPrefix(ct, "audio/") {
		return false
	}
	return true
}

func reqURL(req *proto.NetworkRequest) string {
	if req == nil {
		return ""
	}
	return req.URL
}

func reqMethod(req *proto.NetworkRequest) string {
	if req == nil || req.Method == "" {
		return "GET"
	}
	return req.Method
}

func reqHeaders(req *proto.NetworkRequest) proto.NetworkHeaders {
	if req == nil {
		return nil
	}
	return req.Headers
}

func reqPostData(req *proto.NetworkRequest) string {
	if req == nil {
		return ""
	}
	return req.PostData
}

func headersToMap(h proto.NetworkHeaders) map[string]string {
	if len(h) == 0 {
		return nil
	}
	out := make(map[string]string, len(h))
	for k, v := range h {
		out[k] = v.String()
	}
	return out
}

func truncate(s string) string {
	if len(s) <= MaxBodyBytes {
		return s
	}
	return s[:MaxBodyBytes] + "\n… (truncated)"
}

// DecodeBody decodes a CDP NetworkGetResponseBody result.
func DecodeBody(body string, base64Encoded bool) string {
	if !base64Encoded {
		return truncate(body)
	}
	raw, err := base64.StdEncoding.DecodeString(body)
	if err != nil {
		return truncate(body)
	}
	return truncate(string(raw))
}
