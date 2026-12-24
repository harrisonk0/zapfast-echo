package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func useTestCache(t *testing.T) string {
	t.Helper()
	d, err := os.MkdirTemp("/dev/shm", "zfe-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(d) })
	t.Setenv("TECHO5_ADDON_TMP", d)
	return d
}

func TestCacheTmpfs(t *testing.T) {
	if _, err := cacheDir(""); err == nil {
		t.Fatal("missing scratch path must not fall back to disk")
	}
	d := useTestCache(t)
	p, err := cacheDir(d)
	if err != nil || p != filepath.Join(d, "cache") {
		t.Fatalf("cacheDir: %q %v", p, err)
	}
	s := t.TempDir()
	env := envPairs("/runtime", s, "/tmp/session", p, ":5", "/tmp/session/auth")
	if !slices.Contains(env, "XDG_CACHE_HOME="+p) || !slices.Contains(env, "MESA_SHADER_CACHE_DIR="+p) || !slices.Contains(env, "XDG_DATA_HOME="+filepath.Join(s, "data")) {
		t.Fatalf("wrong cache/persistent paths: %v", env)
	}
}
