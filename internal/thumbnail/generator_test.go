package thumbnail

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeTools makes the given shell script bodies answer to ffprobe and ffmpeg, so
// the installed ones are never run.
func fakeTools(t *testing.T, ffprobe, ffmpeg string) {
	t.Helper()
	dir := t.TempDir()
	for name, body := range map[string]string{"ffprobe": ffprobe, "ffmpeg": ffmpeg} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatalf("write fake %s: %v", name, err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestGenerateTakesFrameAtTenPercent(t *testing.T) {
	// The fake ffmpeg writes its arguments to the last one, the picture's path.
	fakeTools(t, "echo 250", `for out; do :; done; echo "$@" > "$out"`)
	dir := t.TempDir()
	clip, want := filepath.Join(dir, "clip.mp4"), filepath.Join(dir, ".thumbnails", "clip.jpg")

	got, err := NewGenerator().Generate(context.Background(), clip)
	if err != nil || got != want {
		t.Fatalf("Generate = %q, %v, want %q", got, err, want)
	}
	args, err := os.ReadFile(want)
	if err != nil {
		t.Fatalf("read thumbnail: %v", err)
	}
	if wantArgs := "-ss 25.000 -i " + clip + " -vframes 1 -vf scale=320:180 -y " + want + "\n"; string(args) != wantArgs {
		t.Fatalf("ffmpeg ran with %q, want %q", args, wantArgs)
	}
}

func TestGenerateReportsToolErrors(t *testing.T) {
	tests := []struct{ name, ffprobe, ffmpeg, want string }{
		{"ffprobe fails", "exit 1", "exit 0", "probe video duration"},
		{"ffprobe knows no duration", "echo N/A", "exit 0", "probe video duration"},
		{"ffmpeg fails", "echo 250", "exit 1", "extract frame"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fakeTools(t, tt.ffprobe, tt.ffmpeg)
			got, err := NewGenerator().Generate(context.Background(), filepath.Join(t.TempDir(), "clip.mp4"))
			if got != "" || err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Generate = %q, %v, want an error containing %q", got, err, tt.want)
			}
		})
	}
}
