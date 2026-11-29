# Filesystem

Guards around Goravel's Storage: serialised disk resolution, a thin
decorator of the official S3 driver, and a start-up check of the default disk.

## What it does

Storage in the starter is Goravel's own filesystem: the Storage facade, the
framework's `Driver` contract and, for object storage, the official
`github.com/goravel/s3` driver. This package adds no storage implementation.
It holds no client and sends no request of its own.

- `Disk(name)` and `From(storage, name)` return a disk of the Storage facade
  under one lock. Goravel builds a disk on first use in a map without a
  lock, so two requests naming a disk at the same time can stop the process
  with `concurrent map read and map write`.
- `ObjectDisk(name, endpointRequired)` is the `via` callback of the `s3` and
  `r2` disks in `config/filesystems.go`. It builds the `goravel/s3` driver
  and returns it behind a decorator that passes every call to the driver and
  corrects four behaviours of v1.18.0:

  | Call | Driver v1.18.0 | Decorator |
  | --- | --- | --- |
  | `Delete` | Discards the batch answer, so a key the service refused is reported as deleted | Looks every key up afterwards; an object still there, or a lookup that fails, is an error naming the key. Batches of at most 1000 keys |
  | `Copy`, `Move` | Sends the copy source unencoded, so a key with `+`, `%`, a space or a non-ASCII letter is not found | URL-encodes the source; `Move` uses the confirmed `Delete` |
  | `DeleteDirectory` | Lists the next page without the directory prefix and deletes outside the directory past 1000 objects | Returns an error before any request |
  | `WithContext` | Returns the bare driver, or nil when it cannot rebuild itself | Keeps the corrections on the bound driver; returns itself for nil |

  With `endpointRequired`, a disk whose endpoint is empty is refused with
  `please set <disk> configuration first: its endpoint is empty`.
- `RequireDefault(app)` runs in `CoreProvider.Boot`. When the default disk
  cannot be built, Goravel only logs the error and the Storage facade is nil
  for every disk. The start then stops with
  `FILESYSTEM_DISK=<disk>: the default filesystem disk cannot be built: <cause>`.

## Usage

Resolve a disk by name, then use the framework's `Driver` as usual:

```go
disk := corefilesystem.Disk(facades.Config().GetString("files.disk", "local"))
err := disk.WithContext(ctx).Put(key, content)
```

Inside a provider that holds the application instance:

```go
disk := corefilesystem.From(app.MakeStorage(), name)
```

The default disk needs no name and no lock: `facades.Storage().Put(...)`.

Do not call `facades.Storage().Disk(name)` or `DeleteDirectory` in
`bootstrap/`, `core/` or `modules/`; `go test ./tests/architecture` rejects
both.

## Testing

```bash
go test -race ./core/filesystem
go test ./tests/integration/storage
```

The first runs the lock and the decorator against in-memory stand-ins. The
second boots the application and runs both disks against an in-process fake
S3 server.

## Limitations

- The decorator cannot see inside the driver. It confirms a delete with one
  `HeadObject` per key, so on a bucket with versioning a deleted key reads
  as gone while a noncurrent version remains.
- The lock covers callers of `Disk` and `From` only.
- Everything else is the driver's behaviour, unchanged: see
  [Using S3 or Cloudflare R2](../../docs/object-storage.md).
