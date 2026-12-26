package gate

import (
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
)

func homeDir() string {
	if h, err := os.UserHomeDir(); err == nil {
		return h
	}
	if runtime.GOOS == "windows" {
		return os.Getenv("HOMEDRIVE") + os.Getenv("HOMEPATH")
	}
	if u, err := user.Current(); err == nil {
		return u.HomeDir
	}
	return "~"
}

func expandUser(path, home string) string {
	if !strings.HasPrefix(path, "~") {
		return path
	}
	end := 1
	for end < len(path) && !os.IsPathSeparator(path[end]) {
		end++
	}
	if end > 1 {
		name := path[1:end]
		if runtime.GOOS == "windows" {
			if !strings.EqualFold(name, os.Getenv("USERNAME")) {
				if !strings.EqualFold(filepath.Base(home), os.Getenv("USERNAME")) {
					return path
				}
				home = filepath.Join(filepath.Dir(home), name)
			}
		} else {
			if strings.ContainsRune(name, 0) {
				panic("ValueError('embedded null byte')")
			}
			u, err := user.Lookup(name)
			if err != nil {
				return path
			}
			home = u.HomeDir
		}
	}
	return home + path[end:]
}

func normcase(path string) string {
	if runtime.GOOS == "windows" {
		return strings.ToLower(filepath.FromSlash(path))
	}
	return path
}

func skippedPath(path, cwd string) bool {
	home := homeDir()
	full := expandUser(path, home)
	if !filepath.IsAbs(full) {
		full = filepath.Join(cwd, full)
	}
	full, err := filepath.Abs(full)
	if err != nil {
		panic(err)
	}
	full = normcase(full)
	for _, name := range []string{".codex", ".claude", ".agents"} {
		if strings.HasPrefix(full, normcase(filepath.Join(home, name))+string(filepath.Separator)) {
			return true
		}
	}
	for part := range strings.SplitSeq(strings.ReplaceAll(path, `\`, "/"), "/") {
		if strings.ToLower(part) == ".git" {
			return true
		}
	}
	_, base := filepath.Split(path)
	switch strings.ToLower(base) {
	case "package-lock.json", "cargo.lock", "yarn.lock", "pnpm-lock.yaml", "poetry.lock", "uv.lock":
		return true
	}
	return false
}
