package model

import (
	"time"
)

const (
	DEFAULT_LOCALE = "en"

	DATABASE_DRIVER_POSTGRES = "postgres"
)

type LocalizationSettings struct {
	DefaultServerLocale *string `json:"default_server_locale" default:"en"`
	DefaultClientLocale *string `json:"default_client_locale" default:"en"`
	AvailableLocales    *string `json:"available_locales" default:"en"`
}

func (s *LocalizationSettings) SetDefaults() {
	if s.DefaultServerLocale == nil {
		s.DefaultServerLocale = NewString(DEFAULT_LOCALE)
	}

	if s.DefaultClientLocale == nil {
		s.DefaultClientLocale = NewString(DEFAULT_LOCALE)
	}

	if s.AvailableLocales == nil {
		s.AvailableLocales = NewString("")
	}
}

type ServiceSettings struct {
	ListenAddress         string `json:"public_address" flag:"public_address|:10023|Public server address" env:"PUBLIC_ADDRESS"`
	ListenInternalAddress string `json:"internal_address" flag:"internal_address|:10021|Internal server address" env:"INTERNAL_ADDRESS"`
	SysAuthMode           string `json:"sys_auth_mode" flag:"sys_auth_mode|log|Internal /sys URL signature check: off, log or enforce" env:"SYS_AUTH_MODE"`
	PublicHost            string `json:"public_host" flag:"public_host|https://dev.webitel.com/|Public host" env:"PUBLIC_HOST"`
}

type SqlSettings struct {
	DriverName                  *string  `json:"driver_name" flag:"sql_driver_name|postgres|" env:"SQL_DRIVER_NAME"`
	DataSource                  *string  `json:"data_source" flag:"data_source|postgres://postgres:postgres@postgres:5432/webitel?fallback_application_name=engine&sslmode=disable&connect_timeout=10&search_path=call_center|Data source" env:"DATA_SOURCE"`
	DataSourceReplicas          []string `json:"data_source_replicas" flag:"sql_data_source_replicas" default:"" env:"SQL_DATA_SOURCE_REPLICAS"`
	MaxIdleConns                *int     `json:"max_idle_conns" flag:"sql_max_idle_conns|5|Maximum idle connections" env:"SQL_MAX_IDLE_CONNS"`
	MaxOpenConns                *int     `json:"max_open_conns" flag:"sql_max_open_conns|5|Maximum open connections" env:"SQL_MAX_OPEN_CONNS"`
	ConnMaxLifetimeMilliseconds *int     `json:"conn_max_lifetime_milliseconds" flag:"sql_conn_max_lifetime_milliseconds|300000|Connection maximum lifetime milliseconds" env:"SQL_LIFETIME_MILLISECONDS"`
	Trace                       bool     `json:"trace" flag:"sql_trace|false|Trace SQL" env:"SQL_TRACE"`
	Log                         bool     `json:"log" flag:"sql_log|false|Log SQL" env:"SQL_LOG"`
	QueryTimeout                *int     `json:"query_timeout" flag:"sql_query_timeout|10|Sql query timeout seconds" env:"QUERY_TIMEOUT"`
}

type NoSqlSettings struct {
	Host  *string
	Trace bool
}

type Config struct {
	TranslationsDirectory        string                 `json:"translations_directory" flag:"translations_directory|i18n|Translations directory" env:"TRANSLATION_DIRECTORY"`
	NodeName                     string                 `flag:"id|1|Service id" json:"id" env:"ID"`
	IsDev                        bool                   `json:"dev" flag:"dev|false|Dev mode" env:"DEV"`
	PreSignedCertificateLocation string                 `json:"presigned_cert" flag:"presigned_cert|/opt/storage/key.pem|Location to pre signed certificate" env:"PRESIGNED_CERT"`
	PreSignedTimeout             int64                  `json:"presigned_timeout" flag:"presigned_timeout|900000|Pre signed timeout" env:"PRESIGNED_TIMEOUT"`
	DiscoverySettings            DiscoverySettings      `json:"discovery_settings"`
	LocalizationSettings         LocalizationSettings   `json:"localization_settings"`
	ServiceSettings              ServiceSettings        `json:"service_settings"`
	SqlSettings                  SqlSettings            `json:"sql_settings"`
	MediaFileStoreSettings       MediaFileStoreSettings `json:"media_file_store_settings"`
	CryptoKey                    string                 `json:"crypto_key" flag:"crypto_key||Crypto key file" env:"CRYPTO_KEY"`

	TempDir            string                 `json:"temp_dir" flag:"temp_dir|./cache|Temp directory" env:"TEMP_DIRECTORY"`
	DefaultFileStore   *DefaultFileStore      `json:"default_file_store"`
	ServerSettings     ServerSettings         `json:"server_settings"`
	ProxyUploadUrl     string                 `json:"proxy_upload" flag:"proxy_upload||Proxy upload url" env:"PROXY_UPLOAD"`
	ProxyConfigFile    string                 `json:"proxy_config_file" flag:"proxy_config_file||Proxy settings file (http_proxy/https_proxy/no_proxy), reread every minute" env:"PROXY_CONFIG_FILE"`
	EgressAllow        string                 `json:"egress_allow" flag:"egress_allow||Private addresses and host names a URL from a tenant may reach: addr[:ports], separated by spaces" env:"EGRESS_ALLOW"`
	MaxSafeUploadSleep time.Duration          `json:"safe_upload_max_sleep" flag:"safe_upload_max_sleep|60sec|Maximum upload second sleep process" env:"SAFE_UPLOAD_MAX_SLEEP"`
	Thumbnail          ThumbnailSettings      `json:"thumbnail"`
	Log                LogSettings            `json:"log"`
	TtsEndpoint        string                 `json:"tts_endpoint" flag:"wbt_tts_endpoint||Offline TTS endpoint" env:"WBT_TTS_ENDPOINT"`
	MessageBroker      MessageBrokerSettings  `json:"message_broker"`
	TriggerWatcher     TriggerWatcherSettings `json:"trigger_watcher"`
	LoggerWatcher      LoggerWatcherSettings  `json:"logger_watcher"`
	Clamav             ClamavSettings         `json:"clamav"`
	WatchersEnabled    bool                   `json:"watchers_enabled,omitempty" flag:"watchers_enabled|1|Enable watcher" env:"WATCHERS_ENABLED"`
	Health             HealthSettings         `json:"health"`
}

type HealthSettings struct {
	Address      string `json:"address" flag:"health_address||Health probe server address (/livez, /readyz, /healthz); empty disables it" env:"HEALTH_ADDRESS"`
	StartTimeout int    `json:"start_timeout" flag:"health_start_timeout|60|Must stay under unit's TimeoutStartSec. Seconds before sd_notify reports READY=1 regardless of check state" env:"HEALTH_START_TIMEOUT"`
	StopTimeout  int    `json:"stop_timeout" flag:"health_stop_timeout|12|Must exceed DrainHold and fit inside TimeoutStopSec. Seconds budget for readiness drain on shutdown" env:"HEALTH_STOP_TIMEOUT"`
}

type ClamavSettings struct {
	Address string `json:"address" flag:"clam_address||Clam address" env:"CLAM_ADDRESS"`
	Mode    string `json:"mode" flag:"clam_mode|quarantine|Clam mode - aggressive (not save), quarantine (default), skip" env:"CLAM_MODE"` // aggressive (not save), quarantine, skip
}

type MessageBrokerSettings struct {
	URL string `json:"url" flag:"message_broker_url|amqp://admin:admin@rabbit:5672?heartbeat=10|Message broker URL" env:"MESSAGE_BROKER_URL"`
}

type TriggerWatcherSettings struct {
	Enabled  bool   `json:"enabled" flag:"trigger_enabled|1|Enable trigger" env:"TRIGGER_ENABLED"`
	Exchange string `json:"exchange" flag:"message_broker_exchange|cases|Broker exchange" env:"MESSAGE_BROKER_EXCHANGE"`
}

type LoggerWatcherSettings struct {
	Enabled bool `json:"enabled" flag:"logger_enabled|1|Enable logger" env:"LOGGER_ENABLED"`
}

type LogSettings struct {
	Lvl     string `json:"lvl" flag:"log_lvl|debug|Log level" env:"LOG_LVL"`
	Json    bool   `json:"json" flag:"log_json|false|Log format JSON" env:"LOG_JSON"`
	Redact  *bool  `json:"redact" flag:"log_redact|true|Mask secrets in logs" env:"LOG_REDACT"` // nil if the value is not a bool
	Otel    bool   `json:"otel" flag:"log_otel|false|Log OTEL" env:"LOG_OTEL"`
	File    string `json:"file" flag:"log_file||Log file directory" env:"LOG_FILE"`
	Console bool   `json:"console" flag:"log_console|false|Log console" env:"LOG_CONSOLE"`
}

type ThumbnailSettings struct {
	ForceEnabled bool   `json:"force_enabled" flag:"thumbnail_force_enabled|0|Create thumbnail by default" env:"THUMBNAIL_FORCE_ENABLE"`
	DefaultScale string `json:"default_scale" flag:"thumbnail_default_scale||Default scale for thumbnail" env:"THUMBNAIL_DEFAULT_SCALE"`
}

type DiscoverySettings struct {
	Url string `json:"url" flag:"consul|172.0.0.1:8500|Host to consul" env:"CONSUL"`
}

type ServerSettings struct {
	Address string `json:"address" flag:"grpc_addr||GRPC host" env:"GRPC_ADDR"`
	Port    int    `json:"port" flag:"grpc_port|0|GRPC port" env:"GRPC_PORT"`
	Network string `json:"network" flag:"grpc_network|tcp|GRPC network" env:"GRPC_NETWORK"`
}

type MediaFileStoreSettings struct {
	Directory               string `json:"media_directory" flag:"media_directory|/data|Media file directory" env:"MEDIA_DIRECTORY"`
	PathPattern             string `json:"media_store_pattern" flag:"media_store_pattern|$DOMAIN|Media store pattern" env:"MEDIA_STORE_PATTERN"`
	MaxUploadFileSizeString string `json:"max_upload_file_size" flag:"max_upload_file_size|20MB|Media file directory" env:"MAX_UPLOAD_FILE_SIZE"`
	MaxUploadFileSize       int64  `json:"-"`
}

type DefaultFileStore struct {
	Type        string          `json:"type" flag:"file_store_type||Default file store type" env:"FILE_STORE_TYPE"`
	ExpireDay   int             `json:"expire_day" flag:"file_store_expire_day|0|Default file expire day (0 - never delete)" env:"FILE_STORE_EXPIRE_DAY"`
	PropsString string          `json:"-" flag:"file_store_props||Default file store props" env:"FILE_STORE_PROPS"`
	Props       StringInterface `json:"props"`
}

const (
	SysAuthModeOff     = "off"
	SysAuthModeLog     = "log"
	SysAuthModeEnforce = "enforce"
)

func (c *Config) IsValid() AppError {
	switch c.ServiceSettings.SysAuthMode {
	case SysAuthModeOff, SysAuthModeLog, SysAuthModeEnforce:
	default:
		return NewInternalError("model.config.is_valid.sys_auth_mode.app_error", "sys_auth_mode must be off, log or enforce")
	}

	if c.MediaFileStoreSettings.Directory == "" {
		return NewInternalError("model.config.is_valid.media_store_directory.app_error", "parameters media_directory is required")
	}

	if c.MessageBroker.URL == "" {
		return NewInternalError("model.config.is_valid.amqp.app_error", "message broker url is required (message_broker_url)")
	}
	return nil
}
