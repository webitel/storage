package model

import (
	"fmt"
	"os"
	"strings"
)

// SecretFileSuffix marks a variable that holds the path to a file with the
// value instead of the value itself, e.g. MESSAGE_BROKER_URL_FILE. It keeps
// passwords out of /proc/<pid>/environ and out of the environment that child
// processes (ffmpeg, ffprobe) inherit. Works with systemd LoadCredential:
//
//	LoadCredential=message_broker_url:/etc/webitel/storage/message_broker_url
//	Environment=MESSAGE_BROKER_URL_FILE=%d/message_broker_url
const SecretFileSuffix = "_FILE"

// LoadSecretFiles overrides secret settings with the contents of the files
// named by <ENV>_FILE. A file value wins over the plain variable and flag.
func (c *Config) LoadSecretFiles(getenv func(string) string) error {
	secrets := []struct {
		env string
		set func(string)
	}{
		{"DATA_SOURCE", func(v string) { c.SqlSettings.DataSource = &v }},
		{"SQL_DATA_SOURCE_REPLICAS", func(v string) { c.SqlSettings.DataSourceReplicas = splitReplicas(v) }},
		{"MESSAGE_BROKER_URL", func(v string) { c.MessageBroker.URL = v }},
		{"FILE_STORE_PROPS", func(v string) {
			if c.DefaultFileStore == nil {
				c.DefaultFileStore = &DefaultFileStore{}
			}
			c.DefaultFileStore.PropsString = v
		}},
	}

	for _, s := range secrets {
		name := s.env + SecretFileSuffix
		path := getenv(name)
		if path == "" {
			continue
		}

		// #nosec G304 -- the operator sets the path, reading it is the point
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("%s: read secret file: %w", name, err)
		}

		value := strings.TrimSpace(string(data))
		if value == "" {
			return fmt.Errorf("%s: secret file %q is empty", name, path)
		}

		s.set(value)
	}

	return nil
}

// splitReplicas accepts the variable's ";" separator as well as one data
// source per line.
func splitReplicas(v string) []string {
	var replicas []string
	for _, item := range strings.FieldsFunc(v, func(r rune) bool { return r == ';' || r == '\n' || r == '\r' }) {
		if item = strings.TrimSpace(item); item != "" {
			replicas = append(replicas, item)
		}
	}

	return replicas
}
