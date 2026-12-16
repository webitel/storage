package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"

	"github.com/webitel/webitel-go-kit/infra/transport/egress"
	"github.com/webitel/webitel-go-kit/infra/transport/httpclient"
	"github.com/webitel/wlog"

	"github.com/webitel/storage/model"
)

const (
	errFetchURLInvalidID = "app.fetch_url.url.invalid"
	errFetchURLDeniedID  = "app.fetch_url.url.denied"
	errFetchURLStatusID  = "app.fetch_url.response.status"
	errFetchURLFailedID  = "app.fetch_url.request.failed"
)

var errFetchURLBody = errors.New("unable to read url response")

// FetchURL gets rawURL, an address set by a tenant or its client. An error
// of the request or of a read of the response body reaches the caller without
// the connection details, they are logged.
func FetchURL(ctx context.Context, client *httpclient.Client, rawURL string, header http.Header) (*http.Response, model.AppError) {
	return requestURL(ctx, client, http.MethodGet, rawURL, header, nil)
}

// PostURL posts body to rawURL the way FetchURL gets it.
func PostURL(ctx context.Context, client *httpclient.Client, rawURL, contentType string, body io.Reader) (*http.Response, model.AppError) {
	return requestURL(ctx, client, http.MethodPost, rawURL, http.Header{"Content-Type": {contentType}}, body)
}

func requestURL(ctx context.Context, client *httpclient.Client, method, rawURL string, header http.Header, body io.Reader) (*http.Response, model.AppError) {
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil || req.URL.Host == "" || (req.URL.Scheme != "http" && req.URL.Scheme != "https") {
		return nil, model.NewBadRequestError(errFetchURLInvalidID, "url must be an absolute http or https address")
	}

	maps.Copy(req.Header, header)

	host := req.URL.Host

	res, err := client.Do(req)
	if err != nil {
		logFetchURLError(host, err)

		if errors.Is(err, egress.ErrDenied) {
			return nil, model.NewBadRequestError(errFetchURLDeniedID, "url address is not allowed")
		}

		return nil, model.NewCustomCodeError(errFetchURLFailedID, "unable to fetch url", http.StatusBadGateway)
	}

	if res.StatusCode < http.StatusOK || res.StatusCode >= http.StatusMultipleChoices {
		_ = res.Body.Close()

		return nil, fetchURLStatusError(res.StatusCode)
	}

	res.Body = &fetchedBody{ReadCloser: res.Body, host: host}

	return res, nil
}

func fetchURLStatusError(status int) model.AppError {
	detail := fmt.Sprintf("url responded with status %d", status)
	if status >= http.StatusInternalServerError {
		return model.NewCustomCodeError(errFetchURLStatusID, detail, http.StatusBadGateway)
	}

	return model.NewBadRequestError(errFetchURLStatusID, detail)
}

type fetchedBody struct {
	io.ReadCloser

	host   string
	failed bool
}

func (b *fetchedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if err == nil || err == io.EOF {
		return n, err
	}

	if !b.failed {
		b.failed = true

		logFetchURLError(b.host, err)
	}

	return n, errFetchURLBody
}

// The path of a messenger file link can carry a bot token, so only the host
// and the cause are logged.
func logFetchURLError(host string, err error) {
	if errors.Is(err, context.Canceled) {
		return
	}

	if urlErr, ok := errors.AsType[*url.Error](err); ok {
		err = urlErr.Err
	}

	wlog.Error("fetch url failed", wlog.String("host", host), wlog.Err(err))
}
