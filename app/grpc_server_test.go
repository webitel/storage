package app

import (
	"context"
	"strings"
	"testing"

	"google.golang.org/grpc/metadata"

	"github.com/webitel/engine/pkg/wbt/auth_manager"

	"github.com/webitel/storage/model"
)

type fakeAuthManager struct {
	auth_manager.AuthManager

	session *auth_manager.Session
}

func (f *fakeAuthManager) GetSession(_ context.Context, _ string) (*auth_manager.Session, error) {
	return f.session, nil
}

func TestGetSessionFromCtxDoesNotLeakToken(t *testing.T) {
	const token = "secret-token-value"

	cases := []struct {
		name string
		md   metadata.MD
	}{
		{
			name: "expired session",
			md:   metadata.Pairs(model.HEADER_TOKEN, token),
		},
		{
			name: "missing token",
			md:   metadata.Pairs(model.HEADER_REAL_IP, "10.0.0.1"),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := &App{sessionManager: &fakeAuthManager{
				session: &auth_manager.Session{UserId: 1, Expire: 1},
			}}
			ctx := metadata.NewIncomingContext(context.Background(), tc.md)

			_, err := a.GetSessionFromCtx(ctx)
			if err == nil {
				t.Fatal("expected an error")
			}

			if got := err.GetId(); got != "api.context.session_expired.app_error" {
				t.Errorf("error id = %q, want api.context.session_expired.app_error", got)
			}

			if strings.Contains(err.Error(), token) {
				t.Errorf("logged error leaks the token: %s", err.Error())
			}

			if strings.Contains(err.ToJson(), token) {
				t.Errorf("client error leaks the token: %s", err.ToJson())
			}
		})
	}
}
