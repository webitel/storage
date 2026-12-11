package app

import (
	"context"
	"io"
	"os"
	"time"

	"github.com/webitel/storage/model"
	"github.com/webitel/storage/utils"
)

func (app *App) SaveMediaFile(src io.ReadCloser, mediaFile *model.MediaFile) (*model.MediaFile, model.AppError) {
	var size int64
	var err model.AppError

	mediaFile.Channel = model.NewString(model.UploadFileChannelMedia)
	mediaFile.Name = model.SafeStoreName(mediaFile.Name)

	if err = mediaFile.IsValid(); err != nil {
		return nil, err
	}

	src, err = app.FilePolicyForUpload(mediaFile.DomainId, &mediaFile.BaseFile, src)
	if err != nil {
		return nil, err
	}

	size, err = app.MediaFileStore.Write(src, mediaFile)
	if err != nil {
		return nil, err
	}
	mediaFile.Size = size
	mediaFile.Instance = app.GetInstanceId()

	if mediaFile, err = app.Store.MediaFile().Create(mediaFile); err != nil {
		if err.GetId() != "store.sql_media_file.save.saving.duplicate" {
			app.MediaFileStore.Remove(mediaFile)
		}
		return nil, err
	} else {
		return mediaFile, nil
	}
}

// SavePersonalGreeting converts an agent recording to telephony WAV and saves it as a media file.
func (app *App) SavePersonalGreeting(ctx context.Context, src io.ReadCloser, mediaFile *model.MediaFile) (*model.MediaFile, model.AppError) {
	owner, err := app.Store.MediaFile().PersonalGreetingOwner(ctx, mediaFile.DomainId, int64(mediaFile.CreatedBy.Id))
	if err != nil {
		return nil, err
	}

	if !owner.IsAgent {
		return nil, model.NewForbiddenError("app.media.greeting.not_agent", "Personal greeting is available to agents only")
	}

	if owner.Greetings >= model.MaxPersonalGreetings {
		return nil, model.NewBadRequestError("app.media.greeting.limit", "Maximum number of personal greetings reached")
	}

	loc, locErr := time.LoadLocation(owner.Timezone)
	if owner.Timezone == "" || locErr != nil {
		loc = time.UTC
	}

	mediaFile.Channel = model.NewString(model.UploadFileChannelMedia)
	mediaFile.Name = model.PersonalGreetingName(owner.UserName, time.Now().In(loc))
	mediaFile.MimeType = "audio/wav"
	mediaFile.Source = model.NewString(model.MediaFileSourcePersonalGreeting)

	if err = mediaFile.IsValid(); err != nil {
		return nil, err
	}

	src, err = app.FilePolicyForUpload(mediaFile.DomainId, &mediaFile.BaseFile, src)
	if err != nil {
		return nil, err
	}

	wav, err := app.telephonyWav(ctx, src)
	if err != nil {
		return nil, err
	}

	defer func() {
		_ = wav.Close()
		_ = os.Remove(wav.Name())
	}()

	size, err := app.MediaFileStore.Write(wav, mediaFile)
	if err != nil {
		return nil, err
	}

	mediaFile.Size = size
	mediaFile.Instance = app.GetInstanceId()

	res, err := app.Store.MediaFile().CreatePersonalGreeting(ctx, mediaFile)
	if err != nil {
		if err.GetId() != "store.sql_media_file.save.saving.duplicate" {
			_ = app.MediaFileStore.Remove(mediaFile)
		}

		return nil, err
	}

	return res, nil
}

// telephonyWav spools the recording and returns its telephony WAV copy opened for reading.
func (app *App) telephonyWav(ctx context.Context, src io.Reader) (*os.File, model.AppError) {
	in, err := os.CreateTemp(app.Config().TempDir, "greeting-src-*")
	if err != nil {
		return nil, model.NewInternalError("app.media.greeting.spool.app_error", err.Error())
	}

	defer func() {
		_ = in.Close()
		_ = os.Remove(in.Name())
	}()

	if _, err = io.Copy(in, src); err != nil {
		if appErr, ok := err.(model.AppError); ok {
			return nil, appErr
		}

		return nil, model.NewInternalError("app.media.greeting.spool.app_error", err.Error())
	}

	out, err := os.CreateTemp(app.Config().TempDir, "greeting-*.wav")
	if err != nil {
		return nil, model.NewInternalError("app.media.greeting.spool.app_error", err.Error())
	}

	_ = out.Close()

	if err = utils.TelephonyWav(ctx, in.Name(), out.Name()); err != nil {
		_ = os.Remove(out.Name())

		return nil, model.NewBadRequestError("app.media.greeting.audio.app_error", err.Error())
	}

	wav, err := os.Open(out.Name())
	if err != nil {
		_ = os.Remove(out.Name())

		return nil, model.NewInternalError("app.media.greeting.spool.app_error", err.Error())
	}

	return wav, nil
}

func (app *App) SearchPersonalGreeting(ctx context.Context, domainID, userID int64, search *model.ListRequest) ([]*model.MediaFile, bool, model.AppError) {
	files, err := app.Store.MediaFile().SearchPersonalGreeting(ctx, domainID, userID, search)
	if err != nil {
		return nil, false, err
	}

	search.RemoveLastElemIfNeed(&files)

	return files, search.EndOfList(), nil
}

func (app *App) GetMediaFilePage(domainId int64, search *model.SearchMediaFile) ([]*model.MediaFile, bool, model.AppError) {
	files, err := app.Store.MediaFile().GetAllPage(domainId, search)
	if err != nil {
		return nil, false, err
	}

	search.RemoveLastElemIfNeed(&files)
	return files, search.EndOfList(), nil
}

func (app *App) GetMediaFile(domainId int64, id int) (mf *model.MediaFile, err model.AppError) {
	mf, err = app.Store.MediaFile().Get(domainId, id)
	if mf != nil {
		mf.Channel = model.NewString(model.UploadFileChannelMedia)
	}
	return mf, err
}

// TODO: add reverse action in case if removing file from object store failed.
// Think about adding retry mechanism based on RabbitMQ queues based on object store failure.
func (app *App) DeleteMediaFile(ctx context.Context, r *model.DeleteMediaFileRequest) (*model.MediaFile, model.AppError) {
	media, err := app.Store.MediaFile().DeleteReturning(ctx, r)
	if err != nil {
		return nil, err
	}

	if err = app.MediaFileStore.Remove(media); err != nil {
		return nil, err
	}

	return media, nil
}

func (app *App) GetMediaFileByName(name, domain string) (*model.MediaFile, model.AppError) {
	if result := <-app.Store.MediaFile().GetByName(name, domain); result.Err != nil {
		return nil, result.Err
	} else {
		return result.Data.(*model.MediaFile), nil
	}
}

func (app *App) RemoveMediaFileByName(name, domain string) (file *model.MediaFile, err model.AppError) {
	file, err = app.GetMediaFileByName(name, domain)
	if err != nil {
		return file, err
	}

	err = app.MediaFileStore.Remove(file)
	if err != nil {
		return file, err
	}

	result := <-app.Store.MediaFile().DeleteById(file.Id)
	return nil, result.Err
}
