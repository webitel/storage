package private

import (
	"bytes"
	"io"
	"net/http"

	"github.com/webitel/storage/app"
	"github.com/webitel/storage/model"
	"github.com/webitel/storage/pkg/sysurl"
	"github.com/webitel/storage/utils/mimex"
)

const (
	errRedirectPlaybackMethodID   = "api.redirect.playback.method"
	errRedirectPlaybackReadID     = "api.redirect.playback.read"
	errRedirectPlaybackNotAudioID = "api.redirect.playback.not_audio"
)

func (api *API) InitRedirect() {
	api.Routes.Redirect.Handle("/playback", api.ApiHandler(redirectPlayback)).Methods("GET").Name(string(sysurl.RouteRedirectPlayback))
}

func redirectPlayback(c *Context, w http.ResponseWriter, r *http.Request) {
	var (
		url, method string
		body        bytes.Buffer
	)
	params := r.URL.Query()
	headers := make(http.Header)
	for key, value := range params {
		var firstValue string
		if len(value) != 0 {
			firstValue = value[0]
		} else {
			continue
		}
		switch key {
		case "url":
			url = firstValue
		case "method":
			method = firstValue
		case ".mp3", ".wav":
			continue
		default:
			headers.Set(key, firstValue)
		}
	}

	switch method {
	case http.MethodGet, "":
	default:
		c.Err = model.NewBadRequestError(errRedirectPlaybackMethodID, "method must be GET")
		return
	}

	res, err := app.FetchURL(r.Context(), c.App.EgressClient(), url, headers)
	if err != nil {
		c.Err = err
		return
	}
	defer res.Body.Close()

	if _, copyErr := io.Copy(&body, res.Body); copyErr != nil {
		c.Err = model.NewCustomCodeError(errRedirectPlaybackReadID, "unable to read url response", http.StatusBadGateway)
		return
	}
	if !mimex.IsAudio(body.Bytes()) {
		c.Err = model.NewBadRequestError(errRedirectPlaybackNotAudioID, "file is not audio")
		return
	}
	w.WriteHeader(http.StatusOK)
	w.Write(body.Bytes())
}
