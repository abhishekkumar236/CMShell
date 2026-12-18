package editor

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// noTempFiles fails the test if Save left a temporary file in dir.
func noTempFiles(t *testing.T, dir string) {
	t.Helper()
	left, err := filepath.Glob(filepath.Join(dir, ".*.tmp"))
	if err != nil {
		t.Fatal(err)
	}
	if len(left) > 0 {
		t.Errorf("temporary files left behind: %v", left)
	}
}

// CRLF endings, tabs and no final newline must all survive a load and a save.
func TestLoadThenSaveKeepsFileExact(t *testing.T) {
	content := "package main\r\n\r\nfunc main() {\r\n\tprintln(1)\r\n}"
	dir := t.TempDir()
	path := filepath.Join(dir, "main.go")
	writeFile(t, path, content)

	data, err := LoadFile(path, MaxFileSize)
	if err != nil {
		t.Fatal(err)
	}
	if err := Save(path, NewBuffer(data)); err != nil {
		t.Fatal(err)
	}

	if got := readFile(t, path); got != content {
		t.Errorf("file changed:\n got  %q\n want %q", got, content)
	}
	noTempFiles(t, dir)
}

// Opening must never leave an empty file behind (a typo in the name, for example).
func TestLoadMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new.txt")

	if _, err := LoadFile(path, MaxFileSize); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("got %v, want a not-exist error", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Error("LoadFile created the file")
	}
}

func TestLoadFolder(t *testing.T) {
	dir := t.TempDir()

	_, err := LoadFile(dir, MaxFileSize)
	if err == nil {
		t.Fatal("got no error, want one for a folder")
	}
	if !strings.Contains(err.Error(), dir) {
		t.Errorf("the error doesn't say which path: %v", err)
	}
}

func TestLoadSizeLimit(t *testing.T) {
	dir := t.TempDir()
	atLimit := filepath.Join(dir, "ten.txt")
	overLimit := filepath.Join(dir, "eleven.txt")
	writeFile(t, atLimit, "0123456789")     // 10 bytes
	writeFile(t, overLimit, "0123456789\n") // 11 bytes

	if _, err := LoadFile(atLimit, 10); err != nil {
		t.Errorf("file exactly at the limit: got %v, want no error", err)
	}
	if _, err := LoadFile(overLimit, 10); !errors.Is(err, ErrTooLarge) {
		t.Errorf("file over the limit: got %v, want ErrTooLarge", err)
	}
}

func TestSaveNewFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "new.txt")

	if err := Save(path, NewBuffer([]byte("hello\n"))); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, path); got != "hello\n" {
		t.Errorf("got %q, want %q", got, "hello\n")
	}
	noTempFiles(t, dir)
}

func TestSaveKeepsPermissions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "private.txt")
	writeFile(t, path, "secret\n")
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}

	if err := Save(path, NewBuffer([]byte("changed\n"))); err != nil {
		t.Fatal(err)
	}

	after, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if after.Mode().Perm() != before.Mode().Perm() {
		t.Errorf("permissions: got %v, want %v", after.Mode().Perm(), before.Mode().Perm())
	}
}

func TestSaveReadOnlyFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "locked.txt")
	writeFile(t, path, "original\n")
	if err := os.Chmod(path, 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(path, 0o644) }) // so the test folder can be deleted

	if err := Save(path, NewBuffer([]byte("changed\n"))); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("got %v, want ErrReadOnly", err)
	}
	if got := readFile(t, path); got != "original\n" {
		t.Errorf("original changed: got %q", got)
	}
	noTempFiles(t, dir)
}

func TestSaveIntoMissingFolder(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "no-such-folder", "a.txt")

	if err := Save(path, NewBuffer([]byte("x"))); err == nil {
		t.Fatal("got no error, want one")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("Save created %d entries, want none", len(entries))
	}
}

// A folder sits where the file should go, so the final rename fails after the
// temporary file was written: the cleanup must remove it.
func TestSaveFailureRemovesTempFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "taken")
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}

	if err := Save(path, NewBuffer([]byte("x"))); err == nil {
		t.Fatal("got no error, want one")
	}
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		t.Error("the folder in the way was changed")
	}
	noTempFiles(t, dir)
}

func TestSaveThroughLinkKeepsLink(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file.txt")
	link := filepath.Join(dir, "link.txt")
	writeFile(t, file, "old\n")
	if err := os.Symlink(file, link); err != nil {
		t.Skipf("this machine can't create links: %v", err)
	}

	if err := Save(link, NewBuffer([]byte("new\n"))); err != nil {
		t.Fatal(err)
	}

	info, err := os.Lstat(link)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Error("the link was replaced by a plain file")
	}
	if got := readFile(t, file); got != "new\n" {
		t.Errorf("linked file: got %q, want %q", got, "new\n")
	}
}
