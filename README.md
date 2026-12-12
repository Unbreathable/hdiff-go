# hdiff-go

> **Created by AI** — pending human review.

Pure-Go (`CGO_ENABLED=0`) bindings for [HDiffPatch](https://github.com/sisong/HDiffPatch) using [`purego`](https://github.com/ebitengine/purego) with embedded prebuilt shared libraries.

## Usage

```go
diff, err := hdiff.Diff(oldBytes, newBytes, hdiff.CompressZstd)
if err != nil {
	return err
}

patched, err := hdiff.Patch(oldBytes, diff, hdiff.CompressZstd)
if err != nil {
	return err
}
```

## Platforms

Prebuilt shared libraries live in `lib/` and are embedded per `GOOS`/`GOARCH`:

- `linux/amd64` (included)
- `linux/arm64`, `darwin/amd64`, `darwin/arm64`, `windows/amd64` (built via GitHub Actions workflow in `.github/workflows/build-libs.yml`)
