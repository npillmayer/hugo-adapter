package process

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Lookup resolves only explicit absolute paths or absolute entries in the
// supplied PATH. It never consults the adapter process's ambient environment.
func Lookup(name string, env []string) (string, error) {
	valid := func(p string) bool {
		v, e := os.Stat(p)
		return e == nil && v.Mode().IsRegular() && v.Mode().Perm()&0111 != 0
	}
	if filepath.IsAbs(name) {
		if valid(name) {
			return name, nil
		}
		return "", fmt.Errorf("configured tool is unavailable")
	}
	if name == "" || strings.ContainsAny(name, `/\`) {
		return "", fmt.Errorf("invalid tool path")
	}
	for _, entry := range env {
		if path, ok := strings.CutPrefix(entry, "PATH="); ok {
			for _, dir := range filepath.SplitList(path) {
				if filepath.IsAbs(dir) {
					p := filepath.Join(dir, name)
					if valid(p) {
						return p, nil
					}
				}
			}
		}
	}
	return "", fmt.Errorf("configured tool is unavailable in the explicit environment")
}
