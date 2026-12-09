package spots

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestStorePersistsAndProtectsDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "spots.json")
	s := Open(path)
	if len(s.All()) != 3 || !s.All()[0].Default {
		t.Fatalf("defaults: %+v", s.All())
	}
	added, err := s.Add(Spot{ID: "aaaaaaaaaaaaaaaaaaaaaaaa", Name: "Swami's", Region: "CA"})
	if err != nil || !added {
		t.Fatalf("add: %v %v", added, err)
	}
	if added, _ := s.Add(Spot{ID: Defaults[0].ID, Name: "dup"}); added {
		t.Fatal("duplicate default added")
	}

	reopened := Open(path)
	all := reopened.All()
	if len(all) != 4 || all[3].Name != "Swami's" || all[3].Default {
		t.Fatalf("reopen: %+v", all)
	}
	if err := reopened.Remove(Defaults[0].ID); !errors.Is(err, ErrDefault) {
		t.Fatalf("remove default: %v", err)
	}
	if err := reopened.Remove("nope"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("remove unknown: %v", err)
	}
	if err := reopened.Remove("aaaaaaaaaaaaaaaaaaaaaaaa"); err != nil {
		t.Fatal(err)
	}
	if len(Open(path).All()) != 3 {
		t.Fatal("remove not persisted")
	}
}

func TestStoreIgnoresDefaultsAndJunkInFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spots.json")
	os.WriteFile(path, []byte(`[{"id":"`+Defaults[1].ID+`","name":"x"},{"name":"no id"},{"id":"bbbbbbbbbbbbbbbbbbbbbbbb"}]`), 0o644)
	all := Open(path).All()
	if len(all) != 4 || all[3].Name != "bbbbbbbbbbbbbbbbbbbbbbbb" {
		t.Fatalf("%+v", all)
	}
	os.WriteFile(path, []byte(`not json`), 0o644)
	if len(Open(path).All()) != 3 {
		t.Fatal("bad file should yield defaults only")
	}
}
