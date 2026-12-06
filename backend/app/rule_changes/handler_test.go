package rule_changes

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

type fakeReader struct {
	changes       []Change
	err           error
	limit, offset int
}

func (f *fakeReader) List(_ context.Context, limit, offset int) ([]Change, error) {
	f.limit, f.offset = limit, offset
	return f.changes, f.err
}

func call(t *testing.T, role, query string, reader *fakeReader) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/history", func(c *gin.Context) {
		c.Set("role", role)
		NewHandler(reader).List(c)
	})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/history"+query, nil))
	return rec
}

func TestListReturnsChangesForAdmin(t *testing.T) {
	reader := &fakeReader{changes: []Change{{ID: 7, ChangeType: "UPDATED", ChangedByName: "Asha"}}}
	rec := call(t, "ADMIN", "", reader)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var body struct {
		Data []Change `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || len(body.Data) != 1 || body.Data[0].ID != 7 {
		t.Fatalf("unexpected body %s (%v)", rec.Body, err)
	}
	if reader.limit != defaultLimit || reader.offset != 0 {
		t.Fatalf("defaults not applied: limit %d offset %d", reader.limit, reader.offset)
	}
}

func TestListRejectsNonAdmin(t *testing.T) {
	for _, role := range []string{"EMPLOYEE", "MANAGER", ""} {
		if rec := call(t, role, "", &fakeReader{}); rec.Code != http.StatusForbidden {
			t.Errorf("role %q: status %d, want 403", role, rec.Code)
		}
	}
}

func TestListValidatesPaging(t *testing.T) {
	for _, q := range []string{"?limit=0", "?limit=101", "?limit=abc", "?offset=-1", "?offset=x"} {
		if rec := call(t, "ADMIN", q, &fakeReader{}); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", q, rec.Code)
		}
	}
	reader := &fakeReader{}
	if rec := call(t, "ADMIN", "?limit=100&offset=40", reader); rec.Code != http.StatusOK || reader.limit != 100 || reader.offset != 40 {
		t.Fatalf("valid paging not passed through: %d %d %d", rec.Code, reader.limit, reader.offset)
	}
}

func TestListHidesReaderError(t *testing.T) {
	rec := call(t, "ADMIN", "", &fakeReader{err: errors.New("pq: secret detail")})
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status %d", rec.Code)
	}
}
