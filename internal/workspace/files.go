// Package workspace provides owned storage, immutable artifacts and atomic selections.
//
// Open creates or verifies ownership by the canonical settings-file path;
// OpenExisting never adopts a directory. Put captures exact files and Read verifies
// the complete inventory. UpdateReference selects an existing artifact with a
// compare-and-swap revision; retention by itself does not validate or publish it.
//
// WithLock callbacks must use Transaction methods and must not reacquire the writer
// lock. Job leases span external work and publication independently of short storage
// transactions. Callers must close Store and any returned os.Root handles.
//
// Locks are cooperative and managed writes require Darwin or Linux. Atomic rename
// gives reference visibility, not a power-loss durability guarantee; arbitrary
// external editors can still race observations and writes.
package workspace

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/npillmayer/hugo-adapter/internal/contract"
)

var (
	// ErrConflict means a compare-and-swap revision no longer matches; reload before deciding what to write.
	ErrConflict = errors.New("revision conflict")
	// ErrBusy means another owner holds the requested writer lock or job lease.
	ErrBusy = errors.New("another adapter writer holds the lock")
	// ErrUnowned means the path, marker or object cannot be used as managed storage.
	ErrUnowned = errors.New("destination is not owned by this workspace")
	// ErrCorrupt means retained bytes differ from their ownership inventory.
	ErrCorrupt = errors.New("managed artifact was modified")
)

// CanonicalPath resolves existing ancestors, including /tmp's macOS alias,
// while allowing a not-yet-created final path. It performs no writes.
func CanonicalPath(name string) (string, error) {
	abs, err := filepath.Abs(name)
	if err != nil {
		return "", err
	}
	var suffix []string
	for {
		resolved, err := filepath.EvalSymlinks(abs)
		if err == nil {
			for i := len(suffix) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, suffix[i])
			}
			return resolved, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(abs)
		if parent == abs {
			return "", err
		}
		suffix = append(suffix, filepath.Base(abs))
		abs = parent
	}
}

func plainFile(root *os.Root, name string) ([]byte, contract.FileRevision, error) {
	info, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	if !info.Mode().IsRegular() {
		return nil, "", fmt.Errorf("%w: not a regular file: %s", ErrUnowned, name)
	}
	b, err := root.ReadFile(name)
	if err != nil {
		return nil, "", err
	}
	return b, contract.FileHash(b), nil
}

func lock(root *os.Root, name string) (func(), error) {
	if info, err := root.Lstat(name); err == nil {
		if !info.Mode().IsRegular() || info.Size() != 0 {
			return nil, ErrUnowned
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	f, err := root.OpenFile(name, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := lockFile(f); err != nil {
		f.Close()
		return nil, err
	}
	return func() { f.Close() }, nil // Closing releases the OS lock, including on process exit.
}

// AtomicFile saves adapter settings using a byte revision and a sibling lock.
// The parent must exist. It refuses symlink destinations and never adopts an
// existing file when expected is empty. Returned errors precede the rename.
// Noncooperating editors can still race the final check/rename; see package docs.
func AtomicFile(name string, expected contract.FileRevision, data []byte) (contract.FileRevision, error) {
	abs, err := filepath.Abs(name)
	if err != nil {
		return "", err
	}
	r, err := os.OpenRoot(filepath.Dir(abs))
	if err != nil {
		return "", err
	}
	defer r.Close()
	base := filepath.Base(abs)
	unlock, err := lock(r, ".tyse-"+base+".lock")
	if err != nil {
		return "", err
	}
	defer unlock()
	return replace(r, base, expected, data, r.Rename)
}

// WithFileLock serializes a read/check/commit operation with AtomicFile saves
// of the same settings file. Acquire a workspace lock first when both are used.
// The callback must not call AtomicFile for this file. Arbitrary manual editors
// do not participate in this advisory lock.
func WithFileLock(name string, fn func() error) error {
	abs, err := filepath.Abs(name)
	if err != nil {
		return err
	}
	r, err := os.OpenRoot(filepath.Dir(abs))
	if err != nil {
		return err
	}
	defer r.Close()
	unlock, err := lock(r, ".tyse-"+filepath.Base(abs)+".lock")
	if err != nil {
		return err
	}
	defer unlock()
	return fn()
}

// The rename is the commit point. Sync the new file before committing; this
// promises atomic visibility, not power-loss durability of directory entries.
func replace(root *os.Root, name string, expected contract.FileRevision, data []byte, rename func(string, string) error) (contract.FileRevision, error) {
	_, rev, err := plainFile(root, name)
	if err != nil {
		return "", err
	}
	if rev != expected {
		return "", ErrConflict
	}
	id, err := contract.NewGenerationID()
	if err != nil {
		return "", err
	}
	tmp := filepath.Join(filepath.Dir(name), ".tmp-"+string(id))
	if err := writeNew(root, tmp, data); err != nil {
		return "", err
	}
	defer root.Remove(tmp)
	_, current, err := plainFile(root, name)
	if err != nil {
		return "", err
	}
	if current != expected {
		return "", ErrConflict
	}
	if err := rename(tmp, name); err != nil {
		return "", err
	}
	return contract.FileHash(data), nil
}

func writeNew(root *os.Root, name string, data []byte) error {
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		root.Remove(name)
		return err
	}
	if closeErr != nil {
		root.Remove(name)
		return closeErr
	}
	return nil
}

func safeRelative(name string) bool {
	return fs.ValidPath(name) && name != "." && !strings.Contains(name, "\\") && contract.Text(name)
}

func directory(root *os.Root, name string) error {
	if err := root.Mkdir(name, 0700); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	info, err := root.Lstat(name)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return ErrUnowned
	}
	return nil
}
