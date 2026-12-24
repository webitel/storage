package utils

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func makeAudio(t *testing.T, name string, args ...string) string {
	t.Helper()

	out := filepath.Join(t.TempDir(), name)
	cmd := make([]string, 0, 10+len(args))
	cmd = append(cmd, "-v", "error", "-y", "-f", "lavfi", "-i", "sine=frequency=440:duration=2:sample_rate=48000", "-ac", "2")
	cmd = append(append(cmd, args...), out)

	if err := exec.Command("ffmpeg", cmd...).Run(); err != nil {
		t.Skipf("ffmpeg cannot encode %s: %v", name, err)
	}

	return out
}

func TestTelephonyWav(t *testing.T) {
	requireFFmpeg(t)

	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}

		return p
	}

	mp3 := makeAudio(t, "rec.mp3", "-c:a", "libmp3lame")

	tests := []struct {
		name        string
		src         string
		maxDuration time.Duration
		wantErr     bool
		wantSeconds float64
	}{
		{"webm opus", makeAudio(t, "rec.webm", "-c:a", "libopus"), time.Minute, false, 2},
		{"ogg opus", makeAudio(t, "rec.ogg", "-c:a", "libopus"), time.Minute, false, 2},
		{"mp4 aac", makeAudio(t, "rec.mp4", "-c:a", "aac"), time.Minute, false, 2},
		{"fragmented mp4 aac", makeAudio(t, "frag.mp4", "-c:a", "aac", "-movflags", "frag_keyframe+empty_moov"), time.Minute, false, 2},
		{"wav 48 kHz stereo", makeAudio(t, "rec.wav"), time.Minute, false, 2},
		{"longer than limit is cut", makeAudio(t, "long.webm", "-c:a", "libopus"), time.Second, false, 1},
		{"mp3", mp3, time.Minute, true, 0},
		{"hls playlist", write("hls.webm", "#EXTM3U\n#EXT-X-TARGETDURATION:2\n#EXTINF:2.0,\n"+mp3+"\n#EXT-X-ENDLIST\n"), time.Minute, true, 0},
		{"concat playlist", write("concat.webm", "ffconcat version 1.0\nfile "+mp3+"\n"), time.Minute, true, 0},
		{"garbage", write("garbage.webm", "not an audio file at all"), time.Minute, true, 0},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dst := filepath.Join(t.TempDir(), "out.wav")

			err := TelephonyWav(context.Background(), tc.src, dst, tc.maxDuration)
			if tc.wantErr {
				var exitErr *exec.ExitError
				if !errors.As(err, &exitErr) {
					t.Fatalf("expected ffmpeg exit error, got %v", err)
				}

				return
			}

			if err != nil {
				t.Fatal(err)
			}

			b, err := os.ReadFile(dst)
			if err != nil {
				t.Fatal(err)
			}

			if len(b) < 36 || string(b[0:4]) != "RIFF" || string(b[8:12]) != "WAVE" || string(b[12:16]) != "fmt " {
				t.Fatalf("not a wav file: %q", b[:min(len(b), 16)])
			}

			format := binary.LittleEndian.Uint16(b[20:22])
			channels := binary.LittleEndian.Uint16(b[22:24])
			rate := binary.LittleEndian.Uint32(b[24:28])
			bits := binary.LittleEndian.Uint16(b[34:36])

			if format != 1 || channels != 1 || rate != 8000 || bits != 16 {
				t.Fatalf("format=%d channels=%d rate=%d bits=%d, want PCM mono 8000 Hz 16 bit", format, channels, rate, bits)
			}

			data := bytes.Index(b, []byte("data"))
			if data < 0 || len(b) < data+8 {
				t.Fatal("no data chunk")
			}

			seconds := float64(binary.LittleEndian.Uint32(b[data+4:data+8])) / (8000 * 2)
			if math.Abs(seconds-tc.wantSeconds) > 0.1 {
				t.Fatalf("duration=%.3fs, want %.0fs", seconds, tc.wantSeconds)
			}
		})
	}
}
