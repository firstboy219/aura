package tools

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseSearXNG(t *testing.T) {
	body := []byte(`{"results":[
	 {"title":"Jakarta - Wikipedia","url":"https://en.wikipedia.org/wiki/Jakarta","content":"Jakarta is the capital…","score":3},
	 {"title":"dup","url":"https://en.wikipedia.org/wiki/Jakarta#History","content":"same page","score":2},
	 {"title":"bad","url":"javascript:alert(1)","content":"x"},
	 {"title":"Surabaya","url":"https://id.wikipedia.org/wiki/Surabaya","content":"Kota terbesar kedua"}]}`)
	r, err := ParseSearXNG(body, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(r) != 2 || r[0].URL != "https://en.wikipedia.org/wiki/Jakarta" || r[1].Title != "Surabaya" {
		t.Fatalf("got %+v", r)
	}
	if r, _ := ParseSearXNG(body, 1); len(r) != 1 {
		t.Fatalf("limit not applied: %d", len(r))
	}
}

func TestNewSearXNGRejectsUnsafeBase(t *testing.T) {
	for _, b := range []string{"", "ftp://x", "http://user:pw@searxng:8080", "http://searxng:8080/?q=1", "searxng:8080"} {
		if _, err := NewSearXNG(b, nil); err == nil {
			t.Errorf("accepted %q", b)
		}
	}
	if _, err := NewSearXNG("http://searxng:8080/", nil); err != nil {
		t.Fatal(err)
	}
}

func TestSearXNGSearch(t *testing.T) {
	var gotQ, gotFmt, gotEng string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQ, gotFmt, gotEng = r.URL.Query().Get("q"), r.URL.Query().Get("format"), r.URL.Query().Get("engines")
		if r.URL.Path != "/search" {
			w.WriteHeader(404)
			return
		}
		w.Write([]byte(`{"results":[{"title":"A","url":"https://a.example/","content":"aa"}]}`))
	}))
	defer srv.Close()
	s, err := NewSearXNG(srv.URL, []string{"google", "bing"})
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Search(context.Background(), "harga emas", 3)
	if err != nil || len(r) != 1 || gotQ != "harga emas" || gotFmt != "json" || gotEng != "google,bing" {
		t.Fatalf("r=%v err=%v q=%q fmt=%q eng=%q", r, err, gotQ, gotFmt, gotEng)
	}
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(429) }))
	defer bad.Close()
	s2, _ := NewSearXNG(bad.URL, nil)
	if _, err := s2.Search(context.Background(), "x", 3); err == nil {
		t.Fatal("HTTP 429 must be an error so the next searcher is tried")
	}
}
