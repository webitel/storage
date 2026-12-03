package grpc_api

import (
	"context"

	"github.com/webitel/storage/app"

	"github.com/webitel/storage/controller"
	"github.com/webitel/storage/gen/storage"
	"github.com/webitel/storage/model"
)

type media struct {
	ctrl *controller.Controller
	app  *app.App
	storage.UnsafeMediaFileServiceServer
}

func NewMediaApi(c *controller.Controller, a *app.App) *media {
	return &media{
		ctrl: c,
		app:  a,
	}
}

func (api *media) SearchMediaFile(ctx context.Context, in *storage.SearchMediaFileRequest) (*storage.ListMedia, error) {
	session, err := api.ctrl.GetSessionFromCtx(ctx)
	if err != nil {
		return nil, err
	}

	var list []*model.MediaFile
	var endOfList bool

	req := &model.SearchMediaFile{
		ListRequest: model.ListRequest{
			Q:       in.GetQ(),
			Page:    int(in.GetPage()),
			PerPage: int(in.GetSize()),
			Fields:  in.Fields,
			Sort:    in.Sort,
		},
		Ids: in.Id,
	}

	list, endOfList, err = api.ctrl.SearchMediaFile(session, session.Domain(0), req)

	if err != nil {
		return nil, err
	}

	items := make([]*storage.MediaFile, 0, len(list))
	for _, v := range list {
		items = append(items, toGrpcMediaFile(v))
	}
	return &storage.ListMedia{
		Next:  !endOfList,
		Items: items,
	}, nil
}

func (api *media) ReadMediaFile(ctx context.Context, in *storage.ReadMediaFileRequest) (*storage.MediaFile, error) {
	session, err := api.ctrl.GetSessionFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	var file *model.MediaFile

	file, err = api.ctrl.GetMediaFile(session, in.GetDomainId(), int(in.GetId()))
	if err != nil {
		return nil, err
	}

	return toGrpcMediaFile(file), nil
}

func (api *media) ReadMediaFileNA(ctx context.Context, in *storage.ReadMediaFileRequest) (*storage.MediaFile, error) {
	file, err := api.app.GetMediaFile(in.GetDomainId(), int(in.GetId()))
	if err != nil {
		return nil, err
	}

	return toGrpcMediaFile(file), nil
}

func (api *media) SearchPersonalGreeting(ctx context.Context, in *storage.SearchPersonalGreetingRequest) (*storage.ListMedia, error) {
	session, err := api.ctrl.GetSessionFromCtx(ctx)
	if err != nil {
		return nil, err
	}

	req := &model.ListRequest{
		Page:    int(in.GetPage()),
		PerPage: int(in.GetSize()),
		Fields:  in.GetFields(),
		Sort:    in.GetSort(),
	}

	list, endOfList, err := api.ctrl.SearchPersonalGreeting(ctx, session, req)
	if err != nil {
		return nil, err
	}

	items := make([]*storage.MediaFile, 0, len(list))
	for _, v := range list {
		items = append(items, toGrpcMediaFile(v))
	}

	return &storage.ListMedia{
		Next:  !endOfList,
		Items: items,
	}, nil
}

func (api *media) DeleteMediaFile(ctx context.Context, in *storage.DeleteMediaFileRequest) (*storage.MediaFile, error) {
	session, err := api.ctrl.GetSessionFromCtx(ctx)
	if err != nil {
		return nil, err
	}

	deleteRequest := model.NewDeleteMediaFileRequest(int(in.GetId()), in.GetForce())

	file, err := api.ctrl.DeleteMediaFile(ctx, session, deleteRequest)
	if err != nil {
		return nil, err
	}

	return toGrpcMediaFile(file), nil
}

func toGrpcMediaFile(src *model.MediaFile) *storage.MediaFile {
	return &storage.MediaFile{
		Id:        src.Id,
		CreatedAt: src.CreatedAt,
		CreatedBy: GetProtoLookup(src.CreatedBy),
		UpdatedAt: src.UpdatedAt,
		UpdatedBy: GetProtoLookup(src.UpdatedBy),
		Name:      src.Name,
		Size:      src.Size,
		MimeType:  src.MimeType,
		Source:    mediaFileSourceGrpc(src.Source),
	}
}

func mediaFileSourceGrpc(source *string) storage.MediaFileSource {
	if source == nil {
		return storage.MediaFileSource_UnknownSource
	}

	switch *source {
	case model.MediaFileSourceUpload:
		return storage.MediaFileSource_UploadSource
	case model.MediaFileSourceTts:
		return storage.MediaFileSource_TtsSource
	case model.MediaFileSourcePersonalGreeting:
		return storage.MediaFileSource_PersonalGreetingSource
	default:
		return storage.MediaFileSource_UnknownSource
	}
}
