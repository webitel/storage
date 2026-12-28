package utils

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const telephonyWavTimeout = 60 * time.Second

// TelephonyWav converts a browser recording to WAV PCM 16 bit mono 8 kHz, cut to maxDuration.
func TelephonyWav(ctx context.Context, src, dst string, maxDuration time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, telephonyWavTimeout)
	defer cancel()

	stderr := limitedBuffer{limit: mediaProbeStderr}
	cmd := exec.CommandContext(ctx, "ffmpeg",
		"-v", "error",
		"-y",
		"-format_whitelist", "matroska,ogg,mov,wav",
		"-protocol_whitelist", "file",
		"-i", src,
		"-t", strconv.FormatFloat(maxDuration.Seconds(), 'f', -1, 64),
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
