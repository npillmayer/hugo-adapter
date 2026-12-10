package workspace

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/npillmayer/hugo-adapter/internal/contract"
)

// Job is the ownership token for a mutable downstream output directory, not a retained stage.
type Job struct {
	SchemaVersion int                   `json:"schema_version"`
	Generation    contract.GenerationID `json:"generation"`
	Tool          string                `json:"tool"`
}

// AllocateJob creates isolated mutable output for downstream processes. It never
// creates/selects a stage artifact; callers capture verified bytes with Put later.
// Hugo builds use AllocateGeneration; downstream jobs have separate ownership markers.
func (s *Store) AllocateJob(tool string) (Job, string, error) {
	var job Job
	var output string
	if tool != "fontfind" && tool != "tyse" && tool != "preparation" && tool != "pipeline" {
		return job, "", fmt.Errorf("unsupported job owner")
	}
	err := s.WithLock(func(tx *Transaction) error {
		if err := directory(s.root, "jobs"); err != nil {
			return err
		}
		id, err := contract.NewGenerationID()
		if err != nil {
			return err
		}
		job = Job{1, id, tool}
		base := path.Join("jobs", string(id))
		if err = s.root.Mkdir(base, 0700); err != nil {
			return err
		}
		b, _ := json.Marshal(job)
		if err = writeNew(s.root, path.Join(base, ".tyse-job.json"), b); err != nil {
			return err
		}
		if err = s.root.Mkdir(path.Join(base, "output"), 0700); err != nil {
			return err
		}
		output = filepath.Join(s.root.Name(), base, "output")
		return nil
	})
	return job, output, err
}
func (s *Store) checkJob(job Job) error {
	if job.SchemaVersion != 1 || !contract.Name(string(job.Generation)) || !strings.HasPrefix(string(job.Generation), "generation-") || (job.Tool != "fontfind" && job.Tool != "tyse" && job.Tool != "preparation" && job.Tool != "pipeline") {
		return ErrUnowned
	}
	base := path.Join("jobs", string(job.Generation))
	for _, n := range []string{"jobs", base} {
		info, err := s.root.Lstat(n)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return ErrUnowned
		}
	}
	b, _, err := plainFile(s.root, path.Join(base, ".tyse-job.json"))
	if err != nil {
		return err
	}
	var got Job
	if contract.DecodeStrict(b, &got) != nil || got != job {
		return ErrUnowned
	}
	return nil
}

// OpenJobOutput checks the job ownership marker and opens its output root. The caller must close it.
func (s *Store) OpenJobOutput(job Job) (*os.Root, error) {
	if err := s.checkJob(job); err != nil {
		return nil, err
	}
	p := path.Join("jobs", string(job.Generation), "output")
	info, err := s.root.Lstat(p)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, ErrUnowned
	}
	return s.root.OpenRoot(p)
}

// WriteJob writes a new diagnostic file beside job output; it never replaces an existing file.
func (s *Store) WriteJob(job Job, name string, data []byte) error {
	if err := s.checkJob(job); err != nil {
		return err
	}
	if !contract.Name(name) || strings.HasPrefix(name, ".") || name == "output" {
		return ErrUnowned
	}
	return writeNew(s.root, path.Join("jobs", string(job.Generation), name), data)
}

// WithJobLease holds an OS lock for the complete downstream attempt, including
// publication. Recovery may acquire it only after the owner has exited. It is
// independent of the short workspace transaction lock.
func (s *Store) WithJobLease(job Job, fn func() error) error {
	if err := s.checkJob(job); err != nil {
		return err
	}
	unlock, err := lock(s.root, path.Join("jobs", string(job.Generation), ".lease"))
	if err != nil {
		return err
	}
	defer unlock()
	return fn()
}
