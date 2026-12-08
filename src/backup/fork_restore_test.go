package backup

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

// A file restored from a backup is never executable and never writable by other users, whatever modes the archive
// carries: an uploaded archive could otherwise put a program into the data folder that a curve then runs as its
// sensor (the hook in unzipFile, EverHub).
func TestRestoredFilesAreNotExecutable(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "backup.zip")
	out, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(out)
	add := func(name string, mode os.FileMode, data string) {
		h := &zip.FileHeader{Name: name, Method: zip.Deflate}
		h.SetMode(mode)
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	add("database/", os.ModeDir|0o755, "")
	add("database/evil", 0o755, "#!/bin/sh\necho 40\n")
	add("database/open.json", 0o777, "{}")
	add("database/plain.json", 0o644, "{}")
	add("database/private.json", 0o600, "{}")
	add("config.json", 0, "{}")
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}

	dest := filepath.Join(dir, "staging")
	if err := os.Mkdir(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := unzipFile(archive, dest); err != nil {
		t.Fatalf("unzipFile: %v", err)
	}
	for name, want := range map[string]os.FileMode{
		"database/evil":         0o644,
		"database/open.json":    0o644,
		"database/plain.json":   0o644,
		"database/private.json": 0o600,
		"config.json":           0o600,
	} {
		info, err := os.Stat(filepath.Join(dest, name))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		// the umask of the test can only remove bits, never add the forbidden ones
		if got := info.Mode().Perm(); got&0o133 != 0 || got&^want != 0 {
			t.Errorf("%s: mode %o, want %o (no x bits, no group/other write)", name, got, want)
		}
	}
	if info, err := os.Stat(filepath.Join(dest, "database")); err != nil || !info.IsDir() || info.Mode().Perm()&0o700 != 0o700 {
		t.Errorf("database folder: %v %v, want a folder the service can enter", info, err)
	}
}
