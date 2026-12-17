package projects

// Mirantis-style drill: a small REST API on the Go 1.22+ standard library.
//
// Implement in projects.go:
//
//	func NewServer() http.Handler
//
// API (JSON everywhere, errors as {"error": "message"}):
//
//	POST   /v1/projects        body {"name": "...", "description": "..."}
//	                           201 + created project; 400 bad JSON or invalid name;
//	                           409 name already taken.
//	                           Header Idempotency-Key: a repeat with the same key
//	                           returns the same project (status 201), no duplicate.
//	GET    /v1/projects/{id}   200 project, 404 not found
//	GET    /v1/projects        ?limit=N (default 20, max 100) &cursor=...
//	                           200 {"items": [...], "next_cursor": "..."} in creation
//	                           order; next_cursor is "" on the last page.
//	DELETE /v1/projects/{id}   204, 404 not found
//
// Project JSON: {"id": "...", "name": "...", "description": "...", "created_at": "RFC3339"}
// Name: required, 1..100 characters after trimming spaces.
//
// Run: go test -race ./...

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type project struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
}

type listResp struct {
	Items      []project `json:"items"`
	NextCursor string    `json:"next_cursor"`
}

func do(t *testing.T, h http.Handler, method, path, body string, hdr map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var r *http.Request
	if body != "" {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
	} else {
		r = httptest.NewRequest(method, path, nil)
	}
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func decode[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.NewDecoder(bytes.NewReader(w.Body.Bytes())).Decode(&v); err != nil {
		t.Fatalf("decode response %q: %v", w.Body.String(), err)
	}
	return v
}

func create(t *testing.T, h http.Handler, name string) project {
	t.Helper()
	w := do(t, h, "POST", "/v1/projects", fmt.Sprintf(`{"name":%q,"description":"d"}`, name), nil)
	if w.Code != http.StatusCreated {
		t.Fatalf("create %q: status %d, body %s", name, w.Code, w.Body.String())
	}
	return decode[project](t, w)
}

func TestCreateAndGet(t *testing.T) {
	h := NewServer()
	p := create(t, h, "alpha")
	if p.ID == "" || p.Name != "alpha" || p.CreatedAt.IsZero() {
		t.Fatalf("bad project: %+v", p)
	}
	if ct := do(t, h, "GET", "/v1/projects/"+p.ID, "", nil).Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("Content-Type = %q; want application/json", ct)
	}
	got := decode[project](t, do(t, h, "GET", "/v1/projects/"+p.ID, "", nil))
	if got.ID != p.ID || got.Name != "alpha" {
		t.Fatalf("GET returned %+v; want %+v", got, p)
	}
}

func TestGetMissing(t *testing.T) {
	h := NewServer()
	w := do(t, h, "GET", "/v1/projects/nope", "", nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("status %d; want 404", w.Code)
	}
	if e := decode[map[string]string](t, w); e["error"] == "" {
		t.Fatalf("want JSON error body, got %s", w.Body.String())
	}
}

func TestValidation(t *testing.T) {
	h := NewServer()
	cases := []struct {
		name, body string
	}{
		{"broken json", `{"name":`},
		{"missing name", `{"description":"x"}`},
		{"blank name", `{"name":"   "}`},
		{"too long", fmt.Sprintf(`{"name":%q}`, strings.Repeat("a", 101))},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := do(t, h, "POST", "/v1/projects", c.body, nil)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("status %d; want 400 (body %s)", w.Code, w.Body.String())
			}
		})
	}
}

func TestDuplicateName(t *testing.T) {
	h := NewServer()
	create(t, h, "dup")
	w := do(t, h, "POST", "/v1/projects", `{"name":"dup"}`, nil)
	if w.Code != http.StatusConflict {
		t.Fatalf("status %d; want 409", w.Code)
	}
}

func TestIdempotencyKey(t *testing.T) {
	h := NewServer()
	hdr := map[string]string{"Idempotency-Key": "k-1"}
	w1 := do(t, h, "POST", "/v1/projects", `{"name":"idem"}`, hdr)
	w2 := do(t, h, "POST", "/v1/projects", `{"name":"idem"}`, hdr)
	if w1.Code != http.StatusCreated || w2.Code != http.StatusCreated {
		t.Fatalf("statuses %d, %d; want 201, 201", w1.Code, w2.Code)
	}
	if a, b := decode[project](t, w1).ID, decode[project](t, w2).ID; a != b {
		t.Fatalf("repeat with same key created a new project: %s vs %s", a, b)
	}
	l := decode[listResp](t, do(t, h, "GET", "/v1/projects", "", nil))
	if len(l.Items) != 1 {
		t.Fatalf("want 1 project, got %d", len(l.Items))
	}
}

func TestDelete(t *testing.T) {
	h := NewServer()
	p := create(t, h, "gone")
	if w := do(t, h, "DELETE", "/v1/projects/"+p.ID, "", nil); w.Code != http.StatusNoContent {
		t.Fatalf("delete status %d; want 204", w.Code)
	}
	if w := do(t, h, "GET", "/v1/projects/"+p.ID, "", nil); w.Code != http.StatusNotFound {
		t.Fatalf("get after delete %d; want 404", w.Code)
	}
	if w := do(t, h, "DELETE", "/v1/projects/"+p.ID, "", nil); w.Code != http.StatusNotFound {
		t.Fatalf("second delete %d; want 404", w.Code)
	}
	// the name is free again
	create(t, h, "gone")
}

func TestListPagination(t *testing.T) {
	h := NewServer()
	for _, n := range []string{"p1", "p2", "p3"} {
		create(t, h, n)
	}
	page1 := decode[listResp](t, do(t, h, "GET", "/v1/projects?limit=2", "", nil))
	if len(page1.Items) != 2 || page1.Items[0].Name != "p1" || page1.Items[1].Name != "p2" {
		t.Fatalf("page1 = %+v", page1.Items)
	}
	if page1.NextCursor == "" {
		t.Fatal("page1 must have next_cursor")
	}
	page2 := decode[listResp](t, do(t, h, "GET", "/v1/projects?limit=2&cursor="+page1.NextCursor, "", nil))
	if len(page2.Items) != 1 || page2.Items[0].Name != "p3" {
		t.Fatalf("page2 = %+v", page2.Items)
	}
	if page2.NextCursor != "" {
		t.Fatalf("last page next_cursor = %q; want empty", page2.NextCursor)
	}
	if w := do(t, h, "GET", "/v1/projects?limit=abc", "", nil); w.Code != http.StatusBadRequest {
		t.Fatalf("limit=abc status %d; want 400", w.Code)
	}
}

func TestEmptyListIsArray(t *testing.T) {
	h := NewServer()
	w := do(t, h, "GET", "/v1/projects", "", nil)
	if !strings.Contains(w.Body.String(), `"items":[]`) {
		t.Fatalf("empty list must be [] not null: %s", w.Body.String())
	}
}

func TestMethodNotAllowed(t *testing.T) {
	h := NewServer()
	if w := do(t, h, "PUT", "/v1/projects", `{}`, nil); w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status %d; want 405", w.Code)
	}
}

func TestConcurrentCreates(t *testing.T) {
	h := NewServer()
	const n = 50
	var wg sync.WaitGroup
	ids := make(chan string, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			w := do(t, h, "POST", "/v1/projects", fmt.Sprintf(`{"name":"c%d"}`, i), nil)
			if w.Code == http.StatusCreated {
				var p project
				_ = json.Unmarshal(w.Body.Bytes(), &p)
				ids <- p.ID
			}
		}(i)
	}
	wg.Wait()
	close(ids)
	seen := map[string]bool{}
	for id := range ids {
		if seen[id] {
			t.Fatalf("duplicate id %s", id)
		}
		seen[id] = true
	}
	if len(seen) != n {
		t.Fatalf("created %d; want %d", len(seen), n)
	}
}
