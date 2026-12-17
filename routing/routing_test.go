package routing

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNewServer(t *testing.T) {
	server := NewServer()
	if server == nil {
		t.Fatal("NewServer() returned nil")
	}

	//get request

	req := httptest.NewRequest(http.MethodGet, "/v2/method", nil)

	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusOK {
		t.Errorf("expected status code %d, got %d", http.StatusOK, recorder.Code)
	}

	//post request

	body := strings.NewReader("{\"value1\":\"test\"}")

	req = httptest.NewRequest(http.MethodPost, "/v1/method", body)

	recorder = httptest.NewRecorder()
	server.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusOK {
		t.Errorf("expected status code %d, got %d", http.StatusOK, recorder.Code)
	}

	dec := json.NewDecoder(recorder.Result().Body)
	var response map[string]interface{}
	if err := dec.Decode(&response); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
}
