package installer

import (
	"os"
	path "path/filepath"
	"testing"
)

func TestDesktopAsarHashAndCompleteness(t *testing.T) {
	dir := t.TempDir()
	old := patcher
	defer func() { patcher, InstalledHash = old, "None" }()

	patcher = path.Join(dir, "desktop.asar")
	if BuildsComplete() {
		t.Fatal("missing asar reported complete")
	}

	if err := os.WriteFile(patcher, []byte("\x00header...// Plexcord abc1234\n..."), 0644); err != nil {
		t.Fatal(err)
	}
	if !BuildsComplete() {
		t.Fatal("existing asar reported incomplete")
	}
	readInstalledHash()
	if InstalledHash != "abc1234" {
		t.Fatalf("got hash %q", InstalledHash)
	}

	_ = os.WriteFile(patcher, []byte("// Plexcord ff032ff76712b122432abebf17a207d4f9047c5f\n"), 0644)
	readInstalledHash()
	if InstalledHash != "ff032ff" {
		t.Fatalf("full hash: got %q", InstalledHash)
	}

	// dev install: folder with main.js
	devDir := path.Join(dir, "dev")
	_ = os.Mkdir(devDir, 0755)
	_ = os.WriteFile(path.Join(devDir, "main.js"), []byte("// Plexcord dev999\n"), 0644)
	patcher = devDir
	readInstalledHash()
	if InstalledHash != "dev999" {
		t.Fatalf("dev: got hash %q", InstalledHash)
	}
}

func TestReplaceFile(t *testing.T) {
	dir := t.TempDir()
	src, dst := path.Join(dir, "new"), path.Join(dir, "desktop.asar")
	_ = os.WriteFile(src, []byte("new"), 0644)
	_ = os.WriteFile(dst, []byte("old"), 0644)
	if err := replaceFile(src, dst); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dst); string(b) != "new" {
		t.Fatalf("got %q", b)
	}
}
