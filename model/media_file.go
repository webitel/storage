package model

import (
	"encoding/json"
	"strings"
	"time"
)

// Media file sources.
const (
	MediaFileSourceUpload           = "upload"
	MediaFileSourceTts              = "tts"
	MediaFileSourcePersonalGreeting = "personal_greeting"
)

// MaxPersonalGreetings limits personal greetings per agent.
const MaxPersonalGreetings = 5

type MediaFile struct {
	BaseFile
	DomainRecord
	DomainName string  `json:"-" db:"domain_name"`
	Source     *string `json:"source,omitempty" db:"source"`
}

type SearchMediaFile struct {
	ListRequest
	Ids []uint32
}

func (MediaFile) DefaultOrder() string {
	return "-created_at"
}

func (a MediaFile) AllowFields() []string {
	return []string{"id", "name", "mime_type", "size", "domain_id", "created_at", "created_by", "updated_at", "updated_by", "source"}
}

func (a MediaFile) DefaultFields() []string {
	return []string{"id", "name", "mime_type", "size", "created_at"}
}

func (a MediaFile) EntityName() string {
	return "media_files_view"
}

func (self *MediaFile) PreSave() AppError {
	self.CreatedAt = GetMillis()
	self.UpdatedAt = self.CreatedAt
	return nil
}

func (f *MediaFile) IsValid() AppError {
	if len(f.Name) < 3 {
		return NewBadRequestError("model.media.is_valid.name.app_error", "name="+f.Name)
	}

	if len(f.MimeType) < 3 {
		return NewBadRequestError("model.media.is_valid.mime_type.app_error", "name="+f.Name)
	}

	if f.DomainId == 0 {
		return NewBadRequestError("model.media.is_valid.domain_id.app_error", "name="+f.Name)
	}

	if f.Size == 0 {
		//FIXME
		//return NewBadRequestError("model.media.is_valid.size.app_error", "name="+f.Name)
	}
	return nil
}

func (self MediaFile) GetStoreName() string {
	return self.Name
}

func (self *MediaFile) ToJson() string {
	b, _ := json.Marshal(self)
	return string(b)
}

func (self *MediaFile) Domain() int64 {
	return self.DomainId
}

type DeleteMediaFileRequest struct {
	DomainID int
	ID       int
	Force    bool
}

func NewDeleteMediaFileRequest(id int, force bool) *DeleteMediaFileRequest {
	return &DeleteMediaFileRequest{
		ID:    id,
		Force: force,
	}
}

// IsPersonalGreetingOf reports whether the file is a personal greeting recorded by the user.
func (a *MediaFile) IsPersonalGreetingOf(userID int64) bool {
	return a.Source != nil && *a.Source == MediaFileSourcePersonalGreeting &&
		a.CreatedBy != nil && int64(a.CreatedBy.Id) == userID
}

// PersonalGreetingOwner is the user state checked before a personal greeting is saved.
type PersonalGreetingOwner struct {
	UserName  string `db:"user_name"`
	Timezone  string `db:"timezone"`
	IsAgent   bool   `db:"is_agent"`
	Greetings int    `db:"greetings"`
}

const personalGreetingUserNameMax = 80

// PersonalGreetingName builds the greeting name from the user name and the record time.
func PersonalGreetingName(userName string, t time.Time) string {
	name := []rune(strings.Join(strings.Fields(userName), ""))
	if len(name) > personalGreetingUserNameMax {
		name = name[:personalGreetingUserNameMax]
	}

	return SafeStoreName(string(name) + "_" + t.Format("2006-01-02_15-04-05"))
}
