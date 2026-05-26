# nyasync

`nyasync` is a very small one-way file sync tool written in Go.

It has two binaries:

- `nyasyncs`: the server
- `nyasyncc`: the client

The sync direction is always:

- server -> client

The server declares what must exist and what must be removed. The client applies that state to a target directory.

## Goals

This project is intentionally small and simple:

- Linux-first
- Go standard library first
- HTTP only
- no database
- no authentication
- no HTTPS requirement
- no WebSocket
- no GUI
- no bidirectional sync
- no realtime watching

The focus is a stable, minimal MVP.

## How Sync Works

The server exposes two logical sets:

- `include`: files that must exist on the client
- `exclude`: files or directories that should be removed on the client

The client applies the following rules:

- If a path exists in `include`, the client must have that file.
- If a path exists in `exclude`, the client should remove that file.
- If a path exists in `exclude` as a directory, the client removes the directory only when it is empty.
- Any other client files are ignored.

This is not a mirror of the whole client directory. Only declared paths are managed.

## Important Semantics

### Include only syncs files

`include` only represents files.

Empty directories are not synced as desired state. Parent directories are created automatically when needed for included files.

### Exclude directories are not recursively force-deleted

If `exclude` contains a directory path:

- the client tries to remove that directory
- if the directory is empty, it is deleted
- if the directory is not empty, it is kept

This avoids destructive recursive deletion of unrelated client files.

### Same-path include/exclude file conflicts are resolved on the server

If the same file path exists in both `include` and `exclude`:

- the server resolves the conflict before returning `/manifest`
- the final manifest keeps the `include` entry
- the conflicting `exclude` file entry is removed

That means the client receives an already-normalized manifest.

### Same-content file reuse on the client

If the client needs an included file and there is an excluded file with the same SHA-256 but a different path:

- the client tries to reuse the local file first
- it prefers `rename` or move
- if move is not possible, it falls back to copying
- only if reuse fails does it download the file again

This reduces unnecessary downloads and preserves a simple local optimization path.

## Server

### Defaults

- host: `0.0.0.0`
- port: `8256`
- include dir: `./include`
- exclude dir: `./exclude`

### Environment Variables

You can override the defaults with:

- `NYASYNC_HOST`
- `NYASYNC_PORT`
- `NYASYNC_INCLUDE_DIR`
- `NYASYNC_EXCLUDE_DIR`

### Startup Behavior

On startup, the server:

1. scans `include` and `exclude`
2. builds a normalized manifest
3. precomputes SHA-256 for include files
4. stores file size and modification time for include files
5. serves an HTTP API

### Server File Validation Cache

The server does not recompute SHA-256 for every request by default.

For each include file, the server caches at startup:

- `sha256`
- `size`
- `mtime`

When `/file/{path}` is requested, the server:

1. checks the current file `size`
2. checks the current file `mtime`
3. if both match the cached values, it serves the file immediately
4. if they differ, it recomputes SHA-256 once
5. if the content no longer matches the cached startup state, it returns `409 Conflict`

This keeps the common path fast while still detecting post-startup file changes.

### API

- `GET /manifest`
- `GET /file/{path}`

The server rejects invalid or unsafe file paths. Relative paths must:

- use Unix-style `/`
- not be absolute
- not contain `..`
- already be normalized

Symlinks are ignored during scanning.

## Manifest Format

The manifest is JSON.

Example:

```json
{
  "include": [
    {
      "path": "bin/test.txt",
      "type": "file",
      "sha256": "...",
      "size": 123
    }
  ],
  "exclude": [
    {
      "path": "cache",
      "type": "dir"
    },
    {
      "path": "cache/tmp.txt",
      "type": "file"
    }
  ]
}
```

Rules:

- `path` is always relative
- `path` always uses `/`
- `path` never contains `..`
- `include` contains files only
- `exclude` can contain files and directories

## Client

The client does not read or write a config file.

It uses command-line arguments only.

### Usage

```bash
nyasyncc -c http://127.0.0.1:8256
nyasyncc -c http://127.0.0.1:8256 .
nyasyncc . -c http://127.0.0.1:8256
```

Arguments:

- `-c URL`: required, remote server base URL
- `[DIR]`: optional target directory

If `[DIR]` is omitted, the client syncs into the current directory.

### Client Sync Flow

The client performs these steps:

1. download `/manifest`
2. validate the manifest
3. normalize the sync plan based on the manifest already returned by the server
4. sync include files
5. delete remaining excluded files
6. remove excluded directories if they are empty

### File Sync Rules

For each include file:

- if the file does not exist, download or reuse it
- if the hash differs, replace it
- if the hash matches, skip it

### Safe Download and Replace

The client never overwrites a file directly.

It uses this process:

1. download to a temporary file
2. compute SHA-256 during download
3. verify the hash matches the manifest
4. atomically replace the target using `rename`

## Logging

The project uses simple log prefixes:

- `[INFO]`
- `[WARN]`
- `[ERROR]`

## Build

### Requirements

- Go 1.24+

### Make Targets

Build optimized binaries into `./bin`:

```bash
make server
make client
```

Cleanup:

```bash
make clean
```

The build uses:

- `-trimpath`
- `-ldflags='-s -w'`

### Direct Go Build

```bash
go build ./cmd/nyasyncs
go build ./cmd/nyasyncc
```

## Example

Server directory layout:

```text
include/
  1.txt
  app/config.json

exclude/
  cache/
  old.txt
```

Start the server:

```bash
./bin/nyasyncs
```

Sync into the current directory on the client side:

```bash
./bin/nyasyncc -c http://127.0.0.1:8256
```

Sync into a custom directory:

```bash
./bin/nyasyncc /path/to/target -c http://127.0.0.1:8256
```

## Project Layout

```text
cmd/
  nyasyncs/
  nyasyncc/

internal/
  client/
  fileutil/
  manifest/
  server/
```

### Package Overview

- `internal/client`: client CLI flow, HTTP fetch, sync plan, file sync logic
- `internal/server`: server startup, HTTP handlers, file serving
- `internal/manifest`: manifest model, scanning, normalization
- `internal/fileutil`: path safety and file hashing helpers

## Current Scope

This project intentionally does not try to solve:

- live synchronization
- conflict resolution between two writable peers
- remote change notifications
- authentication and authorization
- Windows-specific or macOS-specific UX
- preserving every possible file metadata detail

It is a small server-declared, client-applied one-way sync tool.
