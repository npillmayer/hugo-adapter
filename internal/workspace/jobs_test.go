package workspace

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDownstreamJobsAreOwnedAndUnpublished(t *testing.T) {
	root := t.TempDir()
	s, err := Open(filepath.Join(root, "work"), filepath.Join(root, "settings.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	job, output, err := s.AllocateJob("fontfind")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(output, "partial-font"), []byte("incomplete"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, rev, err := s.Reference("current-pipeline"); err != nil || rev != "" {
		t.Fatal("job allocation published stage")
	}
	if err = s.WriteJob(job, "stderr.log", []byte("private")); err != nil {
		t.Fatal(err)
	}
	if err = s.WriteJob(job, "stderr.log", []byte("overwrite")); err == nil {
		t.Fatal("job logs overwritten")
	}
	forged := job
	forged.Tool = "tyse"
	if _, err = s.OpenJobOutput(forged); err == nil {
		t.Fatal("foreign job ownership accepted")
	}
	if err = os.Rename(output, output+"-old"); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(root, output); err != nil {
		t.Fatal(err)
	}
	if _, err = s.OpenJobOutput(job); err == nil {
		t.Fatal("symlink output accepted")
	}
}
