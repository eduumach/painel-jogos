package manager

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

type Failure struct {
	Summary string   `json:"summary"`
	Hint    string   `json:"hint,omitempty"`
	Lines   []string `json:"lines,omitempty"`
}

var (
	reNoApplicable = regexp.MustCompile(`NoApplicableVersionsException\(`)
	reVersionName  = regexp.MustCompile(`name=([^,)]+?) for ([A-Za-z]+) ([0-9][0-9.]*)`)
	reVersionType  = regexp.MustCompile(`versionType=([a-z]+)`)
	rePreferred    = regexp.MustCompile(`VersionTypePref\(versionType=([a-z]+)`)
	reHelperError  = regexp.MustCompile(`\[mc-image-helper\].*ERROR\s*:\s*(.+)$`)
	reNotFound     = regexp.MustCompile(`(?i)(could not find|not found).*(project|mod|version)`)
)

// ExplainFailure turns the container log of a dead server into something the
// screen can show. The interesting line is the one itzg prints before the
// stack trace; the trace itself tells the player nothing.
func ExplainFailure(lines []string) (Failure, bool) {
	var errorLines []string
	for _, line := range lines {
		clean := stripANSI(line)
		if strings.HasPrefix(strings.TrimSpace(clean), "at ") {
			continue
		}
		if m := reHelperError.FindStringSubmatch(clean); m != nil {
			errorLines = append(errorLines, strings.TrimSpace(m[1]))
			continue
		}
		if reNoApplicable.MatchString(clean) {
			if f, ok := explainNoApplicableVersions(clean); ok {
				f.Lines = tail(errorLines, 3)
				return f, true
			}
		}
		if strings.Contains(clean, "Exception") || reNotFound.MatchString(clean) {
			errorLines = append(errorLines, strings.TrimSpace(clean))
		}
	}

	if len(errorLines) == 0 {
		return Failure{}, false
	}
	return Failure{
		Summary: "o container morreu enquanto preparava o servidor",
		Hint:    "a mensagem do log está abaixo; se falar de versão de mod, experimente aceitar versões beta",
		Lines:   tail(errorLines, 4),
	}, true
}

// explainNoApplicableVersions reads the exception itzg throws when every
// version of a dependency is of a type the server refuses — the beta-only
// dependency that killed the modpack.
func explainNoApplicableVersions(line string) (Failure, bool) {
	names := reVersionName.FindAllStringSubmatch(line, -1)
	if len(names) == 0 {
		return Failure{}, false
	}
	mod, loader, gameVersion := strings.TrimSpace(names[0][1]), names[0][2], names[0][3]
	if i := strings.LastIndex(mod, " "); i > 0 {
		mod = strings.TrimSpace(mod[:i])
	}

	available := map[string]bool{}
	for _, m := range reVersionType.FindAllStringSubmatch(line, -1) {
		available[m[1]] = true
	}
	wanted := "release"
	if m := rePreferred.FindStringSubmatch(line); m != nil {
		wanted = m[1]
		delete(available, wanted)
	}

	kinds := make([]string, 0, len(available))
	for k := range available {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	if len(kinds) == 0 {
		kinds = []string{"beta"}
	}

	f := Failure{
		Summary: fmt.Sprintf(
			"o mod %q só tem versão %s para %s %s, e este servidor está aceitando só %s — "+
				"por isso o download parou e nenhum mod foi instalado",
			mod, strings.Join(kinds, "/"), loader, gameVersion, wanted),
	}
	if available["beta"] || available["alpha"] {
		f.Hint = "ligue \"aceitar versões beta\" nesta aba e aplique de novo"
	}
	return f, true
}

var reANSI = regexp.MustCompile(`\x1b\[[0-9;]*m|\[[0-9];[0-9]+m|\[[0-9]+m`)

func stripANSI(s string) string { return reANSI.ReplaceAllString(s, "") }

func tail(lines []string, n int) []string {
	if len(lines) <= n {
		return lines
	}
	return lines[len(lines)-n:]
}
