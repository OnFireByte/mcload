// Package curseforge resolves modpack references and locates their server
// packs through CurseForge's keyless web API.
package curseforge

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	apiBase     = "https://www.curseforge.com/api/v1"
	cfwidgetURL = "https://api.cfwidget.com"
	userAgent   = "mchost/0.1 (+https://github.com/onfirebyte/mchost)"
	pageSize    = 50
	maxPages    = 100
)

// File is a CurseForge file object. It models both a Modpack File and an
// Additional File.
type File struct {
	ID            int64     `json:"id"`
	DisplayName   string    `json:"displayName"`
	FileName      string    `json:"fileName"`
	FileLength    int64     `json:"fileLength"`
	DateCreated   time.Time `json:"dateCreated"`
	ReleaseType   int       `json:"releaseType"`
	GameVersions  []string  `json:"gameVersions"`
	HasServerPack bool      `json:"hasServerPack"`
}

// Client is a CurseForge web-API client.
type Client struct {
	http *http.Client
}

// NewClient returns a Client with sane timeouts.
func NewClient() *Client {
	return &Client{http: &http.Client{Timeout: 60 * time.Second}}
}

// Reference is a parsed user-supplied modpack identifier.
type Reference struct {
	Game     string
	Category string
	Slug     string
	ModID    int64
	HasID    bool
}

// ParseReference turns a URL, a slug, or a numeric project id into a Reference.
func ParseReference(ref string) (Reference, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return Reference{}, fmt.Errorf("empty reference")
	}

	if u, err := url.Parse(ref); err == nil && u.Host != "" {
		segments := splitPath(u.Path)
		switch {
		case len(segments) >= 3:
			return Reference{Game: segments[0], Category: segments[1], Slug: segments[2]}, nil
		case len(segments) == 1:
			return Reference{Game: "minecraft", Category: "modpacks", Slug: segments[0]}, nil
		default:
			return Reference{}, fmt.Errorf("unrecognised curseforge url: %q", ref)
		}
	}

	if id, err := strconv.ParseInt(ref, 10, 64); err == nil {
		return Reference{ModID: id, HasID: true}, nil
	}

	return Reference{Game: "minecraft", Category: "modpacks", Slug: ref}, nil
}

// Resolve returns the numeric project id for a reference, looking up the slug
// via cfwidget when the reference is not already numeric.
func (c *Client) Resolve(ctx context.Context, ref string) (Reference, error) {
	r, err := ParseReference(ref)
	if err != nil {
		return Reference{}, err
	}
	if r.HasID {
		return r, nil
	}

	endpoint := fmt.Sprintf("%s/%s/%s/%s", cfwidgetURL, r.Game, r.Category, url.PathEscape(r.Slug))
	var resp struct {
		ID int64 `json:"id"`
	}
	if err := c.getJSON(ctx, endpoint, &resp); err != nil {
		return Reference{}, fmt.Errorf("resolving %q: %w", r.Slug, err)
	}
	if resp.ID == 0 {
		return Reference{}, fmt.Errorf("no modpack found for %q", r.Slug)
	}
	r.ModID = resp.ID
	r.HasID = true
	return r, nil
}

// Files returns every Modpack File of a project.
func (c *Client) Files(ctx context.Context, modID int64) ([]File, error) {
	var all []File
	for page := 0; page < maxPages; page++ {
		endpoint := fmt.Sprintf("%s/mods/%d/files?pageIndex=%d&pageSize=%d", apiBase, modID, page, pageSize)
		var resp struct {
			Data       []File `json:"data"`
			Pagination struct {
				TotalCount int `json:"totalCount"`
			} `json:"pagination"`
		}
		if err := c.getJSON(ctx, endpoint, &resp); err != nil {
			return nil, err
		}
		all = append(all, resp.Data...)
		if len(resp.Data) == 0 || len(all) >= resp.Pagination.TotalCount {
			break
		}
	}
	return all, nil
}

// AdditionalFiles returns the Additional Files attached to a Modpack File.
func (c *Client) AdditionalFiles(ctx context.Context, modID, fileID int64) ([]File, error) {
	endpoint := fmt.Sprintf("%s/mods/%d/files/%d/additional-files", apiBase, modID, fileID)
	var resp struct {
		Data []File `json:"data"`
	}
	if err := c.getJSON(ctx, endpoint, &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

// WithServerPack returns only the files that report an available Server Pack.
func WithServerPack(files []File) []File {
	out := make([]File, 0, len(files))
	for _, f := range files {
		if f.HasServerPack {
			out = append(out, f)
		}
	}
	return out
}

// ServerPack picks the Server Pack out of a set of Additional Files. It returns
// false when none of the names identifies a server pack.
func ServerPack(files []File) (File, bool) {
	for _, f := range files {
		if strings.Contains(strings.ToLower(f.FileName), "server") {
			return f, true
		}
	}
	return File{}, false
}

// DownloadURLs returns the candidate download URLs for a file, in preference
// order: the web API download endpoint, then the Forge CDN.
func DownloadURLs(modID, fileID int64, fileName string) []string {
	return []string{
		fmt.Sprintf("%s/mods/%d/files/%d/download", apiBase, modID, fileID),
		fmt.Sprintf("https://mediafilez.forgecdn.net/files/%d/%d/%s", fileID/1000, fileID%1000, url.PathEscape(fileName)),
	}
}

func (c *Client) getJSON(ctx context.Context, endpoint string, v any) error {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return err
		}
		req.Header.Set("User-Agent", userAgent)
		req.Header.Set("Accept", "application/json")

		resp, err := c.http.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			lastErr = err
			continue
		}
		if resp.StatusCode != http.StatusOK {
			lastErr = fmt.Errorf("http %s", resp.Status)
			continue
		}
		if err := json.Unmarshal(body, v); err != nil {
			return fmt.Errorf("decoding response from %s: %w", endpoint, err)
		}
		return nil
	}
	return lastErr
}

func splitPath(p string) []string {
	var out []string
	for _, s := range strings.Split(strings.Trim(p, "/"), "/") {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}
