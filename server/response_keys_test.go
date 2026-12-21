// Licensed to The Moov Authors under one or more contributor
// license agreements. See the NOTICE file distributed with
// this work for additional information regarding copyright
// ownership. The Moov Authors licenses this file to you under
// the Apache License, Version 2.0 (the "License"); you may
// not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing,
// software distributed under the License is distributed on an
// "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
// KIND, either express or implied.  See the License for the
// specific language governing permissions and limitations
// under the License.

package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/moov-io/ach"
	"github.com/moov-io/base/log"

	kitlog "github.com/go-kit/log"
	"github.com/stretchr/testify/require"
)

func decodeKeys(t *testing.T, w *httptest.ResponseRecorder) map[string]json.RawMessage {
	t.Helper()

	var out map[string]json.RawMessage
	require.NoError(t, json.NewDecoder(w.Body).Decode(&out))
	return out
}

func TestResponseKeys__CreateFileInvalid(t *testing.T) {
	repo := NewRepositoryInMemory(testTTLDuration, log.NewNopLogger())
	router := MakeHTTPHandler(NewService(repo), repo, kitlog.NewNopLogger())

	// A File that fails validation is stored and the response has its ID.
	body := `{"id":"invalid-file","fileHeader":{"immediateDestination":"x","immediateOrigin":"y"}}`
	req := httptest.NewRequest("POST", "/files/create", strings.NewReader(body))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	require.Equal(t, http.StatusBadRequest, w.Code)
	keys := decodeKeys(t, w)

	// keys of the success response
	require.Contains(t, keys, "id")
	require.Contains(t, keys, "file")
	require.Contains(t, keys, "error")

	// older keys stay for existing clients
	require.Contains(t, keys, "ID")
	require.Contains(t, keys, "File")
	require.JSONEq(t, string(keys["ID"]), string(keys["id"]))
	require.JSONEq(t, string(keys["File"]), string(keys["file"]))

	var id string
	require.NoError(t, json.Unmarshal(keys["id"], &id))
	require.Equal(t, "invalid-file", id)

	// the invalid File is kept
	_, err := repo.FindFile("invalid-file")
	require.NoError(t, err)
}

func TestResponseKeys__CreateFileSuccess(t *testing.T) {
	repo := NewRepositoryInMemory(testTTLDuration, log.NewNopLogger())
	router := MakeHTTPHandler(NewService(repo), repo, kitlog.NewNopLogger())

	bs, err := os.ReadFile(filepath.Join("..", "test", "testdata", "ppd-valid.json"))
	require.NoError(t, err)

	req := httptest.NewRequest("POST", "/files/create", strings.NewReader(string(bs)))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	keys := decodeKeys(t, w)
	require.Contains(t, keys, "id")
	require.Contains(t, keys, "file")
	require.NotContains(t, keys, "ID")
	require.NotContains(t, keys, "File")
}

func TestResponseKeys__NotFound(t *testing.T) {
	repo := NewRepositoryInMemory(testTTLDuration, log.NewNopLogger())
	router := MakeHTTPHandler(NewService(repo), repo, kitlog.NewNopLogger())

	req := httptest.NewRequest("GET", "/files/missing", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	require.Equal(t, http.StatusNotFound, w.Code)
	keys := decodeKeys(t, w)
	require.Contains(t, keys, "error")
	require.Contains(t, keys, "file")
	require.Contains(t, keys, "File")
}

func TestResponseKeys__DeleteFile(t *testing.T) {
	repo := NewRepositoryInMemory(testTTLDuration, log.NewNopLogger())
	router := MakeHTTPHandler(NewService(repo), repo, kitlog.NewNopLogger())

	f := ach.NewFile()
	f.ID = "to-delete"
	require.NoError(t, repo.StoreFile(f))

	req := httptest.NewRequest("DELETE", "/files/to-delete", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	require.JSONEq(t, `{"err":null,"error":null}`, w.Body.String())
}

func TestResponseKeys__DeleteFileResponseError(t *testing.T) {
	bs, err := json.Marshal(deleteFileResponse{Err: ErrNotFound})
	require.NoError(t, err)
	require.JSONEq(t, `{"err":"not found","error":"not found"}`, string(bs))
}

func TestResponseKeys__CreateFileExistingIDAndInvalid(t *testing.T) {
	repo := NewRepositoryInMemory(testTTLDuration, log.NewNopLogger())
	router := MakeHTTPHandler(NewService(repo), repo, kitlog.NewNopLogger())

	f := ach.NewFile()
	f.ID = "existing"
	require.NoError(t, repo.StoreFile(f))

	// The new file is not valid and its ID exists. The server does not store it.
	body := `{"id":"existing","fileHeader":{"immediateDestination":"x"}}`
	req := httptest.NewRequest("POST", "/files/create", strings.NewReader(body))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	require.Equal(t, http.StatusBadRequest, w.Code)
	keys := decodeKeys(t, w)

	var msg string
	require.NoError(t, json.Unmarshal(keys["error"], &msg))
	require.Equal(t, ErrAlreadyExists.Error(), msg)

	stored, err := repo.FindFile("existing")
	require.NoError(t, err)
	require.Same(t, f, stored)
}

func TestResponseKeys__DeleteFileErrorEncoding(t *testing.T) {
	w := httptest.NewRecorder()
	require.NoError(t, encodeResponse(context.Background(), w, deleteFileResponse{Err: ErrNotFound}))

	require.Equal(t, http.StatusNotFound, w.Code)
	require.JSONEq(t, `{"err":"not found","error":"not found"}`, w.Body.String())
}

func TestResponseKeys__WrappedResponses(t *testing.T) {
	repo := NewRepositoryInMemory(testTTLDuration, log.NewNopLogger())
	router := MakeHTTPHandler(NewService(repo), repo, kitlog.NewNopLogger())

	bs, err := os.ReadFile(filepath.Join("..", "test", "testdata", "ppd-valid.json"))
	require.NoError(t, err)

	req := httptest.NewRequest("POST", "/files/create", strings.NewReader(string(bs)))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	var created struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &created))
	require.NotEmpty(t, created.ID)

	req = httptest.NewRequest("GET", "/files/"+created.ID+"/batches", nil)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	var batches struct {
		Batches []struct {
			BatchHeader struct {
				ID string `json:"id"`
			}
		}
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &batches))
	require.Len(t, batches.Batches, 1)
	batchID := batches.Batches[0].BatchHeader.ID
	require.NotEmpty(t, batchID)

	// These responses are JSON objects with the list or item under a key,
	// and an "error" key. openapi.yaml describes the same shape.
	cases := []struct {
		path string
		key  string
	}{
		{"/files", "files"},
		{"/files/" + created.ID, "file"},
		{"/files/" + created.ID + "/batches", "batches"},
		{"/files/" + created.ID + "/batches/" + batchID, "batch"},
		{"/files/" + created.ID + "/build", "file"},
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			req := httptest.NewRequest("GET", tc.path, nil)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			require.Equal(t, http.StatusOK, w.Code)
			keys := decodeKeys(t, w)
			require.Contains(t, keys, tc.key)
			require.Contains(t, keys, "error")
			require.Len(t, keys, 2)
		})
	}
}

func TestResponseKeys__MergeFilesEmpty(t *testing.T) {
	repo := NewRepositoryInMemory(testTTLDuration, log.NewNopLogger())
	router := MakeHTTPHandler(NewService(repo), repo, kitlog.NewNopLogger())

	// A merge with no Files returns "files": null.
	req := httptest.NewRequest("POST", "/merge", strings.NewReader(`{}`))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	require.JSONEq(t, `{"files":null,"error":null}`, w.Body.String())
}

func TestResponseKeys__MergeFiles(t *testing.T) {
	repo := NewRepositoryInMemory(testTTLDuration, log.NewNopLogger())
	router := MakeHTTPHandler(NewService(repo), repo, kitlog.NewNopLogger())

	bs, err := os.ReadFile(filepath.Join("..", "test", "testdata", "ppd-valid.json"))
	require.NoError(t, err)

	req := httptest.NewRequest("POST", "/files/create", strings.NewReader(string(bs)))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	var created struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &created))

	// The merge response is an object with "files" and "error".
	req = httptest.NewRequest("POST", "/merge", strings.NewReader(`{"fileIDs":["`+created.ID+`"]}`))
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	keys := decodeKeys(t, w)
	require.Contains(t, keys, "files")
	require.Contains(t, keys, "error")
	require.Len(t, keys, 2)
}
