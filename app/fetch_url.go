package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/webitel/webitel-go-kit/infra/transport/egress"
	"github.com/webitel/webitel-go-kit/infra/transport/httpclient"
	"github.com/webitel/wlog"

	"github.com/webitel/storage/model"
)

const (
	ErrFetchURLInvalidId = "app.fetch_url.url.invalid"
	ErrFetchURLDeniedId  = "app.fetch_url.url.denied"
	ErrFetchURLStatusId  = "app.fetch_url.response.status"
	ErrFetchURLFailedId  = "app.fetch_url.request.failed"
)

// FetchedURL is a 2xx response to FetchURL.
type FetchedURL struct {
	*http.Response
	body *fetchedBody
}

// BodyErr returns the error the body failed with while it was read, nil if
// there was none.
func (f *FetchedURL) BodyErr() model.AppError {
	if f.body.err == nil {
		return nil
	}

	return fetchURLError(f.body.err)
}

type fetchedBody struct {
	io.ReadCloser
	host string
	err  error
}

func (b *fetchedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if err != nil && err != io.EOF && b.err == nil {
		b.err = err
		logFetchURLError(b.host, err)
	}

	return n, err
}

// FetchURL gets rawURL, an address set by a tenant or its client. The caller
// gets an error without the connection details; they are logged.
func FetchURL(ctx context.Context, client *httpclient.Client, rawURL string, header http.Header) (*FetchedURL, model.AppError) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, model.NewBadRequestError(ErrFetchURLInvalidId, "url must be an absolute http or https address")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, model.NewBadRequestError(ErrFetchURLInvalidId, "url must be an absolute http or https address")
	}

	for name, values := range header {
		req.Header[name] = values
	}

	res, err := client.Do(req)
	if err != nil {
		logFetchURLError(u.Host, err)

		return nil, fetchURLError(err)
	}

	if res.StatusCode < http.StatusOK || res.StatusCode >= http.StatusMultipleChoices {
		_ = res.Body.Close()

		return nil, model.NewBadRequestError(ErrFetchURLStatusId, fmt.Sprintf("url responded with status %d", res.StatusCode))
	}

	body := &fetchedBody{ReadCloser: res.Body, host: u.Host}
	res.Body = body

	return &FetchedURL{Response: res, body: body}, nil
}

func fetchURLError(err error) model.AppError {
	switch {
	case errors.Is(err, egress.ErrDenied):
		return model.NewBadRequestError(ErrFetchURLDeniedId, "url address is not allowed")
	default:
		return model.NewCustomCodeError(ErrFetchURLFailedId, "unable to fetch url", http.StatusBadGateway)
	}
}

// The path of a messenger file link can carry a bot token, so only the host
// and the cause are logged.
func logFetchURLError(host string, err error) {
	if urlErr, ok := errors.AsType[*url.Error](err); ok {
		err = urlErr.Err
	}

	wlog.Error("fetch url failed", wlog.String("host", host), wlog.Err(err))
}
