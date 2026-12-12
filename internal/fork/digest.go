package fork

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// StateDigest is the sha256 of a fork base's state database (base/db), in hex.
// It answers "which base state did this preview run on" without depending on
// absolute paths or on the order the filesystem lists files. A published note
// records it so another publisher can tell whether a different digest means a
// different base, not a different note.
//
// Only file names, sizes and bytes go in. Timestamps, permissions and the
// config directory (which holds the node's own keys) are left out: two copies
// of the same state must hash the same. The value is cached next to the base
// (base+".sha256") keyed by the files' names, sizes and mtimes, so a warm
// preview does not re-read 150 MB on every run. A rebuild replaces the base
// directory and with it the mtimes, which invalidates the cache.
func StateDigest(base string) (string, error) {
	db := filepath.Join(base, "db")
	fingerprint, files, err := stateFiles(db)
	if err != nil {
		return "", err
	}
	cachePath := base + ".sha256"
	if d, ok := readDigestCache(cachePath, fingerprint); ok {
		return d, nil
	}

	h := sha256.New()
	for _, f := range files {
		io.WriteString(h, f.rel)
		io.WriteString(h, "\x00")
		fmt.Fprintf(h, "%d\x00", f.size)
		file, err := os.Open(f.path)
		if err != nil {
			return "", fmt.Errorf("hash %s: %w", f.path, err)
		}
		_, copyErr := io.Copy(h, file)
		closeErr := file.Close()
		if copyErr != nil {
			return "", fmt.Errorf("hash %s: %w", f.path, copyErr)
		}
		if closeErr != nil {
			return "", fmt.Errorf("hash %s: %w", f.path, closeErr)
		}
	}
	sum := hex.EncodeToString(h.Sum(nil))
	// A cache write failure is not a digest failure: the next run pays the
	// read again, but the note still gets the right value.
	_ = os.WriteFile(cachePath, []byte(fingerprint+" "+sum+"\n"), 0o600)
	return sum, nil
}

type stateFile struct {
	rel     string
	path    string
	size    int64
	modTime int64
}

// stateFiles walks db and returns the files in a stable order plus a cheap
// fingerprint of the tree (sha256 of each name, size and mtime). A cache hit
// means no file was rewritten since the digest was taken.
func stateFiles(db string) (string, []stateFile, error) {
	var files []stateFile
	err := filepath.WalkDir(db, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("unexpected %s in state database (%s)", info.Mode().Type(), path)
		}
		rel, err := filepath.Rel(db, path)
		if err != nil {
			return err
		}
		files = append(files, stateFile{
			rel: filepath.ToSlash(rel), path: path,
			size: info.Size(), modTime: info.ModTime().UnixNano(),
		})
		return nil
	})
	if err != nil {
		return "", nil, fmt.Errorf("state database %s: %w", db, err)
	}
	if len(files) == 0 {
		return "", nil, fmt.Errorf("state database %s is empty", db)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].rel < files[j].rel })

	fp := sha256.New()
	for _, f := range files {
		fmt.Fprintf(fp, "%s\x00%d\x00%d\n", f.rel, f.size, f.modTime)
	}
	return hex.EncodeToString(fp.Sum(nil)), files, nil
}

// readDigestCache returns the cached digest when the stored fingerprint
// matches. Any read or parse problem is a miss.
func readDigestCache(path, fingerprint string) (string, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	parts := strings.Fields(string(b))
	if len(parts) != 2 || parts[0] != fingerprint || len(parts[1]) != 64 {
		return "", false
	}
	return parts[1], true
}
