package controller

import (
	"context"
	"io"

	"github.com/webitel/engine/pkg/wbt/auth_manager"
	"github.com/webitel/storage/model"
)

func (c *Controller) CreateMediaFile(session *auth_manager.Session, src io.ReadCloser, mediaFile *model.MediaFile) (*model.MediaFile, model.AppError) {
	//var err model.AppError
	permission := session.GetPermission(model.PERMISSION_SCOPE_MEDIA_FILE)
	if !permission.CanCreate() {
		return nil, c.app.MakePermissionError(session, permission, auth_manager.PERMISSION_ACCESS_CREATE)
	}

	mediaFile.DomainRecord = model.DomainRecord{
		DomainId:  session.Domain(mediaFile.DomainId),
		CreatedAt: model.GetMillis(),
		CreatedBy: &model.Lookup{
			Id: int(session.UserId),
		},
		UpdatedAt: model.GetMillis(),
		UpdatedBy: &model.Lookup{
			Id: int(session.UserId),
		},
	}

	if err := mediaFile.IsValid(); err != nil {
		return nil, err
	}

	return c.app.SaveMediaFile(src, mediaFile)
}

// CreatePersonalGreeting saves the session user's own greeting; it requires an agent, not media permissions.
func (c *Controller) CreatePersonalGreeting(ctx context.Context, session *auth_manager.Session, src io.ReadCloser, mediaFile *model.MediaFile) (*model.MediaFile, model.AppError) {
	if !session.HasCallCenterLicense() {
		return nil, model.NewForbiddenError("media.greeting.license", "Call center license required")
	}

	mediaFile.DomainRecord = model.DomainRecord{
		DomainId:  session.Domain(0),
		CreatedAt: model.GetMillis(),
		CreatedBy: &model.Lookup{
			Id: int(session.UserId),
		},
		UpdatedAt: model.GetMillis(),
		UpdatedBy: &model.Lookup{
			Id: int(session.UserId),
		},
	}

	return c.app.SavePersonalGreeting(ctx, src, mediaFile)
}

func (c *Controller) SearchPersonalGreeting(ctx context.Context, session *auth_manager.Session, search *model.ListRequest) ([]*model.MediaFile, bool, model.AppError) {
	if !session.HasCallCenterLicense() {
		return nil, false, model.NewForbiddenError("media.greeting.license", "Call center license required")
	}

	return c.app.SearchPersonalGreeting(ctx, session.Domain(0), session.UserId, search)
}

func (c *Controller) SearchMediaFile(session *auth_manager.Session, domainId int64, search *model.SearchMediaFile) ([]*model.MediaFile, bool, model.AppError) {
	permission := session.GetPermission(model.PERMISSION_SCOPE_MEDIA_FILE)
	if !permission.CanRead() {
		return nil, false, c.app.MakePermissionError(session, permission, auth_manager.PERMISSION_ACCESS_READ)
	}

	list, next, err := c.app.GetMediaFilePage(session.Domain(domainId), search)
	return list, next, err
}

func (c *Controller) GetMediaFile(session *auth_manager.Session, domainId int64, id int) (*model.MediaFile, model.AppError) {
	permission := session.GetPermission(model.PERMISSION_SCOPE_MEDIA_FILE)
	if !permission.CanRead() {
		// an agent may read own personal greetings
		mf, err := c.app.GetMediaFile(session.Domain(domainId), id)
		if err == nil && mf.IsPersonalGreetingOf(session.UserId) {
			return mf, nil
		}

		return nil, c.app.MakePermissionError(session, permission, auth_manager.PERMISSION_ACCESS_READ)
	}

	return c.app.GetMediaFile(session.Domain(domainId), id)
}

func (c *Controller) DeleteMediaFile(ctx context.Context, session *auth_manager.Session, r *model.DeleteMediaFileRequest) (*model.MediaFile, model.AppError) {
	permission := session.GetPermission(model.PERMISSION_SCOPE_MEDIA_FILE)
	if !permission.CanRead() {
		return nil, c.app.MakePermissionError(session, permission, auth_manager.PERMISSION_ACCESS_READ)
	}

	if !permission.CanDelete() {
		return nil, c.app.MakePermissionError(session, permission, auth_manager.PERMISSION_ACCESS_DELETE)
	}

	r.DomainID = int(session.Domain(0))

	return c.app.DeleteMediaFile(ctx, r)
}
