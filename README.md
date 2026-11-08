# folder-sync

Dropbox-lite folder sync: **watch** a local directory, push/pull over HTTP, track metadata in **SQLite**, resolve conflicts with **last-write-wins** (newest `mod_time`, then `updated_at`).

## Commands

```bash
go build -o foldersync ./cmd/foldersync

# Terminal 1 — sync server
./foldersync server -addr :9090 -data ./sync-data -db ./sync-meta.db

# Terminal 2 — watch client folder
./foldersync watch -root ./my-folder -server http://localhost:9090

# One-shot full sync
./foldersync sync-once -root ./my-folder
```

## API

| Method | Path | Description |
|--------|------|-------------|
| `PUT` | `/files/{path}` | Upload file (`X-Mod-Time` header) |
| `GET` | `/files/{path}` | Download file |
| `DELETE` | `/files/{path}` | Remove file |
| `GET` | `/meta/{path}` | JSON metadata |
| `GET` | `/health` | Liveness |

Conflicting uploads return **409** when the server copy is newer.

## Layout

```
cmd/foldersync/       CLI (server, watch, sync-once)
internal/server/      HTTP API + conflict checks
internal/sync/        Watcher client + HTTP helpers
internal/store/       SQLite metadata + LWW logic
```

## Tests

```bash
go test ./...
```

## License

MIT — see [LICENSE](LICENSE).
