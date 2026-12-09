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

func newTestRouter() (http.Handler, Repository) {
	repo := NewRepositoryInMemory(testTTLDuration, log.NewNopLogger())
	return MakeHTTPHandler(NewService(repo), repo, kitlog.NewNopLogger()), repo
}

func TestBadRequest__InvalidBooleanQueryParameter(t *testing.T) {
	router, repo := newTestRouter()

	bs, err := os.ReadFile(filepath.Join("..", "test", "testdata", "ppd-valid.json"))
	require.NoError(t, err)
	file, err := ach.FileFromJSON(bs)
	require.NoError(t, err)
	file.ID = "stored"
	require.NoError(t, repo.StoreFile(file))

	cases := []struct {
		name   string
		method string
		path   string
		body   string
		want   int
	}{
		{"validate post bad boolean", "POST", "/files/stored/validate?skipAll=maybe", "", http.StatusBadRequest},
		{"validate get bad boolean", "GET", "/files/stored/validate?requireABAOrigin=maybe", "", http.StatusBadRequest},
		{"create bad boolean", "POST", "/files/create?skipAll=maybe", string(bs), http.StatusBadRequest},
		{"validate good boolean", "POST", "/files/stored/validate?skipAll=true", "", http.StatusOK},
		{"create good boolean", "POST", "/files/create?skipAll=true", string(bs), http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			require.Equal(t, tc.want, w.Code, w.Body.String())
			if tc.want == http.StatusBadRequest {
				require.Contains(t, w.Body.String(), "is an invalid boolean")
			}
		})
	}
}

func TestBadRequest__CreateBatchNoBatch(t *testing.T) {
	router, repo := newTestRouter()

	bs, err := os.ReadFile(filepath.Join("..", "test", "testdata", "ppd-valid.json"))
	require.NoError(t, err)
	file, err := ach.FileFromJSON(bs)
	require.NoError(t, err)
	file.ID = "stored"
	require.NoError(t, repo.StoreFile(file))

	for _, body := range []string{`{}`, ``, `null`, `[]`, `nope`, `[[]]`} {
		t.Run("body "+body, func(t *testing.T) {
			req := httptest.NewRequest("POST", "/files/stored/batches", strings.NewReader(body))
			w := httptest.NewRecorder()
			require.NotPanics(t, func() { router.ServeHTTP(w, req) })
			require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())

			var resp map[string]interface{}
			require.NoError(t, json.NewDecoder(w.Body).Decode(&resp))
			require.NotEmpty(t, resp["error"])
		})
	}
}

func TestBadRequest__CreateBatchBodyTooLarge(t *testing.T) {
	router, repo := newTestRouter()

	file := ach.NewFile()
	file.ID = "stored"
	require.NoError(t, repo.StoreFile(file))

	original := MaxBodySize()
	t.Cleanup(func() { SetMaxBodySize(original) })
	SetMaxBodySize(16)

	req := httptest.NewRequest("POST", "/files/stored/batches", strings.NewReader(strings.Repeat("a", 64)))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusRequestEntityTooLarge, w.Code, w.Body.String())
}
