package app

import (
	"fmt"

	"github.com/webitel/webitel-go-kit/infra/transport/egress"
	"github.com/webitel/webitel-go-kit/infra/transport/httpclient"
	"github.com/webitel/webitel-go-kit/pkg/logging"

	"github.com/webitel/storage/model"
)

// initHTTPClients sets the outbound proxy on http.DefaultTransport and builds
// the clients for addresses set by a tenant.
func (app *App) initHTTPClients(config *model.Config) error {
	proxy := httpclient.FromEnvironment()
	proxy.File = config.ProxyConfigFile

	// logging.New writes to the OpenTelemetry provider only, without it the
	// records of the clients would be dropped.
	log := logging.New()
	if !config.Log.Otel {
		log = logging.Bootstrap()
	}

	if err := httpclient.HookDefaultTransport(proxy, log); err != nil {
		return err
	}

	allow, err := egress.ParseAllow(config.EgressAllow)
	if err != nil {
		return fmt.Errorf("egress_allow: %w", err)
	}

	policy := egress.Policy{Allow: allow}

	app.egressClient, err = newEgressClient(policy, proxy, log)
	if err != nil {
		return err
	}

	app.uploadFileClient = app.egressClient

	if config.ProxyUploadUrl == "" {
		return nil
	}

	uploadProxy := httpclient.ProxyConfig{HTTPProxy: config.ProxyUploadUrl, HTTPSProxy: config.ProxyUploadUrl}

	app.uploadFileClient, err = newEgressClient(policy, uploadProxy, log)
	if err != nil {
		return fmt.Errorf("proxy_upload: %w", err)
	}

	return nil
}

func newEgressClient(policy egress.Policy, proxy httpclient.ProxyConfig, log *logging.Logger) (*httpclient.Client, error) {
	return httpclient.New(httpclient.Config{},
		httpclient.WithEgressPolicy(policy),
		httpclient.WithProxy(proxy),
		httpclient.WithLogger(log),
		// An upload is limited by the file policy of the domain, a playback
		// response is not limited.
		httpclient.WithMaxResponseBytes(0),
	)
}

// EgressClient is the client for addresses set by a tenant.
func (app *App) EgressClient() *httpclient.Client {
	return app.egressClient
}

// UploadFileClient is EgressClient that goes through proxy_upload when it is set.
func (app *App) UploadFileClient() *httpclient.Client {
	return app.uploadFileClient
}
