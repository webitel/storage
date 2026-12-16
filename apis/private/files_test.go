package private

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/webitel/storage/app"
	"github.com/webitel/storage/web"
)

func TestPutAiSpeechRefusesURL(t *testing.T) {
	c := &Context{App: &app.App{}, Params: &web.Params{Id: "speech"}}
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPut, "/sys/recordings/ai/speech?url=file:///etc/passwd", strings.NewReader("audio"))

	done := make(chan struct{})

	go func() {
		defer close(done)

		putAiSpeech(c, w, r)
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("putAiSpeech() has not returned; want the url refused")
	}

	if _, ok := getSafeAiProcess("speech"); ok {
		t.Fatal("putAiSpeech() stored a response; want none for a refused url")
	}
}
