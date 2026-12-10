package resources

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"path"
	"sort"
	"strings"

	"github.com/npillmayer/hugo-adapter/internal/contract"
)

// Reference records a dependency URL, its originating document/stylesheet URL and expected resource kind.
type Reference struct {
	From string `json:"from"`
	URL  string `json:"url"`
	Kind string `json:"kind"`
}

// File records captured resource bytes and the references that led to their inclusion.
type File struct {
	Path       string                `json:"path"`
	URL        string                `json:"url"`
	Kind       string                `json:"kind"`
	Size       int                   `json:"size"`
	Digest     contract.FileRevision `json:"digest"`
	References []Reference           `json:"references"`
}

// Capture contains the dependency closure, inventory and whether CSS requests unresolved local fonts.
type Capture struct {
	Files      map[string][]byte
	Inventory  []File
	LocalFonts bool
}

func raster(data []byte) error {
	c, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "png" && format != "jpeg") || c.Width <= 0 || c.Height <= 0 || int64(c.Width)*int64(c.Height) > 16_000_000 {
		return fmt.Errorf("unsupported/invalid raster image")
	}
	_, _, err = image.Decode(bytes.NewReader(data))
	return err
}
func binaryKind(name string, data []byte) (string, error) {
	switch strings.ToLower(path.Ext(name)) {
	case ".png", ".jpg", ".jpeg":
		return "image", raster(data)
	case ".woff", ".woff2":
		magic := "wOFF"
		min := 44
		if strings.HasSuffix(strings.ToLower(name), ".woff2") {
			magic = "wOF2"
			min = 48
		}
		if len(data) < min || string(data[:4]) != magic || int(binary.BigEndian.Uint32(data[8:12])) != len(data) {
			return "", fmt.Errorf("invalid web font header")
		}
		return "font", nil
	case ".ttf", ".otf":
		if len(data) < 12 || (string(data[:4]) != "OTTO" && !bytes.Equal(data[:4], []byte{0, 1, 0, 0})) {
			return "", fmt.Errorf("invalid sfnt header")
		}
		n := int(binary.BigEndian.Uint16(data[4:6]))
		if n == 0 || 12+16*n > len(data) {
			return "", fmt.Errorf("invalid sfnt table directory")
		}
		for i := 0; i < n; i++ {
			entry := data[12+i*16:]
			off := uint64(binary.BigEndian.Uint32(entry[8:12]))
			size := uint64(binary.BigEndian.Uint32(entry[12:16]))
			if off+size > uint64(len(data)) {
				return "", fmt.Errorf("invalid sfnt table extent")
			}
		}
		return "font", nil
	default:
		return "", fmt.Errorf("unsupported resource type: %s", path.Ext(name))
	}
}

// Collect traverses every import/URL, including conditional branches. Cycles
// are bounded by canonical publication paths. Byte and graph limits fail closed.
func Collect(mapping Mapping, read Reader, references []Reference) (Capture, error) {
	result := Capture{Files: map[string][]byte{}, Inventory: []File{}}
	index := map[string]int{}
	type pending struct {
		ref   Reference
		depth int
	}
	queue := []pending{}
	for _, r := range references {
		queue = append(queue, pending{r, 0})
	}
	total := 0
	for n := 0; n < len(queue); n++ {
		if len(queue) > 8192 {
			return result, fmt.Errorf("resource reference limit exceeded")
		}
		item := queue[n]
		ref := item.ref
		loc, err := mapping.Resolve(ref.From, ref.URL)
		if err != nil {
			return result, fmt.Errorf("resource %q from %q: %w", ref.URL, ref.From, err)
		}
		if i, ok := index[loc.Path]; ok {
			kind := result.Inventory[i].Kind
			if ref.Kind != "binary" && kind != ref.Kind || ref.Kind == "binary" && kind != "font" && kind != "image" {
				return result, fmt.Errorf("inconsistent resource use: %s", loc.Path)
			}
			result.Inventory[i].References = append(result.Inventory[i].References, ref)
			continue
		}
		if len(index) >= 512 || item.depth > 32 {
			return result, fmt.Errorf("resource graph limit exceeded")
		}
		data, err := read(loc.Path)
		if err != nil {
			return result, fmt.Errorf("resource %s from %s: %w", loc.Path, ref.From, err)
		}
		total += len(data)
		if len(data) > MaxFile || total > 128<<20 {
			return result, fmt.Errorf("resource byte limit exceeded")
		}
		kind := ref.Kind
		if kind == "css" {
			if path.Ext(loc.Path) != ".css" {
				return result, fmt.Errorf("stylesheet extension unsupported")
			}
			deps, local, err := cssDependencies(data)
			if err != nil {
				return result, fmt.Errorf("stylesheet %s: %w", loc.Path, err)
			}
			result.LocalFonts = result.LocalFonts || local
			for _, d := range deps {
				queue = append(queue, pending{Reference{loc.URL, d.value, d.kind}, item.depth + 1})
			}
		} else {
			kind, err = binaryKind(loc.Path, data)
			if err != nil {
				return result, fmt.Errorf("resource %s: %w", loc.Path, err)
			}
			if ref.Kind == "image" && kind != "image" || ref.Kind != "binary" && ref.Kind != "image" {
				return result, fmt.Errorf("unexpected resource use")
			}
		}
		index[loc.Path] = len(result.Inventory)
		result.Inventory = append(result.Inventory, File{loc.Path, loc.URL, kind, len(data), contract.FileHash(data), []Reference{ref}})
		result.Files[loc.Path] = append([]byte(nil), data...)
	}
	sort.Slice(result.Inventory, func(i, j int) bool { return result.Inventory[i].Path < result.Inventory[j].Path })
	return result, nil
}
