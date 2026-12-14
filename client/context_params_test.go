package client

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestContextParams(t *testing.T) {
	const projectID = "ProjectCtx"
	const expectedPath = "/app/rest/projects/id:" + projectID + "/versionedSettings/contextParameters"

	t.Run("set context params: success", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPut || r.URL.Path != expectedPath {
				t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
			}
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Fatalf("failed reading request body: %v", err)
			}
			const wantBody = `{"versionedSettingsContextParameter":[{"name":"a","value":"1"},{"name":"b","value":"two"}]}`
			if string(body) != wantBody {
				t.Fatalf("body = %s, want %s", string(body), wantBody)
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(body)
		}))
		defer server.Close()

		httpClient := NewClient(server.URL, "token", "", "", 0)
		got, err := httpClient.SetContextParams(projectID, map[string]string{"b": "two", "a": "1"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := map[string]string{"a": "1", "b": "two"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})

	t.Run("set context params: 404 returns ErrNotFound", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		}))
		defer server.Close()

		httpClient := NewClient(server.URL, "token", "", "", 0)
		_, err := httpClient.SetContextParams(projectID, map[string]string{"a": "1"})
		if !errors.Is(err, ErrNotFound) {
			t.Fatalf("err = %v, want ErrNotFound", err)
		}
	})

	t.Run("set context params: 500 returns error", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("boom"))
		}))
		defer server.Close()

		httpClient := NewClient(server.URL, "token", "", "", 0)
		_, err := httpClient.SetContextParams(projectID, map[string]string{"a": "1"})
		if err == nil {
			t.Fatalf("expected error, got nil")
		}
	})

	t.Run("get context params: success", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.URL.Path != expectedPath {
				t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
			}
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(ContextParams{
				Params: nil,
			})
		}))
		defer server.Close()

		httpClient := NewClient(server.URL, "token", "", "", 0)
		got, err := httpClient.GetContextParams(projectID)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got == nil || len(got) != 0 {
			t.Fatalf("got %#v, want non-nil empty map", got)
		}
	})

	t.Run("get context params: 404 returns nil", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		}))
		defer server.Close()

		httpClient := NewClient(server.URL, "token", "", "", 0)
		got, err := httpClient.GetContextParams(projectID)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != nil {
			t.Fatalf("got %#v, want nil", got)
		}
	})

	t.Run("get context params: 500 returns error", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("boom"))
		}))
		defer server.Close()

		httpClient := NewClient(server.URL, "token", "", "", 0)
		_, err := httpClient.GetContextParams(projectID)
		if err == nil {
			t.Fatalf("expected error, got nil")
		}
	})
}
