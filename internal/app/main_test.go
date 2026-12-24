package app

import (
	"log"
	"os"
	"path/filepath"
	"testing"
)

// TestMain puts stubs that fail in front of the multimedia tools. Without them
// the tests would run whatever is installed, and playing a video would open a
// real VLC window. A test that needs a tool to answer replaces it with fakeTool.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "yoga-tools-")
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	for _, name := range []string{"ffmpeg", "ffprobe", "vlc"} {
		if err := writeTool(dir, name, "exit 1"); err != nil {
			log.Fatal(err)
		}
	}
	if err := os.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH")); err != nil {
		log.Fatal(err)
	}
	m.Run() // The exit code reaches os.Exit once TestMain returns.
}

// fakeTool makes the shell script body answer to name until the test ends.
func fakeTool(t *testing.T, name, body string) {
	t.Helper()
	dir := t.TempDir()
	if err := writeTool(dir, name, body); err != nil {
		t.Fatalf("write fake %s: %v", name, err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func writeTool(dir, name, body string) error {
	return os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755)
}

// writeFile creates a small file in dir and returns its path.
func writeFile(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	return path
}
