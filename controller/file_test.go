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

func TestCheckScreenRecordingRead(t *testing.T) {
	read := auth_manager.PERMISSION_ACCESS_READ.Value()

	cases := []struct {
		name    string
		channel *string
		scope   auth_manager.SessionPermission
		wantErr bool
	}{
		{"obac disabled", model.NewString(model.UploadFileChannelScreenRecording), auth_manager.SessionPermission{}, false},
		{"read allowed", model.NewString(model.UploadFileChannelScreenRecording), auth_manager.SessionPermission{Obac: true, Access: read}, false},
		{"read forbidden", model.NewString(model.UploadFileChannelScreenRecording), auth_manager.SessionPermission{Obac: true}, true},
		{"call file", model.NewString(model.UploadFileChannelCall), auth_manager.SessionPermission{Obac: true}, false},
		{"without channel", nil, auth_manager.SessionPermission{Obac: true}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.scope.Name = model.PermissionScreenRecordings
			session := &auth_manager.Session{Scopes: []auth_manager.SessionPermission{tc.scope}}
			f := &model.File{BaseFile: model.BaseFile{Channel: tc.channel}}

			if err := (&Controller{}).CheckScreenRecordingRead(session, f); (err != nil) != tc.wantErr {
				t.Errorf("CheckScreenRecordingRead() err = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}
