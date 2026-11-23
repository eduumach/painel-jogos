package web

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"html"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"
)

const (
	avatarByUUID = "https://crafatar.com/avatars/%s?size=64&overlay"
	avatarByName = "https://minotar.net/helm/%s/64.png"
	uuidByName   = "https://api.mojang.com/users/profiles/minecraft/%s"

	avatarTTL    = 7 * 24 * time.Hour
	avatarMaxB   = 64 * 1024
	avatarDir    = "avatares"
	avatarUserAg = "painel-jogos/1.0"
)

var validNick = regexp.MustCompile(`^[A-Za-z0-9_]{1,16}$`)

var avatarClient = &http.Client{Timeout: 6 * time.Second}

// The browser never talks to the skin service: the panel fetches the head
// once, keeps it on disk, and serves it from there. No nick and no visitor
// address leaves this machine on a screen render, and the panel still draws
// faces with the network down.
func (s *Server) getAvatar(w http.ResponseWriter, r *http.Request) {
	nick := r.PathValue("nick")
	if !validNick.MatchString(nick) {
		writeGeneratedAvatar(w, nick)
		return
	}

	dir := filepath.Join(s.g.Options().Data(), avatarDir)
	file := filepath.Join(dir, strings.ToLower(nick)+".png")

	if b, err := os.ReadFile(file); err == nil {
		if info, err := os.Stat(file); err == nil && time.Since(info.ModTime()) < avatarTTL {
			servePNG(w, b)
			return
		}
	}

	b, err := s.fetchAvatar(r, nick, dir)
	if err != nil {
		writeGeneratedAvatar(w, nick)
		return
	}
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(file, b, 0o644)
	servePNG(w, b)
}

func (s *Server) fetchAvatar(r *http.Request, nick, dir string) ([]byte, error) {
	if uuid := s.playerUUID(nick); uuid != "" {
		if b, err := getImage(r, fmt.Sprintf(avatarByUUID, uuid)); err == nil {
			return b, nil
		}
	}
	if known, err := nickIsKnown(r, nick, dir); err != nil || !known {
		return nil, fmt.Errorf("nick sem skin conhecido")
	}
	return getImage(r, fmt.Sprintf(avatarByName, nick))
}

// usercache.json is what the server itself wrote about who logged in, so it
// beats asking a stranger for the name.
func (s *Server) playerUUID(nick string) string {
	want := strings.ToLower(nick)
	for _, v := range s.g.View() {
		b, err := os.ReadFile(filepath.Join(v.DataDir, "usercache.json"))
		if err != nil {
			continue
		}
		var cache []struct {
			Name string `json:"name"`
			UUID string `json:"uuid"`
		}
		if json.Unmarshal(b, &cache) != nil {
			continue
		}
		for _, e := range cache {
			if strings.ToLower(e.Name) == want && e.UUID != "" {
				return strings.ReplaceAll(e.UUID, "-", "")
			}
		}
	}
	return ""
}

func nickIsKnown(r *http.Request, nick, dir string) (bool, error) {
	marker := filepath.Join(dir, strings.ToLower(nick)+".desconhecido")
	if info, err := os.Stat(marker); err == nil && time.Since(info.ModTime()) < avatarTTL {
		return false, nil
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet,
		fmt.Sprintf(uuidByName, nick), nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("User-Agent", avatarUserAg)
	resp, err := avatarClient.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode == http.StatusOK {
		return true, nil
	}
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusNoContent {
		_ = os.MkdirAll(dir, 0o755)
		_ = os.WriteFile(marker, nil, 0o644)
		return false, nil
	}
	return false, fmt.Errorf("mojang respondeu %d", resp.StatusCode)
}

func getImage(r *http.Request, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", avatarUserAg)
	resp, err := avatarClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("skin: HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, avatarMaxB))
	if err != nil {
		return nil, err
	}
	if len(b) < 64 || string(b[1:4]) != "PNG" {
		return nil, fmt.Errorf("skin: não é PNG")
	}
	return b, nil
}

func servePNG(w http.ResponseWriter, b []byte) {
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(b)
}

func writeGeneratedAvatar(w http.ResponseWriter, nick string) {
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = io.WriteString(w, generatedAvatar(nick))
}

func generatedAvatar(nick string) string {
	hue, initials := avatarLook(nick)
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64" role="img">`+
		`<rect width="64" height="64" fill="hsl(%d 42%% 52%%)"/>`+
		`<text x="32" y="33" fill="#fff" font-family="system-ui, sans-serif" font-size="30"`+
		` font-weight="500" text-anchor="middle" dominant-baseline="central">%s</text></svg>`,
		hue, html.EscapeString(initials))
}

func avatarLook(nick string) (hue int, initials string) {
	clean := strings.TrimSpace(nick)
	if clean == "" {
		return 210, "?"
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(strings.ToLower(clean)))
	hue = int(h.Sum32() % 360)

	// Só letra e número entram no desenho: o nick pode ser qualquer coisa que
	// veio pela URL, e isto aqui vira um documento SVG servido pelo painel.
	runes := []rune(clean)
	initials = letterOrMark(runes[0])
	for i, r := range runes {
		if i > 0 && (r == '_' || r == '-' || r == '.') && i+1 < len(runes) {
			initials += letterOrMark(runes[i+1])
			break
		}
	}
	return hue, initials
}

func letterOrMark(r rune) string {
	if unicode.IsLetter(r) || unicode.IsDigit(r) {
		return strings.ToUpper(string(r))
	}
	return "?"
}
