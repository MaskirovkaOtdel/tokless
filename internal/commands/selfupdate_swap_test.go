package commands

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSwapBinaryReplacesAndCleansBackup(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "tokless")
	download := filepath.Join(dir, "tokless.download-123")
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(download, []byte("new"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := swapBinary(exe, download); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(exe); err != nil || string(got) != "new" {
		t.Fatalf("exe = %q, err = %v", got, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != "tokless" {
			// Windows keeps .old while the old image may be mapped;
			// it is cleaned on the next update.
			if len(e.Name()) > 11 && e.Name()[:11] == "tokless.old" {
				continue
			}
			t.Fatalf("leftover file %s", e.Name())
		}
	}
}
