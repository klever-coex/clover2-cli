package version

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Keep staged files and backups on the same filesystem as their originals.
// Each rename is atomic. A failed batch restores earlier files in reverse order.
type fileEdit struct {
	path, dir  string
	original   []byte
	mode       os.FileMode
	existed    bool
	keepBackup bool
}

type batch struct {
	edits  []*fileEdit
	byPath map[string]*fileEdit
}

func (b *batch) stage(path string, allowCreate bool) (string, error) {
	if e := b.byPath[path]; e != nil {
		return filepath.Join(e.dir, "new"), nil
	}

	e := &fileEdit{path: path, mode: 0644}
	info, err := os.Lstat(path)
	switch {
	case err == nil:
		if !info.Mode().IsRegular() || info.Mode().Perm()&0222 == 0 {
			return "", fmt.Errorf("%s: expected a writable regular file", path)
		}
		e.existed = true
		e.mode = info.Mode().Perm()
		e.original, err = os.ReadFile(path)
		if err != nil {
			return "", err
		}
	case !allowCreate || !os.IsNotExist(err):
		return "", err
	}

	e.dir, err = os.MkdirTemp(filepath.Dir(path), ".clover2-version-*")
	if err != nil {
		return "", err
	}
	b.edits = append(b.edits, e)
	if b.byPath == nil {
		b.byPath = make(map[string]*fileEdit)
	}
	b.byPath[path] = e
	next := filepath.Join(e.dir, "new")
	if e.existed {
		if err := os.WriteFile(next, e.original, 0600); err != nil {
			return "", err
		}
		backup := filepath.Join(e.dir, "original")
		if err := os.WriteFile(backup, e.original, 0600); err != nil {
			return "", err
		}
		if err := os.Chmod(backup, e.mode); err != nil {
			return "", err
		}
	}
	return next, nil
}

func (b *batch) cleanup() {
	for _, e := range b.edits {
		if !e.keepBackup {
			os.RemoveAll(e.dir)
		}
	}
}

func (e *fileEdit) replace() error {
	// Do not silently overwrite a manifest edited during staging.
	info, err := os.Lstat(e.path)
	if e.existed {
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Mode().Perm() != e.mode {
			return fmt.Errorf("%s changed during version update", e.path)
		}
		current, err := os.ReadFile(e.path)
		if err != nil {
			return err
		}
		if !bytes.Equal(e.original, current) {
			return fmt.Errorf("%s changed during version update", e.path)
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("cannot create %s: path no longer available", e.path)
	}

	next := filepath.Join(e.dir, "new")
	if err := os.Chmod(next, e.mode); err != nil {
		return err
	}
	return os.Rename(next, e.path)
}

func (e *fileEdit) restore() error {
	if !e.existed {
		return os.Remove(e.path)
	}
	backup := filepath.Join(e.dir, "original")
	if err := os.Rename(backup, e.path); err != nil {
		e.keepBackup = true
		return fmt.Errorf("restore %s from %s: %w", e.path, backup, err)
	}
	return nil
}

func (b *batch) commit() error {
	for i, e := range b.edits {
		if err := e.replace(); err != nil {
			failure := fmt.Errorf("update %s: %w", e.path, err)
			for j := i - 1; j >= 0; j-- {
				if restoreErr := b.edits[j].restore(); restoreErr != nil {
					failure = errors.Join(failure, restoreErr)
				}
			}
			return failure
		}
	}
	return nil
}
