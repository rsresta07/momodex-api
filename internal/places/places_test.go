package places

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSearch(t *testing.T) {
	var at []time.Time
	status := 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		at = append(at, time.Now())
		if !strings.HasPrefix(r.UserAgent(), "Momodex/") {
			t.Errorf("the policy asks for our own User-Agent, sent %q", r.UserAgent())
		}
		w.WriteHeader(status)
		w.Write([]byte(`[{"display_name":"Patan, Lalitpur, Nepal","lat":"27.67","lon":"85.32","address":{"city":"Lalitpur"}},{"display_name":"broken","lat":"x","lon":"y"}]`))
	}))
	defer srv.Close()
	s := &Searcher{url: srv.URL, gap: 100 * time.Millisecond, client: srv.Client(), cache: map[string]cached{}}
	ctx := context.Background()

	got, err := s.Search(ctx, "Patan")
	if err != nil || len(got) != 1 || got[0].City != "Lalitpur" || got[0].Latitude != 27.67 {
		t.Fatalf("got %+v, %v", got, err)
	}
	s.Search(ctx, "  PATAN ")
	if len(at) != 1 {
		t.Errorf("the same search must come from the cache, sent %d", len(at))
	}
	s.Search(ctx, "Thamel")
	if len(at) != 2 || at[1].Sub(at[0]) < 100*time.Millisecond {
		t.Errorf("requests must keep their distance: %v", at)
	}
	status = 500
	if _, err := s.Search(ctx, "Pokhara"); err == nil {
		t.Error("a failed search must be an error, not an empty list")
	}
	status = 200
	if got, err := s.Search(ctx, "Pokhara"); err != nil || len(got) != 1 {
		t.Error("a failure must not be cached")
	}
}
