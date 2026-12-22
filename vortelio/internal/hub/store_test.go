package hub

import (
	"os"
	"path/filepath"
	"testing"
)

func TestModelNamesCannotLeaveTheStore(t *testing.T) {
	for _, s := range []string{"llm/..:..", "llm/../..:x", "llm/a:../..", `llm/..\..:x`, "llm/x:.", "llm/ :x", "llm//a:b", "llm/C:/x"} {
		if ref, err := ParseModelRef(s); err == nil {
			t.Errorf("%q accepted as %+v", s, ref)
		}
	}
	for _, s := range []string{"llm/mistral:7b", "llm/unsloth/qwen3.5-4b-gguf:ud-q4_k_m", "image/flux.1-dev:latest"} {
		if _, err := ParseModelRef(s); err != nil {
			t.Errorf("%q refused: %v", s, err)
		}
	}
	root := t.TempDir()
	keep := filepath.Join(root, "keep.txt")
	os.WriteFile(keep, nil, 0644)
	s := &ModelStore{baseDir: filepath.Join(root, "models")}
	if err := s.Remove(&ModelRef{Type: "llm", Name: "..", Tag: ".."}); err == nil {
		t.Error("Remove accepted a traversal")
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatal("file outside the store deleted")
	}
}

// A copy shares the weights: they must survive the original and go away with
// the copy.
func TestRemoveKeepsSharedWeights(t *testing.T) {
	s := &ModelStore{baseDir: filepath.Join(t.TempDir(), "models")}
	dir := filepath.Join(s.baseDir, "llm", "orig", "q4")
	os.MkdirAll(dir, 0755)
	weights := filepath.Join(dir, "w.gguf")
	os.WriteFile(weights, []byte("x"), 0644)
	for _, name := range []string{"orig", "copy"} {
		if err := s.Save(&Model{Type: "llm", Name: name, Tag: "q4", LocalPath: weights}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Remove(&ModelRef{Type: "llm", Name: "orig", Tag: "q4"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(weights); err != nil {
		t.Fatal("weights of the copy deleted with the original")
	}
	if all, _ := s.List(); len(all) != 1 || all[0].Name != "copy" {
		t.Fatalf("models left: %v", all)
	}
	if err := s.Remove(&ModelRef{Type: "llm", Name: "copy", Tag: "q4"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("orphan weights left on disk")
	}
}
