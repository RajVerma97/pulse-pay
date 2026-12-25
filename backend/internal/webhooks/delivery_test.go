package webhooks

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

type capturedRequest struct {
	eventID   string
	timestamp string
	signature string
	body      []byte
}

func TestPostSignsPayload(t *testing.T) {
	captured := make(chan capturedRequest, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		captured <- capturedRequest{
			eventID:   r.Header.Get("X-PulsePay-Event-ID"),
			timestamp: r.Header.Get("X-PulsePay-Timestamp"),
			signature: r.Header.Get("X-PulsePay-Signature"),
			body:      body,
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	sender := &Sender{client: srv.Client()}
	payload := []byte(`{"payout_id":1,"status":"SETTLED"}`)
	err := sender.post(context.Background(),
		Endpoint{Tenant: "foodfast", URL: srv.URL, Secret: "top-secret"},
		Event{ID: 42, Payload: payload})
	if err != nil {
		t.Fatalf("post: %v", err)
	}

	got := <-captured
	if got.eventID != "42" {
		t.Fatalf("event id = %q", got.eventID)
	}
	if string(got.body) != string(payload) {
		t.Fatalf("body = %s", got.body)
	}
	mac := hmac.New(sha256.New, []byte("top-secret"))
	mac.Write([]byte(got.timestamp + "."))
	mac.Write(payload)
	wantSig := hex.EncodeToString(mac.Sum(nil))
	if got.signature != wantSig {
		t.Fatalf("signature = %q, want %q", got.signature, wantSig)
	}
}

func TestPostNon2xxIsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	sender := &Sender{client: srv.Client()}
	err := sender.post(context.Background(),
		Endpoint{Tenant: "foodfast", URL: srv.URL, Secret: "secret"},
		Event{ID: 1, Payload: []byte(`{}`)})
	if err == nil || !strings.Contains(err.Error(), "500") {
		t.Fatalf("expected 500 error, got %v", err)
	}
}

func TestMockRejectsStaleEvents(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &Mock{}
	r := gin.New()
	r.POST("/mock-webhook/:tenantId", m.Receive)

	send := func(eventID int64, payoutID int) int {
		body := `{"payout_id":` + strconv.Itoa(payoutID) + `,"status":"SETTLED"}`
		req := httptest.NewRequest(http.MethodPost, "/mock-webhook/foodfast", strings.NewReader(body))
		req.Header.Set("X-PulsePay-Event-ID", strconv.FormatInt(eventID, 10))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w.Code
	}

	if code := send(10, 1); code != http.StatusOK {
		t.Fatalf("first delivery = %d", code)
	}
	if code := send(11, 1); code != http.StatusOK {
		t.Fatalf("newer delivery = %d", code)
	}
	if code := send(10, 1); code != http.StatusConflict {
		t.Fatalf("stale delivery = %d, want 409", code)
	}
	if code := send(11, 1); code != http.StatusOK {
		t.Fatalf("duplicate delivery = %d, want 200", code)
	}
}
