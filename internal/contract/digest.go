package contract

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"sort"
	"strings"
)

// FileDigestScheme names the ecosystem scheme; it is NOT input to the hash.
const FileDigestScheme = "tyse/file/v1"

type ContentDigest string

func DigestBytes(b []byte) ContentDigest {
	h := sha256.Sum256(b)
	return ContentDigest(hex.EncodeToString(h[:]))
}
func DigestReader(r io.Reader) (ContentDigest, error) {
	h := sha256.New()
	if _, err := io.Copy(h, r); err != nil {
		return "", err
	}
	return ContentDigest(hex.EncodeToString(h.Sum(nil))), nil
}
func (d ContentDigest) Valid() bool {
	b, err := hex.DecodeString(string(d))
	return err == nil && len(b) == sha256.Size && strings.ToLower(string(d)) == string(d)
}

// InventoryFile is also the exact TySE v1 file entry. No digest-scheme field is
// inserted into the consumer's descriptor. Legacy FileRevision stays separate.
type InventoryFile struct {
	Path   string        `json:"path"`
	Size   int64         `json:"size"`
	SHA256 ContentDigest `json:"sha256"`
}

func ProjectPath(name string) bool {
	return fs.ValidPath(name) && name != "." && Text(name) && !strings.ContainsAny(name, "\\:")
}
func Inventory(files map[string][]byte) ([]InventoryFile, error) {
	entries := make([]InventoryFile, 0, len(files))
	for name, data := range files {
		if !ProjectPath(name) {
			return nil, fmt.Errorf("invalid captured file path")
		}
		entries = append(entries, InventoryFile{name, int64(len(data)), DigestBytes(data)})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })
	return entries, nil
}
func VerifyInventory(entries []InventoryFile, files map[string][]byte) error {
	if len(entries) != len(files) {
		return fmt.Errorf("inventory file count differs")
	}
	seen := map[string]bool{}
	for _, e := range entries {
		b, exists := files[e.Path]
		if !ProjectPath(e.Path) || seen[e.Path] || !exists || e.Size != int64(len(b)) || !e.SHA256.Valid() || DigestBytes(b) != e.SHA256 {
			return fmt.Errorf("captured file inventory mismatch: %s", e.Path)
		}
		seen[e.Path] = true
	}
	return nil
}

type RecipeID string

func NewRecipeID(value any) (RecipeID, error) {
	s, err := identity("pipeline-recipe", value)
	return RecipeID(s), err
}
func (id RecipeID) Valid() bool {
	const prefix = "pipeline-recipe-"
	return strings.HasPrefix(string(id), prefix) && ContentDigest(strings.TrimPrefix(string(id), prefix)).Valid()
}
