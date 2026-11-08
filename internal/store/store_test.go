package store

import (
	"path/filepath"
	"testing"
	"time"
)

func TestUpsertAndGet(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "meta.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	m := FileMeta{RelPath: "docs/a.txt", Hash: "abc", ModTime: time.Now().UTC(), Size: 10}
	if err := s.Upsert(m); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get("docs/a.txt")
	if err != nil || got.Hash != "abc" {
		t.Fatalf("got %+v err %v", got, err)
	}
}

func TestLastWriteWins(t *testing.T) {
	older := &FileMeta{ModTime: time.Unix(100, 0), Hash: "a", UpdatedAt: time.Unix(100, 0)}
	newer := &FileMeta{ModTime: time.Unix(200, 0), Hash: "b", UpdatedAt: time.Unix(200, 0)}
	if !ShouldAcceptRemote(older, newer) {
		t.Fatal("remote newer mod_time should win")
	}
	if ShouldAcceptRemote(newer, older) {
		t.Fatal("local newer should win")
	}
}

func TestTieBreakByUpdatedAt(t *testing.T) {
	local := &FileMeta{ModTime: time.Unix(100, 0), Hash: "a", UpdatedAt: time.Unix(50, 0)}
	remote := &FileMeta{ModTime: time.Unix(100, 0), Hash: "b", UpdatedAt: time.Unix(150, 0)}
	if !ShouldAcceptRemote(local, remote) {
		t.Fatal("remote newer updated_at should win on tie")
	}
}
