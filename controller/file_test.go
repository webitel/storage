package controller

import (
	"testing"

	"github.com/webitel/engine/pkg/wbt/auth_manager"

	"github.com/webitel/storage/model"
)

func TestIsRecordFile(t *testing.T) {
	cases := []struct {
		name    string
		channel *string
		mime    string
		want    bool
	}{
		{"call audio", model.NewString(model.UploadFileChannelCall), "audio/mpeg", true},
		{"screen recording", model.NewString(model.UploadFileChannelScreenRecording), "video/mp4", true},
		{"screenshot", model.NewString(model.UploadFileChannelScreenRecording), "image/png", false},
		{"pdf", model.NewString(model.UploadFileChannelScreenRecording), "application/pdf", false},
		{"chat video", model.NewString(model.UploadFileChannelChat), "video/mp4", false},
		{"without channel", nil, "video/mp4", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := &model.File{BaseFile: model.BaseFile{Channel: tc.channel, MimeType: tc.mime}}
			if got := isRecordFile(f); got != tc.want {
				t.Errorf("isRecordFile() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCheckFileRead(t *testing.T) {
	read := auth_manager.PERMISSION_ACCESS_READ.Value()
	allowed := auth_manager.SessionPermission{Obac: true, Access: read}
	forbidden := auth_manager.SessionPermission{Obac: true}
	screen := model.NewString(model.UploadFileChannelScreenRecording)
	call := model.NewString(model.UploadFileChannelCall)

	cases := []struct {
		name      string
		channel   *string
		mime      string
		screen    auth_manager.SessionPermission
		videocall auth_manager.SessionPermission
		wantErr   bool
	}{
		{"screen obac disabled", screen, "video/mp4", auth_manager.SessionPermission{}, forbidden, false},
		{"screen read allowed", screen, "image/png", allowed, forbidden, false},
		{"screen read forbidden", screen, "application/pdf", forbidden, allowed, true},
		{"videocall obac disabled", call, "image/png", forbidden, auth_manager.SessionPermission{}, false},
		{"videocall read allowed", call, "application/pdf", forbidden, allowed, false},
		{"videocall image read forbidden", call, "image/png", allowed, forbidden, true},
		{"videocall pdf read forbidden", call, "application/pdf", allowed, forbidden, true},
		{"call audio", call, "audio/mpeg", forbidden, forbidden, false},
		{"call video", call, "video/mp4", forbidden, forbidden, false},
		{"chat image", model.NewString(model.UploadFileChannelChat), "image/png", forbidden, forbidden, false},
		{"without channel", nil, "image/png", forbidden, forbidden, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.screen.Name = model.PermissionScreenRecordings
			tc.videocall.Name = model.PermissionVideocallFiles
			session := &auth_manager.Session{Scopes: []auth_manager.SessionPermission{tc.screen, tc.videocall}}
			f := &model.File{BaseFile: model.BaseFile{Channel: tc.channel, MimeType: tc.mime}}

			if err := (&Controller{}).CheckFileRead(session, f); (err != nil) != tc.wantErr {
				t.Errorf("CheckFileRead() err = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}
