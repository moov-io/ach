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
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/moov-io/ach"
	"github.com/moov-io/base"
	"github.com/moov-io/base/log"

	httptransport "github.com/go-kit/kit/transport/http"
	kitlog "github.com/go-kit/log"
	"github.com/gorilla/mux"
	"github.com/stretchr/testify/require"
)

func TestFiles__decodeCreateFileRequest(t *testing.T) {
	f := ach.NewFile()
	f.ID = "foo"
	f.Header = *mockFileHeader()
	batch := mockBatchWEB(t)
	batch.Entries[0].TraceNumber = "121042880000007"
	f.AddBatch(batch)

	// Setup our persistence
	repo := NewRepositoryInMemory(testTTLDuration, log.NewNopLogger())
	svc := NewService(repo)

	var body bytes.Buffer
	err := json.NewEncoder(&body).Encode(f)
	require.NoError(t, err)

	req := httptest.NewRequest("POST", "/files/create", &body)
	req.Header.Set("x-request-id", "test")
	req.Header.Set("content-type", "application/json")

	// setup our HTTP handler
	handler := MakeHTTPHandler(svc, repo, kitlog.NewNopLogger())

	// execute our HTTP request
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	w.Flush()

	if w.Code != http.StatusOK {
		t.Errorf("bogus HTTP status code: %d: %s", w.Code, w.Body.String())
	}

	var resp createFileResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatal(err)
	}
	if resp.ID == "" || resp.Err != nil {
		t.Errorf("id=%q error=%v", resp.ID, resp.Err)
	}
	require.Equal(t, "foo", f.ID)
	require.NotNil(t, resp.File)
	require.Equal(t, "foo", resp.File.ID)

	// Check stored file state
	got, _ := svc.GetFile(f.ID)
	if got.Batches[0].ID() != batch.ID() {
		t.Fatalf("batch ID: got %v, want %v", got.Batches[0].ID(), batch.ID())
	}
	require.Len(t, got.Batches, 1)

	entries := got.Batches[0].GetEntries()
	require.Len(t, entries, 1)
	require.Equal(t, "121042880000007", entries[0].TraceNumber)
}

func TestFiles__createFileEndpoint(t *testing.T) {
	repo := NewRepositoryInMemory(testTTLDuration, nil)
	svc := NewService(repo)

	body := strings.NewReader(`{"random":"json"}`)

	resp, err := createFileEndpoint(svc, repo, nil)(context.TODO(), body)
	r, ok := resp.(createFileResponse)
	if !ok {
		t.Errorf("got %#v", resp)
	}
	if err == nil || r.Err == nil {
		t.Errorf("expected error: err=%v resp.Err=%v", err, r.Err)
	}
}

func TestFiles__CreateFileNacha(t *testing.T) {
	repo := NewRepositoryInMemory(testTTLDuration, log.NewNopLogger())
	svc := NewService(repo)

	fd, err := os.Open(filepath.Join("..", "test", "testdata", "ppd-debit.ach"))
	require.NoError(t, err)
	defer fd.Close()

	fileID := base.ID()
	req := httptest.NewRequest("POST", "/files/"+fileID, fd)
	req.Header.Set("content-type", "text/html")

	handler := MakeHTTPHandler(svc, repo, kitlog.NewNopLogger())

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)

	var resp createFileResponse
	err = json.NewDecoder(w.Body).Decode(&resp)
	require.NoError(t, err)
	require.Equal(t, fileID, resp.ID)
	require.NotNil(t, resp.File)
	require.Equal(t, fileID, resp.File.ID)

	got, _ := svc.GetFile(fileID)
	require.Len(t, got.Batches, 1)

	entries := got.Batches[0].GetEntries()
	require.Len(t, entries, 1)
	require.Equal(t, "121042880000001", entries[0].TraceNumber)
}

func TestFiles_CreateWithOffset(t *testing.T) {
	repo := NewRepositoryInMemory(testTTLDuration, log.NewNopLogger())
	svc := NewService(repo)

	fd, err := os.Open(filepath.Join("..", "test", "testdata", "ppd-with-offset.json"))
	require.NoError(t, err)
	defer fd.Close()

	fileID := base.ID()
	req := httptest.NewRequest("POST", "/files/"+fileID, fd)
	req.Header.Set("content-type", "application/json")

	handler := MakeHTTPHandler(svc, repo, kitlog.NewNopLogger())

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	var resp createFileResponse
	err = json.NewDecoder(w.Body).Decode(&resp)
	require.NoError(t, err)
	require.Len(t, resp.File.Batches, 1)

	b, ok := resp.File.Batches[0].(*ach.BatchPPD)
	require.True(t, ok)

	entries := b.GetEntries()
	require.Len(t, entries, 2)
	require.Equal(t, "088888880123459", entries[0].TraceNumber)
	require.Equal(t, "088888880123460", entries[1].TraceNumber)

	offset := reflect.ValueOf(b).Elem().FieldByName("offset")
	expected := `&ach.Offset{RoutingNumber:"987654320", AccountNumber:"123123123", AccountType:"checking", Description:"OFFSET"}`
	require.Equal(t, expected, fmt.Sprintf("%#v", offset))
}

func TestFiles__CustomJsonValidation(t *testing.T) {
	repo := NewRepositoryInMemory(testTTLDuration, nil)
	svc := NewService(repo)

	body, err := os.Open(filepath.Join("..", "test", "testdata", "json-bypass-origin-and-destination.json"))
	require.NoError(t, err)

	req := httptest.NewRequest("POST", "/files/create?bypassDestination=true&bypassOrigin=true", body)
	req.Header.Set("content-type", "application/json")

	// setup our HTTP handler
	handler := MakeHTTPHandler(svc, repo, kitlog.NewNopLogger())

	// execute our HTTP request
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	w.Flush()

	require.Equal(t, http.StatusOK, w.Code)

	var resp createFileResponse
	err = json.NewDecoder(w.Body).Decode(&resp)

	require.NoError(t, err)
	require.Equal(t, "adam-01", resp.ID)
	require.NotNil(t, resp.File)
	require.NoError(t, resp.Err)
}

func TestFiles__decodeCreateFileRequest__validateOpts(t *testing.T) {
	f := ach.NewFile()
	f.ID = "foo"
	f.Header = *mockFileHeader()
	f.AddBatch(mockBatchWEB(t))

	var body bytes.Buffer
	if err := json.NewEncoder(&body).Encode(f); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		query  string
		expect ach.ValidateOpts
	}{
		{
			query: "?skipAll=true",
			expect: ach.ValidateOpts{
				SkipAll: true,
			},
		},
		{
			query: "?bypassCompanyIdentificationMatch=true",
			expect: ach.ValidateOpts{
				BypassCompanyIdentificationMatch: true,
			},
		},
		{
			query: "?bypassOrigin=true&requireABAOrigin=true",
			expect: ach.ValidateOpts{
				RequireABAOrigin:       true,
				BypassOriginValidation: true,
			},
		},
		{
			query: "?bypassDestination=1&requireABAOrigin=0",
			expect: ach.ValidateOpts{
				BypassDestinationValidation: true,
			},
		},
		{
			query: "?requireABAOrigin=TRUE&bypassOrigin=true&bypassDestination=1",
			expect: ach.ValidateOpts{
				RequireABAOrigin:            true,
				BypassOriginValidation:      true,
				BypassDestinationValidation: true,
			},
		},
		{
			query: "?requireABAOrigin=false&bypassOrigin=true&bypassDestination=true",
			expect: ach.ValidateOpts{
				RequireABAOrigin:            false,
				BypassOriginValidation:      true,
				BypassDestinationValidation: true,
			},
		},
		{
			query: "?customTraceNumbers=true",
			expect: ach.ValidateOpts{
				CustomTraceNumbers: true,
			},
		},
		{
			query: "?allowMissingFileHeader=true&allowMissingFileControl=true",
			expect: ach.ValidateOpts{
				AllowMissingFileHeader:  true,
				AllowMissingFileControl: true,
			},
		},
		{
			query: "?unorderedBatchNumbers=true",
			expect: ach.ValidateOpts{
				AllowUnorderedBatchNumbers: true,
			},
		},
		{
			query: "?allowInvalidCheckDigit=true",
			expect: ach.ValidateOpts{
				AllowInvalidCheckDigit: true,
			},
		},
		{
			query: "?preserveSpaces=true",
			expect: ach.ValidateOpts{
				PreserveSpaces: true,
			},
		},
		{
			query: "?allowInvalidAmounts=true",
			expect: ach.ValidateOpts{
				AllowInvalidAmounts: true,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.query, func(t *testing.T) {
			httpRequest := httptest.NewRequest("POST", "/files/create"+tc.query, &body)
			httpRequest.Header.Set("x-request-id", "test")

			decodedReq, err := decodeCreateFileRequest(context.TODO(), httpRequest)
			if err != nil {
				t.Fatal(err)
			}
			req, ok := decodedReq.(createFileRequest)
			require.True(t, ok)
			if !reflect.DeepEqual(tc.expect, *req.validateOpts) {
				t.Fatalf("validateOpts: want %v, got %v", tc.expect, *req.validateOpts)
			}
		})
	}
}

func TestFiles__getFilesEndpoint(t *testing.T) {
	repo := NewRepositoryInMemory(testTTLDuration, nil)
	svc := NewService(repo)

	f := ach.NewFile()
	f.ID = "foo"
	f.Header = *mockFileHeader()
	f.AddBatch(mockBatchWEB(t))
	if err := repo.StoreFile(f); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest("GET", "/files", nil)
	req.Header.Set("x-request-id", "test")
	req.Header.Set("content-type", "application/json")

	// setup our HTTP handler
	handler := MakeHTTPHandler(svc, repo, kitlog.NewNopLogger())

	// execute our HTTP request
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	w.Flush()

	if w.Code != http.StatusOK {
		t.Errorf("bogus HTTP status code: %d: %s", w.Code, w.Body.String())
	}

	// sad path
	body := strings.NewReader(`{"random":"json"}`)
	resp, err := getFilesEndpoint(svc)(context.TODO(), body)
	_, ok := resp.(getFilesResponse)
	if !ok || err != nil {
		t.Errorf("got %#v : err=%v", resp, err)
	}
}

func TestFiles__getFileEndpoint(t *testing.T) {
	repo := NewRepositoryInMemory(testTTLDuration, nil)
	svc := NewService(repo)

	f := ach.NewFile()
	f.ID = "foo"
	f.Header = *mockFileHeader()
	f.AddBatch(mockBatchWEB(t))
	if err := repo.StoreFile(f); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest("GET", "/files/foo", nil)
	req.Header.Set("x-request-id", "test")
	req.Header.Set("content-type", "application/json")

	// setup our HTTP handler
	handler := MakeHTTPHandler(svc, repo, kitlog.NewNopLogger())

	// execute our HTTP request
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	w.Flush()

	if w.Code != http.StatusOK {
		t.Errorf("bogus HTTP status code: %d: %s", w.Code, w.Body.String())
	}

	// sad path
	body := strings.NewReader(`{"random":"json"}`)
	resp, err := getFileEndpoint(svc, nil)(context.TODO(), body)
	r, ok := resp.(getFileResponse)
	if !ok {
		t.Errorf("got %#v", resp)
	}
	if err == nil || r.Err == nil {
		t.Errorf("expected error: err=%v resp.Err=%v", err, r.Err)
	}
}

func TestFiles__buildFileEndpoint(t *testing.T) {
	repo := NewRepositoryInMemory(testTTLDuration, nil)
	svc := NewService(repo)

	f := ach.NewFile()
	f.ID = "foo"
	f.Header = *mockFileHeader()
	batch := mockBatchWEB(t)
	batch.Entries[0].TraceNumber = "121042880000007"
	f.AddBatch(batch)

	if err := repo.StoreFile(f); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest("GET", "/files/foo/build", nil)
	req.Header.Set("x-request-id", "test")
	req.Header.Set("content-type", "application/json")

	// setup our HTTP handler
	handler := MakeHTTPHandler(svc, repo, kitlog.NewNopLogger())

	// execute our HTTP request
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	w.Flush()

	require.Equal(t, http.StatusOK, w.Code)

	var response struct {
		File  ach.File `json:"file"`
		Error error    `json:"error"`
	}
	err := json.NewDecoder(w.Body).Decode(&response)
	require.NoError(t, err)

	require.Len(t, response.File.Batches, 1)

	entries := response.File.Batches[0].GetEntries()
	require.Len(t, entries, 1)
	require.Equal(t, "121042880000007", entries[0].TraceNumber)
}

func TestFiles__getFileContentsEndpoint(t *testing.T) {
	repo := NewRepositoryInMemory(testTTLDuration, nil)
	svc := NewService(repo)

	f := ach.NewFile()
	f.ID = "foo3"
	f.Header = *mockFileHeader()
	batch := mockBatchWEB(t)
	batch.Entries[0].TraceNumber = "121042880000007"
	require.NoError(t, batch.Create())

	f.AddBatch(batch)
	require.NoError(t, f.Create())

	if err := repo.StoreFile(f); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest("GET", "/files/foo3/contents", nil)
	req.Header.Set("x-request-id", "test")

	// setup our HTTP handler
	handler := MakeHTTPHandler(svc, repo, kitlog.NewLogfmtLogger(os.Stdout))

	// execute our HTTP request
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	w.Flush()

	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "text/plain", w.Header().Get("content-type"))

	require.Contains(t, w.Body.String(), "121042880000007")

	// sad path
	body := strings.NewReader(`{"random":"json"}`)
	resp, err := getFileContentsEndpoint(svc, nil)(context.TODO(), body)
	_, ok := resp.(getFileContentsResponse)
	if !ok {
		t.Errorf("got %#v", resp)
	}
	if err == nil {
		t.Errorf("expected error: err=%v", err)
	}
}

func TestFiles__validateFileEndpoint(t *testing.T) {
	logger := log.NewNopLogger()
	repo := NewRepositoryInMemory(testTTLDuration, logger)
	svc := NewService(repo)

	rawBody := `{"random":"json"}`

	resp, err := validateFileEndpoint(svc, logger)(context.TODO(), strings.NewReader(rawBody))
	r, ok := resp.(validateFileResponse)
	if !ok {
		t.Errorf("got %#v", resp)
	}
	if err == nil || r.Err == nil {
		t.Errorf("expected error: err=%v resp.Err=%v", err, r.Err)
	}

	// write an ACH file into repository
	fd, err := os.Open(filepath.Join("..", "test", "testdata", "ppd-valid.json"))
	if fd == nil {
		t.Fatalf("empty ACH file: %v", err)
	}
	defer fd.Close()
	bs, _ := io.ReadAll(fd)
	file, _ := ach.FileFromJSON(bs)
	file.Header.ImmediateDestination = "" // invalid routing number
	repo.StoreFile(file)

	// test status code
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", fmt.Sprintf("/files/%s/validate", file.ID), strings.NewReader(rawBody))

	router := mux.NewRouter()
	router.Methods("GET").Path("/files/{id}/validate").Handler(
		httptransport.NewServer(validateFileEndpoint(svc, logger), decodeValidateFileRequest, encodeResponse),
	)

	req.Header.Set("Origin", "https://moov.io")
	req.Header.Set("X-Request-Id", "55555")
	router.ServeHTTP(w, req)
	w.Flush()

	if w.Code != http.StatusBadRequest {
		t.Errorf("bogus HTTP status: %d", w.Code)
	}
	if !strings.HasPrefix(w.Body.String(), `{"error":"invalid ACH file: ImmediateDestination`) {
		t.Errorf("unknown error: %v\n%v", err, w.Body.String())
	}
}

func TestFiles__validateFileEndpoint_ValidateTotals(t *testing.T) {
	logger := log.NewNopLogger()
	repo := NewRepositoryInMemory(testTTLDuration, logger)
	svc := NewService(repo)

	raw, err := os.ReadFile(filepath.Join("..", "test", "testdata", "ppd-debit.ach"))
	require.NoError(t, err)

	// storeRaw reads a raw Nacha file without validation, so the stored control
	// records are kept as they were in the file, and stores it under id.
	storeRaw := func(t *testing.T, id, contents string) {
		t.Helper()

		r := ach.NewReader(strings.NewReader(contents))
		r.SetValidation(&ach.ValidateOpts{SkipAll: true})
		file, err := r.Read()
		require.NoError(t, err)

		file.ID = id
		require.NoError(t, repo.StoreFile(&file))
	}

	balanced := string(raw)
	// FileControl BatchCount is 2, but the file has one batch.
	wrongBatchCount := strings.Replace(balanced, "\n9000001000001", "\n9000002000001", 1)
	// The entry amount no longer matches the BatchControl debit total.
	wrongEntryAmount := strings.Replace(balanced, "12345678         0100000000", "12345678         0100000001", 1)
	require.NotEqual(t, balanced, wrongBatchCount)
	require.NotEqual(t, balanced, wrongEntryAmount)

	storeRaw(t, "balanced", balanced)
	storeRaw(t, "wrong-batch-count", wrongBatchCount)
	storeRaw(t, "wrong-entry-amount", wrongEntryAmount)

	router := mux.NewRouter()
	router.Methods("GET", "POST").Path("/files/{id}/validate").Handler(
		httptransport.NewServer(validateFileEndpoint(svc, logger), decodeValidateFileRequest, encodeResponse, httptransport.ServerErrorEncoder(encodeError)),
	)

	cases := []struct {
		name         string
		method       string
		fileID       string
		query        string
		expectedCode int
		expectedBody string
	}{
		{
			name:         "balanced file passes totals with skipAll",
			fileID:       "balanced",
			query:        "skipAll=true&validateTotals=true",
			expectedCode: http.StatusOK,
		},
		{
			name:         "skipAll alone does not check totals",
			fileID:       "wrong-batch-count",
			query:        "skipAll=true",
			expectedCode: http.StatusOK,
		},
		{
			name:         "validateTotals=false does not check totals",
			fileID:       "wrong-batch-count",
			query:        "skipAll=true&validateTotals=false",
			expectedCode: http.StatusOK,
		},
		{
			name:         "wrong file BatchCount fails with skipAll",
			fileID:       "wrong-batch-count",
			query:        "skipAll=true&validateTotals=true",
			expectedCode: http.StatusBadRequest,
			expectedBody: "BatchCount calculated 1 is out-of-balance with file control 2",
		},
		{
			name:         "wrong batch debit total fails with skipAll",
			fileID:       "wrong-entry-amount",
			query:        "skipAll=true&validateTotals=true",
			expectedCode: http.StatusBadRequest,
			expectedBody: "calculated 100000001 is out-of-balance with batch control 100000000",
		},
		{
			name:         "invalid boolean returns 400",
			fileID:       "balanced",
			query:        "validateTotals=maybe",
			expectedCode: http.StatusBadRequest,
			expectedBody: "validateTotals is an invalid boolean",
		},
		{
			name:         "POST validateTotals=true fails a wrong file with skipAll",
			method:       "POST",
			fileID:       "wrong-batch-count",
			query:        "skipAll=true&validateTotals=true",
			expectedCode: http.StatusBadRequest,
			expectedBody: "BatchCount calculated 1 is out-of-balance with file control 2",
		},
		{
			name:         "POST invalid boolean returns 400",
			method:       "POST",
			fileID:       "balanced",
			query:        "validateTotals=maybe",
			expectedCode: http.StatusBadRequest,
			expectedBody: "validateTotals is an invalid boolean",
		},
		{
			name:         "empty validateTotals does not check totals",
			fileID:       "wrong-batch-count",
			query:        "skipAll=true&validateTotals=",
			expectedCode: http.StatusOK,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			method := tc.method
			if method == "" {
				method = "GET"
			}
			req := httptest.NewRequest(method, fmt.Sprintf("/files/%s/validate?%s", tc.fileID, tc.query), nil)
			router.ServeHTTP(w, req)
			w.Flush()

			require.Equal(t, tc.expectedCode, w.Code, w.Body.String())
			if tc.expectedBody != "" {
				require.Contains(t, w.Body.String(), tc.expectedBody)
			}
		})
	}
}

func TestFiles__ValidateOpts(t *testing.T) {
	logger := log.NewNopLogger()
	repo := NewRepositoryInMemory(testTTLDuration, logger)
	svc := NewService(repo)

	// Write file into storage
	fd, err := os.Open(filepath.Join("..", "test", "testdata", "ppd-valid.json"))
	if fd == nil {
		t.Fatalf("empty ACH file: %v", err)
	}
	defer fd.Close()

	bs, _ := io.ReadAll(fd)
	file, _ := ach.FileFromJSON(bs)
	file.Header.ImmediateOrigin = "123456789" // invalid routing number
	repo.StoreFile(file)

	// validate, expect failure
	w := httptest.NewRecorder()
	body := strings.NewReader(`{"requireABAOrigin": true}`)
	req := httptest.NewRequest("POST", fmt.Sprintf("/files/%s/validate", file.ID), body)

	router := mux.NewRouter()
	router.Methods("POST").Path("/files/{id}/validate").Handler(
		httptransport.NewServer(validateFileEndpoint(svc, logger), decodeValidateFileRequest, encodeResponse),
	)

	req.Header.Set("X-Request-Id", "55555")
	router.ServeHTTP(w, req)
	w.Flush()

	if w.Code != http.StatusBadRequest {
		t.Errorf("bogus HTTP status: %d", w.Code)
	}

	// correct file
	file.Header.ImmediateOrigin = "987654320" // routing number
	repo.StoreFile(file)

	// retry, but with different ValidateOpts
	w = httptest.NewRecorder()
	body = strings.NewReader(`{"requireABAOrigin": true}`)
	req = httptest.NewRequest("POST", fmt.Sprintf("/files/%s/validate", file.ID), body)
	router.ServeHTTP(w, req)
	w.Flush()

	if w.Code != http.StatusOK {
		t.Errorf("bogus HTTP status: %d: %s", w.Code, w.Body.String())
	}
}

func TestFilesErr__balanceFileEndpoint(t *testing.T) {
	repo := NewRepositoryInMemory(testTTLDuration, nil)
	svc := NewService(repo)

	resp, err := balanceFileEndpoint(svc, repo, log.NewNopLogger())(context.TODO(), nil)
	r, ok := resp.(balanceFileResponse)
	if !ok {
		t.Errorf("got %#v", resp)
	}
	if err == nil || r.Err == nil {
		t.Errorf("expected error: err=%v resp.Err=%v", err, r.Err)
	}
}

func TestFiles__balanceFileEndpoint(t *testing.T) {
	logger := log.NewNopLogger()
	repo := NewRepositoryInMemory(testTTLDuration, logger)
	svc := NewService(repo)
	router := MakeHTTPHandler(svc, repo, kitlog.NewNopLogger())

	// write an ACH file into the repository
	fd, err := os.Open(filepath.Join("..", "test", "testdata", "ppd-mixedDebitCredit-valid.json"))
	if err != nil {
		t.Fatalf("empty ACH file: %v", err)
	}
	defer fd.Close()

	bs, _ := io.ReadAll(fd)
	file, _ := ach.FileFromJSON(bs)
	repo.StoreFile(file)

	w := httptest.NewRecorder()
	body := strings.NewReader(`{"routingNumber": "987654320", "accountNumber": "216112", "accountType": "checking", "description": "OFFSET"}`)
	req := httptest.NewRequest("POST", fmt.Sprintf("/files/%s/balance", file.ID), body)
	req.Header.Set("X-Request-ID", base.ID())

	router.ServeHTTP(w, req)
	w.Flush()

	if w.Code != http.StatusOK {
		t.Errorf("bogus HTTP status: %d", w.Code)
	}

	var resp balanceFileResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatal(err)
	}
	if resp.FileID == "" {
		t.Error("empty FileID")
	}

	// check for ErrBadRouting
	if _, err := decodeBalanceFileRequest(context.TODO(), &http.Request{}); err != ErrBadRouting {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestFilesErr__balanceInvalidFile(t *testing.T) {
	logger := log.NewNopLogger()
	repo := NewRepositoryInMemory(testTTLDuration, logger)
	svc := NewService(repo)
	router := MakeHTTPHandler(svc, repo, kitlog.NewNopLogger())

	// write an invalid (partial) file
	fh := ach.NewFileHeader()
	fileID, err := svc.CreateFile(&fh)
	if err != nil {
		t.Fatal(err)
	}

	w := httptest.NewRecorder()
	body := strings.NewReader(`{"routingNumber": "987654320", "accountNumber": "216112", "accountType": "checking", "description": "OFFSET"}`)
	req := httptest.NewRequest("POST", fmt.Sprintf("/files/%s/balance", fileID), body)
	req.Header.Set("X-Request-ID", base.ID())

	router.ServeHTTP(w, req)
	w.Flush()

	if w.Code != http.StatusBadRequest {
		t.Errorf("bogus HTTP status: %d", w.Code)
	}

	var resp struct {
		Err string `json:"error"`
	}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatal(err)
	}
	if resp.Err == "" {
		t.Errorf("resp.Err=%q", resp.Err)
	}
}

func TestFilesErr__balanceFileEndpointJSON(t *testing.T) {
	logger := log.NewNopLogger()
	repo := NewRepositoryInMemory(testTTLDuration, logger)
	svc := NewService(repo)
	router := MakeHTTPHandler(svc, repo, kitlog.NewNopLogger())

	// write an ACH file into the repository
	fd, err := os.Open(filepath.Join("..", "test", "testdata", "ppd-mixedDebitCredit-valid.json"))
	if err != nil {
		t.Fatalf("empty ACH file: %v", err)
	}
	defer fd.Close()

	bs, _ := io.ReadAll(fd)
	file, _ := ach.FileFromJSON(bs)
	repo.StoreFile(file)

	w := httptest.NewRecorder()

	body := strings.NewReader(`{"routingNumber": "987654320"}`) // partial JSON, but we left off fields
	req := httptest.NewRequest("POST", fmt.Sprintf("/files/%s/balance", file.ID), body)
	req.Header.Set("X-Request-ID", base.ID())

	router.ServeHTTP(w, req)
	w.Flush()

	if w.Code != http.StatusBadRequest {
		t.Errorf("bogus HTTP status: %d", w.Code)
	}

	var resp struct {
		Err string `json:"error"`
	}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatal(err)
	}
	if resp.Err == "" {
		t.Errorf("resp.Err=%q", resp.Err)
	}

	// send totally invalid JSON
	w = httptest.NewRecorder()
	body = strings.NewReader(`invalid-json asdlsk`)
	req = httptest.NewRequest("POST", fmt.Sprintf("/files/%s/balance", file.ID), body)
	req.Header.Set("X-Request-ID", base.ID())

	router.ServeHTTP(w, req)
	w.Flush()

	if w.Code != http.StatusBadRequest {
		t.Errorf("bogus HTTP status: %d", w.Code)
	}
}

// TestFilesError__segmentFileIDEndpoint test an error returned from segmentFileIDEndpoint
func TestFilesError__segmentFileIDEndpoint(t *testing.T) {
	repo := NewRepositoryInMemory(testTTLDuration, nil)
	svc := NewService(repo)

	resp, err := segmentFileIDEndpoint(svc, repo, nil)(context.TODO(), nil)
	r, ok := resp.(segmentedFilesResponse)
	if !ok {
		t.Errorf("got %#v", resp)
	}
	if err == nil || r.Err == nil {
		t.Errorf("expected error: err=%v resp.Err=%v", err, r.Err)
	}
}

// TestFiles__segmentFileIDEndpoint tests segmentFileIDEndpoints
func TestFiles__segmentFileIDEndpoint(t *testing.T) {
	logger := log.NewNopLogger()
	repo := NewRepositoryInMemory(testTTLDuration, logger)
	svc := NewService(repo)
	router := MakeHTTPHandler(svc, repo, kitlog.NewNopLogger())

	// write an ACH file into repository
	fd, err := os.Open(filepath.Join("..", "test", "testdata", "ppd-mixedDebitCredit-valid.json"))
	if fd == nil {
		t.Fatalf("empty ACH file: %v", err)
	}
	defer fd.Close()
	bs, _ := io.ReadAll(fd)
	file, _ := ach.FileFromJSON(bs)
	repo.StoreFile(file)

	body := strings.NewReader(`{}`)

	// test status code
	w := httptest.NewRecorder()
	req := httptest.NewRequest("POST", fmt.Sprintf("/files/%s/segment", file.ID), body)
	req.Header.Set("Origin", "https://moov.io")
	req.Header.Set("X-Request-Id", "11111")

	router.ServeHTTP(w, req)
	w.Flush()

	if w.Code != http.StatusOK {
		t.Errorf("bogus HTTP status: %d", w.Code)
	}

	var resp segmentedFilesResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatal(err)
	}
	require.NotEmpty(t, resp.CreditFileID)
	require.NotNil(t, resp.CreditFile)
	require.NotEmpty(t, resp.DebitFileID)
	require.NotNil(t, resp.DebitFile)
}

func TestFiles__segmentFileEndpoint(t *testing.T) {
	logger := log.NewNopLogger()
	repo := NewRepositoryInMemory(testTTLDuration, logger)
	svc := NewService(repo)
	router := MakeHTTPHandler(svc, repo, kitlog.NewNopLogger())

	fd, err := os.Open(filepath.Join("..", "test", "testdata", "ppd-mixedDebitCredit.ach"))
	require.NoError(t, err)

	w := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/segment", fd)
	req.Header.Set("Origin", "https://moov.io")
	req.Header.Set("X-Request-Id", "222222")

	router.ServeHTTP(w, req)
	w.Flush()

	require.Equal(t, http.StatusOK, w.Code)

	var resp segmentedFilesResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatal(err)
	}
	require.NotEmpty(t, resp.CreditFileID)
	require.NotNil(t, resp.CreditFile)
	require.NotEmpty(t, resp.DebitFileID)
	require.NotNil(t, resp.DebitFile)
}

func TestFiles__segmentFileEndpointJSON(t *testing.T) {
	logger := log.NewNopLogger()
	repo := NewRepositoryInMemory(testTTLDuration, logger)
	svc := NewService(repo)
	router := MakeHTTPHandler(svc, repo, kitlog.NewNopLogger())

	file, err := ach.ReadFile(filepath.Join("..", "test", "testdata", "ppd-mixedDebitCredit.ach"))
	require.NoError(t, err)

	var buf bytes.Buffer
	err = json.NewEncoder(&buf).Encode(struct {
		File *ach.File `json:"file"`
	}{
		File: file,
	})
	require.NoError(t, err)

	w := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/segment", &buf)
	req.Header.Set("Origin", "https://moov.io")
	req.Header.Set("X-Request-Id", "222222")
	req.Header.Set("Content-Type", "application/json")

	router.ServeHTTP(w, req)
	w.Flush()

	require.Equal(t, http.StatusOK, w.Code)

	var resp segmentedFilesResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatal(err)
	}
	require.NotEmpty(t, resp.CreditFileID)
	require.NotNil(t, resp.CreditFile)
	require.NotEmpty(t, resp.DebitFileID)
	require.NotNil(t, resp.DebitFile)
}

func TestFiles__segmentFileEndpointValidateOpts(t *testing.T) {
	logger := log.NewNopLogger()
	repo := NewRepositoryInMemory(testTTLDuration, logger)
	svc := NewService(repo)
	router := MakeHTTPHandler(svc, repo, kitlog.NewNopLogger())

	opts := &ach.ValidateOpts{
		AllowUnorderedBatchNumbers: true,
		CustomTraceNumbers:         true,
		AllowMissingFileHeader:     true,
	}

	bs, err := os.ReadFile(filepath.Join("..", "test", "testdata", "ppd-mixedDebitCredit-invalid.json"))
	require.NoError(t, err)

	file, err := ach.FileFromJSONWith(bs, opts)
	require.NoError(t, err)

	file.Header.ImmediateDestination = ""

	var buf bytes.Buffer
	err = json.NewEncoder(&buf).Encode(struct {
		File         *ach.File         `json:"file"`
		ValidateOpts *ach.ValidateOpts `json:"validateOpts"`
	}{
		File:         file,
		ValidateOpts: opts,
	})
	require.NoError(t, err)

	w := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/segment", &buf)
	req.Header.Set("Origin", "https://moov.io")
	req.Header.Set("X-Request-Id", "222222")
	req.Header.Set("Content-Type", "application/json")

	router.ServeHTTP(w, req)
	w.Flush()

	objmap := make(map[string]json.RawMessage)
	err = json.NewDecoder(w.Body).Decode(&objmap)
	require.NoError(t, err)

	// Credit File
	creditFileID, exists := objmap["creditFileID"]
	require.True(t, exists)
	require.NotEmpty(t, creditFileID)

	creditFileJSON, exists := objmap["creditFile"]
	require.True(t, exists)
	require.NotNil(t, creditFileJSON)
	creditFile, err := ach.FileFromJSONWith(creditFileJSON, opts)
	require.NoError(t, err)
	require.NotNil(t, creditFile.GetValidation())

	// Debit File
	debitFileID, exists := objmap["debitFileID"]
	require.True(t, exists)
	require.NotEmpty(t, debitFileID)

	debitFileJSON, exists := objmap["debitFile"]
	require.True(t, exists)
	require.NotNil(t, debitFileJSON)
	debitFile, err := ach.FileFromJSONWith(debitFileJSON, opts)
	require.NoError(t, err)
	require.NotNil(t, debitFile.GetValidation())
}

// TestFiles__decodeSegmentFileIDRequest tests segmentFileIDEndpoints
func TestFiles__decodeSegmentFileIDRequest(t *testing.T) {
	req := httptest.NewRequest("POST", "/files/segment", nil)
	req.Header.Set("Origin", "https://moov.io")
	req.Header.Set("X-Request-Id", "11111")

	_, err := decodeSegmentFileIDRequest(context.TODO(), req)

	if !base.Match(err, ErrBadRouting) {
		t.Errorf("%T: %s", err, err)
	}
}

// TestFiles__flattenFileEndpoint tests flattenFileEndpoints
func TestFiles__flattenFileEndpoint(t *testing.T) {
	logger := log.NewNopLogger()
	repo := NewRepositoryInMemory(testTTLDuration, logger)
	svc := NewService(repo)
	router := MakeHTTPHandler(svc, repo, kitlog.NewNopLogger())

	// write an ACH file into repository
	fd, err := os.Open(filepath.Join("..", "test", "testdata", "ppd-mixedDebitCredit-valid.json"))
	if fd == nil {
		t.Fatalf("empty ACH file: %v", err)
	}
	defer fd.Close()
	bs, _ := io.ReadAll(fd)
	file, _ := ach.FileFromJSON(bs)
	repo.StoreFile(file)

	// test status code
	w := httptest.NewRecorder()
	req := httptest.NewRequest("POST", fmt.Sprintf("/files/%s/flatten", file.ID), nil)
	req.Header.Set("Origin", "https://moov.io")
	req.Header.Set("X-Request-Id", "11111")

	router.ServeHTTP(w, req)
	w.Flush()

	require.Equal(t, http.StatusOK, w.Code)

	var resp flattenBatchesResponse
	err = json.NewDecoder(w.Body).Decode(&resp)
	require.NoError(t, err)
	require.NotEqual(t, file.ID, resp.ID)
	require.NotNil(t, resp.File)
	require.NotEqual(t, file.ID, resp.File.ID)
}

// TestFilesError__flattenFileEndpoint test an error returned from flattenFileEndpoint
func TestFilesError__flattenFileEndpoint(t *testing.T) {
	repo := NewRepositoryInMemory(testTTLDuration, nil)
	svc := NewService(repo)

	resp, err := flattenBatchesEndpoint(svc, repo, nil)(context.TODO(), nil)
	r, ok := resp.(flattenBatchesResponse)
	if !ok {
		t.Errorf("got %#v", resp)
	}
	if err == nil || r.Err == nil {
		t.Errorf("expected error: err=%v resp.Err=%v", err, r.Err)
	}

}

// TestFiles__decodeFlattenFileRequest tests segmentFileIDEndpoints
func TestFiles__decodeFlattenFileRequest(t *testing.T) {
	req := httptest.NewRequest("POST", "/files/flatten", nil)
	req.Header.Set("Origin", "https://moov.io")
	req.Header.Set("X-Request-Id", "11111")

	_, err := decodeFlattenBatchesRequest(context.TODO(), req)

	if !base.Match(err, ErrBadRouting) {
		t.Errorf("%T: %s", err, err)
	}
}

// TestFilesByID__getFileEndpoint tests getFileEndpoint by File ID
func TestFilesByID__getFileEndpoint(t *testing.T) {
	logger := log.NewNopLogger()
	repo := NewRepositoryInMemory(testTTLDuration, logger)
	svc := NewService(repo)
	router := MakeHTTPHandler(svc, repo, kitlog.NewNopLogger())

	// write an ACH file into repository
	fd, err := os.Open(filepath.Join("..", "test", "testdata", "ppd-mixedDebitCredit-valid.json"))
	if fd == nil {
		t.Fatalf("empty ACH file: %v", err)
	}
	defer fd.Close()
	bs, _ := io.ReadAll(fd)
	file, _ := ach.FileFromJSON(bs)
	repo.StoreFile(file)

	// test status code
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/files/"+file.ID, nil)
	req.Header.Set("Origin", "https://moov.io")
	req.Header.Set("X-Request-Id", "11112")

	router.ServeHTTP(w, req)
	w.Flush()

	if w.Code != http.StatusOK {
		t.Errorf("bogus HTTP status: %d", w.Code)
	}

}

// TestFileContentsByID__getFileContentsEndpoint tests getFileContentsEndpoint by File ID
func TestFileContentsByID__getFileContentsEndpoint(t *testing.T) {
	logger := log.NewNopLogger()
	repo := NewRepositoryInMemory(testTTLDuration, logger)
	svc := NewService(repo)
	router := MakeHTTPHandler(svc, repo, kitlog.NewNopLogger())

	// write an ACH file into repository
	fd, err := os.Open(filepath.Join("..", "test", "testdata", "ppd-mixedDebitCredit-valid.json"))
	if fd == nil {
		t.Fatalf("empty ACH file: %v", err)
	}
	defer fd.Close()
	bs, _ := io.ReadAll(fd)
	file, _ := ach.FileFromJSON(bs)
	repo.StoreFile(file)

	// test status code
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", fmt.Sprintf("/files/%s/contents", file.ID), nil)
	req.Header.Set("Origin", "https://moov.io")
	req.Header.Set("X-Request-Id", "11112")

	router.ServeHTTP(w, req)
	w.Flush()

	if w.Code != http.StatusOK {
		t.Errorf("bogus HTTP status: %d", w.Code)
	}
}

func TestFileContentsByID__getFileContentsEndpoint_WindowsLineEndings(t *testing.T) {
	logger := log.NewNopLogger()
	repo := NewRepositoryInMemory(testTTLDuration, logger)
	svc := NewService(repo)
	router := MakeHTTPHandler(svc, repo, kitlog.NewNopLogger())

	// write an ACH file into repository
	fd, err := os.Open(filepath.Join("..", "test", "testdata", "ppd-mixedDebitCredit-valid.json"))
	if fd == nil {
		t.Fatalf("empty ACH file: %v", err)
	}
	defer fd.Close()
	bs, _ := io.ReadAll(fd)
	file, _ := ach.FileFromJSON(bs)
	repo.StoreFile(file)

	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", fmt.Sprintf("/files/%s/contents", file.ID), nil)
	req.Header.Set("Origin", "https://moov.io")
	req.Header.Set("X-Request-Id", "11113")
	req.Header.Set("X-Line-Ending", "CRLF")

	router.ServeHTTP(w, req)
	w.Flush()

	if w.Code != http.StatusOK {
		t.Errorf("bogus HTTP status: %d", w.Code)
	}
	lines := strings.Split(w.Body.String(), "\r\n")
	require.GreaterOrEqual(t, len(lines), 10)
}

func TestFileContentsByID__getFileContentsEndpoint_UnixLineEndings(t *testing.T) {
	logger := log.NewNopLogger()
	repo := NewRepositoryInMemory(testTTLDuration, logger)
	svc := NewService(repo)
	router := MakeHTTPHandler(svc, repo, kitlog.NewNopLogger())

	// write an ACH file into repository
	fd, err := os.Open(filepath.Join("..", "test", "testdata", "ppd-mixedDebitCredit-valid.json"))
	if fd == nil {
		t.Fatalf("empty ACH file: %v", err)
	}
	defer fd.Close()
	bs, _ := io.ReadAll(fd)
	file, _ := ach.FileFromJSON(bs)
	repo.StoreFile(file)

	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", fmt.Sprintf("/files/%s/contents", file.ID), nil)
	req.Header.Set("Origin", "https://moov.io")
	req.Header.Set("X-Request-Id", "11113")
	req.Header.Set("X-Line-Ending", "LF")

	router.ServeHTTP(w, req)
	w.Flush()

	if w.Code != http.StatusOK {
		t.Errorf("bogus HTTP status: %d", w.Code)
	}
	lines := strings.Split(w.Body.String(), "\n")
	require.GreaterOrEqual(t, len(lines), 10)
	// Line terminator should be `\n` and NOT include a carriage return.
	windowsLines := strings.Split(w.Body.String(), "\r\n")
	require.Len(t, windowsLines, 1)
}

// TestFilesByID__deleteFileEndpoint tests by File ID
func TestFilesByID__deleteFileEndpoint(t *testing.T) {
	logger := log.NewNopLogger()
	repo := NewRepositoryInMemory(testTTLDuration, logger)
	svc := NewService(repo)
	router := MakeHTTPHandler(svc, repo, kitlog.NewNopLogger())

	// write an ACH file into repository
	fd, err := os.Open(filepath.Join("..", "test", "testdata", "ppd-mixedDebitCredit-valid.json"))
	if fd == nil {
		t.Fatalf("empty ACH file: %v", err)
	}
	defer fd.Close()
	bs, _ := io.ReadAll(fd)
	file, _ := ach.FileFromJSON(bs)
	repo.StoreFile(file)

	// test status code
	w := httptest.NewRecorder()
	req := httptest.NewRequest("DELETE", "/files/"+file.ID, nil)
	req.Header.Set("Origin", "https://moov.io")
	req.Header.Set("X-Request-Id", "11113")

	router.ServeHTTP(w, req)
	w.Flush()

	if w.Code != http.StatusOK {
		t.Errorf("bogus HTTP status: %d", w.Code)
	}

}

// TestFilesError__deleteFileEndpoint tests error returned for deleteFileEndpoint
func TestFilesError__deleteFileEndpoint(t *testing.T) {
	repo := NewRepositoryInMemory(testTTLDuration, nil)
	svc := NewService(repo)

	body := strings.NewReader(`{"random":"json"}`)

	resp, err := deleteFileEndpoint(svc, nil)(context.TODO(), body)
	r, ok := resp.(deleteFileResponse)
	if !ok {
		t.Errorf("got %#v", resp)
	}
	if err == nil || r.Err == nil {
		t.Errorf("expected error: err=%v resp.Err=%v", err, r.Err)
	}

}

// TestFiles__CreateFileEndpoint test CreateFileEndpoint
func TestFiles__CreateFileEndpoint(t *testing.T) {
	logger := log.NewNopLogger()
	repo := NewRepositoryInMemory(testTTLDuration, logger)
	svc := NewService(repo)
	router := MakeHTTPHandler(svc, repo, kitlog.NewNopLogger())

	testCases := []struct {
		filename           string
		queryParams        string
		expectedStatusCode int
	}{
		{
			filename:           "ppd-debit.ach",
			queryParams:        "",
			expectedStatusCode: http.StatusOK,
		},
		{
			filename:           "ppd-debit-customTraceNumber.ach",
			queryParams:        "?bypassOrigin=true",
			expectedStatusCode: http.StatusOK,
		},
		{
			filename:           "ppd-debit-customTraceNumber.ach",
			queryParams:        "?bypassOrigin=false",
			expectedStatusCode: http.StatusBadRequest,
		},
	}

	for _, tc := range testCases {
		// write an ACH file into repository
		fd, err := os.Open(filepath.Join("..", "test", "testdata", tc.filename))
		if fd == nil {
			t.Fatalf("empty ACH file: %v", err)
		}
		defer fd.Close()

		// test status code
		w := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/files/create"+tc.queryParams, fd)
		req.Header.Set("Origin", "https://moov.io")
		req.Header.Set("X-Request-Id", "11114")

		router.ServeHTTP(w, req)
		w.Flush()

		require.Equal(t, tc.expectedStatusCode, w.Code)

		var resp struct {
			ID string `json:"id"`
		}
		err = json.NewDecoder(w.Body).Decode(&resp)
		require.NoError(t, err)

		require.NotEmpty(t, resp.ID)
		require.NotEqual(t, "create", resp.ID)
	}
}

func TestFiles__CreateFileWithZeroBatches(t *testing.T) {
	repo := NewRepositoryInMemory(testTTLDuration, log.NewNopLogger())
	svc := NewService(repo)
	handler := MakeHTTPHandler(svc, repo, kitlog.NewNopLogger())

	f := ach.NewFile()
	f.ID = "foo"
	f.Header = *mockFileHeader()

	var body bytes.Buffer
	if err := json.NewEncoder(&body).Encode(f); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest("POST", "/files/create?allowZeroBatches=true", &body)
	req.Header.Set("content-type", "application/json")

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	w.Flush()

	// Get contents back
	req = httptest.NewRequest("GET", fmt.Sprintf("/files/%s/contents", f.ID), nil)
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	w.Flush()

	got, err := ach.NewReader(w.Body).Read()
	if err != nil {
		t.Fatalf("reading file: %v", err)
	}
	if err := got.Validate(); err != nil {
		t.Fatalf("validating file: %v", err)
	}
}

func TestFiles__CreateFileEndpointErr(t *testing.T) {
	logger := log.NewNopLogger()
	repo := NewRepositoryInMemory(testTTLDuration, logger)
	svc := NewService(repo)
	router := MakeHTTPHandler(svc, repo, kitlog.NewNopLogger())

	// write an ACH file into repository
	fd, err := os.Open(filepath.Join("..", "test", "issues", "testdata", "issue702.ach"))
	if fd == nil {
		t.Fatalf("empty ACH file: %v", err)
	}
	defer fd.Close()

	// test status code
	w := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/files/create", fd)
	req.Header.Set("Origin", "https://moov.io")
	req.Header.Set("X-Request-Id", "11114")

	router.ServeHTTP(w, req)
	w.Flush()

	if w.Code != http.StatusBadRequest {
		t.Errorf("bogus HTTP status: %d: %s", w.Code, w.Body.String())
	}

	var resp struct {
		ID  string `json:"id"`
		Err string `json:"error"`
	}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatal(err)
	}
	if resp.ID == "" || resp.Err == "" {
		t.Errorf("resp.ID=%q resp.Err=%q", resp.ID, resp.Err)
	}
}

func TestFiles__CreateFileEndpointJSONErr(t *testing.T) {
	logger := log.NewNopLogger()
	repo := NewRepositoryInMemory(testTTLDuration, logger)
	svc := NewService(repo)
	router := MakeHTTPHandler(svc, repo, kitlog.NewNopLogger())

	// write an ACH file into repository
	fd, err := os.Open(filepath.Join("..", "test", "testdata", "ppd-noBatches.json"))
	if fd == nil {
		t.Fatalf("empty ACH file: %v", err)
	}
	defer fd.Close()

	// test status code
	w := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/files/create", fd)
	req.Header.Set("Origin", "https://moov.io")
	req.Header.Set("X-Request-Id", "11114")
	req.Header.Set("Content-Type", "application/json")

	router.ServeHTTP(w, req)
	w.Flush()

	if w.Code != http.StatusBadRequest {
		t.Errorf("bogus HTTP status: %d: %s", w.Code, w.Body.String())
	}

	var resp struct {
		ID  string `json:"id"`
		Err string `json:"error"`
	}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatal(err)
	}
	if resp.ID == "" || resp.Err == "" {
		t.Errorf("resp.ID=%q resp.Err=%q", resp.ID, resp.Err)
	}
}

func TestFiles__CreateFileEndpointOmitsOptionalFields(t *testing.T) {
	bs, err := os.ReadFile(filepath.Join("..", "test", "testdata", "ppd-valid.json"))
	require.NoError(t, err)

	var raw map[string]any
	require.NoError(t, json.Unmarshal(bs, &raw))
	delete(raw, "IATBatches")
	header, ok := raw["fileHeader"].(map[string]any)
	require.True(t, ok)
	delete(header, "fileCreationDate")
	delete(header, "fileCreationTime")

	body, err := json.Marshal(raw)
	require.NoError(t, err)

	logger := log.NewNopLogger()
	repo := NewRepositoryInMemory(testTTLDuration, logger)
	svc := NewService(repo)
	router := MakeHTTPHandler(svc, repo, kitlog.NewNopLogger())

	w := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/files/create", bytes.NewReader(body))
	req.Header.Set("Content-Type", "text/plain")
	router.ServeHTTP(w, req)
	w.Flush()

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	var resp struct {
		ID   string    `json:"id"`
		File *ach.File `json:"file"`
		Err  string    `json:"error"`
	}
	require.NoError(t, json.NewDecoder(w.Body).Decode(&resp))
	require.Empty(t, resp.Err)
	require.NotEmpty(t, resp.ID)
	require.NotNil(t, resp.File)
	require.Empty(t, resp.File.IATBatches)
	require.NotEmpty(t, resp.File.Header.FileCreationDate)
	require.NotEmpty(t, resp.File.Header.FileCreationTime)
}

// TestFiles_segmentFileIDEndpointError tests segmentFileIDEndpoints
func TestFiles__segmentFileIDEndpointError(t *testing.T) {
	logger := log.NewNopLogger()
	repo := NewRepositoryInMemory(testTTLDuration, logger)
	svc := NewService(repo)
	router := MakeHTTPHandler(svc, repo, kitlog.NewNopLogger())

	// write an ACH file into repository
	fd, err := os.Open(filepath.Join("..", "test", "testdata", "ppd-mixedDebitCredit-valid.json"))
	if fd == nil {
		t.Fatalf("empty ACH file: %v", err)
	}
	defer fd.Close()
	bs, _ := io.ReadAll(fd)
	file, _ := ach.FileFromJSON(bs)
	file.Header.ImmediateDestination = "" // invalid routing number
	repo.StoreFile(file)

	// test status code
	w := httptest.NewRecorder()
	req := httptest.NewRequest("POST", fmt.Sprintf("/files/%s/segment", file.ID), nil)
	req.Header.Set("Origin", "https://moov.io")
	req.Header.Set("X-Request-Id", "11110")

	router.ServeHTTP(w, req)
	w.Flush()

	if w.Code != http.StatusBadRequest {
		t.Errorf("bogus HTTP status: %d", w.Code)
	}

	var resp struct {
		Err string `json:"error"`
	}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatal(err)
	}
	if resp.Err == "" {
		t.Errorf("resp.Err=%q", resp.Err)
	}
}

// TestFiles_flattenFileEndpointError tests flattenFileEndpoints
func TestFiles__flattenFileEndpointError(t *testing.T) {
	logger := log.NewNopLogger()
	repo := NewRepositoryInMemory(testTTLDuration, logger)
	svc := NewService(repo)
	router := MakeHTTPHandler(svc, repo, kitlog.NewNopLogger())

	// write an ACH file into repository
	fd, err := os.Open(filepath.Join("..", "test", "testdata", "ppd-mixedDebitCredit-valid.json"))
	if fd == nil {
		t.Fatalf("empty ACH file: %v", err)
	}
	defer fd.Close()
	bs, _ := io.ReadAll(fd)
	file, _ := ach.FileFromJSON(bs)
	file.Header.ImmediateDestination = "" // invalid routing number
	repo.StoreFile(file)

	// test status code
	w := httptest.NewRecorder()
	req := httptest.NewRequest("POST", fmt.Sprintf("/files/%s/flatten", file.ID), nil)
	req.Header.Set("Origin", "https://moov.io")
	req.Header.Set("X-Request-Id", "11110")

	router.ServeHTTP(w, req)
	w.Flush()

	if w.Code != http.StatusBadRequest {
		t.Errorf("bogus HTTP status: %d", w.Code)
	}

	var resp struct {
		Err string `json:"error"`
	}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatal(err)
	}
	if resp.Err == "" {
		t.Errorf("resp.Err=%q", resp.Err)
	}
}

func TestFiles_MergeFiles(t *testing.T) {
	logger := log.NewTestLogger()
	repo := NewRepositoryInMemory(testTTLDuration, logger)
	svc := NewService(repo)
	router := MakeHTTPHandler(svc, repo, kitlog.NewLogfmtLogger(os.Stdout))

	// Write a file into the repository
	file, err := ach.ReadJSONFile(filepath.Join("..", "test", "testdata", "ppd-mixedDebitCredit-valid.json"))
	require.NoError(t, err)

	file.ID = base.ID()

	err = repo.StoreFile(file)
	require.NoError(t, err)

	// Merge this with another file
	file2, err := ach.ReadJSONFile(filepath.Join("..", "test", "testdata", "ppd-valid.json"))
	require.NoError(t, err)

	var body bytes.Buffer
	err = json.NewEncoder(&body).Encode(mergeFilesRequest{
		FileIDs: []string{file.ID},
		Files:   []*ach.File{file2},
	})
	require.NoError(t, err)
	req := httptest.NewRequest("POST", "/merge", &body)

	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	w.Flush()

	require.Equal(t, http.StatusOK, w.Code)

	var resp mergeFilesResponse
	err = json.NewDecoder(w.Body).Decode(&resp)
	require.NoError(t, err)

	require.Len(t, resp.Files, 1)

	// Check the file
	merged := resp.Files[0]
	require.Len(t, merged.Batches, 2)

	var foundEntries int
	for idx := range merged.Batches {
		foundEntries += len(merged.Batches[idx].GetEntries())
	}
	require.Equal(t, 3, foundEntries)

	require.Equal(t, 100000, merged.Control.TotalDebitEntryDollarAmountInFile)
	require.Equal(t, 200000, merged.Control.TotalCreditEntryDollarAmountInFile)
}

func TestFiles__reverseFileEndpoint(t *testing.T) {
	logger := log.NewNopLogger()
	repo := NewRepositoryInMemory(testTTLDuration, logger)
	svc := NewService(repo)
	router := MakeHTTPHandler(svc, repo, kitlog.NewNopLogger())

	// write an ACH file into repository
	fd, err := os.Open(filepath.Join("..", "test", "testdata", "ppd-mixedDebitCredit-valid.json"))
	if fd == nil {
		t.Fatalf("empty ACH file: %v", err)
	}
	defer fd.Close()
	bs, _ := io.ReadAll(fd)
	file, _ := ach.FileFromJSON(bs)
	repo.StoreFile(file)

	// test with empty body (should use current time)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("POST", fmt.Sprintf("/files/%s/reverse", file.ID), nil)
	req.Header.Set("Origin", "https://moov.io")
	req.Header.Set("X-Request-Id", "22222")

	router.ServeHTTP(w, req)
	w.Flush()

	require.Equal(t, http.StatusOK, w.Code)

	var resp reverseFileResponse
	err = json.NewDecoder(w.Body).Decode(&resp)
	require.NoError(t, err)
	require.NotEqual(t, file.ID, resp.ID)
	require.NotNil(t, resp.File)
	require.NotEqual(t, file.ID, resp.File.ID)

	// Verify reversal was applied
	require.NotEmpty(t, resp.File.Batches)
	bh := resp.File.Batches[0].GetHeader()
	require.Equal(t, "REVERSAL", bh.CompanyEntryDescription)
}

func TestFiles__reverseFileEndpointWithDate(t *testing.T) {
	logger := log.NewNopLogger()
	repo := NewRepositoryInMemory(testTTLDuration, logger)
	svc := NewService(repo)
	router := MakeHTTPHandler(svc, repo, kitlog.NewNopLogger())

	// write an ACH file into repository
	fd, err := os.Open(filepath.Join("..", "test", "testdata", "ppd-mixedDebitCredit-valid.json"))
	if fd == nil {
		t.Fatalf("empty ACH file: %v", err)
	}
	defer fd.Close()
	bs, _ := io.ReadAll(fd)
	file, _ := ach.FileFromJSON(bs)
	repo.StoreFile(file)

	// test with specific effectiveEntryDate
	body := strings.NewReader(`{"effectiveEntryDate": "2025-06-15T10:00:00Z"}`)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("POST", fmt.Sprintf("/files/%s/reverse", file.ID), body)
	req.Header.Set("Origin", "https://moov.io")
	req.Header.Set("X-Request-Id", "33333")

	router.ServeHTTP(w, req)
	w.Flush()

	require.Equal(t, http.StatusOK, w.Code)

	var resp reverseFileResponse
	err = json.NewDecoder(w.Body).Decode(&resp)
	require.NoError(t, err)
	require.NotNil(t, resp.File)

	// Verify reversal was applied with correct date
	bh := resp.File.Batches[0].GetHeader()
	require.Equal(t, "REVERSAL", bh.CompanyEntryDescription)
	require.Equal(t, "250615", bh.EffectiveEntryDate)
}

func TestFiles__reverseFileEndpointUnsupported(t *testing.T) {
	tests := []struct {
		name    string
		fixture string
		want    error
	}{
		{name: "IAT", fixture: "iat-debit.ach", want: ach.ErrReversingIATBatches},
		{name: "ADV", fixture: "adv.ach", want: ach.ErrReversingADVBatches},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			logger := log.NewNopLogger()
			repo := NewRepositoryInMemory(testTTLDuration, logger)
			svc := NewService(repo)
			router := MakeHTTPHandler(svc, repo, kitlog.NewNopLogger())

			file, err := ach.ReadFile(filepath.Join("..", "test", "testdata", tc.fixture))
			require.NoError(t, err)
			file.ID = base.ID()
			require.NoError(t, repo.StoreFile(file))

			w := httptest.NewRecorder()
			req := httptest.NewRequest("POST", fmt.Sprintf("/files/%s/reverse", file.ID), nil)
			req.Header.Set("Origin", "https://moov.io")
			router.ServeHTTP(w, req)
			w.Flush()

			require.Equal(t, http.StatusBadRequest, w.Code)
			var resp struct {
				Err string `json:"error"`
			}
			require.NoError(t, json.NewDecoder(w.Body).Decode(&resp))
			require.Equal(t, tc.want.Error(), resp.Err)
		})
	}
}

func TestFilesError__reverseFileEndpoint(t *testing.T) {
	repo := NewRepositoryInMemory(testTTLDuration, nil)
	svc := NewService(repo)

	resp, err := reverseFileEndpoint(svc, repo, nil)(context.TODO(), nil)
	r, ok := resp.(reverseFileResponse)
	if !ok {
		t.Errorf("got %#v", resp)
	}
	if err == nil || r.Err == nil {
		t.Errorf("expected error: err=%v resp.Err=%v", err, r.Err)
	}
}

func TestFiles__decodeReverseFileRequest(t *testing.T) {
	req := httptest.NewRequest("POST", "/files/reverse", nil)
	req.Header.Set("Origin", "https://moov.io")
	req.Header.Set("X-Request-Id", "44444")

	_, err := decodeReverseFileRequest(context.TODO(), req)

	if !base.Match(err, ErrBadRouting) {
		t.Errorf("%T: %s", err, err)
	}
}

func TestFiles__decodeReverseFileRequestWithFileID(t *testing.T) {
	body := strings.NewReader(`{"effectiveEntryDate": "2025-01-15T10:00:00Z"}`)
	req := httptest.NewRequest("POST", "/files/test-file-id/reverse", body)
	req = mux.SetURLVars(req, map[string]string{"fileID": "test-file-id"})
	req.Header.Set("Origin", "https://moov.io")
	req.Header.Set("X-Request-Id", "55555")

	result, err := decodeReverseFileRequest(context.TODO(), req)
	require.NoError(t, err)

	r, ok := result.(reverseFileRequest)
	require.True(t, ok)
	require.Equal(t, "test-file-id", r.fileID)
	require.Equal(t, 2025, r.effectiveEntryDate.Year())
	require.Equal(t, 1, int(r.effectiveEntryDate.Month()))
	require.Equal(t, 15, r.effectiveEntryDate.Day())
}

func TestParseMaxBodySize(t *testing.T) {
	tests := []struct {
		in      string
		want    int64
		wantErr bool
	}{
		{in: "12MB", want: 12 * 1024 * 1024},
		{in: "12mb", want: 12 * 1024 * 1024},
		{in: "12M", want: 12 * 1024 * 1024},
		{in: "12MiB", want: 12 * 1024 * 1024},
		{in: "25MB", want: 25 * 1024 * 1024},
		{in: "1024KB", want: 1024 * 1024},
		{in: "1G", want: 1024 * 1024 * 1024},
		{in: "1GB", want: 1024 * 1024 * 1024},
		{in: "10485760", want: 10485760},
		{in: "100B", want: 100},
		{in: "1.5MB", want: 1572864},
		{in: " 15MB ", want: 15 * 1024 * 1024},
		{in: "", wantErr: true},
		{in: "0", wantErr: true},
		{in: "-5MB", wantErr: true},
		{in: "abc", wantErr: true},
	}
	for _, tc := range tests {
		name := tc.in
		if name == "" {
			name = "empty"
		}
		t.Run(name, func(t *testing.T) {
			got, err := ParseMaxBodySize(tc.in)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.want, got)
		})
	}
}

func TestConfigureMaxBodySizeFromEnv(t *testing.T) {
	original := MaxBodySize()
	t.Cleanup(func() {
		SetMaxBodySize(original)
	})

	t.Setenv("ACH_MAX_BODY_SIZE", "")
	// Ensure empty resets nothing harmful — restore default first
	SetMaxBodySize(defaultMaxBodySize)

	size, err := ConfigureMaxBodySizeFromEnv()
	require.NoError(t, err)
	require.Equal(t, defaultMaxBodySize, size)
	require.Equal(t, defaultMaxBodySize, MaxBodySize())

	t.Setenv("ACH_MAX_BODY_SIZE", "25MB")
	size, err = ConfigureMaxBodySizeFromEnv()
	require.NoError(t, err)
	require.Equal(t, int64(25*1024*1024), size)
	require.Equal(t, int64(25*1024*1024), MaxBodySize())

	t.Setenv("ACH_MAX_BODY_SIZE", "nope")
	size, err = ConfigureMaxBodySizeFromEnv()
	require.Error(t, err)
	// Invalid value should leave the previous setting in place
	require.Equal(t, int64(25*1024*1024), size)
	require.Equal(t, int64(25*1024*1024), MaxBodySize())
}

func TestReadBodyRespectsMaxBodySize(t *testing.T) {
	original := MaxBodySize()
	t.Cleanup(func() {
		SetMaxBodySize(original)
	})

	SetMaxBodySize(16)

	// Bodies within the limit are accepted in full.
	body := io.NopCloser(strings.NewReader(strings.Repeat("a", 16)))
	bs, err := readBody(body)
	require.NoError(t, err)
	require.Len(t, bs, 16)

	// Bodies over the limit are rejected rather than silently truncated.
	body = io.NopCloser(strings.NewReader(strings.Repeat("a", 64)))
	bs, err = readBody(body)
	require.ErrorIs(t, err, ErrRequestBodyTooLarge)
	require.Nil(t, bs)
}

func TestCreateFileRejectsOversizedBody(t *testing.T) {
	original := MaxBodySize()
	t.Cleanup(func() {
		SetMaxBodySize(original)
	})

	// Build a valid ACH JSON file, then pad it past a tight body limit so that a
	// silent truncate would still leave parseable JSON prefix content.
	f := ach.NewFile()
	f.ID = "oversized-should-not-store"
	f.Header = *mockFileHeader()
	batch := mockBatchWEB(t)
	batch.Entries[0].TraceNumber = "121042880000007"
	f.AddBatch(batch)

	var body bytes.Buffer
	require.NoError(t, json.NewEncoder(&body).Encode(f))
	// Pad with spaces after the JSON object; truncation mid-pad would still parse.
	body.WriteString(strings.Repeat(" ", 256))

	// Limit smaller than the full payload but large enough that a truncated read
	// could still produce a partial *ach.File under the old LimitReader behavior.
	require.Greater(t, body.Len(), 64)
	SetMaxBodySize(int64(body.Len() - 32))

	repo := NewRepositoryInMemory(testTTLDuration, log.NewNopLogger())
	svc := NewService(repo)
	handler := MakeHTTPHandler(svc, repo, kitlog.NewNopLogger())

	req := httptest.NewRequest("POST", "/files/create", bytes.NewReader(body.Bytes()))
	req.Header.Set("content-type", "application/json")
	req.Header.Set("x-request-id", "oversized-body")

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	require.Equal(t, http.StatusRequestEntityTooLarge, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), "request body too large")

	// Failed create must leave the repository unchanged.
	files := svc.GetFiles()
	require.Empty(t, files)

	_, err := svc.GetFile(f.ID)
	require.ErrorIs(t, err, ErrNotFound)
}

func TestWriteRoutesRejectOversizedBodies(t *testing.T) {
	original := MaxBodySize()
	t.Cleanup(func() {
		SetMaxBodySize(original)
	})

	repo := NewRepositoryInMemory(testTTLDuration, log.NewNopLogger())
	svc := NewService(repo)
	handler := MakeHTTPHandler(svc, repo, kitlog.NewNopLogger())

	f := ach.NewFile()
	f.ID = "target"
	f.Header = *mockFileHeader()
	batch := mockBatchWEB(t)
	batch.Entries[0].TraceNumber = "121042880000007"
	f.AddBatch(batch)
	require.NoError(t, repo.StoreFile(f))

	var batchBody bytes.Buffer
	require.NoError(t, json.NewEncoder(&batchBody).Encode(mockBatchWEB(t)))

	cases := []struct {
		name string
		path string
		body string
	}{
		{"batches", "/files/target/batches", batchBody.String()},
		{"balance", "/files/target/balance", `{"routingNumber":"987654320","accountNumber":"216112","accountType":"checking","description":"OFFSET"}`},
		{"segment", "/files/target/segment", `{}`},
		{"reverse", "/files/target/reverse", `{"effectiveEntryDate":"2025-01-15T10:00:00Z"}`},
		{"merge", "/merge", `{"fileIDs":["target"]}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			padded := tc.body + strings.Repeat(" ", 256)
			require.Greater(t, len(padded), 64)
			SetMaxBodySize(int64(len(padded) - 32))

			req := httptest.NewRequest("POST", tc.path, strings.NewReader(padded))
			req.Header.Set("content-type", "application/json")
			req.Header.Set("x-request-id", "oversized-"+tc.name)

			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)

			require.Equal(t, http.StatusRequestEntityTooLarge, w.Code, w.Body.String())
			require.Contains(t, w.Body.String(), "request body too large")

			files := svc.GetFiles()
			require.Len(t, files, 1)
			require.Equal(t, "target", files[0].ID)
			require.Len(t, svc.GetBatches("target"), 1)
		})
	}
}

func TestSetMaxBodySizeIgnoresNonPositive(t *testing.T) {
	original := MaxBodySize()
	t.Cleanup(func() {
		SetMaxBodySize(original)
	})

	SetMaxBodySize(defaultMaxBodySize)
	SetMaxBodySize(0)
	require.Equal(t, defaultMaxBodySize, MaxBodySize())
	SetMaxBodySize(-1)
	require.Equal(t, defaultMaxBodySize, MaxBodySize())
}

func TestFiles__segmentFileIDEndpointSides(t *testing.T) {
	repo := NewRepositoryInMemory(testTTLDuration, log.NewNopLogger())
	svc := NewService(repo)
	router := MakeHTTPHandler(svc, repo, kitlog.NewNopLogger())

	bs, err := os.ReadFile(filepath.Join("..", "test", "testdata", "ppd-mixedDebitCredit-valid.json"))
	require.NoError(t, err)
	file, err := ach.FileFromJSON(bs)
	require.NoError(t, err)
	require.NoError(t, repo.StoreFile(file))

	w := httptest.NewRecorder()
	req := httptest.NewRequest("POST", fmt.Sprintf("/files/%s/segment", file.ID), strings.NewReader(`{}`))
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	var resp segmentedFilesResponse
	require.NoError(t, json.NewDecoder(w.Body).Decode(&resp))
	require.NotNil(t, resp.CreditFile)
	require.NotNil(t, resp.DebitFile)

	check := func(f *ach.File, want string) {
		require.NotEmpty(t, f.Batches)
		for _, b := range f.Batches {
			for _, e := range b.GetEntries() {
				require.Equal(t, want, e.CreditOrDebit())
			}
		}
	}
	check(resp.CreditFile, "C")
	check(resp.DebitFile, "D")

	stored, err := repo.FindFile(resp.CreditFileID)
	require.NoError(t, err)
	check(stored, "C")
}

// TestFiles__balanceThenContents balances a file and downloads it. The download, and balancing what was
// downloaded, must keep one offset entry with the sum of the debits.
func TestFiles__balanceThenContents(t *testing.T) {
	const offset = `{"routingNumber":"121042882","accountNumber":"999","accountType":"checking","description":"OF"}`

	for _, secCode := range []string{ach.PPD, ach.CTX} {
		t.Run(secCode, func(t *testing.T) {
			repo := NewRepositoryInMemory(testTTLDuration, log.NewNopLogger())
			router := MakeHTTPHandler(NewService(repo), repo, kitlog.NewNopLogger())

			do := func(method, path, body string) string {
				t.Helper()
				w := httptest.NewRecorder()
				router.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
				w.Flush()
				require.Equal(t, http.StatusOK, w.Code, w.Body.String())
				return w.Body.String()
			}
			balance := func(fileID string) string {
				t.Helper()
				var resp struct {
					ID string `json:"id"`
				}
				require.NoError(t, json.Unmarshal([]byte(do("POST", "/files/"+fileID+"/balance", offset)), &resp))
				require.NotEmpty(t, resp.ID)
				return do("GET", "/files/"+resp.ID+"/contents", "")
			}

			name := "Ann Example           "
			if secCode == ach.CTX {
				name = "0000Ann Example       "
			}
			// One $25.00 debit
			do("POST", "/files/original", strings.Join([]string{
				"101 231380104 1210428822612231200A094101Federal Reserve Bank   My Bank Name                   ",
				"5225ACME Corporation                    121042882 " + secCode + "INVOICES        261224   1121042880000001",
				"627231380104111              0000002500               " + name + "  0121042880000001",
				"82250000010023138010000000002500000000000000121042882                          121042880000001",
				"9000001000001000000010023138010000000002500000000000000                                       ",
			}, "\n"))

			// The offset credits $25.00 and the hash is 23138010 + 12104288 = 35242298
			expected := []string{
				"627231380104111              0000002500               " + name + "  0121042880000001",
				"622121042882999              0000002500               OFFSET                OF0121042880000002",
				"82000000020035242298000000002500000000002500121042882                          121042880000001",
				"9000001000001000000020035242298000000002500000000002500                                       ",
			}

			contents := balance("original")
			require.Equal(t, expected, strings.Split(contents, "\n")[2:6])

			do("POST", "/files/downloaded", contents)
			contents = balance("downloaded")
			require.Equal(t, expected, strings.Split(contents, "\n")[2:6])
		})
	}
}
