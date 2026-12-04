package hugo

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// ProjectMountStream models only the qualified 0.170.1 stream projection.
// Full config keeps nonexistent declarations; the stream removes them and
// appends a conventional fallback for any component then left without mounts.
// Implicit defaults are reported even when their directories do not exist.
// Callers retain the full records separately; this is not overlay composition.
func ProjectMountStream(source string, mounts []Object, explicit func(Object) bool) ([]Object, error) {
	result := []Object{}
	components := map[string]bool{}
	for _, mount := range mounts {
		src, err := required[string](mount, "source")
		if err != nil {
			return nil, err
		}
		target, err := required[string](mount, "target")
		if err != nil {
			return nil, err
		}
		if explicit(mount) {
			name := src
			if !filepath.IsAbs(name) {
				name = filepath.Join(source, name)
			}
			if _, err := os.Stat(name); errors.Is(err, os.ErrNotExist) {
				continue
			} else if err != nil {
				return nil, err
			}
		}
		components[strings.Split(target, "/")[0]] = true
		result = append(result, Object{"source": mount["source"], "target": mount["target"]})
	}
	for _, component := range []string{"content", "data", "layouts", "i18n", "archetypes", "assets", "static"} {
		if !components[component] {
			b, _ := json.Marshal(component)
			result = append(result, Object{"source": b, "target": b})
		}
	}
	return result, nil
}
