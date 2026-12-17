package model

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func writeSecret(t *testing.T, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(path, []byte(content), 0o400); err != nil {
		t.Fatal(err)
	}

	return path
}

func TestLoadSecretFiles(t *testing.T) {
	plain := "postgres://plain"
	cfg := Config{
		SqlSettings:   SqlSettings{DataSource: &plain},
		MessageBroker: MessageBrokerSettings{URL: "amqp://plain"},
	}

	env := map[string]string{
		"DATA_SOURCE_FILE":              writeSecret(t, "postgres://u:p@db/webitel\n"),
		"SQL_DATA_SOURCE_REPLICAS_FILE": writeSecret(t, "postgres://r1\npostgres://r2;postgres://r3\n"),
		"MESSAGE_BROKER_URL_FILE":       writeSecret(t, "amqp://u:p@rabbit:5672\n"),
		"FILE_STORE_PROPS_FILE":         writeSecret(t, `{"key":"k","secret":"s"}`),
	}

	if err := cfg.LoadSecretFiles(func(k string) string { return env[k] }); err != nil {
		t.Fatal(err)
	}

	if got := *cfg.SqlSettings.DataSource; got != "postgres://u:p@db/webitel" {
		t.Errorf("DataSource = %q", got)
	}

	if got, want := cfg.SqlSettings.DataSourceReplicas, []string{"postgres://r1", "postgres://r2", "postgres://r3"}; !reflect.DeepEqual(got, want) {
		t.Errorf("DataSourceReplicas = %q, want %q", got, want)
	}

	if got := cfg.MessageBroker.URL; got != "amqp://u:p@rabbit:5672" {
		t.Errorf("MessageBroker.URL = %q", got)
	}

	if cfg.DefaultFileStore == nil || cfg.DefaultFileStore.PropsString != `{"key":"k","secret":"s"}` {
		t.Errorf("DefaultFileStore = %+v", cfg.DefaultFileStore)
	}
}

func TestLoadSecretFilesUnset(t *testing.T) {
	plain := "postgres://plain"
	cfg := Config{
		SqlSettings:   SqlSettings{DataSource: &plain},
		MessageBroker: MessageBrokerSettings{URL: "amqp://plain"},
	}

	if err := cfg.LoadSecretFiles(func(string) string { return "" }); err != nil {
		t.Fatal(err)
	}

	if *cfg.SqlSettings.DataSource != plain || cfg.MessageBroker.URL != "amqp://plain" || cfg.DefaultFileStore != nil {
		t.Errorf("config changed without _FILE variables: %+v", cfg)
	}
}

func TestLoadSecretFilesErrors(t *testing.T) {
	cases := map[string]struct {
		path    string
		wantErr error
	}{
		"missing file": {filepath.Join(t.TempDir(), "nope"), fs.ErrNotExist},
		"empty file":   {writeSecret(t, " \n"), nil},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var cfg Config
			env := map[string]string{"MESSAGE_BROKER_URL_FILE": tc.path}

			err := cfg.LoadSecretFiles(func(k string) string { return env[k] })
			if err == nil {
				t.Fatal("want error")
			}

			if tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
				t.Errorf("err = %v, want %v", err, tc.wantErr)
			}
		})
	}
}
