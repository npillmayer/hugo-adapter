package process

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/npillmayer/hugo-adapter/internal/contract"
)

// ToolIdentity binds executable bytes and path, not shared libraries or the entire host runtime.
type ToolIdentity struct {
	Path   string                 `json:"path"`
	SHA256 contract.ContentDigest `json:"sha256"`
}

// Invocation records a tool/context identity while omitting literal arguments and environment values.
type Invocation struct {
	SchemaVersion int                    `json:"schema_version"`
	Identity      contract.RecipeID      `json:"identity"`
	Tool          ToolIdentity           `json:"tool"`
	Directory     string                 `json:"directory"`
	Environment   contract.EnvironmentID `json:"environment_id"`
}

// Capture binds exact executable bytes, argv, directory and environment without
// running the tool or serializing argv/environment values. Callers qualify tool
// versions separately and check executable freshness again before launch.
func Capture(c Command) (Invocation, error) {
	if !filepath.IsAbs(c.Executable) || !filepath.IsAbs(c.Dir) {
		return Invocation{}, fmt.Errorf("absolute invocation paths required")
	}
	info, err := os.Stat(c.Executable)
	if err != nil {
		return Invocation{}, err
	}
	if !info.Mode().IsRegular() {
		return Invocation{}, fmt.Errorf("executable is not a regular file")
	}
	f, err := os.Open(c.Executable)
	if err != nil {
		return Invocation{}, err
	}
	digest, err := contract.DigestReader(f)
	closeErr := f.Close()
	if err != nil {
		return Invocation{}, err
	}
	if closeErr != nil {
		return Invocation{}, closeErr
	}
	env := append([]string{}, c.Env...)
	sort.Strings(env)
	seen := map[string]bool{}
	for _, e := range env {
		k, _, ok := strings.Cut(e, "=")
		if !ok || k == "" || seen[k] || strings.ContainsRune(e, 0) {
			return Invocation{}, fmt.Errorf("invalid captured environment")
		}
		seen[k] = true
	}
	b, _ := json.Marshal(env)
	in := Invocation{SchemaVersion: 1, Tool: ToolIdentity{c.Executable, digest}, Directory: c.Dir, Environment: contract.EnvironmentHash(b)}
	in.Identity, err = contract.NewRecipeID(struct {
		Tool      ToolIdentity
		Dir       string
		Args, Env []string
	}{in.Tool, c.Dir, c.Args, env})
	return in, err
}

// MarshalJSON exposes executable/directory paths and argument/environment counts.
// Raw arguments and environment values remain available only through explicit fields.
func (c Command) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Executable, Directory         string
		Arguments, EnvironmentEntries int
	}{c.Executable, c.Dir, len(c.Args), len(c.Env)})
}

// String formats paths and argument/environment counts, never their values.
func (c Command) String() string { b, _ := c.MarshalJSON(); return string(b) }

// GoString uses the same redacted representation as String.
func (c Command) GoString() string { return c.String() }
