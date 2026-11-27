# mcload

Download and install a CurseForge modpack's **server pack** from the command line.

Point it at a modpack and it lists the releases that ship a server pack, lets you
filter and pick one, downloads the server archive, and extracts it flat into the
directory you choose. No API key, no launcher.

```
$ mcload https://www.curseforge.com/minecraft/modpacks/society-sunlit-valley
• Resolving society-sunlit-valley…
✓ Found 59 of 85 versions with a server pack.

filter: ▌
type to filter · ↑/↓ select · enter confirm · esc clears filter

> Society - Sunlit Valley - 4.2.2    2026-11-24
  Society - Sunlit Valley - 4.2.1    2026-11-20
  Society - Sunlit Valley - 4.2.0    2026-11-19

  3 of 59
```

## Install

Linux and macOS, no Go toolchain needed:

```sh
curl -fsSL https://raw.githubusercontent.com/OnFireByte/mcload/main/install.sh | sh
```

The script picks the right binary for your OS and architecture, verifies it
against the release's `checksums.txt`, and installs to `/usr/local/bin` when
writable, otherwise `~/.local/bin`. Override either:

```sh
MCLOAD_VERSION=v0.1.0 MCLOAD_INSTALL_DIR="$HOME/bin" \
  curl -fsSL https://raw.githubusercontent.com/OnFireByte/mcload/main/install.sh | sh
```

Prebuilt archives are also on the
[releases page](https://github.com/OnFireByte/mcload/releases): Linux and macOS
`amd64`/`arm64` (`.tar.gz`), Windows `amd64` (`.zip`).

With a Go toolchain (1.27.4+):

```sh
go install github.com/OnFireByte/mcload@latest
```

Or build from source:

```sh
go build -o bin/mcload .        # bin/mcload.exe on Windows
```

## Usage

```sh
mcload <url|slug|project-id>
mcload                       # prompts for a reference
```

All of these work:

```sh
mcload https://www.curseforge.com/minecraft/modpacks/society-sunlit-valley
mcload https://www.curseforge.com/minecraft/modpacks/society-sunlit-valley/files/9792131
mcload society-sunlit-valley
mcload 1093382
```

## Keys

| Stage | Keys |
| --- | --- |
| Any | `ctrl+c` quit |
| Reference prompt | `enter` resolve |
| Version list | type to filter · `↑`/`↓` (or `ctrl+p`/`ctrl+n`) move · `enter` select · `esc` clear filter, then quit |
| Install target | `↑`/`↓` (or `1`/`2`) choose · `enter` confirm · `esc` quit |
| Subdirectory name | type to override the default · `enter` accept · `esc` back |

The default subdirectory name is `<slug>-<version>`, lowercased and sanitized —
e.g. `society-sunlit-valley-4.2.2`.

## What it does

1. Resolves the reference to a CurseForge project id.
2. Fetches every release and keeps only those that report a server pack.
3. Fetches the selected release's additional files and picks the server pack.
4. Downloads it, verifying the byte count against CurseForge's metadata.
5. Validates the archive, then extracts it into the chosen directory through an
   `os.Root` sandbox — overwriting existing files and refusing anything that
   would escape the target, including via an existing symbolic link.
6. Deletes the downloaded archive on success.

Progress renders inline, installer style: completed steps stay in your
scrollback, and only the active prompt redraws.

## Notes and limitations

- **No API key.** mcload uses CurseForge's undocumented, unauthenticated web
  endpoints plus `api.cfwidget.com` for slug lookup. See
  [`docs/adr/0001-keyless-curseforge-web-api.md`](docs/adr/0001-keyless-curseforge-web-api.md).
  These endpoints may change or rate-limit without notice.
- **Version rows show no size.** The file list only knows the *client* archive's
  size, which is roughly an eighth of the server pack's. The real server pack
  name and size are printed once the version is selected.
- **Integrity.** Downloads are checked against `Content-Length`, and Go's zip
  reader validates each entry's CRC-32 while extracting. There is no
  cryptographic hash: the keyless API exposes none, and the CDN's `ETag` is an
  S3 multipart digest that cannot be recomputed from the file.
- **Extraction is not atomic.** If mcload is killed mid-extract, the target can
  hold a partial install; the archive is kept in that case.
- **Packs without a server pack** are not listed at all.

## Development

```sh
go test ./...       # unit tests, no network
go vet ./...
gofmt -l .
```

Layout:

| Path | Purpose |
| --- | --- |
| `main.go` | wiring and exit codes |
| `internal/curseforge` | reference parsing, file listing, server-pack lookup |
| `internal/download` | URL fallback, retries, size check, progress |
| `internal/extract` | zip → directory, overwrite, zip-slip guard |
| `internal/tui` | inline bubbletea front end; no domain logic |

The TUI is deliberately thin — swap it out and the three packages below it still
work.

Terminology used by the code and docs is defined in [`GLOSSARY.md`](GLOSSARY.md).

### Releasing

Pushing a `v*` tag builds Linux/macOS/Windows binaries and publishes them with
checksums:

```sh
git tag v0.1.0
git push origin main --tags
```

`install.sh` reads the latest release from the GitHub API, so no update is
needed after a tag.
