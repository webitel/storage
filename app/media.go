package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"time"

	"github.com/webitel/wlog"

	"github.com/webitel/storage/gen/storage"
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

	loc, locErr := time.LoadLocation(owner.Timezone)
	if owner.Timezone == "" || locErr != nil {
		loc = time.UTC
	}

	mediaFile.Channel = model.NewString(model.UploadFileChannelMedia)
	mediaFile.Name = model.PersonalGreetingName(owner.UserName, time.Now().In(loc))
	mediaFile.MimeType = "audio/wav"
	mediaFile.Source = storage.MediaFileSource_PersonalGreetingSource

	if err = mediaFile.IsValid(); err != nil {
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

	res, err := app.Store.MediaFile().CreatePersonalGreeting(ctx, mediaFile)
	if err != nil {
		return nil, err
	}

	mediaFile.Id = res.Id
	mediaFile.Name = res.Name

	if err = app.writePersonalGreeting(ctx, wav, mediaFile); err != nil {
		if delErr := app.Store.MediaFile().Delete(ctx, mediaFile.DomainId, mediaFile.Id); delErr != nil {
			wlog.Error(fmt.Sprintf("failed to remove personal greeting %d: %s", mediaFile.Id, delErr.Error()))
		}

		return nil, err
	}

	res.Size = mediaFile.Size
	res.Properties = mediaFile.Properties

	return res, nil
}

// writePersonalGreeting stores the converted greeting under the reserved name.
func (app *App) writePersonalGreeting(ctx context.Context, wav io.ReadCloser, mediaFile *model.MediaFile) model.AppError {
	src, err := app.FilePolicyForUpload(mediaFile.DomainId, &mediaFile.BaseFile, wav)
	if err != nil {
		return err
	}

	size, err := app.MediaFileStore.Write(src, mediaFile)
	if err != nil {
		return err
	}

	mediaFile.Size = size
	mediaFile.Instance = app.GetInstanceId()

	if err = app.Store.MediaFile().SetFile(ctx, mediaFile); err != nil {
		_ = app.MediaFileStore.Remove(mediaFile)

		return err
	}

	return nil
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

	maxSize := app.MaxUploadFileSize()
	if maxSize > 0 {
		src = io.LimitReader(src, maxSize+1)
	}

	n, err := io.Copy(in, src)
	if err != nil {
		return nil, model.NewInternalError("app.media.greeting.spool.app_error", err.Error())
	}

	if maxSize > 0 && n > maxSize {
		return nil, model.NewCustomCodeError("app.media.greeting.size.app_error", "Recording is too large", http.StatusRequestEntityTooLarge)
	}

	out, err := os.CreateTemp(app.Config().TempDir, "greeting-*.wav")
	if err != nil {
		return nil, model.NewInternalError("app.media.greeting.spool.app_error", err.Error())
	}

	_ = out.Close()

	if err = utils.TelephonyWav(ctx, in.Name(), out.Name(), model.MaxPersonalGreetingDuration); err != nil {
		_ = os.Remove(out.Name())

		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			wlog.Warn(fmt.Sprintf("personal greeting conversion failed: %s", err))

			return nil, model.NewBadRequestError("app.media.greeting.audio.app_error", "Unsupported or corrupted audio")
		}

		return nil, model.NewInternalError("app.media.greeting.convert.app_error", err.Error())
	}

	wav, err := os.Open(out.Name())
	if err != nil {
		_ = os.Remove(out.Name())

		return nil, model.NewInternalError("app.media.greeting.spool.app_error", err.Error())
	}

	return wav, nil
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
