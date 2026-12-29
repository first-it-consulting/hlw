package models

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFetchModels_Success(t *testing.T) {
	// Create test server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		response := ModelList{
			Models: []Model{
				{ID: "claude-3-opus", Name: "Claude 3 Opus", DisplayName: "Claude 3 Opus (Preview)"},
				{ID: "claude-3-sonnet", Name: "Claude 3 Sonnet", DisplayName: "Claude 3 Sonnet"},
			},
		}
		json.NewEncoder(w).Encode(response)
	}))
	defer server.Close()

	modelList, err := FetchModels(server.URL, nil)
	if err != nil {
		t.Fatalf("Expected no error, got: %v", err)
	}

	if len(modelList.Models) != 2 {
		t.Errorf("Expected 2 models, got: %d", len(modelList.Models))
	}

	if modelList.Models[0].ID != "claude-3-opus" {
		t.Errorf("Expected first model 'claude-3-opus', got: %s", modelList.Models[0].ID)
	}
}

func TestFetchModels_InvalidURL(t *testing.T) {
	_, err := FetchModels("http://invalid-url-that-does-not-exist.example.com/models", nil)
	if err == nil {
		t.Fatal("Expected error for invalid URL")
	}
}

func TestFetchModels_ServerError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error": "Internal Server Error"}`))
	}))
	defer server.Close()

	_, err := FetchModels(server.URL, nil)
	if err == nil {
		t.Fatal("Expected error for server error")
	}
}

func TestFetchModels_InvalidJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{invalid json`))
	}))
	defer server.Close()

	_, err := FetchModels(server.URL, nil)
	if err == nil {
		t.Fatal("Expected error for invalid JSON")
	}
}

func TestFind(t *testing.T) {
	list := []Model{{ID: "a", MaxModelLen: 100}, {ID: "b"}}
	if m, ok := Find(list, "a"); !ok || m.ContextWindow() != 100 {
		t.Errorf("Find(a) = %+v, %v; want the full model", m, ok)
	}
	if _, ok := Find(list, "missing"); ok {
		t.Error("Find should not match an unknown id")
	}
	if _, ok := Find(nil, "a"); ok {
		t.Error("Find on an empty list should not match")
	}
}

func TestUnreachable(t *testing.T) {
	// Grab a free port, then close it so nothing listens there.
	server := httptest.NewServer(http.NotFoundHandler())
	closedURL := server.URL
	server.Close()
	_, err := FetchModels(closedURL+"/v1/models", nil)
	if !Unreachable(err) {
		t.Errorf("connection refused should be unreachable, got %v", err)
	}

	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusUnauthorized)
	}))
	defer server.Close()
	_, err = FetchModels(server.URL, nil)
	if Unreachable(err) {
		t.Errorf("401 means the endpoint answered, got unreachable for %v", err)
	}
	var se *StatusError
	if !errors.As(err, &se) || se.Code != http.StatusUnauthorized {
		t.Errorf("expected StatusError 401, got %v", err)
	}

	if Unreachable(nil) {
		t.Error("nil error is not unreachable")
	}
}

func TestModelListToleratesUnexpectedAlias(t *testing.T) {
	var list ModelList
	data := `{"data":[{"id":"a","alias":["x","y"]},{"id":"b","alias":null},{"id":"org/c","alias":"short"}]}`
	if err := json.Unmarshal([]byte(data), &list); err != nil {
		t.Fatalf("an odd alias must not break the list: %v", err)
	}
	var labels []string
	for _, m := range list.Models {
		labels = append(labels, m.PickerLabel())
	}
	if got := strings.Join(labels, "|"); got != "a|b|short (org)" {
		t.Errorf("labels = %s", got)
	}
}
