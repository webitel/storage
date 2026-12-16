package sqlstore

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"strings"

	"github.com/lib/pq"
	"github.com/webitel/storage/gen/storage"
	"github.com/webitel/storage/model"
	"github.com/webitel/storage/store"
)

type SqlMediaFileStore struct {
	SqlStore
}

func NewSqlMediaFileStore(sqlStore SqlStore) store.MediaFileStore {
	us := &SqlMediaFileStore{sqlStore}
	return us
}

func (self SqlMediaFileStore) CreateIndexesIfNotExists() {

}

func (s *SqlMediaFileStore) Create(file *model.MediaFile) (*model.MediaFile, model.AppError) {
	err := s.GetMaster().SelectOne(&file, `with f as (
    insert into storage.media_files (name,
                                     size,
                                     mime_type,
                                     properties,
                                     instance,
                                     created_by,
                                     created_at, updated_by, updated_at, domain_id, source)
    values (:Name, :Size, :Mime, :Properties, :Instance, :CreatedBy, :CreatedAt, :UpdatedBy, :UpdatedAt, :DomainId, :Source)
    returning *
)
select f.id, f.name, f.created_at, call_center.cc_get_lookup(c.id, c.name) created_by,
       f.updated_at, call_center.cc_get_lookup(u.id, u.name) updated_by, f.mime_type, f.size, properties, d.name as domain_name, f.source
from f
    left join directory.wbt_user c on f.created_by = c.id
    left join directory.wbt_user u on f.updated_by = u.id
    inner join directory.wbt_domain d on d.dc = f.domain_id`, map[string]interface{}{
		"Name":       file.Name,
		"Size":       file.Size,
		"Mime":       file.MimeType,
		"Properties": model.StringInterfaceToJson(file.Properties),
		"Instance":   file.Instance,
		"CreatedBy":  file.CreatedBy.GetSafeId(),
		"CreatedAt":  file.CreatedAt,
		"UpdatedBy":  file.UpdatedBy.GetSafeId(),
		"UpdatedAt":  file.UpdatedAt,
		"DomainId":   file.DomainId,
		"Source":     file.Source,
	})

	if err != nil {
		if strings.Index(err.Error(), "duplicate") > -1 {
			return nil, model.NewInternalError("store.sql_media_file.save.saving.duplicate", fmt.Sprintf("name=%s, %s", file.Name, err.Error()))
		} else {
			return nil, model.NewInternalError("store.sql_media_file.save.saving.app_error", fmt.Sprintf("name=%s, %s", file.Name, err.Error()))
		}
	}

	return file, nil
}

func (s *SqlMediaFileStore) GetAllPage(domainId int64, search *model.SearchMediaFile) ([]*model.MediaFile, model.AppError) {
	var files []*model.MediaFile

	f := map[string]interface{}{
		"DomainId":  domainId,
		"Ids":       pq.Array(search.Ids),
		"Q":         search.GetQ(),
		"Sources":   pq.Array(search.Sources),
		"CreatedBy": pq.Array(search.CreatedBy),
	}

	err := s.ListQuery(&files, search.ListRequest,
		`domain_id = :DomainId
				and (:Ids::int[] isnull or id = any(:Ids))
				and (:Q::varchar isnull or (name ilike :Q::varchar ))
				and (:Sources::smallint[] isnull or source = any(:Sources::smallint[]))
				and (:CreatedBy::int8[] isnull or id = any(array(select m.id from storage.media_files m
					where m.domain_id = :DomainId and m.created_by = any(:CreatedBy::int8[]))))`,
		model.MediaFile{}, f)

	if err != nil {
		return nil, model.NewCustomCodeError("store.sql_media_file.get_all.finding.app_error", err.Error(), extractCodeFromErr(err))
	}

	return files, nil
}

func (s *SqlMediaFileStore) Get(domainId int64, id int) (*model.MediaFile, model.AppError) {
	var file *model.MediaFile

	err := s.GetMaster().SelectOne(&file, `select f.id, f.name, f.created_at, call_center.cc_get_lookup(c.id, c.name) created_by,
       f.updated_at, call_center.cc_get_lookup(u.id, u.name) updated_by, f.mime_type, f.size, properties, d.name as domain_name, f.source
	from  storage.media_files f
		left join directory.wbt_user c on f.created_by = c.id
		left join directory.wbt_user u on f.updated_by = u.id
		inner join directory.wbt_domain d on d.dc = f.domain_id
    where f.domain_id = :DomainId and f.id = :Id`, map[string]interface{}{
		"DomainId": domainId,
		"Id":       id,
	})
	if err != nil {
		return nil, model.NewCustomCodeError("store.sql_media_file.get.finding.app_error", err.Error(), extractCodeFromErr(err))
	}

	return file, nil
}

func (s SqlMediaFileStore) PersonalGreetingOwner(ctx context.Context, domainID, userID int64) (*model.PersonalGreetingOwner, model.AppError) {
	var owner model.PersonalGreetingOwner

	err := s.GetReplica().WithContext(ctx).SelectOne(&owner, `select coalesce(nullif(btrim(u.name), ''), u.username)::text as user_name,
       coalesce((select case jsonb_typeof(st.value)
                            when 'object' then st.value ->> 'timezone'
                            when 'string' then st.value #>> '{}'
                            else null
                        end
                 from directory.wbt_user_setting st
                 where st.user_id = u.id and st.name = 'timezone'), '') as timezone
from directory.wbt_user u
where u.id = :UserId and u.dc = :DomainId`, map[string]any{
		"DomainId": domainID,
		"UserId":   userID,
	})
	if err != nil {
		return nil, model.NewCustomCodeError("store.sql_media_file.greeting_owner.app_error", err.Error(), extractCodeFromErr(err))
	}

	return &owner, nil
}

// personalGreetingNameAttempts bounds name suffixes tried for greetings recorded in the same second.
const personalGreetingNameAttempts = 10

// CreatePersonalGreeting inserts a personal greeting of an agent within the limit, adding a name suffix on collision.
func (s SqlMediaFileStore) CreatePersonalGreeting(ctx context.Context, file *model.MediaFile) (*model.MediaFile, model.AppError) {
	tx, err := s.GetMaster().Begin()
	if err != nil {
		return nil, model.NewInternalError("store.sql_media_file.greeting.create.app_error", err.Error())
	}

	defer func() { _ = tx.Rollback() }()

	ex := tx.WithContext(ctx)
	params := map[string]any{
		"DomainId":   file.DomainId,
		"UserId":     file.CreatedBy.GetSafeId(),
		"Size":       file.Size,
		"Mime":       file.MimeType,
		"Properties": model.StringInterfaceToJson(file.Properties),
		"Instance":   file.Instance,
		"CreatedAt":  file.CreatedAt,
		"Source":     storage.MediaFileSource_PersonalGreetingSource,
	}

	agent, err := ex.SelectNullInt(`select a.id from call_center.cc_agent a
where a.domain_id = :DomainId and a.user_id = :UserId
for no key update`, params)
	if err != nil {
		return nil, model.NewCustomCodeError("store.sql_media_file.greeting.create.app_error", err.Error(), extractCodeFromErr(err))
	}

	if !agent.Valid {
		return nil, model.NewForbiddenError("store.sql_media_file.greeting.not_agent", "Personal greeting is available to agents only")
	}

	count, err := ex.SelectInt(`select count(*) from storage.media_files
where domain_id = :DomainId and created_by = :UserId and source = :Source`, params)
	if err != nil {
		return nil, model.NewCustomCodeError("store.sql_media_file.greeting.create.app_error", err.Error(), extractCodeFromErr(err))
	}

	if count >= model.MaxPersonalGreetings {
		return nil, model.NewBadRequestError("store.sql_media_file.greeting.limit", "Maximum number of personal greetings reached")
	}

	var res model.MediaFile

	for i := 1; i <= personalGreetingNameAttempts; i++ {
		params["Name"] = file.Name
		if i > 1 {
			params["Name"] = fmt.Sprintf("%s_%d", file.Name, i)
		}

		err = ex.SelectOne(&res, `with f as (
    insert into storage.media_files (name, size, mime_type, properties, instance, created_by,
                                     created_at, updated_by, updated_at, domain_id, source)
    values (:Name, :Size, :Mime, :Properties, :Instance, :UserId, :CreatedAt, :UserId, :CreatedAt, :DomainId, :Source)
    on conflict do nothing
    returning *
)
select f.id, f.name, f.created_at, call_center.cc_get_lookup(c.id, c.name) created_by,
       f.updated_at, call_center.cc_get_lookup(c.id, c.name) updated_by, f.mime_type, f.size, f.properties, d.name as domain_name, f.source
from f
    left join directory.wbt_user c on f.created_by = c.id
    inner join directory.wbt_domain d on d.dc = f.domain_id`, params)
		if err == nil {
			break
		}

		if err != sql.ErrNoRows {
			return nil, model.NewCustomCodeError("store.sql_media_file.greeting.create.app_error", fmt.Sprintf("name=%s, %s", file.Name, err.Error()), extractCodeFromErr(err))
		}
	}

	if err != nil {
		return nil, model.NewInternalError("store.sql_media_file.save.saving.duplicate", "name="+file.Name)
	}

	if err = tx.Commit(); err != nil {
		return nil, model.NewCustomCodeError("store.sql_media_file.greeting.create.app_error", err.Error(), extractCodeFromErr(err))
	}

	return &res, nil
}

// SetFile stores the size, instance and properties of a written file.
func (s SqlMediaFileStore) SetFile(ctx context.Context, file *model.MediaFile) model.AppError {
	_, err := s.GetMaster().WithContext(ctx).Exec(`update storage.media_files
set size = :Size, instance = :Instance, properties = :Properties
where domain_id = :DomainId and id = :Id`, map[string]any{
		"DomainId":   file.DomainId,
		"Id":         file.Id,
		"Size":       file.Size,
		"Instance":   file.Instance,
		"Properties": model.StringInterfaceToJson(file.Properties),
	})
	if err != nil {
		return model.NewCustomCodeError("store.sql_media_file.set_file.app_error", fmt.Sprintf("Id=%v, %s", file.Id, err.Error()), extractCodeFromErr(err))
	}

	return nil
}

func (s SqlMediaFileStore) Delete(ctx context.Context, domainId, id int64) model.AppError {
	if _, err := s.GetMaster().Exec(`delete from storage.media_files p where id = :Id and domain_id = :DomainId`,
		map[string]interface{}{"Id": id, "DomainId": domainId}); err != nil {
		return model.NewCustomCodeError("store.sql_media_file.delete.app_error", fmt.Sprintf("Id=%v, %s", id, err.Error()), extractCodeFromErr(err))
	}
	return nil
}

func (s SqlMediaFileStore) DeleteReturning(ctx context.Context, r *model.DeleteMediaFileRequest) (*model.MediaFile, model.AppError) {
	const query = "select * from storage.media_file_delete_returning(:ID, :DomainID, :IsForce);"

	args := map[string]any{
		"ID":       r.ID,
		"DomainID": r.DomainID,
		"IsForce":  r.Force,
	}

	var media model.MediaFile
	if err := s.GetMaster().WithContext(ctx).SelectOne(&media, query, args); err != nil {
		if pgerr, ok := err.(*pq.Error); ok && pgerr.Code == "CC409" {
			return nil, model.NewCustomCodeError("store.sql_media_file.delete.in_use", pgerr.Message, http.StatusConflict)
		}

		if appErr := MediaFileConstraints.Map(err); appErr != nil {
			return nil, appErr
		}

		return nil, model.NewCustomCodeError("store.sql_media_file.delete.app_error", fmt.Sprintf("ID=%d %+v", r.ID, err), extractCodeFromErr(err))
	}

	return &media, nil
}

func (self *SqlMediaFileStore) Save(file *model.MediaFile) store.StoreChannel {
	return store.Do(func(result *store.StoreResult) {
		file.PreSave()
		if err := self.GetMaster().Insert(file); err != nil {
			//TODO
			if strings.Index(err.Error(), "duplicate") > -1 {
				result.Err = model.NewInternalError("store.sql_media_file.save.saving.duplicate", fmt.Sprintf("name=%s, %s", file.Name, err.Error()))
			} else {
				result.Err = model.NewInternalError("store.sql_media_file.save.saving.app_error", fmt.Sprintf("name=%s, %s", file.Name, err.Error()))
			}
		} else {
			result.Data = file
		}
	})
}

func (self *SqlMediaFileStore) GetAllByDomain(domain string, offset, limit int) store.StoreChannel {
	return store.Do(func(result *store.StoreResult) {
		var files []*model.MediaFile

		query := `SELECT * FROM storage.media_files
			WHERE domain = :Domain
			LIMIT :Limit OFFSET :Offset`

		if _, err := self.GetReplica().Select(&files, query, map[string]interface{}{"Domain": domain, "Offset": offset, "Limit": limit}); err != nil {
			result.Err = model.NewInternalError("store.sql_media_file.get_all.finding.app_error", err.Error())
		} else {
			result.Data = files
		}
	})
}

func (self *SqlMediaFileStore) GetCountByDomain(domain string) store.StoreChannel {
	return store.Do(func(result *store.StoreResult) {
		query := `SELECT count(*) FROM storage.media_files
			WHERE domain = :Domain`

		if count, err := self.GetReplica().SelectInt(query, map[string]interface{}{"Domain": domain}); err != nil {
			result.Err = model.NewInternalError("store.sql_media_file.get_all.finding.app_error", err.Error())
		} else {
			result.Data = count
		}
	})
}

func (self *SqlMediaFileStore) Get1(id int64, domain string) store.StoreChannel {
	return store.Do(func(result *store.StoreResult) {
		query := `SELECT * FROM storage.media_files WHERE id = :Id AND domain = :Domain`

		file := &model.MediaFile{}

		if err := self.GetReplica().SelectOne(file, query, map[string]interface{}{"Id": id, "Domain": domain}); err != nil {
			result.Err = model.NewInternalError("store.sql_media_file.get.finding.app_error", fmt.Sprintf("id=%d, domain=%s, %s", id, domain, err.Error()))

			if err == sql.ErrNoRows {
				result.Err.SetStatusCode(http.StatusNotFound)
			}
		} else {
			result.Data = file
		}
	})
}

func (self *SqlMediaFileStore) GetByName(name, domain string) store.StoreChannel {
	return store.Do(func(result *store.StoreResult) {
		query := `SELECT * FROM storage.media_files WHERE name = :Name AND domain = :Domain`

		file := &model.MediaFile{}

		if err := self.GetReplica().SelectOne(file, query, map[string]interface{}{"Name": name, "Domain": domain}); err != nil {
			result.Err = model.NewInternalError("store.sql_media_file.get_by_name.finding.app_error", fmt.Sprintf("name=%s, domain=%s, %s", name, domain, err.Error()))

			if err == sql.ErrNoRows {
				result.Err.SetStatusCode(http.StatusNotFound)
			}
		} else {
			result.Data = file
		}
	})
}

func (self *SqlMediaFileStore) DeleteByName(name, domain string) store.StoreChannel {
	return store.Do(func(result *store.StoreResult) {
		res, err := self.GetMaster().Exec("DELETE FROM storage.media_files WHERE name = :Name AND domain = :Domain", map[string]interface{}{"Name": name, "Domain": domain})
		if err != nil {
			result.Err = model.NewInternalError("store.sql_media_file.delete.app_error", fmt.Sprintf("name=%s, err: %s", name, err.Error()))
			return
		}
		count, _ := res.RowsAffected()
		if count == 0 {
			result.Err = model.NewNotFoundError("store.sql_media_file.delete.not_found.app_error", "").SetTranslationParams(map[string]interface{}{"Name": name})
		}
	})
}

func (self *SqlMediaFileStore) DeleteById(id int64) store.StoreChannel {
	return store.Do(func(result *store.StoreResult) {
		res, err := self.GetMaster().Exec("DELETE FROM storage.media_files WHERE id = :Id", map[string]interface{}{"Id": id})
		if err != nil {
			result.Err = model.NewInternalError("store.sql_media_file.delete.app_error", fmt.Sprintf("id=%d, err: %s", id, err.Error()))
			return
		}
		count, _ := res.RowsAffected()
		if count == 0 {
			result.Err = model.NewNotFoundError("store.sql_media_file.delete.not_found.app_error", "").SetTranslationParams(map[string]interface{}{"Id": id})
		}
	})
}

func (s SqlMediaFileStore) Metadata(domainId int64, id int64) (model.BaseFile, model.AppError) {
	var m model.BaseFile
	err := s.GetReplica().SelectOne(&m, `select mime_type, name, size
from storage.media_files
where domain_id = :DomainId and id = :Id`, map[string]any{
		"DomainId": domainId,
		"Id":       id,
	})

	if err != nil {
		return model.BaseFile{}, model.NewCustomCodeError("store.sql_file.metadata.app_error", err.Error(), extractCodeFromErr(err))
	}

	return m, nil
}
