package sqlstore

import (
	"context"
	dbsql "database/sql"
	"errors"
	"fmt"
	"github.com/lib/pq"
	"os"
	"time"

	"encoding/json"
	"sync/atomic"

	"github.com/go-gorp/gorp"
	"github.com/webitel/storage/model"
	"github.com/webitel/storage/store"
	"github.com/webitel/webitel-go-kit/pkg/logging/redact"
	"github.com/webitel/wlog"
)

const (
	DB_PING_ATTEMPTS     = 18
	DB_PING_TIMEOUT_SECS = 10
)

const (
	EXIT_CREATE_TABLE = 100
	EXIT_DB_OPEN      = 101
	EXIT_PING         = 102
	EXIT_NO_DRIVER    = 103
)

type SqlSupplierOldStores struct {
	uploadJob          store.UploadJobStore
	fileBackendProfile store.FileBackendProfileStore
	file               store.FileStore
	mediaFile          store.MediaFileStore
	job                store.JobStore
	scheduler          store.ScheduleStore
	syncFile           store.SyncFileStore
	cognitiveProfile   store.CognitiveProfileStore
	transcriptFile     store.TranscriptFileStore
	importTemplate     store.ImportTemplateStore
	filePolicies       store.FilePoliciesStore
	sysSettings        store.SystemSettingsStore
}

type SqlSupplier struct {
	rrCounter      int64
	srCounter      int64
	next           store.LayeredStoreSupplier
	master         *gorp.DbMap
	replicas       []*gorp.DbMap
	searchReplicas []*gorp.DbMap
	oldStores      SqlSupplierOldStores
	settings       *model.SqlSettings
	lockedToMaster bool
}

func NewSqlSupplier(settings model.SqlSettings) *SqlSupplier {
	supplier := &SqlSupplier{
		rrCounter: 0,
		srCounter: 0,
		settings:  &settings,
	}

	supplier.initConnection()

	supplier.oldStores.uploadJob = NewSqlUploadJobStore(supplier)
	supplier.oldStores.fileBackendProfile = NewSqlFileBackendProfileStore(supplier)
	supplier.oldStores.file = NewSqlFileStore(supplier)
	supplier.oldStores.mediaFile = NewSqlMediaFileStore(supplier)
	supplier.oldStores.job = NewSqlJobStore(supplier)
	supplier.oldStores.scheduler = NewSqlScheduleStore(supplier)
	supplier.oldStores.syncFile = NewSqlSyncFileStore(supplier)
	supplier.oldStores.cognitiveProfile = NewSqlCognitiveProfileStore(supplier)
	supplier.oldStores.transcriptFile = NewSqlTranscriptFileStore(supplier)
	supplier.oldStores.importTemplate = NewSqlImportTemplateStore(supplier)
	supplier.oldStores.filePolicies = NewSqlFilePoliciesStore(supplier)
	supplier.oldStores.sysSettings = NewSqlSysSettingsStore(supplier)

	err := supplier.GetMaster().CreateTablesIfNotExists()
	if err != nil {
		wlog.Critical(fmt.Sprintf("Error creating database tables: %v", err))
		time.Sleep(time.Second)
		os.Exit(EXIT_CREATE_TABLE)
	}

	supplier.oldStores.uploadJob.(*SqlUploadJobStore).CreateIndexesIfNotExists()
	supplier.oldStores.fileBackendProfile.(*SqlFileBackendProfileStore).CreateIndexesIfNotExists()
	supplier.oldStores.file.(*SqlFileStore).CreateIndexesIfNotExists()
	supplier.oldStores.scheduler.(*SqlScheduleStore).CreateIndexesIfNotExists()

	return supplier
}

func (s *SqlSupplier) SetChainNext(next store.LayeredStoreSupplier) {
	s.next = next
}

func (s *SqlSupplier) Next() store.LayeredStoreSupplier {
	return s.next
}

func (ss *SqlSupplier) GetAllConns() []*gorp.DbMap {
	all := make([]*gorp.DbMap, len(ss.replicas)+1)
	copy(all, ss.replicas)
	all[len(ss.replicas)] = ss.master
	return all
}

func setupConnection(con_type string, dataSource string, settings *model.SqlSettings) *gorp.DbMap {
	db, err := dbsql.Open(*settings.DriverName, dataSource)
	if err != nil {
		wlog.Critical(fmt.Sprintf("Failed to open SQL connection to err:%v", err.Error()))
		time.Sleep(time.Second)
		os.Exit(EXIT_DB_OPEN)
	}

	for i := 0; i < DB_PING_ATTEMPTS; i++ {
		wlog.Info(fmt.Sprintf("Pinging SQL %v database", con_type))
		ctx, cancel := context.WithTimeout(context.Background(), DB_PING_TIMEOUT_SECS*time.Second)
		defer cancel()
		err = db.PingContext(ctx)
		if err == nil {
			break
		} else {
			if i == DB_PING_ATTEMPTS-1 {
				wlog.Critical(fmt.Sprintf("Failed to ping DB, server will exit err=%v", err))
				time.Sleep(time.Second)
				os.Exit(EXIT_PING)
			} else {
				wlog.Error(fmt.Sprintf("Failed to ping DB retrying in %v seconds err=%v", DB_PING_TIMEOUT_SECS, err))
				time.Sleep(DB_PING_TIMEOUT_SECS * time.Second)
			}
		}
	}

	db.SetMaxIdleConns(*settings.MaxIdleConns)
	db.SetMaxOpenConns(*settings.MaxOpenConns)
	db.SetConnMaxLifetime(time.Duration(*settings.ConnMaxLifetimeMilliseconds) * time.Millisecond)

	var dbmap *gorp.DbMap

	if *settings.DriverName == model.DATABASE_DRIVER_POSTGRES {
		dbmap = &gorp.DbMap{Db: db, TypeConverter: typeConverter{}, Dialect: PostgresJSONDialect{}}
	} else {
		wlog.Critical("Failed to create dialect specific driver")
		time.Sleep(time.Second)
		os.Exit(EXIT_NO_DRIVER)
	}

	if settings.Trace {
		dbmap.TraceOn("", &sqlLogger{
			log: wlog.GlobalLogger().With(
				wlog.Namespace("sql"),
			),
		})
	}

	return dbmap
}

type sqlLogger struct {
	log *wlog.Logger
}

func (l *sqlLogger) Printf(_ string, v ...any) {
	l.log.Debug("sql query",
		wlog.String("query", fmt.Sprint(v[1])),
		wlog.String("parameters", redact.ArgsText(fmt.Sprint(v[2]))),
		wlog.Any("duration", v[3]),
	)
}

func (s *SqlSupplier) initConnection() {
	s.master = setupConnection("master", *s.settings.DataSource, s.settings)

	if len(s.settings.DataSourceReplicas) > 0 {
		s.replicas = make([]*gorp.DbMap, len(s.settings.DataSourceReplicas))
		for i, replica := range s.settings.DataSourceReplicas {
			s.replicas[i] = setupConnection(fmt.Sprintf("replica-%v", i), replica, s.settings)
		}
	}
}

type typeConverter struct{}

func (me typeConverter) ToDb(val interface{}) (interface{}, error) {

	switch t := val.(type) {
	case model.StringMap:
		return model.MapToJson(t), nil
	case map[string]string:
		return model.MapToJson(model.StringMap(t)), nil
	case model.StringArray:
		return model.ArrayToJson(t), nil
	case model.StringInterface:
		return model.StringInterfaceToJson(t), nil
	case *model.StringInterface:
		return model.StringInterfaceToJson(*t), nil
	case map[string]interface{}:
		return model.StringInterfaceToJson(model.StringInterface(t)), nil
	}

	return val, nil
}

func (me typeConverter) FromDb(target interface{}) (gorp.CustomScanner, bool) {
	switch target.(type) {

	case **model.Thumbnail, **model.MalwareScan, **model.CustomFileProperties:
		binder := func(holder, target interface{}) error {
			s, ok := holder.(*[]byte)
			if !ok {
				return errors.New("store.sql.convert_model")
			}
			if *s == nil {
				return nil
			}
			return json.Unmarshal(*s, target)
		}
		return gorp.CustomScanner{Holder: &[]byte{}, Target: target, Binder: binder}, true

	case *model.Lookup:
		binder := func(holder, target interface{}) error {
			s, ok := holder.(*string)
			if !ok {
				return errors.New("store.sql.convert_lookup")
			}
			b := []byte(*s)
			return json.Unmarshal(b, target)
		}
		return gorp.CustomScanner{Holder: new(string), Target: target, Binder: binder}, true

	case **model.Lookup:
		binder := func(holder, target interface{}) error {
			s, ok := holder.(*[]byte)
			if !ok {
				return errors.New("store.sql.convert_lookup")
			}
			if *s == nil {
				return nil
			}
			return json.Unmarshal(*s, target)
		}
		return gorp.CustomScanner{Holder: new([]byte), Target: target, Binder: binder}, true

	case *model.StringInterface:
		binder := func(holder, target interface{}) error {
			s, ok := holder.(*model.JSON)
			if !ok {
				return errors.New("store.sql.convert_string_interface")
			}
			b := []byte(*s)
			return json.Unmarshal(b, target)
		}
		return gorp.CustomScanner{Holder: new(model.JSON), Target: target, Binder: binder}, true

	case *[]model.StringInterface, *[]model.TranscriptPhrase, *[]model.TranscriptChannel:
		binder := func(holder, target interface{}) error {
			s, ok := holder.(*model.JSON)
			if !ok {
				return errors.New("store.sql.convert_string_interface_array")
			}
			b := []byte(*s)
			return json.Unmarshal(b, target)
		}

		return gorp.CustomScanner{Holder: new(model.JSON), Target: target, Binder: binder}, true

	case **[]model.StringInterface:
		binder := func(holder, target interface{}) error {
			s, ok := holder.(**string)
			if !ok {
				return errors.New("store.sql.convert_string_interface_array")
			}

			if *s == nil {
				return nil
			}

			b := []byte(**s)
			return json.Unmarshal(b, target)
		}

		return gorp.CustomScanner{Holder: new(*string), Target: target, Binder: binder}, true

	case *model.StringMap:
		binder := func(holder, target interface{}) error {
			s, ok := holder.(*string)
			if !ok {
				return errors.New("store.sql.convert_string_map")
			}
			b := []byte(*s)
			return json.Unmarshal(b, target)
		}
		return gorp.CustomScanner{Holder: new(string), Target: target, Binder: binder}, true

	case *map[string]string:
		binder := func(holder, target interface{}) error {
			s, ok := holder.(*string)
			if !ok {
				return errors.New("store.sql.convert_string_map")
			}
			b := []byte(*s)
			return json.Unmarshal(b, target)
		}
		return gorp.CustomScanner{Holder: new(string), Target: target, Binder: binder}, true

	case *model.StringArray,
		**model.StringArray:
		binder := func(holder, target interface{}) error {
			s, ok := holder.(*[]byte)
			if !ok {
				return errors.New("store.sql.convert_string_array")
			}

			if *s == nil {
				return nil
			}

			var a pq.StringArray

			if err := a.Scan(*s); err != nil {
				return err
			} else {
				*(target).(*model.StringArray) = model.StringArray(a)
				return nil
			}
		}
		return gorp.CustomScanner{Holder: &[]byte{}, Target: target, Binder: binder}, true

	case *map[string]interface{}:
		binder := func(holder, target interface{}) error {
			s, ok := holder.(*string)
			if !ok {
				return errors.New("store.sql.convert_string_interface")
			}
			b := []byte(*s)
			return json.Unmarshal(b, target)
		}
		return gorp.CustomScanner{Holder: new(string), Target: target, Binder: binder}, true
	}

	return gorp.CustomScanner{}, false
}

// Ping reports whether the master connection is usable.
func (ss *SqlSupplier) Ping(ctx context.Context) error {
	return ss.master.Db.PingContext(ctx)
}

func (ss *SqlSupplier) GetMaster() *gorp.DbMap {
	return ss.master
}

func (ss *SqlSupplier) GetReplica() *gorp.DbMap {
	if len(ss.settings.DataSourceReplicas) == 0 || ss.lockedToMaster {
		return ss.GetMaster()
	}

	rrNum := atomic.AddInt64(&ss.rrCounter, 1) % int64(len(ss.replicas))
	return ss.replicas[rrNum]
}

func (ss *SqlSupplier) DriverName() string {
	return *ss.settings.DriverName
}

func (ss *SqlSupplier) UploadJob() store.UploadJobStore {
	return ss.oldStores.uploadJob
}

func (ss *SqlSupplier) FileBackendProfile() store.FileBackendProfileStore {
	return ss.oldStores.fileBackendProfile
}

func (ss *SqlSupplier) File() store.FileStore {
	return ss.oldStores.file
}

func (ss *SqlSupplier) Job() store.JobStore {
	return ss.oldStores.job
}

func (ss *SqlSupplier) MediaFile() store.MediaFileStore {
	return ss.oldStores.mediaFile
}

func (ss *SqlSupplier) Schedule() store.ScheduleStore {
	return ss.oldStores.scheduler
}

func (ss *SqlSupplier) SyncFile() store.SyncFileStore {
	return ss.oldStores.syncFile
}

func (ss *SqlSupplier) CognitiveProfile() store.CognitiveProfileStore {
	return ss.oldStores.cognitiveProfile
}

func (ss *SqlSupplier) TranscriptFile() store.TranscriptFileStore {
	return ss.oldStores.transcriptFile
}

func (ss *SqlSupplier) ImportTemplate() store.ImportTemplateStore {
	return ss.oldStores.importTemplate
}

func (ss *SqlSupplier) FilePolicies() store.FilePoliciesStore {
	return ss.oldStores.filePolicies
}

func (ss *SqlSupplier) SystemSettings() store.SystemSettingsStore {
	return ss.oldStores.sysSettings
}
