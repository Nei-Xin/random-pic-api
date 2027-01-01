package randompic

import (
	"context"
	"errors"
	"io/fs"
	"math/rand/v2"
	"os"
	"path"
	"runtime"
	"strings"
)

func mimeType(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	}
	return ""
}

// Match the spelling used on disk even on case-insensitive desktop filesystems.
// Only inspect this one directory, never adjacent subtrees.
func exactEntry(root *os.Root, dir, name string) bool {
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		return true
	}
	f, err := root.Open(dir)
	if err != nil {
		return false
	}
	defer f.Close()
	for {
		names, err := f.Readdirnames(128)
		for _, entry := range names {
			if entry == name {
				return true
			}
		}
		if err != nil {
			return false
		}
	}
}

// Check every component before opening through the confined gallery root.
// Direct links and file= requests must not follow directory or file symlinks.
func lookup(root *os.Root, name string) (*os.File, error) {
	if !fs.ValidPath(name) || mimeType(name) == "" || strings.Contains(name, `\`) {
		return nil, fs.ErrNotExist
	}
	parent := "."
	for part := range strings.SplitSeq(name, "/") {
		rel := path.Join(parent, part)
		info, err := root.Lstat(rel)
		if err != nil {
			return nil, err
		}
		if (rel != name && !info.IsDir()) || (rel == name && !info.Mode().IsRegular()) || !exactEntry(root, parent, part) {
			return nil, fs.ErrNotExist
		}
		parent = rel
	}
	return root.Open(name)
}

// With a uniform random priority per file, the highest readable priority
// wins. Only open candidates that could replace the current choice.
func pick(ctx context.Context, root *os.Root, first bool) (string, *os.File, error) {
	var selected *os.File
	var name string
	var best uint64
	var scanErr error
	err := fs.WalkDir(root.FS(), ".", func(rel string, entry fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			scanErr = err
			return nil
		}
		if !entry.Type().IsRegular() || mimeType(rel) == "" {
			return nil
		}
		rank := rand.Uint64()
		if selected != nil && rank <= best {
			return nil
		}
		f, err := root.Open(rel)
		if err != nil {
			scanErr = err
			return nil
		}
		if selected != nil {
			selected.Close()
		}
		name, selected, best = rel, f, rank
		if first {
			return fs.SkipAll
		}
		return nil
	})
	if err != nil {
		if selected != nil {
			selected.Close()
		}
		return "", nil, err
	}
	return name, selected, scanErr
}

// CheckGallery opens at most one readable image and never reads its contents.
func CheckGallery(dir string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	_, file, err := pick(context.Background(), root, true)
	if file != nil {
		return file.Close()
	}
	if err != nil {
		return err
	}
	return errors.New("no supported images")
}
