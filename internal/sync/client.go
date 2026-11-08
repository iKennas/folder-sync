package syncer

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/portfolio/folder-sync/internal/store"
)

type Client struct {
	Root      string
	ServerURL string
	Store     *store.Store
}

func HashFile(path string) (string, int64, time.Time, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, time.Time{}, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, time.Time{}, err
	}
	info, err := f.Stat()
	if err != nil {
		return "", 0, time.Time{}, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, info.ModTime().UTC(), nil
}

func (c *Client) SyncFile(rel string) error {
	abs := filepath.Join(c.Root, filepath.FromSlash(rel))
	hash, size, mod, err := HashFile(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return c.deleteRemote(rel)
		}
		return err
	}
	localMeta := &store.FileMeta{RelPath: rel, Hash: hash, ModTime: mod, Size: size}
	remoteMeta, err := c.fetchMeta(rel)
	if err != nil {
		return err
	}
	if !store.ShouldAcceptRemote(localMeta, remoteMeta) && remoteMeta != nil {
		return c.pullFile(rel, remoteMeta)
	}
	if remoteMeta != nil && remoteMeta.Hash == hash {
		return c.Store.Upsert(*localMeta)
	}
	if err := c.pushFile(rel, abs, localMeta); err != nil {
		return err
	}
	return c.Store.Upsert(*localMeta)
}

func (c *Client) Watch() error {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	defer w.Close()
	if err := filepath.Walk(c.Root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return w.Add(path)
		}
		return nil
	}); err != nil {
		return err
	}
	debounce := time.NewTimer(0)
	if !debounce.Stop() {
		<-debounce.C
	}
	pending := map[string]struct{}{}
	for {
		select {
		case ev, ok := <-w.Events:
			if !ok {
				return nil
			}
			if ev.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Remove|fsnotify.Rename) != 0 {
				rel, _ := filepath.Rel(c.Root, ev.Name)
				if rel != "" && !strings.HasPrefix(rel, ".") {
					pending[filepath.ToSlash(rel)] = struct{}{}
					debounce.Reset(300 * time.Millisecond)
				}
			}
		case <-debounce.C:
			for rel := range pending {
				_ = c.SyncFile(rel)
			}
			pending = map[string]struct{}{}
		case err, ok := <-w.Errors:
			if !ok {
				return nil
			}
			return err
		}
	}
}

func (c *Client) pushFile(rel, abs string, meta *store.FileMeta) error {
	data, err := os.ReadFile(abs)
	if err != nil {
		return err
	}
	return HTTPPut(c.ServerURL+"/files/"+escapePath(rel), data, meta)
}

func (c *Client) pullFile(rel string, remote *store.FileMeta) error {
	data, err := HTTPGet(c.ServerURL + "/files/" + escapePath(rel))
	if err != nil {
		return err
	}
	abs := filepath.Join(c.Root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0755); err != nil {
		return err
	}
	if err := os.WriteFile(abs, data, 0644); err != nil {
		return err
	}
	return c.Store.Upsert(*remote)
}

func (c *Client) deleteRemote(rel string) error {
	if err := HTTPDelete(c.ServerURL + "/files/" + escapePath(rel)); err != nil {
		return err
	}
	return c.Store.Delete(rel)
}

func (c *Client) fetchMeta(rel string) (*store.FileMeta, error) {
	return HTTPGetMeta(c.ServerURL + "/meta/" + escapePath(rel))
}

func escapePath(rel string) string {
	return strings.ReplaceAll(rel, "/", "%2F")
}

func ContentHash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func EqualHash(a, b string) bool {
	return bytes.Equal([]byte(a), []byte(b))
}
