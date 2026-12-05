// Package media stores uploaded videos and turns browser recordings into
// files every browser can play.
package media

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/primodevstudio/proofpost/internal/store"
)

// Accepted upload types. MediaRecorder produces WebM in Chrome and Firefox
// and MP4 in Safari.
var extensions = map[string]string{
	"video/webm":      ".webm",
	"video/mp4":       ".mp4",
	"video/quicktime": ".mov",
}

var ErrType = errors.New("unsupported video type")

type Library struct {
	Dir     string
	FFmpeg  string // empty when ffmpeg is not installed
	FFprobe string
	Log     *slog.Logger
}

func New(dir string, log *slog.Logger) (*Library, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	l := &Library{Dir: dir, Log: log}
	if p, err := exec.LookPath("ffmpeg"); err == nil {
		l.FFmpeg = p
	}
	if p, err := exec.LookPath("ffprobe"); err == nil {
		l.FFprobe = p
	}
	return l, nil
}

// Save writes an upload to disk and returns its file name. The type is
// sniffed from the content rather than trusted from the request.
func (l *Library) Save(r io.Reader, limit int64) (string, error) {
	head := make([]byte, 512)
	n, err := io.ReadFull(r, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return "", err
	}
	head = head[:n]
	ext := sniff(head)
	if ext == "" {
		return "", ErrType
	}

	name := store.Token(12) + ext
	f, err := os.OpenFile(filepath.Join(l.Dir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if _, err := f.Write(head); err != nil {
		return "", err
	}
	written, err := io.Copy(f, io.LimitReader(r, limit-int64(n)+1))
	if err != nil {
		os.Remove(f.Name())
		return "", err
	}
	if int64(n)+written > limit {
		os.Remove(f.Name())
		return "", fmt.Errorf("video is larger than %d MB", limit>>20)
	}
	return name, nil
}

func sniff(head []byte) string {
	// WebM/Matroska starts with the EBML magic number.
	if len(head) >= 4 && head[0] == 0x1a && head[1] == 0x45 && head[2] == 0xdf && head[3] == 0xa3 {
		return ".webm"
	}
	ct := http.DetectContentType(head)
	if ext, ok := extensions[ct]; ok {
		return ext
	}
	// ISO base media files have "ftyp" at offset 4.
	if len(head) >= 12 && string(head[4:8]) == "ftyp" {
		if string(head[8:10]) == "qt" {
			return ".mov"
		}
		return ".mp4"
	}
	return ""
}

func (l *Library) Path(name string) (string, bool) {
	if name == "" || strings.ContainsAny(name, `/\`) || strings.HasPrefix(name, ".") {
		return "", false
	}
	p := filepath.Join(l.Dir, name)
	if _, err := os.Stat(p); err != nil {
		return "", false
	}
	return p, true
}

func (l *Library) Remove(names ...string) {
	for _, n := range names {
		if p, ok := l.Path(n); ok {
			os.Remove(p)
		}
	}
}

type Result struct {
	Video   string
	Poster  string
	Seconds int
}

// Process transcodes a recording to H.264 MP4 with the moov atom up front, so
// it starts playing before it has fully downloaded, and grabs a poster frame.
// Without ffmpeg the original file is used as is.
func (l *Library) Process(ctx context.Context, name string, fallbackSeconds int) (Result, error) {
	src, ok := l.Path(name)
	if !ok {
		return Result{}, fmt.Errorf("video %s is missing", name)
	}
	if l.FFmpeg == "" {
		return Result{Video: name, Seconds: fallbackSeconds}, nil
	}

	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()

	base := strings.TrimSuffix(name, filepath.Ext(name))
	out := base + "-web.mp4"
	poster := base + ".jpg"

	err := l.run(ctx, "-y", "-i", src,
		"-vf", "scale='min(720,iw)':-2", "-c:v", "libx264", "-preset", "veryfast", "-crf", "26",
		"-pix_fmt", "yuv420p", "-c:a", "aac", "-b:a", "128k", "-movflags", "+faststart",
		filepath.Join(l.Dir, out))
	if err != nil {
		return Result{}, fmt.Errorf("transcode: %w", err)
	}
	if err := l.run(ctx, "-y", "-ss", "0.5", "-i", filepath.Join(l.Dir, out), "-frames:v", "1",
		"-vf", "scale='min(720,iw)':-2", "-q:v", "4", filepath.Join(l.Dir, poster)); err != nil {
		l.Log.Warn("poster frame failed", "video", name, "err", err)
		poster = ""
	}

	seconds := l.duration(ctx, filepath.Join(l.Dir, out))
	if seconds == 0 {
		seconds = fallbackSeconds
	}
	if out != name {
		os.Remove(src)
	}
	return Result{Video: out, Poster: poster, Seconds: seconds}, nil
}

func (l *Library) run(ctx context.Context, args ...string) error {
	cmd := exec.CommandContext(ctx, l.FFmpeg, append([]string{"-hide_banner", "-loglevel", "error"}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (l *Library) duration(ctx context.Context, path string) int {
	if l.FFprobe == "" {
		return 0
	}
	out, err := exec.CommandContext(ctx, l.FFprobe, "-v", "error", "-show_entries", "format=duration",
		"-of", "default=noprint_wrappers=1:nokey=1", path).Output()
	if err != nil {
		return 0
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	if err != nil {
		return 0
	}
	return int(f + 0.5)
}
