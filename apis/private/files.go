package private

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/webitel/wlog"

	"github.com/webitel/storage/app"
	"github.com/webitel/storage/model"
	"github.com/webitel/storage/pkg/sysurl"
)

func (api *API) InitFile() {
	api.Routes.Files.Handle("", api.ApiHandler(putRecordCallFile)).Methods("PUT").Name(string(sysurl.RouteRecordingUpload))
	api.Routes.Files.Handle("/ai/{id}", api.ApiHandler(putAiSpeech)).Methods("PUT").Name(string(sysurl.RouteAiUpload))
	api.Routes.Files.Handle("/ai/{id}", api.ApiHandler(getAiSpeech)).Methods("GET").Name(string(sysurl.RouteAiSpeech))
	api.Routes.Files.Handle("/ai/{id}/metadata", api.ApiHandler(getAiMetadata)).Methods("GET").Name(string(sysurl.RouteAiMetadata))
	api.Routes.Files.Handle("", api.ApiHandler(putRecordCallFile)).Methods("POST").Name(string(sysurl.RouteRecordingUpload))
}

//	/sys/records?
//
// domain=10.10.10.144
// &id=65d252ab-3f9d-4293-b680-0728bb566acc
// &type=mp3
// &email=none
// &name=recordSession
// &email_sbj=none
// &email_msg=none
func putRecordCallFile(c *Context, w http.ResponseWriter, r *http.Request) {
	var fileRequest model.JobUploadFile
	var domainId int
	var err error

	if domainId, err = strconv.Atoi(r.URL.Query().Get("domain")); err != nil {
		c.SetInvalidUrlParam("domain")
		return
	}

	fileRequest.DomainId = int64(domainId)
	fileRequest.Uuid = r.URL.Query().Get("id")
	fileRequest.ViewName = model.NewString(r.URL.Query().Get("name"))
	fileRequest.Name = fmt.Sprintf("%s_%s", fileRequest.Uuid, *fileRequest.ViewName)
	fileRequest.MimeType = r.Header.Get("Content-Type")
	fileRequest.Channel = model.NewString(model.UploadFileChannelCall)

	if r.URL.Query().Get("email_msg") != "" && r.URL.Query().Get("email_msg") != "none" {
		fileRequest.EmailMsg = r.URL.Query().Get("email_msg")
		fileRequest.EmailSub = r.URL.Query().Get("email_sbj")
	}

	fileRequest.GenerateThumbnail = r.URL.Query().Get("thumbnail") == "true"

	defer r.Body.Close()

	if err := c.App.AddUploadJobFile(r.Body, &fileRequest); err != nil {
		c.Err = err
		return
	}

	w.WriteHeader(http.StatusOK)
	w.Write([]byte("{\"status\": \"+OK\"}"))
}

func getAiMetadata(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireId()

	if c.Err != nil {
		return
	}

	ai, err := RecoverySafeAi(c.Params.Id)
	if err != nil {
		wlog.Error(err.Error())
		w.WriteHeader(http.StatusNotFound)
		return
	}

	m := make(map[string]string)
	tmp, _ := base64.StdEncoding.DecodeString(ai.res.Header.Get("Human"))
	m["ai_human"] = string(tmp)

	tmp, _ = base64.StdEncoding.DecodeString(ai.res.Header.Get("Bot_answer"))
	m["ai_answer"] = string(tmp)

	tmp, _ = base64.StdEncoding.DecodeString(ai.res.Header.Get("Context"))
	m["ai_context"] = string(tmp)
	ai.Wait(time.Second * 2)

	res, _ := json.Marshal(m)

	w.WriteHeader(http.StatusOK)
	w.Write(res)

}

func getAiSpeech(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireId()

	if c.Err != nil {
		return
	}

	ai, err := RecoverySafeAi(c.Params.Id)
	if err != nil {
		wlog.Error(err.Error())
		w.WriteHeader(http.StatusNotFound)
		return
	}
	defer func() {
		ai.Close()
	}()

	w.WriteHeader(http.StatusOK)
	io.Copy(w, ai.res.Body)

}

func writeAiSpeech(w *multipart.Writer, q url.Values, fileName string, file io.Reader) error {
	for _, name := range []string{"addresses", "context", "chat_history"} {
		value, _ := base64.URLEncoding.DecodeString(q.Get(name))
		if err := w.WriteField(name, base64.StdEncoding.EncodeToString(value)); err != nil {
			return err
		}
	}

	part, err := w.CreateFormFile("file", fileName)
	if err != nil {
		return err
	}

	if _, err = io.Copy(part, file); err != nil {
		return fmt.Errorf("copy %s: %w", fileName, err)
	}

	return w.Close()
}

func putAiSpeech(c *Context, w http.ResponseWriter, r *http.Request) {
	c.RequireId()

	if c.Err != nil {
		return
	}
	id := c.Params.Id
	wlog.Debug(fmt.Sprintf("start record %s", id))
	defer wlog.Debug(fmt.Sprintf("stop record %s", id))

	q := r.URL.Query()

	body, writer := io.Pipe()
	mwriter := multipart.NewWriter(writer)
	contentType := mwriter.FormDataContentType()

	errchan := make(chan error, 1)

	go func() {
		err := writeAiSpeech(mwriter, q, id+".mp3", r.Body)
		_ = writer.CloseWithError(err)

		errchan <- err
	}()

	// getAiSpeech reads the response after this request has ended.
	ctx := context.WithoutCancel(r.Context())

	resp, err := app.PostURL(ctx, c.App.EgressClient(), q.Get("url"), contentType, body)
	if err != nil {
		// A request refused before it was sent leaves the writer blocked on the pipe.
		_ = body.Close()
	}

	merr := <-errchan
	_ = body.Close()

	if err != nil || merr != nil {
		if resp != nil {
			_ = resp.Body.Close()
		}

		wlog.Error(fmt.Sprintf("http error: %v / %v", err, merr))
		return
	}

	StoreSafeAi(id, resp, time.Second*2)
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("{\"status\": \"+OK\"}"))
}
