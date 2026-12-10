// Package resources captures bounded static dependencies from a Hugo publication.
//
// Mapping resolves website URLs under one canonical BaseURL to physical relative
// paths. Collect follows supported CSS imports/URLs through a Reader, captures
// bytes and checks resource containers. It does not fetch external network URLs.
// DiskReader rejects symlink components; MemoryReader supports retained-byte checks.
//
// StandaloneCSS tests whether print-design sheets can be combined without changing
// resource bases. It is not a consumer CSS or layout compatibility check.
package resources

import (
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"strings"

	"github.com/npillmayer/hugo-adapter/internal/contract"
)

// MaxFile is the per-file byte limit enforced by the bounded resource readers.
const MaxFile = 32 << 20

// Reader returns publication-relative file bytes. Implementations must reject
// escaping paths and satisfy the caller's stability/size requirements.
type Reader func(string) ([]byte, error)

// Mapping resolves website resource URLs into one publication rooted at a canonical BaseURL.
type Mapping struct {
	BaseURL string `json:"base_url"`
}

// Location pairs a canonical resource URL with its relative physical publication path.
type Location struct {
	URL  string `json:"url"`
	Path string `json:"path"`
}

// Resolve maps reference relative to from into the same publication, rejecting
// external origins, ambiguous encodings and paths outside BaseURL.
func (m Mapping) Resolve(from, reference string) (Location, error) {
	var zero Location
	base, err := url.Parse(m.BaseURL)
	if err != nil || base.Host == "" || (base.Scheme != "http" && base.Scheme != "https") || base.User != nil || base.RawQuery != "" || base.ForceQuery || base.Fragment != "" || base.RawPath != "" || !strings.HasSuffix(base.Path, "/") || (path.Clean(base.Path)+"/" != base.Path && base.Path != "/") {
		return zero, fmt.Errorf("invalid publication mapping")
	}
	if !contract.Text(reference) || strings.Contains(reference, "\\") || strings.TrimSpace(reference) != reference || reference == "" {
		return zero, fmt.Errorf("invalid resource URL")
	}
	u, err := url.Parse(reference)
	if err != nil || u.Opaque != "" || u.User != nil || u.RawPath != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.Contains(u.Path, "%") {
		return zero, fmt.Errorf("unsupported resource URL encoding/query/fragment")
	}
	parent := base
	if from != "" {
		parent, err = url.Parse(from)
		if err != nil || parent.Scheme != base.Scheme || parent.Host != base.Host || !strings.HasPrefix(parent.Path, base.Path) {
			return zero, fmt.Errorf("invalid resource base")
		}
	}
	u = parent.ResolveReference(u)
	if u.Scheme != base.Scheme || u.Host != base.Host || !strings.HasPrefix(u.Path, base.Path) {
		return zero, fmt.Errorf("resource is outside publication")
	}
	rel := strings.TrimPrefix(u.Path, base.Path)
	if !fs.ValidPath(rel) || rel == "." || strings.HasSuffix(rel, "/") || !contract.Text(rel) {
		return zero, fmt.Errorf("resource does not map to a file")
	}
	return Location{u.String(), rel}, nil
}

// URL maps a clean publication-relative path to its canonical website URL.
func (m Mapping) URL(name string) (string, error) {
	if !fs.ValidPath(name) || name == "." || strings.Contains(name, "\\") {
		return "", fmt.Errorf("invalid publication path")
	}
	u, err := url.Parse(m.BaseURL)
	if err != nil {
		return "", err
	}
	u.Path += name
	u.RawPath = ""
	loc, err := m.Resolve("", u.String())
	return loc.URL, err
}

// DiskReader rejects every symlink component and bounds allocations. os.Root
// additionally confines path resolution; files are copied, never hard-linked.
func DiskReader(root *os.Root) Reader {
	return func(name string) ([]byte, error) {
		if !fs.ValidPath(name) || name == "." || strings.Contains(name, "\\") {
			return nil, fmt.Errorf("invalid output path")
		}
		parts := strings.Split(name, "/")
		for i := range parts {
			info, err := root.Lstat(strings.Join(parts[:i+1], "/"))
			if err != nil {
				return nil, err
			}
			if i < len(parts)-1 && !info.IsDir() || i == len(parts)-1 && !info.Mode().IsRegular() {
				return nil, fmt.Errorf("nonregular output path")
			}
		}
		f, err := root.Open(name)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		before, err := f.Stat()
		if err != nil {
			return nil, err
		}
		if before.Size() > MaxFile {
			return nil, fmt.Errorf("output file exceeds limit")
		}
		b, err := io.ReadAll(io.LimitReader(f, MaxFile+1))
		if err != nil {
			return nil, err
		}
		after, err := root.Stat(name)
		if err != nil {
			return nil, err
		}
		if len(b) > MaxFile || !os.SameFile(before, after) || before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) {
			return nil, fmt.Errorf("output changed during capture")
		}
		return b, nil
	}
}

// MemoryReader returns independent copies from files without applying DiskReader limits.
// The caller must not mutate the map concurrently.
func MemoryReader(files map[string][]byte) Reader {
	return func(name string) ([]byte, error) {
		b, ok := files[name]
		if !ok {
			return nil, fmt.Errorf("missing captured file: %s", name)
		}
		return append([]byte(nil), b...), nil
	}
}
