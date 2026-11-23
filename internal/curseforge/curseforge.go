package curseforge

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
	apiBase       = "https://api.curseforge.com/v1"
	userAgent     = "painel-jogos/1.0"
	gameMinecraft = 432
	classMods     = 6
	classPlugins  = 5
)

// loaderType is the number CurseForge uses for each loader.
var loaderType = map[string]int{
	"forge": 1, "fabric": 4, "quilt": 5, "neoforge": 6,
}

type Client struct {
	http *http.Client
	base string
}

func New() *Client {
	return &Client{http: &http.Client{Timeout: 20 * time.Second}, base: apiBase}
}

func SetBaseForTest(c *Client, base string) { c.base = base }

var ErrNoKey = fmt.Errorf("o CurseForge precisa de uma chave de API: ponha a sua em Configurações")

type Project struct {
	ID          int    `json:"id"`
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Downloads   int64  `json:"downloads"`
	IconURL     string `json:"icon_url"`
	ProjectType string `json:"project_type"`
}

type cfMod struct {
	ID            int     `json:"id"`
	Name          string  `json:"name"`
	Slug          string  `json:"slug"`
	Summary       string  `json:"summary"`
	DownloadCount float64 `json:"downloadCount"`
	Logo          struct {
		URL string `json:"url"`
	} `json:"logo"`
}

type searchResponse struct {
	Data []cfMod `json:"data"`
}

func (c *Client) get(ctx context.Context, apiKey, path string, query url.Values, out any) error {
	if strings.TrimSpace(apiKey) == "" {
		return ErrNoKey
	}
	u := c.base + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("x-api-key", apiKey)
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("falando com o CurseForge: %w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return fmt.Errorf("o CurseForge recusou a chave de API: confira em Configurações")
	default:
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("CurseForge respondeu %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(out)
}

func (c *Client) Search(ctx context.Context, apiKey, query, projectType, loader, gameVersion string, limit int) ([]Project, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	class := classMods
	if projectType == "plugin" {
		class = classPlugins
	}
	q := url.Values{}
	q.Set("gameId", fmt.Sprint(gameMinecraft))
	q.Set("classId", fmt.Sprint(class))
	q.Set("searchFilter", query)
	q.Set("pageSize", fmt.Sprint(limit))
	q.Set("sortField", "2")
	q.Set("sortOrder", "desc")
	if gameVersion != "" {
		q.Set("gameVersion", gameVersion)
	}
	if n, ok := loaderType[strings.ToLower(loader)]; ok {
		q.Set("modLoaderType", fmt.Sprint(n))
	}

	var resp searchResponse
	if err := c.get(ctx, apiKey, "/mods/search", q, &resp); err != nil {
		return nil, err
	}
	out := make([]Project, 0, len(resp.Data))
	for _, m := range resp.Data {
		kind := "mod"
		if class == classPlugins {
			kind = "plugin"
		}
		out = append(out, Project{
			ID: m.ID, Slug: m.Slug, Title: m.Name, Description: m.Summary,
			Downloads: int64(m.DownloadCount), IconURL: m.Logo.URL, ProjectType: kind,
		})
	}
	return out, nil
}

func (c *Client) Project(ctx context.Context, apiKey, slug string) (Project, error) {
	hits, err := c.Search(ctx, apiKey, slug, "mod", "", "", 50)
	if err != nil {
		return Project{}, err
	}
	for _, h := range hits {
		if strings.EqualFold(h.Slug, slug) {
			return h, nil
		}
	}
	return Project{}, fmt.Errorf("não achei %q no CurseForge", slug)
}
