package grpc_api

import (
	"testing"

	"github.com/webitel/storage/model"
)

func TestFileMatches(t *testing.T) {
	t.Parallel()

	const owner = "0199a8f2-6a1e-7c3b-9d4e-2f5a6b7c8d9e"

	chat := model.UploadFileChannelChat
	call := model.UploadFileChannelCall

	tests := []struct {
		name             string
		channel          *string
		uuid             string
		requireChannel   string
		requireReference string
		want             bool
	}{
		{name: "no requirements", channel: &call, uuid: "x", want: true},
		{name: "channel only match", channel: &chat, uuid: "x", requireChannel: chat, want: true},
		{name: "channel only mismatch", channel: &call, uuid: owner, requireChannel: chat, want: false},
		{name: "legacy null channel", channel: nil, uuid: owner, requireChannel: chat, requireReference: owner, want: true},
		{name: "reference match", channel: &chat, uuid: owner, requireChannel: chat, requireReference: owner, want: true},
		{name: "reference mismatch", channel: &chat, uuid: "other", requireChannel: chat, requireReference: owner, want: false},
		{name: "reference empty on file", channel: &chat, uuid: "", requireChannel: chat, requireReference: owner, want: false},
		{name: "reference only", channel: &call, uuid: owner, requireReference: owner, want: true},
		{name: "reference ok channel wrong", channel: &call, uuid: owner, requireChannel: chat, requireReference: owner, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			meta := model.File{Uuid: tt.uuid}
			meta.Channel = tt.channel

			if got := fileMatches(meta, tt.requireChannel, tt.requireReference); got != tt.want {
				t.Fatalf("fileMatches() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCloneQueryWithout(t *testing.T) {
	t.Parallel()

	in := map[string]string{
		model.PreSignRequireChannelParam:   "chat",
		model.PreSignRequireReferenceParam: "owner",
		"name":                             "a.png",
	}

	got := cloneQueryWithout(in, model.PreSignRequireChannelParam, model.PreSignRequireReferenceParam)

	if len(got) != 1 || got["name"] != "a.png" {
		t.Fatalf("cloneQueryWithout() = %v, want only name", got)
	}

	if len(in) != 3 {
		t.Fatalf("input mutated: %v", in)
	}
}
