package editor

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// MaxFileSize is the largest file the app opens: 1 GB. The whole file is kept in
// memory (about 1.15 × its size).
const MaxFileSize = 1 << 30

var (
	// ErrTooLarge means the file is bigger than the limit given to LoadFile.
	ErrTooLarge = errors.New("file too large")
	// ErrReadOnly means Save refused to replace a read-only file.
	ErrReadOnly = errors.New("file is read-only")
)

// LoadFile reads a file. It never creates or changes anything on disk: a missing
// file gives an error that matches os.ErrNotExist, and the app decides what to do.
func LoadFile(filename string, maxSize int64) ([]byte, error) {
	filePath, err := filepath.Abs(filename)
	if err != nil {
		return nil, err
	}

	// Check if the path exists. Any error (not found, no permission) goes back to the caller.
	info, err := os.Stat(filePath)
	if err != nil {
		return nil, err
	}

	// Check if it's a directory
	if info.IsDir() {
		return nil, fmt.Errorf("%s is a directory, not a file", filePath)
	}

	// Check the size before reading, so a huge file can't use up all the memory
	if info.Size() > maxSize {
		return nil, fmt.Errorf("%w: %s is %d MB, the limit is %d MB", ErrTooLarge, filePath, info.Size()>>20, maxSize>>20)
	}

	// Read file contents
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}

	return data, nil
}

// Save writes the buffer to path without ever leaving a half-written file: it writes
// a temporary file in the same folder, then swaps it in with one rename. If anything
// fails, the original file is untouched and the temporary file is removed.
func Save(path string, b *Buffer) (err error) {
	// If path is a link, save into the file it points to, so the link survives.
	target := path
	if resolved, linkErr := filepath.EvalSymlinks(path); linkErr == nil {
		target = resolved
	}

	mode := os.FileMode(0o644) // a new file: owner can write, everyone can read
	info, statErr := os.Stat(target)
	if statErr == nil {
		if info.Mode().Perm()&0o200 == 0 {
			return fmt.Errorf("save %s: %w", path, ErrReadOnly)
		}
		mode = info.Mode().Perm() // keep the original's permissions
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return statErr
	}

	tmp, err := os.CreateTemp(filepath.Dir(target), "."+filepath.Base(target)+".*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil { // a step below failed: best-effort removal of the temporary file
			tmp.Close()
			os.Remove(tmp.Name())
		}
	}()

	w := bufio.NewWriterSize(tmp, 1<<20) // line by line through a 1 MB buffer
	if _, err = b.WriteTo(w); err != nil {
		return err
	}
	if err = w.Flush(); err != nil {
		return err
	}
	if err = tmp.Sync(); err != nil { // the bytes must be on disk before the swap
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	if err = os.Chmod(tmp.Name(), mode); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), target)
}
