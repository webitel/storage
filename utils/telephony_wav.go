package utils

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

const telephonyWavTimeout = 60 * time.Second

// TelephonyWav converts an audio file to WAV PCM 16 bit mono 8 kHz.
func TelephonyWav(ctx context.Context, src, dst string) error {
	ctx, cancel := context.WithTimeout(ctx, telephonyWavTimeout)
	defer cancel()

	stderr := limitedBuffer{limit: mediaProbeStderr}
	cmd := exec.CommandContext(ctx, "ffmpeg",
		"-v", "error",
		"-y",
		"-i", src,
		"-vn",
		"-ac", "1",
		"-ar", "8000",
		"-acodec", "pcm_s16le",
		"-f", "wav",
		dst,
	)
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return errors.New("ffmpeg: timed out")
		}

		return fmt.Errorf("ffmpeg: %w: %s", err, strings.TrimSpace(stderr.String()))
	}

	return nil
}
