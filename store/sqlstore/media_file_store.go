package sqlstore

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"strings"

	"github.com/lib/pq"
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
		"DomainId": domainId,
		"Ids":      pq.Array(search.Ids),
		"Q":        search.GetQ(),
	}

	err := s.ListQuery(&files, search.ListRequest,
		`domain_id = :DomainId
				and (:Ids::int[] isnull or id = any(:Ids))
				and (:Q::varchar isnull or (name ilike :Q::varchar ))`,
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

	err := s.GetMaster().WithContext(ctx).SelectOne(&owner, `select coalesce(u.name, u.username)::text as user_name,
       coalesce((select case jsonb_typeof(st.value)
                            when 'object' then st.value ->> 'timezone'
                            when 'string' then st.value #>> '{}'
                            else null
                        end
                 from directory.wbt_user_setting st
                 where st.user_id = u.id and st.name = 'timezone'), '') as timezone,
       exists(select 1 from call_center.cc_agent a
              where a.domain_id = :DomainId and a.user_id = u.id) as is_agent,
       (select count(*) from storage.media_files m
        where m.domain_id = :DomainId and m.created_by = u.id and m.source = :Source) as greetings
from directory.wbt_user u
where u.id = :UserId and u.dc = :DomainId`, map[string]any{
		"DomainId": domainID,
		"UserId":   userID,
		"Source":   model.MediaFileSourcePersonalGreeting,
	})
	if err != nil {
		return nil, model.NewCustomCodeError("store.sql_media_file.greeting_owner.app_error", err.Error(), extractCodeFromErr(err))
	}

	return &owner, nil
}

func (s SqlMediaFileStore) CreatePersonalGreeting(ctx context.Context, file *model.MediaFile) (*model.MediaFile, model.AppError) {
	const query = `select * from storage.media_file_personal_greeting_create(:DomainId, :UserId, :Name, :Size, :Mime,
    :Properties, :Instance, :CreatedAt, :Max)`

	var res model.MediaFile

	err := s.GetMaster().WithContext(ctx).SelectOne(&res, query, map[string]any{
		"DomainId":   file.DomainId,
		"UserId":     file.CreatedBy.GetSafeId(),
		"Name":       file.Name,
		"Size":       file.Size,
		"Mime":       file.MimeType,
		"Properties": model.StringInterfaceToJson(file.Properties),
		"Instance":   file.Instance,
		"CreatedAt":  file.CreatedAt,
		"Max":        model.MaxPersonalGreetings,
	})
	if err != nil {
		if pgerr, ok := err.(*pq.Error); ok {
			switch pgerr.Code {
			case "CC403":
				return nil, model.NewCustomCodeError("store.sql_media_file.greeting.not_agent", pgerr.Message, http.StatusForbidden)
			case "CC400":
				return nil, model.NewCustomCodeError("store.sql_media_file.greeting.limit", pgerr.Message, http.StatusBadRequest)
			}
		}

		if strings.Contains(err.Error(), "duplicate") {
			return nil, model.NewInternalError("store.sql_media_file.save.saving.duplicate", fmt.Sprintf("name=%s, %s", file.Name, err.Error()))
		}

		return nil, model.NewCustomCodeError("store.sql_media_file.greeting.create.app_error", fmt.Sprintf("name=%s, %s", file.Name, err.Error()), extractCodeFromErr(err))
	}

	return &res, nil
}

func (s SqlMediaFileStore) SearchPersonalGreeting(ctx context.Context, domainID, userID int64, search *model.ListRequest) ([]*model.MediaFile, model.AppError) {
	var files []*model.MediaFile

	err := s.ListQueryCtx(ctx, &files, *search,
		`domain_id = :DomainId
				and id = any(array(select m.id from storage.media_files m
					where m.domain_id = :DomainId and m.created_by = :UserId and m.source = :Source))`,
		model.MediaFile{}, map[string]any{
			"DomainId": domainID,
			"UserId":   userID,
			"Source":   model.MediaFileSourcePersonalGreeting,
		})
	if err != nil {
		return nil, model.NewCustomCodeError("store.sql_media_file.greeting.search.app_error", err.Error(), extractCodeFromErr(err))
	}

	return files, nil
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
