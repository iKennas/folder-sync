package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"github.com/portfolio/folder-sync/internal/server"
	"github.com/portfolio/folder-sync/internal/store"
	syncer "github.com/portfolio/folder-sync/internal/sync"
)

func main() {
	if len(os.Args) < 2 {
		log.Fatal("usage: foldersync server|watch|sync-once")
	}
	switch os.Args[1] {
	case "server":
		cmdServer()
	case "watch":
		cmdWatch()
	case "sync-once":
		cmdSyncOnce()
	default:
		log.Fatal("unknown command")
	}
}

func cmdServer() {
	fs := flag.NewFlagSet("server", flag.ExitOnError)
	addr := fs.String("addr", ":9090", "listen address")
	data := fs.String("data", "./sync-data", "file storage directory")
	db := fs.String("db", "./sync-meta.db", "sqlite metadata path")
	_ = fs.Parse(os.Args[2:])
	_ = os.MkdirAll(*data, 0755)
	st, err := store.Open(*db)
	if err != nil {
		log.Fatal(err)
	}
	defer st.Close()
	srv := server.New(*data, st)
	log.Printf("folder-sync server on %s", *addr)
	log.Fatal(http.ListenAndServe(*addr, srv.Handler()))
}

func cmdWatch() {
	fs := flag.NewFlagSet("watch", flag.ExitOnError)
	root := fs.String("root", ".", "folder to watch")
	url := fs.String("server", "http://localhost:9090", "server URL")
	db := fs.String("db", "./client-meta.db", "local sqlite metadata")
	_ = fs.Parse(os.Args[2:])
	st, err := store.Open(*db)
	if err != nil {
		log.Fatal(err)
	}
	defer st.Close()
	c := &syncer.Client{Root: *root, ServerURL: *url, Store: st}
	log.Printf("watching %s → %s", *root, *url)
	log.Fatal(c.Watch())
}

func cmdSyncOnce() {
	fs := flag.NewFlagSet("sync-once", flag.ExitOnError)
	root := fs.String("root", ".", "folder to sync")
	url := fs.String("server", "http://localhost:9090", "server URL")
	db := fs.String("db", "./client-meta.db", "local sqlite metadata")
	_ = fs.Parse(os.Args[2:])
	st, err := store.Open(*db)
	if err != nil {
		log.Fatal(err)
	}
	defer st.Close()
	c := &syncer.Client{Root: *root, ServerURL: *url, Store: st}
	filepath.Walk(*root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(*root, path)
		return c.SyncFile(filepath.ToSlash(rel))
	})
}
