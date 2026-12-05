package media

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func TestSniff(t *testing.T) {
	cases := map[string][]byte{
		".webm": {0x1a, 0x45, 0xdf, 0xa3, 0, 0, 0, 0},
		".mp4":  append([]byte{0, 0, 0, 0x20}, []byte("ftypisom\x00\x00\x02\x00")...),
		".mov":  append([]byte{0, 0, 0, 0x14}, []byte("ftypqt  \x00\x00\x00\x00")...),
		"":      []byte("<html><script>alert(1)</script>"),
	}
	for want, head := range cases {
		if got := sniff(head); got != want {
			t.Errorf("sniff(%q) = %q, want %q", head[:8], got, want)
		}
	}
}

func TestSaveRejectsOtherFilesAndEnforcesLimit(t *testing.T) {
	lib, _ := New(t.TempDir(), quiet())
	if _, err := lib.Save(strings.NewReader("GIF89a......"), 1<<20); err != ErrType {
		t.Fatalf("gif err = %v", err)
	}
	big := append([]byte{0x1a, 0x45, 0xdf, 0xa3}, bytes.Repeat([]byte{0}, 2048)...)
	if _, err := lib.Save(bytes.NewReader(big), 1024); err == nil {
		t.Fatal("oversized upload accepted")
	}
	entries, _ := os.ReadDir(lib.Dir)
	if len(entries) != 0 {
		t.Fatalf("left files behind: %v", entries)
	}
	name, err := lib.Save(bytes.NewReader(big), 1<<20)
	if err != nil || !strings.HasSuffix(name, ".webm") {
		t.Fatalf("save = %q, %v", name, err)
	}
	if _, ok := lib.Path("../" + name); ok {
		t.Fatal("path traversal allowed")
	}
}

func TestProcessWithFFmpeg(t *testing.T) {
	ff, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not installed")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "rec.webm")
	cmd := exec.Command(ff, "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc=s=320x240:d=2",
		"-f", "lavfi", "-i", "sine=d=2", "-shortest", "-c:v", "libvpx", "-c:a", "libopus", src)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("could not make a test clip: %v %s", err, out)
	}
	lib, _ := New(dir, quiet())
	res, err := lib.Process(context.Background(), "rec.webm", 0)
	if err != nil {
		t.Fatal(err)
	}
	if res.Video != "rec-web.mp4" || res.Poster != "rec.jpg" || res.Seconds != 2 {
		t.Fatalf("result = %+v", res)
	}
	if _, ok := lib.Path("rec.webm"); ok {
		t.Error("original recording was not removed")
	}
}
