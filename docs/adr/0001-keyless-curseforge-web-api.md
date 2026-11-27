# Use CurseForge's keyless web API instead of the official keyed API

To list a **Modpack**'s files and locate its **Server Packs**, mcload calls the
undocumented, unauthenticated endpoints under
`https://www.curseforge.com/api/v1/...` (`files`, `additional-files`,
`download`) plus `api.cfwidget.com` for slug→id resolution. The official
CurseForge Eternal API would require every user to register an API key, which
defeats a zero-config CLI; we accept dependence on undocumented endpoints that
may change or rate-limit without notice.

## Considered Options

- **Official CurseForge Eternal API** — stable and documented, but requires a
  per-user API key. Rejected for a zero-config tool.
- **cfwidget only** — keyless and gives the file list, but does not expose the
  `Server Pack` linkage, so server packs would have to be guessed by filename.
- **HTML scraping** — the site returns `403` to non-browser clients; not viable.
