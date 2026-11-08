package store

import (
	"database/sql"
	"fmt"
	"time"

	_ "modernc.org/sqlite"
)

type FileMeta struct {
	RelPath   string
	Hash      string
	ModTime   time.Time
	Size      int64
	UpdatedAt time.Time
}

type Store struct {
	db *sql.DB
}

func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate() error {
	_, err := s.db.Exec(`
CREATE TABLE IF NOT EXISTS files (
  rel_path TEXT PRIMARY KEY,
  hash TEXT NOT NULL,
  mod_time INTEGER NOT NULL,
  size INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);`)
	return err
}

func (s *Store) Get(relPath string) (*FileMeta, error) {
	row := s.db.QueryRow(`SELECT rel_path, hash, mod_time, size, updated_at FROM files WHERE rel_path = ?`, relPath)
	var m FileMeta
	var modUnix, updUnix int64
	if err := row.Scan(&m.RelPath, &m.Hash, &modUnix, &m.Size, &updUnix); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	m.ModTime = time.Unix(modUnix, 0).UTC()
	m.UpdatedAt = time.Unix(updUnix, 0).UTC()
	return &m, nil
}

func (s *Store) Upsert(m FileMeta) error {
	now := time.Now().UTC()
	_, err := s.db.Exec(`
INSERT INTO files (rel_path, hash, mod_time, size, updated_at)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT(rel_path) DO UPDATE SET
  hash=excluded.hash,
  mod_time=excluded.mod_time,
  size=excluded.size,
  updated_at=excluded.updated_at`,
		m.RelPath, m.Hash, m.ModTime.Unix(), m.Size, now.Unix())
	return err
}

func (s *Store) Delete(relPath string) error {
	_, err := s.db.Exec(`DELETE FROM files WHERE rel_path = ?`, relPath)
	return err
}

func (s *Store) List() ([]FileMeta, error) {
	rows, err := s.db.Query(`SELECT rel_path, hash, mod_time, size, updated_at FROM files ORDER BY rel_path`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FileMeta
	for rows.Next() {
		var m FileMeta
		var modUnix, updUnix int64
		if err := rows.Scan(&m.RelPath, &m.Hash, &modUnix, &m.Size, &updUnix); err != nil {
			return nil, err
		}
		m.ModTime = time.Unix(modUnix, 0).UTC()
		m.UpdatedAt = time.Unix(updUnix, 0).UTC()
		out = append(out, m)
	}
	return out, rows.Err()
}

// ShouldAcceptRemote returns true if remote wins (last-write-wins by mod_time).
func ShouldAcceptRemote(local, remote *FileMeta) bool {
	if local == nil {
		return true
	}
	if remote == nil {
		return false
	}
	if remote.ModTime.After(local.ModTime) {
		return true
	}
	if remote.ModTime.Equal(local.ModTime) && remote.Hash != local.Hash {
		return remote.UpdatedAt.After(local.UpdatedAt)
	}
	return false
}

func (s *Store) String() string {
	return fmt.Sprintf("sqlite-store(%p)", s.db)
}
