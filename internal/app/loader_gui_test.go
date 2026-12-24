package app

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"git.buetow.org/yoga/internal/tags"
)

// fakeFFmpeg writes a file to its last argument, where ffmpeg puts the picture.
const fakeFFmpeg = `for out; do :; done; echo picture > "$out"`

// TestLoaderQueuesOnlyUnknownVideos loads one video whose duration, tags and
// thumbnail are known next to one that is new.
func TestLoaderQueuesOnlyUnknownVideos(t *testing.T) {
	root := t.TempDir()
	fresh, known := writeFile(t, root, "fresh.mp4"), writeFile(t, root, "known.mp4")
	info, err := os.Stat(known)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	cache := newDurationCache(filepath.Join(root, "durations.json"))
	if err := errors.Join(cache.Record(known, info, 90*time.Second), cache.Flush(), tags.Save(known, []string{"calm"})); err != nil {
		t.Fatalf("prepare known video: %v", err)
	}
	fakeTool(t, "ffprobe", "echo 90")
	fakeTool(t, "ffmpeg", fakeFFmpeg)

	loader := NewLoader(root, cache.path)
	thumb, err := loader.GenerateThumbnail(context.Background(), known, info)
	if err != nil {
		t.Fatalf("GenerateThumbnail: %v", err)
	}
	videos, durations, thumbnails, err := loader.LoadVideos(context.Background())
	if err != nil {
		t.Fatalf("LoadVideos: %v", err)
	}
	if want := []string{fresh}; !slices.Equal(durations, want) || !slices.Equal(thumbnails, want) {
		t.Fatalf("queued durations %v and thumbnails %v, want %v for both", durations, thumbnails, want)
	}
	want := video{
		Name: "known.mp4", Path: known, Duration: 90 * time.Second, ModTime: info.ModTime(), Size: info.Size(),
		Tags: []string{"calm"}, Thumbnail: thumb, ThumbnailGenerated: true,
	}
	if len(videos) != 2 || !reflect.DeepEqual(videos[1], want) {
		t.Fatalf("loaded %+v, want the second to be %+v", videos, want)
	}
}

func TestLoaderKeepsGoingPastBadFiles(t *testing.T) {
	root := t.TempDir()
	clip := writeFile(t, root, "clip.mp4")
	writeFile(t, root, "clip.json") // Holds "x", which is not JSON.
	if err := os.Symlink(filepath.Join(root, "missing"), filepath.Join(root, "broken.mp4")); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}
	videos, durations, thumbnails, err := NewLoader(root, filepath.Join(root, "durations.json")).LoadVideos(context.Background())
	if err == nil || !strings.HasPrefix(err.Error(), "clip.mp4: ") {
		t.Fatalf("error = %v, want one about the tags of clip.mp4", err)
	}
	if len(videos) != 2 || videos[0].Err == nil || videos[1].Err != nil {
		t.Fatalf("loaded %+v, want broken.mp4 with an error, then clip.mp4 without", videos)
	}
	if want := []string{clip}; !slices.Equal(durations, want) || !slices.Equal(thumbnails, want) {
		t.Fatalf("queued durations %v and thumbnails %v, want %v for both", durations, thumbnails, want)
	}
}

func TestLoaderRoots(t *testing.T) {
	dir := t.TempDir()
	tests := []struct {
		name, root string
		videos     int
		err        error
	}{
		{"single video", writeFile(t, dir, "clip.mp4"), 1, nil},
		{"file that is no video", writeFile(t, dir, "notes.txt"), 0, nil},
		{"missing", filepath.Join(dir, "missing"), 0, fs.ErrNotExist},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			videos, _, _, err := NewLoader(tt.root, filepath.Join(dir, "durations.json")).LoadVideos(context.Background())
			if len(videos) != tt.videos || !errors.Is(err, tt.err) {
				t.Fatalf("loaded %d videos with error %v, want %d with %v", len(videos), err, tt.videos, tt.err)
			}
		})
	}
}

func TestLoaderGenerateThumbnailErrors(t *testing.T) {
	tests := []struct {
		name, ffmpeg string
		blockCache   bool
		want         string
	}{
		{"ffmpeg fails", "exit 1", false, "extract frame"},
		{"cache cannot be written", fakeFFmpeg, true, "store thumbnail cache"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			clip := writeFile(t, root, "clip.mp4")
			info, err := os.Stat(clip)
			if err != nil {
				t.Fatalf("stat: %v", err)
			}
			if tt.blockCache { // A directory cannot be overwritten by the cache file.
				if err := os.Mkdir(filepath.Join(root, ".video_thumbnails.json"), 0o755); err != nil {
					t.Fatalf("mkdir: %v", err)
				}
			}
			fakeTool(t, "ffprobe", "echo 90")
			fakeTool(t, "ffmpeg", tt.ffmpeg)
			thumb, err := NewLoader(root, "").GenerateThumbnail(context.Background(), clip, info)
			if thumb != "" || err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("got %q with error %v, want an error containing %q", thumb, err, tt.want)
			}
		})
	}
}
