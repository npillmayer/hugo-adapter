package workspace

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"

	"github.com/npillmayer/hugo-adapter/internal/contract"
)

const markerName = ".tyse-workspace.json"
const artifactMarker = ".tyse-artifact.json"

type ownership struct {
	SchemaVersion int    `json:"schema_version"`
	SettingsFile  string `json:"settings_file"`
}

// Store owns an open workspace directory and its settings-path identity.
// Close it after all readers, transactions and job leases have finished.
type Store struct {
	root  *os.Root
	owner []byte
}

// Transaction methods must be called serially inside the WithLock callback.
type Transaction struct {
	store  *Store
	active atomic.Bool
}

// Open creates/opens a workspace owned by the canonical settings-file path.
// A new workspace must be empty, except for that settings file and its empty
// adapter lock when they reside here. Never use a site or package directory.
func Open(dir, settingsFile string) (*Store, error) {
	return open(dir, settingsFile, true)
}

// OpenExisting never creates/adopts a directory. Read-only inspection of a
// managed candidate must not initialize a workspace as a side effect.
func OpenExisting(dir, settingsFile string) (*Store, error) {
	return open(dir, settingsFile, false)
}

func open(dir, settingsFile string, create bool) (*Store, error) {
	ownerPath, err := CanonicalPath(settingsFile)
	if err != nil {
		return nil, err
	}
	rootPath, err := CanonicalPath(dir)
	if err != nil {
		return nil, err
	}
	if create {
		if err := os.MkdirAll(rootPath, 0700); err != nil {
			return nil, err
		}
	}
	r, err := os.OpenRoot(rootPath)
	if err != nil {
		return nil, err
	}
	s := &Store{root: r}
	s.owner, _ = json.Marshal(ownership{1, ownerPath})
	ok := false
	defer func() {
		if !ok {
			r.Close()
		}
	}()
	data, rev, err := plainFile(r, markerName)
	if err != nil {
		return nil, err
	}
	if rev == "" {
		if !create {
			return nil, ErrUnowned
		}
		entries, err := fs.ReadDir(r.FS(), ".")
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			allowed := filepath.Dir(ownerPath) == rootPath && e.Name() == filepath.Base(ownerPath) && e.Type().IsRegular()
			if filepath.Dir(ownerPath) == rootPath && e.Name() == ".tyse-"+filepath.Base(ownerPath)+".lock" {
				info, er := e.Info()
				allowed = er == nil && info.Mode().IsRegular() && info.Size() == 0
			}
			if !allowed {
				return nil, ErrUnowned
			}
		}
		if err := writeNew(r, markerName, s.owner); err != nil {
			return nil, err
		}
	} else if !bytes.Equal(data, s.owner) {
		return nil, ErrUnowned
	}
	ok = true
	return s, nil
}

// Close releases the workspace directory handle; it does not delete retained artifacts.
func (s *Store) Close() error { return s.root.Close() }

// WithLock lets application code check desired state and update a
// reference while holding one workspace lock. It does not roll back a callback's
// already completed writes; each operation has its own commit point.
func (s *Store) WithLock(fn func(*Transaction) error) error {
	data, _, err := plainFile(s.root, markerName)
	if err != nil {
		return err
	}
	if !bytes.Equal(data, s.owner) {
		return ErrUnowned
	}
	unlock, err := lock(s.root, ".tyse-write.lock")
	if err != nil {
		return err
	}
	defer unlock()
	t := &Transaction{store: s}
	t.active.Store(true)
	defer t.active.Store(false)
	return fn(t)
}

func kindOK(k string) bool {
	switch k {
	case "inputs", "inspections", "plans", "assemblies", "designs", "font-catalogs", "font-candidates", "font-sets", "prepared-projects", "render-attempts", "pdfs", "pipeline-states", "pipeline-operations":
		return true
	}
	return false
}

// ArtifactRef addresses an immutable artifact by namespace and ID.
// Its spelling alone does not establish existence, integrity or publication.
type ArtifactRef struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

func (ref ArtifactRef) valid() bool { return kindOK(ref.Kind) && contract.Name(ref.ID) }

type artifactIndex struct {
	SchemaVersion int                              `json:"schema_version"`
	Artifact      ArtifactRef                      `json:"artifact"`
	Files         map[string]contract.FileRevision `json:"files"`
}

// Put retains an inventoried artifact under the workspace lock. Identical
// existing bytes are accepted; a different payload cannot replace the artifact.
func (s *Store) Put(ref ArtifactRef, files map[string][]byte) error {
	return s.WithLock(func(t *Transaction) error { return t.Put(ref, files) })
}

// Put retains an artifact inside the active WithLock callback without reacquiring its lock.
func (t *Transaction) Put(ref ArtifactRef, files map[string][]byte) error {
	if t == nil || !t.active.Load() {
		return fmt.Errorf("workspace transaction is closed")
	}
	if !ref.valid() || len(files) == 0 {
		return fmt.Errorf("invalid artifact identity or empty artifact")
	}
	index := artifactIndex{1, ref, map[string]contract.FileRevision{}}
	names := make([]string, 0, len(files))
	for name, b := range files {
		if !safeRelative(name) || name == artifactMarker || strings.HasPrefix(name, ".tyse-") {
			return fmt.Errorf("invalid artifact path")
		}
		index.Files[name] = contract.FileHash(b)
		names = append(names, name)
	}
	sort.Strings(names)
	dest := path.Join(ref.Kind, ref.ID)
	if _, err := t.store.root.Lstat(dest); err == nil {
		existing, err := t.store.Read(ref)
		if err != nil {
			return err
		}
		if len(existing) != len(files) {
			return ErrConflict
		}
		for name, b := range files {
			if old, ok := existing[name]; !ok || !bytes.Equal(old, b) {
				return ErrConflict
			}
		}
		return nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := directory(t.store.root, ref.Kind); err != nil {
		return err
	}
	id, err := contract.NewGenerationID()
	if err != nil {
		return err
	}
	tmp := path.Join(ref.Kind, ".tmp-"+string(id))
	if err := t.store.root.Mkdir(tmp, 0700); err != nil {
		return err
	}
	defer t.store.root.RemoveAll(tmp)
	for _, name := range names {
		p := path.Join(tmp, name)
		if err := t.store.root.MkdirAll(path.Dir(p), 0700); err != nil {
			return err
		}
		if err := writeNew(t.store.root, p, files[name]); err != nil {
			return err
		}
	}
	b, err := json.Marshal(index)
	if err != nil {
		return err
	}
	if err := writeNew(t.store.root, path.Join(tmp, artifactMarker), b); err != nil {
		return err
	}
	return t.store.root.Rename(tmp, dest)
}

// Read verifies the inventory and returns independent bytes. Extra files,
// symlinks, missing files, or modified content invalidate the artifact.
func (s *Store) Read(ref ArtifactRef) (map[string][]byte, error) {
	if !ref.valid() {
		return nil, fmt.Errorf("invalid artifact reference")
	}
	dir := path.Join(ref.Kind, ref.ID)
	for _, p := range []string{ref.Kind, dir} {
		info, err := s.root.Lstat(p)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			return nil, ErrUnowned
		}
	}
	b, rev, err := plainFile(s.root, path.Join(dir, artifactMarker))
	if err != nil {
		return nil, err
	}
	if rev == "" {
		return nil, ErrUnowned
	}
	var index artifactIndex
	if err := contract.DecodeStrict(b, &index); err != nil || index.SchemaVersion != 1 || index.Artifact != ref || len(index.Files) == 0 {
		return nil, ErrCorrupt
	}
	result := map[string][]byte{}
	err = fs.WalkDir(s.root.FS(), dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return ErrCorrupt
		}
		name := strings.TrimPrefix(p, dir+"/")
		if name == artifactMarker {
			return nil
		}
		data, rev, err := plainFile(s.root, p)
		if err != nil {
			return err
		}
		expected, ok := index.Files[name]
		if !ok || rev != expected {
			return ErrCorrupt
		}
		result[name] = data
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(result) != len(index.Files) {
		return nil, ErrCorrupt
	}
	return result, nil
}

// Reference is an atomic selection of an existing artifact, separate from the artifact itself.
type Reference struct {
	SchemaVersion int         `json:"schema_version"`
	Artifact      ArtifactRef `json:"artifact"`
}

// Reference reads a named selection and its compare-and-swap revision.
// An absent selection returns zero values and a nil error.
func (s *Store) Reference(name string) (Reference, contract.FileRevision, error) {
	if !contract.Name(name) {
		return Reference{}, "", fmt.Errorf("invalid reference name")
	}
	// An existing state directory must itself be an ordinary directory.
	if info, err := s.root.Lstat("state"); err == nil && !info.IsDir() {
		return Reference{}, "", ErrUnowned
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Reference{}, "", err
	}
	b, rev, err := plainFile(s.root, path.Join("state", name+".json"))
	if err != nil || rev == "" {
		return Reference{}, rev, err
	}
	var v Reference
	if err := contract.DecodeStrict(b, &v); err != nil || v.SchemaVersion != 1 || !v.Artifact.valid() {
		return Reference{}, "", ErrUnowned
	}
	return v, rev, nil
}

// UpdateReference verifies the target artifact and selects it only if expected
// matches the current reference revision; empty expected requires absence.
func (s *Store) UpdateReference(name string, expected contract.FileRevision, ref ArtifactRef) error {
	return s.WithLock(func(t *Transaction) error { return t.UpdateReference(name, expected, ref) })
}

// UpdateReference performs the same revision-checked selection within an active transaction.
func (t *Transaction) UpdateReference(name string, expected contract.FileRevision, ref ArtifactRef) error {
	if t == nil || !t.active.Load() {
		return fmt.Errorf("workspace transaction is closed")
	}
	_, rev, err := t.store.Reference(name)
	if err != nil {
		return err
	}
	if rev != expected {
		return ErrConflict
	}
	if _, err := t.store.Read(ref); err != nil {
		return err
	}
	if err := directory(t.store.root, "state"); err != nil {
		return err
	}
	b, _ := json.Marshal(Reference{1, ref})
	_, err = replace(t.store.root, path.Join("state", name+".json"), expected, b, t.store.root.Rename)
	return err
}

// AllocateGeneration creates an owned empty Hugo output directory and returns its ID and absolute path.
func (s *Store) AllocateGeneration() (contract.GenerationID, string, error) {
	var id contract.GenerationID
	var dest string
	err := s.WithLock(func(t *Transaction) error {
		var err error
		id, dest, err = t.AllocateGeneration()
		return err
	})
	return id, dest, err
}

// AllocateGeneration creates a Hugo generation within an active workspace transaction.
func (t *Transaction) AllocateGeneration() (contract.GenerationID, string, error) {
	if t == nil || !t.active.Load() {
		return "", "", fmt.Errorf("workspace transaction is closed")
	}
	s := t.store
	var id contract.GenerationID
	var dest string
	err := func() error {
		if err := directory(s.root, "builds"); err != nil {
			return err
		}
		var err error
		id, err = contract.NewGenerationID()
		if err != nil {
			return err
		}
		base := path.Join("builds", string(id))
		if err := s.root.Mkdir(base, 0700); err != nil {
			return err
		}
		data, _ := json.Marshal(struct {
			SchemaVersion int                   `json:"schema_version"`
			Generation    contract.GenerationID `json:"generation"`
		}{1, id})
		if err := writeNew(s.root, path.Join(base, ".tyse-generation.json"), data); err != nil {
			return err
		}
		if err := s.root.Mkdir(path.Join(base, "hugo"), 0700); err != nil {
			return err
		}
		dest = filepath.Join(s.root.Name(), base, "hugo")
		return nil
	}()
	return id, dest, err
}

// PrepareDirectory creates an owned working directory with no symlink parents.
// Only cache directories are accepted; immutable artifacts use Put instead.
func (t *Transaction) PrepareDirectory(name string) error {
	if t == nil || !t.active.Load() || !safeRelative(name) || !strings.HasPrefix(name, "cache/") {
		return ErrUnowned
	}
	parts := strings.Split(name, "/")
	for i := range parts {
		if err := directory(t.store.root, strings.Join(parts[:i+1], "/")); err != nil {
			return err
		}
	}
	return nil
}

// WriteBuild retains launch/log/outcome bytes outside the mutable Hugo output.
// Files are write-once and tied to an already allocated generation.
func (s *Store) WriteBuild(id contract.GenerationID, name string, data []byte) error {
	if !contract.Name(string(id)) || !strings.HasPrefix(string(id), "generation-") || !contract.Name(name) || strings.HasPrefix(name, ".") || name == "hugo" {
		return ErrUnowned
	}
	base := path.Join("builds", string(id))
	if err := s.checkGeneration(id); err != nil {
		return err
	}
	return writeNew(s.root, path.Join(base, name), data)
}

func (s *Store) checkGeneration(id contract.GenerationID) error {
	if !contract.Name(string(id)) || !strings.HasPrefix(string(id), "generation-") {
		return ErrUnowned
	}
	base := path.Join("builds", string(id))
	for _, name := range []string{"builds", base} {
		info, err := s.root.Lstat(name)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return ErrUnowned
		}
	}
	b, _, err := plainFile(s.root, path.Join(base, ".tyse-generation.json"))
	if err != nil {
		return err
	}
	var marker struct {
		SchemaVersion int                   `json:"schema_version"`
		Generation    contract.GenerationID `json:"generation"`
	}
	if contract.DecodeStrict(b, &marker) != nil || marker.SchemaVersion != 1 || marker.Generation != id {
		return ErrUnowned
	}
	return nil
}

// OpenBuildOutput rejects replaced generation/output roots before opening a
// confined directory. Callers must still reject symlinks within its contents.
func (s *Store) OpenBuildOutput(id contract.GenerationID) (*os.Root, error) {
	if err := s.checkGeneration(id); err != nil {
		return nil, err
	}
	name := path.Join("builds", string(id), "hugo")
	info, err := s.root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, ErrUnowned
	}
	return s.root.OpenRoot(name)
}

// Path is the canonical workspace location, for reporting retained artifact
// locations. Use Read/Reference, not direct path reads, to validate artifacts.
func (s *Store) Path() string { return s.root.Name() }
