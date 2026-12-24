package main

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const runtimeCache = "runtime-0.22.2-6"

func installRuntime(state, bin string) (string, error) {
	return extractBundle(state, runtimeCache, filepath.Join(bin, bundle), true)
}

func extractBundle(state, cache, payload string, replaceV1 bool) (string, error) {
	root := filepath.Join(state, cache)
	marker := filepath.Join(root, ".complete")
	if _, e := os.Stat(marker); e == nil {
		return root, nil
	}
	tmp, e := os.MkdirTemp(state, "runtime-staging-")
	if e != nil {
		return "", e
	}
	defer os.RemoveAll(tmp)
	f, e := os.Open(payload)
	if e != nil {
		return "", e
	}
	defer f.Close()
	gz, e := gzip.NewReader(f)
	if e != nil {
		return "", e
	}
	defer gz.Close()
	// TECHO5 has stopped the previous controller before starting the new one.
	// Remove only its fully materialized, regenerable runtime cache, not its
	// archive, home, config or keyring. The old package will re-extract it on rollback.
	old := filepath.Join(state, "runtime-0.22.2-1")
	if st, err := os.Lstat(old); replaceV1 && err == nil && st.IsDir() {
		if complete, err := os.Lstat(filepath.Join(old, ".complete")); err == nil && complete.Mode().IsRegular() && complete.Size() == 0 {
			if err := os.RemoveAll(old); err != nil {
				return "", fmt.Errorf("could not replace the old runtime cache: %w", err)
			}
		}
	}
	r := tar.NewReader(gz)
	var bytes int64
	count := 0
	for {
		h, e := r.Next()
		if e == io.EOF {
			break
		}
		if e != nil {
			return "", e
		}
		count++
		bytes += h.Size
		p := filepath.Clean(h.Name)
		if count > 12000 || h.Size < 0 || bytes > 550<<20 || p == ".." || filepath.IsAbs(p) || strings.HasPrefix(p, "../") {
			return "", errors.New("invalid runtime archive")
		}
		if p == "." {
			continue
		}
		path := filepath.Join(tmp, p)
		switch h.Typeflag {
		case tar.TypeDir:
			if e = os.MkdirAll(path, 0700); e != nil {
				return "", e
			}
		case tar.TypeReg:
			if e = os.MkdirAll(filepath.Dir(path), 0700); e != nil {
				return "", e
			}
			mode := os.FileMode(0600)
			if h.Mode&0111 != 0 {
				mode = 0700
			}
			out, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
			if e != nil {
				return "", e
			}
			_, e = io.CopyN(out, r, h.Size)
			ce := out.Close()
			if e != nil {
				return "", e
			}
			if ce != nil {
				return "", ce
			}
		default:
			return "", errors.New("unexpected runtime archive entry type")
		}
	}
	if e = os.WriteFile(filepath.Join(tmp, ".complete"), nil, 0600); e != nil {
		return "", e
	}
	if e = os.Rename(tmp, root); e != nil {
		return "", e
	}
	return root, nil
}
