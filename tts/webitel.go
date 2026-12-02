package tts

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/webitel/storage/model"
	"github.com/webitel/wlog"
)

const (
	ttsWebitelResource = "/synthesize/audio"
)

var wbtTTSEndpoint string

func SetWbtTTSEndpoint(endpoint string) {
	wbtTTSEndpoint = endpoint
}

func Webitel(req TTSParams) (io.ReadCloser, *string, *int, error) {
	if wbtTTSEndpoint == "" {
		return nil, nil, nil, model.NewCustomCodeError("tts.webitel.not_configured", "Webitel TTS endpoint is not configured", http.StatusServiceUnavailable)
	}

	req.Text = strings.TrimSpace(req.Text)
	l := len(req.Text)

	if req.Text[l-1:l] != "." {
		req.Text = req.Text + "."
	}

	data := url.Values{}
	data.Set("text", req.Text)
	data.Set("speaker_id", "0")

	u, err := url.ParseRequestURI(wbtTTSEndpoint)
	if err != nil {
		wlog.Error(fmt.Sprintf("[tts] webitel endpoint: %s", err.Error()))

		return nil, nil, nil, model.NewCustomCodeError("tts.webitel.invalid_endpoint", "Webitel TTS endpoint is invalid", http.StatusServiceUnavailable)
	}
	u.Path = ttsWebitelResource
	urlStr := u.String()

	client := &http.Client{}

	r, err := http.NewRequest(http.MethodPost, urlStr, strings.NewReader(strings.Replace(data.Encode(), "+", "%20", -1))) // URL-encoded payload
	if err != nil {
		return nil, nil, nil, err
	}
	r.Header.Add("Accept", "text/plain")
	r.Header.Add("Content-Type", "application/x-www-form-urlencoded")

	result, err := client.Do(r)
	if err != nil {
		return nil, nil, nil, err
	}

	contentType := result.Header.Get("Content-Type")

	if contentType == "" {
		contentType = "audio/wav"
	}

	return result.Body, &contentType, nil, nil
}
