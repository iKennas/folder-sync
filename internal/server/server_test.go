package server

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/portfolio/folder-sync/internal/store"
)

func TestPutGetConflictResolution(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "meta.db")
	st, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	dataDir := filepath.Join(dir, "data")
	srv := New(dataDir, st)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	rel := "notes.txt"
	older := []byte("version-1")
	req, _ := http.NewRequest(http.MethodPut, ts.URL+"/files/"+rel, bytes.NewReader(older))
	req.Header.Set("X-Mod-Time", "100")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	newer := []byte("version-2")
	req2, _ := http.NewRequest(http.MethodPut, ts.URL+"/files/"+rel, bytes.NewReader(newer))
	req2.Header.Set("X-Mod-Time", "200")
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatal(err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusNoContent {
		t.Fatalf("put status %d", resp2.StatusCode)
	}

	getResp, err := http.Get(ts.URL + "/files/" + rel)
	if err != nil {
		t.Fatal(err)
	}
	defer getResp.Body.Close()
	body, _ := io.ReadAll(getResp.Body)
	if string(body) != "version-2" {
		t.Fatalf("got %q", body)
	}

	// Stale write rejected
	stale, _ := http.NewRequest(http.MethodPut, ts.URL+"/files/"+rel, bytes.NewReader([]byte("stale")))
	stale.Header.Set("X-Mod-Time", "50")
	staleResp, _ := http.DefaultClient.Do(stale)
	staleResp.Body.Close()
	if staleResp.StatusCode != http.StatusConflict {
		t.Fatalf("expected conflict, got %d", staleResp.StatusCode)
	}
}

func TestMetaEndpoint(t *testing.T) {
	dir := t.TempDir()
	st, _ := store.Open(filepath.Join(dir, "m.db"))
	defer st.Close()
	srv := New(filepath.Join(dir, "d"), st)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	_ = st.Upsert(store.FileMeta{RelPath: "a.txt", Hash: "h", ModTime: time.Now(), Size: 1})
	resp, err := http.Get(ts.URL + "/meta/a.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
}
