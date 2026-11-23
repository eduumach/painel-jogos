package mcp

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Minecraft reads datapacks from inside the world folder, but the world
// itself must stay off limits. The logical root "datapacks/" is therefore
// mapped onto "<level>/datapacks/", and nothing else under the world is
// reachable.
var logicalRoots = map[string]string{
	"datapacks": "",
	"config":    "config",
}

type Sandbox struct {
	DataDir   string
	LevelName string
}

func (s Sandbox) physicalRoot(logical string) (string, bool) {
	switch logical {
	case "datapacks":
		level := s.LevelName
		if level == "" {
			level = "world"
		}
		return filepath.Join(level, "datapacks"), true
	case "config":
		return "config", true
	default:
		return "", false
	}
}

// Resolve turns a request path such as "datapacks/historia/pack.mcmeta" into
// an absolute path, refusing anything that tries to leave the sandbox.
func (s Sandbox) Resolve(rel string) (string, error) {
	if s.DataDir == "" {
		return "", fmt.Errorf("servidor sem pasta de dados")
	}
	if rel == "" {
		return "", fmt.Errorf("informe o caminho")
	}
	if filepath.IsAbs(rel) || strings.HasPrefix(rel, "~") {
		return "", fmt.Errorf("caminho absoluto não é permitido: use datapacks/... ou config/...")
	}
	if strings.ContainsRune(rel, '\x00') {
		return "", fmt.Errorf("caminho inválido")
	}

	clean := filepath.Clean("/" + filepath.ToSlash(rel))
	clean = strings.TrimPrefix(clean, "/")
	if clean == "" || clean == "." {
		return "", fmt.Errorf("informe o caminho")
	}
	parts := strings.Split(clean, "/")
	root, ok := s.physicalRoot(parts[0])
	if !ok {
		allowed := make([]string, 0, len(logicalRoots))
		for k := range logicalRoots {
			allowed = append(allowed, k+"/")
		}
		return "", fmt.Errorf("só dá para mexer em %s — %q está fora",
			strings.Join(allowed, " e "), parts[0])
	}

	full := filepath.Join(s.DataDir, root, filepath.Join(parts[1:]...))
	base := filepath.Join(s.DataDir, root)

	if err := insideAfterSymlinks(base, full); err != nil {
		return "", err
	}
	return full, nil
}

// insideAfterSymlinks walks up to the deepest ancestor that exists and makes
// sure the real path still sits under the sandbox, so a symlink cannot be
// used as a way out.
func insideAfterSymlinks(base, full string) error {
	realBase, err := resolveDeepest(base)
	if err != nil {
		return err
	}
	realFull, err := resolveDeepest(full)
	if err != nil {
		return err
	}
	if realFull == realBase {
		return nil
	}
	if !strings.HasPrefix(realFull, realBase+string(os.PathSeparator)) {
		return fmt.Errorf("o caminho sai da pasta permitida")
	}
	return nil
}

func resolveDeepest(path string) (string, error) {
	remainder := ""
	current := filepath.Clean(path)
	for {
		resolved, err := filepath.EvalSymlinks(current)
		if err == nil {
			if remainder == "" {
				return resolved, nil
			}
			return filepath.Join(resolved, remainder), nil
		}
		if !os.IsNotExist(err) {
			return "", err
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", fmt.Errorf("caminho inválido")
		}
		remainder = filepath.Join(filepath.Base(current), remainder)
		current = parent
	}
}
