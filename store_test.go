package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/philhealth-eclaims-all-case-rates/internal/eclaims"
)

func TestDamagedDataFilesAreRefusedNotOpenedEmpty(t *testing.T) {
	for name, content := range map[string]string{"empty": "", "cut off": `{"version":1,"claims":[{"id":"C0`, "not ours": `{"hello":1}`} {
		path := filepath.Join(t.TempDir(), "register.json")
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := OpenStore(path); err == nil {
			t.Errorf("%s data file opened as a register", name)
		}
	}
}

func TestFailedWriteChangesNothing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	s, err := OpenStore(filepath.Join(dir, "register.json"))
	if err != nil {
		t.Fatal(err)
	}
	name := func() (n string) { s.Read(func(r *eclaims.Register) { n = r.Facility.Name }); return }
	rename := func(to string, fail error) error {
		return s.Write(func(r *eclaims.Register) error { r.Facility.Name = to; return fail })
	}
	if err := rename("Good", nil); err != nil {
		t.Fatal(err)
	}
	if err := rename("Rejected", errors.New("no")); err == nil || name() != "Good" {
		t.Fatalf("a rejected edit left %q in memory (err %v)", name(), err)
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, nil, 0o600); err != nil { // the folder is now a file, so every save fails
		t.Fatal(err)
	}
	if err := rename("Unsaved", nil); err == nil || name() != "Good" {
		t.Fatalf("a failed save left %q in memory (err %v)", name(), err)
	}
}

func TestSavedFileIsOwnerOnlyAndReloads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "register.json")
	s, _ := OpenStore(path)
	if err := s.Write(func(r *eclaims.Register) error { r.Facility.Name = "Infirmary"; return nil }); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("data file mode %v, %v", info.Mode().Perm(), err)
	}
	again, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	again.Read(func(r *eclaims.Register) {
		if r.Facility.Name != "Infirmary" || len(r.Rates) != 8 {
			t.Fatalf("reloaded %q with %d rates", r.Facility.Name, len(r.Rates))
		}
	})
}
