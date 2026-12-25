package webhooks

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestMockModeGetAndSet(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	RegisterRoutes(r, &Handler{}, &Mock{})

	getMode := func(tenant string) string {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/mock-webhook/"+tenant+"/mode", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("GET mode status = %d, want 200", w.Code)
		}
		var res struct {
			Success bool `json:"success"`
			Data    struct {
				Mode string `json:"mode"`
			} `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if !res.Success {
			t.Fatalf("success = false: %s", w.Body.String())
		}
		return res.Data.Mode
	}

	if got := getMode("foodfast"); got != mockModeOK {
		t.Fatalf("default mode = %q, want %q", got, mockModeOK)
	}

	putMode := func(tenant, mode string) int {
		t.Helper()
		req := httptest.NewRequest(http.MethodPut, "/mock-webhook/"+tenant+"/mode",
			strings.NewReader(`{"mode":"`+mode+`"}`))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w.Code
	}

	if code := putMode("foodfast", mockModeError); code != http.StatusOK {
		t.Fatalf("PUT mode status = %d, want 200", code)
	}
	if got := getMode("foodfast"); got != mockModeError {
		t.Fatalf("foodfast mode = %q, want %q", got, mockModeError)
	}
	if got := getMode("shopkart"); got != mockModeOK {
		t.Fatalf("shopkart mode = %q, want independent %q", got, mockModeOK)
	}
	if code := putMode("foodfast", "invalid"); code != http.StatusBadRequest {
		t.Fatalf("invalid PUT mode status = %d, want 400", code)
	}
}
