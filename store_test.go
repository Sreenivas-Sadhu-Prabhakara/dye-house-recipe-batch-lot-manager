package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/dye-house-recipe-batch-lot-manager/internal/dye"
)

func TestOpenStoreMissingFileCreatesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "none-data.json")
	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("opening should not create the file")
	}
	s.Read(func(b *dye.Book) {
		if len(b.Recipes) != 0 || b.Settings.Currency != "INR" {
			t.Fatalf("empty book: %+v", b)
		}
	})
}

func TestOpenStoreRejectsBadJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad-data.json")
	os.WriteFile(path, []byte("{not json"), 0o600)
	if _, err := OpenStore(path); err == nil {
		t.Fatal("bad JSON should be refused, not overwritten")
	}
}

func TestFailedWriteSavesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "w-data.json")
	s, _ := OpenStore(path)
	err := s.Write(func(b *dye.Book) error {
		_, err := b.PutChemical(dye.Chemical{ID: "BAD ID"})
		return err
	})
	if err == nil {
		t.Fatal("expected an error")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("a failed edit must not write the file")
	}
	if err := s.Write(func(b *dye.Book) error {
		_, err := b.PutChemical(dye.Chemical{ID: "salt", Name: "Salt", Kind: dye.KindAuxiliary})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	again, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	again.Read(func(b *dye.Book) {
		if len(b.Chemicals) != 1 {
			t.Fatalf("reloaded: %+v", b.Chemicals)
		}
	})
	leftovers, _ := filepath.Glob(path + ".tmp-*")
	if len(leftovers) != 0 {
		t.Fatalf("temporary files left: %v", leftovers)
	}
}
