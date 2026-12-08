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
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/moov-io/ach"
	"github.com/moov-io/base/log"

	kitlog "github.com/go-kit/log"
	"github.com/stretchr/testify/require"
)

func TestBadInput__Responses(t *testing.T) {
	repo := NewRepositoryInMemory(testTTLDuration, log.NewNopLogger())
	svc := NewService(repo)
	router := MakeHTTPHandler(svc, repo, kitlog.NewNopLogger())

	bs, err := os.ReadFile(filepath.Join("..", "test", "testdata", "ppd-valid.json"))
	require.NoError(t, err)
	file, err := ach.FileFromJSON(bs)
	require.NoError(t, err)
	file.ID = "stored-file"
	require.NoError(t, repo.StoreFile(file))

	cases := []struct {
		name string
		path string
		body string
		want int
	}{
		// POST /segment
		{"segment empty json object", "/segment", `{}`, http.StatusBadRequest},
		{"segment empty body", "/segment", ``, http.StatusBadRequest},
		{"segment whitespace body", "/segment", " \n", http.StatusBadRequest},
		{"segment null file", "/segment", `{"file":null}`, http.StatusBadRequest},
		{"segment opts only", "/segment", `{"opts":{}}`, http.StatusBadRequest},
		{"segment json array", "/segment", `[]`, http.StatusBadRequest},
		{"segment json string", "/segment", `"text"`, http.StatusBadRequest},
		{"segment bad opts", "/segment", `{"opts":5}`, http.StatusBadRequest},
		{"segment bad validateOpts", "/segment", `{"validateOpts":5}`, http.StatusBadRequest},
		{"segment bad file", "/segment", `{"file":{"fileHeader":{}}}`, http.StatusBadRequest},
		{"segment not an ach file", "/segment", `not an ach file`, http.StatusBadRequest},
		{"segment file json without wrapper", "/segment", string(bs), http.StatusBadRequest},
		{"segment valid", "/segment", `{"file":` + string(bs) + `}`, http.StatusOK},

		// POST /merge
		{"merge empty body", "/merge", ``, http.StatusBadRequest},
		{"merge not json", "/merge", `nope`, http.StatusBadRequest},
		{"merge null file", "/merge", `{"files":[null]}`, http.StatusBadRequest},
		{"merge file ids", "/merge", `{"fileIDs":["stored-file"]}`, http.StatusOK},

		// POST /files/{fileID}/balance
		{"balance empty body", "/files/stored-file/balance", ``, http.StatusBadRequest},
		{"balance empty object", "/files/stored-file/balance", `{}`, http.StatusBadRequest},
		{"balance not json", "/files/stored-file/balance", `nope`, http.StatusBadRequest},
		{"balance missing account type", "/files/stored-file/balance", `{"routingNumber":"121042882","accountNumber":"123"}`, http.StatusBadRequest},
		{"balance unknown account type", "/files/stored-file/balance", `{"routingNumber":"121042882","accountNumber":"123","accountType":"other"}`, http.StatusBadRequest},
		{"balance valid", "/files/stored-file/balance", `{"routingNumber":"121042882","accountNumber":"123","accountType":"checking","description":"OFFSET"}`, http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest("POST", tc.path, strings.NewReader(tc.body))
			w := httptest.NewRecorder()

			require.NotPanics(t, func() {
				router.ServeHTTP(w, req)
			})
			require.Equal(t, tc.want, w.Code, w.Body.String())

			if tc.want >= 400 {
				var resp map[string]interface{}
				require.NoError(t, json.NewDecoder(w.Body).Decode(&resp))
				require.NotEmpty(t, resp["error"])
			}
		})
	}
}

func TestBadInput__SegmentErrorMessage(t *testing.T) {
	repo := NewRepositoryInMemory(testTTLDuration, log.NewNopLogger())
	router := MakeHTTPHandler(NewService(repo), repo, kitlog.NewNopLogger())

	req := httptest.NewRequest("POST", "/segment", strings.NewReader(`{}`))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	require.Equal(t, http.StatusBadRequest, w.Code)
	require.Contains(t, w.Body.String(), "missing file")
	require.Contains(t, w.Body.String(), "file field")
}

func TestBadInput__ServiceNilFile(t *testing.T) {
	svc := NewService(NewRepositoryInMemory(testTTLDuration, log.NewNopLogger()))

	_, _, err := svc.SegmentFile(nil, nil)
	require.ErrorIs(t, err, ErrMissingFile)

	_, err = svc.MergeFiles(nil, []*ach.File{nil}, nil)
	require.ErrorIs(t, err, ErrMissingFile)
}

func TestBadInput__CreateFileEndpointNilFile(t *testing.T) {
	repo := NewRepositoryInMemory(testTTLDuration, log.NewNopLogger())
	svc := NewService(repo)

	resp, err := createFileEndpoint(svc, repo, nil)(context.Background(), createFileRequest{})
	require.ErrorIs(t, err, ErrMissingFile)
	require.NotNil(t, resp)
}

func TestBadInput__SegmentBodyReadError(t *testing.T) {
	repo := NewRepositoryInMemory(testTTLDuration, log.NewNopLogger())
	router := MakeHTTPHandler(NewService(repo), repo, kitlog.NewNopLogger())

	req := httptest.NewRequest("POST", "/segment", io.NopCloser(iotest.ErrReader(io.ErrUnexpectedEOF)))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestBadInput__BalanceAccountTypeNotInError(t *testing.T) {
	repo := NewRepositoryInMemory(testTTLDuration, log.NewNopLogger())
	router := MakeHTTPHandler(NewService(repo), repo, kitlog.NewNopLogger())

	body := `{"routingNumber":"121042882","accountNumber":"123","accountType":"secret-value"}`
	req := httptest.NewRequest("POST", "/files/missing/balance", strings.NewReader(body))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	require.Equal(t, http.StatusBadRequest, w.Code)
	require.NotContains(t, w.Body.String(), "secret-value")
}
