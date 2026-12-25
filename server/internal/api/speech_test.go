package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSpeechAcceptsOnlyAudioAndSaysWhatIsMissing(t *testing.T) {
	h := chatServer(t, echoEngine{})
	call := func(path, kind, body string, header ...string) (int, string) {
		req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:7410/api/v1"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", kind)
		if len(header) == 2 {
			req.Header.Set(header[0], header[1])
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}
	wav := "RIFF\x00\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00\x80\x3e\x00\x00\x00\x7d\x00\x00\x02\x00\x10\x00data\x02\x00\x00\x00\x00\x00"
	if code, body := call("/speech/transcribe", "audio/wav", wav); code != 409 || !strings.Contains(body, "speech_missing") {
		t.Fatal(code, body)
	}
	if code, body := call("/speech/transcribe", "audio/wav", "ses değil"); code != 400 || !strings.Contains(body, "bad_audio") {
		t.Fatal(code, body)
	}
	if code, _ := call("/chats", "audio/wav", "{}"); code != 415 {
		t.Fatal("ses türü başka uçta kabul edildi:", code)
	}
	if code, _ := call("/speech/transcribe", "audio/wav", wav, "Origin", "https://kotu.example"); code != 403 {
		t.Fatal("başka sitenin isteği kabul edildi:", code)
	}
	if code, body := call("/speech/test/0", "audio/wav", wav); code != 200 || !strings.Contains(body, `"recorded":true`) {
		t.Fatal(code, body)
	}
	if code, body := call("/helpers", "application/json", `{"name":"yok-boyle"}`); code != 200 || !strings.Contains(body, "whisper-turbo") {
		t.Fatal(code, body)
	}
}
