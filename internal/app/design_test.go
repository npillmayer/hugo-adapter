package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/pipeline"
	"github.com/npillmayer/hugo-adapter/internal/printdesign"
	"github.com/npillmayer/hugo-adapter/internal/project"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

func TestCaptureSelectedDesignAcrossProofs(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(filepath.Join(root, "designs"), os.DirFS("../../print-designs")); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../project/testdata/chapter-2.yaml")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := project.Parse(filepath.Join(root, "adapter.yaml"), raw)
	if err != nil {
		t.Fatal(err)
	}
	store, err := workspace.Open(filepath.Join(root, "managed"), doc.Path())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	repo := pipeline.Repository{Store: store}
	for _, name := range []string{"book-a5", "my-book"} {
		file := filepath.Join(root, "designs", name, "design.json")
		raw, err = os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		doc, err = doc.SetPipeline(project.PipelineSettings{SchemaVersion: 1, ConsumerProfile: contract.PreProfileV1, Designs: map[string]project.DesignSource{name: {File: file, Revision: contract.DigestBytes(raw)}}, Tools: project.PipelineTools{TySE: project.ToolSettings{Executable: "not-installed-tyse"}, Fontfind: project.ToolSettings{Executable: "not-installed-fontfind"}}})
		if err != nil {
			t.Fatal(err)
		}
		doc, err = doc.EditPublication("starter-book", project.PublicationEdit{PrintDesign: &name})
		if err != nil {
			t.Fatal(err)
		}
		var revision contract.ContentDigest
		for _, proof := range []string{"chapter-2", "spare"} {
			selected, err := doc.Use(proof)
			if err != nil {
				t.Fatal(err)
			}
			c, _, err := selected.ResolvePipeline(nil)
			if err != nil {
				t.Fatal(err)
			}
			ref, err := CaptureDesign(context.Background(), c, repo)
			if err != nil {
				t.Fatal(err)
			}
			s, err := printdesign.Open(repo, ref)
			if err != nil {
				t.Fatal(err)
			}
			if revision != "" && revision != s.Revision() {
				t.Fatal("proof selection changed publication design")
			}
			revision = s.Revision()
		}
		// Reset the publication binding before replacing its registry entry.
		empty := ""
		doc, err = doc.EditPublication("starter-book", project.PublicationEdit{PrintDesign: &empty})
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, rev, err := (Stages{Store: store}).Current(); err != nil || rev != "" {
		t.Fatalf("capture selected pipeline state: %s %v", rev, err)
	}
}
