package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func testSPA() http.Handler {
	return spa(fstest.MapFS{
		"index.html":    {Data: []byte("<html>painel</html>")},
		"assets/app.js": {Data: []byte("console.log(1)")},
	})
}

func TestUnknownAPIRouteAnswersJSON404(t *testing.T) {
	h := testSPA()
	for _, path := range []string{
		"/api/servidores",
		"/api/xpto",
		"/api/servers/nope/deep",
		"/api/",
		"/api",
	} {
		for _, method := range []string{"GET", "POST", "DELETE"} {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(method, path, nil))

			if rec.Code != http.StatusNotFound {
				t.Errorf("%s %s: status %d, queria 404", method, path, rec.Code)
			}
			if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
				t.Errorf("%s %s: content-type %q, queria JSON", method, path, ct)
			}
			var body struct {
				Err string `json:"error"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Errorf("%s %s: corpo não é JSON: %v (%s)", method, path, err, rec.Body.String())
				continue
			}
			if body.Err == "" {
				t.Errorf("%s %s: JSON sem campo error: %s", method, path, rec.Body.String())
			}
			if strings.Contains(rec.Body.String(), "<html") {
				t.Errorf("%s %s: devolveu HTML", method, path)
			}
		}
	}
}

func TestNonAPIPathsStillServeTheSPA(t *testing.T) {
	h := testSPA()
	for _, path := range []string{"/", "/players", "/settings", "/server/mc-teste", "/apiary"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))

		if rec.Code != http.StatusOK {
			t.Errorf("%s: status %d, queria 200", path, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "painel") {
			t.Errorf("%s: não devolveu o index da SPA: %s", path, rec.Body.String())
		}
	}
}

func TestAssetsAreStillServed(t *testing.T) {
	rec := httptest.NewRecorder()
	testSPA().ServeHTTP(rec, httptest.NewRequest("GET", "/assets/app.js", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	if rec.Body.String() != "console.log(1)" {
		t.Errorf("corpo: %q", rec.Body.String())
	}
	if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Errorf("asset sem cache longo: %q", cc)
	}
}

func TestIsAPIPath(t *testing.T) {
	yes := []string{"/api", "/api/", "/api/servers", "/api/x/y/z"}
	no := []string{"/", "/players", "/apiary", "/xapi/", "/settings", ""}
	for _, p := range yes {
		if !isAPIPath(p) {
			t.Errorf("%q devia ser rota de API", p)
		}
	}
	for _, p := range no {
		if isAPIPath(p) {
			t.Errorf("%q NÃO devia ser rota de API", p)
		}
	}
}
