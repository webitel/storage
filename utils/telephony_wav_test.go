package utils

import (
	"context"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func makeAudio(t *testing.T, name string, args ...string) string {
	t.Helper()

	out := filepath.Join(t.TempDir(), name)
	base := []string{"-v", "error", "-y", "-f", "lavfi", "-i", "sine=frequency=440:duration=2:sample_rate=48000", "-ac", "2"}

	if err := exec.Command("ffmpeg", append(append(base, args...), out)...).Run(); err != nil {
		t.Skipf("ffmpeg cannot encode %s: %v", name, err)
	}

	return out
}

func TestTelephonyWav(t *testing.T) {
	requireFFmpeg(t)

	garbage := filepath.Join(t.TempDir(), "garbage.webm")
	if err := os.WriteFile(garbage, []byte("not an audio file at all"), 0o644); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		src     string
		wantErr bool
	}{
		{"webm opus", makeAudio(t, "rec.webm", "-c:a", "libopus"), false},
		{"ogg opus", makeAudio(t, "rec.ogg", "-c:a", "libopus"), false},
		{"mp4 aac", makeAudio(t, "rec.mp4", "-c:a", "aac"), false},
		{"wav 48 kHz stereo", makeAudio(t, "rec.wav"), false},
		{"garbage", garbage, true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dst := filepath.Join(t.TempDir(), "out.wav")

			err := TelephonyWav(context.Background(), tc.src, dst)
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected error")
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
		})
	}
}
