package modrinth

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	apiBase = "https://api.modrinth.com/v2"
	// A generic project agent: Modrinth asks callers to identify themselves,
	// and nothing about whoever runs the panel belongs in an outgoing header.
	userAgent = "painel-jogos/1.0"
)

type Client struct {
	http *http.Client
	base string
}

func New() *Client {
	return &Client{http: &http.Client{Timeout: 20 * time.Second}, base: apiBase}
}

func (c *Client) get(ctx context.Context, path string, query url.Values, out any) error {
	u := c.base + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("falando com o Modrinth: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("Modrinth respondeu %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(out)
}

var ErrNotFound = fmt.Errorf("não encontrado no Modrinth")

type Project struct {
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Downloads   int64  `json:"downloads"`
	ClientSide  string `json:"client_side"`
	ServerSide  string `json:"server_side"`
	ProjectType string `json:"project_type"`
	IconURL     string `json:"icon_url"`
}

type searchHit struct {
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Downloads   int64  `json:"downloads"`
	ClientSide  string `json:"client_side"`
	ServerSide  string `json:"server_side"`
	ProjectType string `json:"project_type"`
	IconURL     string `json:"icon_url"`
}

type searchResponse struct {
	Hits []searchHit `json:"hits"`
}

func facet(values ...string) string {
	quoted := make([]string, 0, len(values))
	for _, v := range values {
		quoted = append(quoted, `"`+v+`"`)
	}
	return "[" + strings.Join(quoted, ",") + "]"
}

func (c *Client) Search(ctx context.Context, query, projectType, loader, gameVersion string, limit int) ([]Project, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	if projectType == "" {
		projectType = "mod"
	}
	facets := []string{facet("project_type:" + projectType)}
	if loader != "" {
		facets = append(facets, facet("categories:"+strings.ToLower(loader)))
	}
	if gameVersion != "" {
		facets = append(facets, facet("versions:"+gameVersion))
	}

	q := url.Values{}
	q.Set("query", query)
	q.Set("limit", fmt.Sprint(limit))
	q.Set("index", "relevance")
	q.Set("facets", "["+strings.Join(facets, ",")+"]")

	var resp searchResponse
	if err := c.get(ctx, "/search", q, &resp); err != nil {
		return nil, err
	}
	out := make([]Project, 0, len(resp.Hits))
	for _, h := range resp.Hits {
		out = append(out, Project(h))
	}
	return out, nil
}

func (c *Client) Project(ctx context.Context, slug string) (Project, error) {
	var p Project
	err := c.get(ctx, "/project/"+url.PathEscape(slug), nil, &p)
	return p, err
}

type FileHashes struct {
	SHA1   string `json:"sha1"`
	SHA512 string `json:"sha512"`
}

type File struct {
	URL      string     `json:"url"`
	Filename string     `json:"filename"`
	Hashes   FileHashes `json:"hashes"`
	Size     int64      `json:"size"`
	Primary  bool       `json:"primary"`
}

type Version struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	VersionNumber string   `json:"version_number"`
	GameVersions  []string `json:"game_versions"`
	Loaders       []string `json:"loaders"`
	Files         []File   `json:"files"`
	DatePublished string   `json:"date_published"`
}

// PrimaryFile is the jar a launcher should download.
func (v Version) PrimaryFile() (File, bool) {
	for _, f := range v.Files {
		if f.Primary {
			return f, true
		}
	}
	if len(v.Files) > 0 {
		return v.Files[0], true
	}
	return File{}, false
}

func (c *Client) Versions(ctx context.Context, slug, loader, gameVersion string) ([]Version, error) {
	q := url.Values{}
	if loader != "" {
		q.Set("loaders", facet(strings.ToLower(loader)))
	}
	if gameVersion != "" {
		q.Set("game_versions", facet(gameVersion))
	}
	var out []Version
	err := c.get(ctx, "/project/"+url.PathEscape(slug)+"/version", q, &out)
	return out, err
}

// LatestVersion is the newest release that matches the loader and the game
// version. Modrinth already returns them newest first.
func (c *Client) LatestVersion(ctx context.Context, slug, loader, gameVersion string) (Version, error) {
	versions, err := c.Versions(ctx, slug, loader, gameVersion)
	if err != nil {
		return Version{}, err
	}
	if len(versions) == 0 {
		return Version{}, fmt.Errorf("%q não tem versão para %s %s", slug, loader, gameVersion)
	}
	return versions[0], nil
}

// SetBaseForTest points the client at a stub server.
func SetBaseForTest(c *Client, base string) { c.base = base }
