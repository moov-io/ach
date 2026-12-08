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
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/moov-io/ach"
	moovhttp "github.com/moov-io/base/http"
	"github.com/moov-io/base/log"

	httptransport "github.com/go-kit/kit/transport/http"
	kitlog "github.com/go-kit/log"
)

func withCORSAllowOrigins(t *testing.T, origins ...string) {
	t.Helper()
	moovhttp.SetCORSAllowedOrigins(origins)
	t.Cleanup(moovhttp.ResetCORSAllowlistForTest)
}

func TestRouting_codeFrom(t *testing.T) {
	if v := codeFrom(nil); v != http.StatusOK {
		t.Errorf("HTTP status: %d", v)
	}
	if v := codeFrom(fmt.Errorf("%v: other", errInvalidFile)); v != http.StatusBadRequest {
		t.Errorf("HTTP status: %d", v)
	}
	if v := codeFrom(ErrNotFound); v != http.StatusNotFound {
		t.Errorf("HTTP status: %d", v)
	}
	if v := codeFrom(ErrAlreadyExists); v != http.StatusBadRequest {
		t.Errorf("HTTP status: %d", v)
	}
	if v := codeFrom(ErrRequestBodyTooLarge); v != http.StatusRequestEntityTooLarge {
		t.Errorf("HTTP status: %d", v)
	}
	if v := codeFrom(fmt.Errorf("%w: max 16 bytes", ErrRequestBodyTooLarge)); v != http.StatusRequestEntityTooLarge {
		t.Errorf("HTTP status: %d", v)
	}
	if v := codeFrom(ach.ErrReversingIATBatches); v != http.StatusBadRequest {
		t.Errorf("HTTP status: %d", v)
	}
	if v := codeFrom(ach.ErrReversingADVBatches); v != http.StatusBadRequest {
		t.Errorf("HTTP status: %d", v)
	}
	if v := codeFrom(fmt.Errorf("reverse: %w", ach.ErrReversingIATBatches)); v != http.StatusBadRequest {
		t.Errorf("HTTP status: %d", v)
	}
	if v := codeFrom(badRequest(errors.New("bad input"))); v != http.StatusBadRequest {
		t.Errorf("HTTP status: %d", v)
	}
	if v := codeFrom(fmt.Errorf("segment: %w", ErrMissingFile)); v != http.StatusBadRequest {
		t.Errorf("HTTP status: %d", v)
	}
	if badRequest(nil) != nil {
		t.Error("expected nil error")
	}
	if v := codeFrom(errors.New("other")); v != http.StatusInternalServerError {
		t.Errorf("HTTP status: %d", v)
	}
}

func TestRouting_ping(t *testing.T) {
	withCORSAllowOrigins(t, "https://moov.io")

	logger := log.NewNopLogger()
	r := NewRepositoryInMemory(1*time.Minute, logger)
	svc := NewService(r)
	router := MakeHTTPHandler(svc, r, kitlog.NewNopLogger())

	req := httptest.NewRequest("GET", "/ping", nil)
	req.Header.Set("Origin", "https://moov.io")

	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	w.Flush()

	if w.Code != http.StatusOK {
		t.Errorf("bogus HTTP status: %d", w.Code)
	}
	if v := w.Body.String(); v != "PONG" {
		t.Errorf("body: %s", v)
	}

	resp := w.Result()
	defer resp.Body.Close()
	if v := resp.Header.Get("Access-Control-Allow-Origin"); v != "https://moov.io" {
		t.Errorf("Access-Control-Allow-Origin: %s", v)
	}
}

func TestEncodeResponse(t *testing.T) {
	ctx := context.TODO()
	w := httptest.NewRecorder()
	if err := encodeResponse(ctx, w, "hi mom"); err != nil {
		t.Fatal(err)
	}
	w.Flush()

	var resp string
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Error(err)
	}
	if resp != "hi mom" {
		t.Errorf("got %q", resp)
	}

	v := w.Header().Get("content-type")
	if v != "application/json; charset=utf-8" {
		t.Errorf("got %q", v)
	}
}

func TestEncodeTextResponse(t *testing.T) {
	ctx := context.TODO()
	w := httptest.NewRecorder()
	if err := encodeTextResponse(ctx, w, strings.NewReader("hi mom")); err != nil {
		t.Fatal(err)
	}
	if v := w.Body.String(); v != "hi mom" {
		t.Errorf("got %q", v)
	}

	if v := w.Header().Get("content-type"); v != "text/plain" {
		t.Errorf("got %q", v)
	}
}

func TestFilesXTotalCountHeader(t *testing.T) {
	counter := getFilesResponse{
		Files: []*ach.File{ach.NewFile()},
		Err:   nil,
	}

	w := httptest.NewRecorder()
	encodeResponse(context.Background(), w, counter)
	resp := w.Result()
	defer resp.Body.Close()

	actual, ok := resp.Header["X-Total-Count"]
	if !ok {
		t.Fatal("should have count")
	}
	if actual[0] != "1" {
		t.Errorf("should be 1, got %v", actual[0])
	}
}

func TestBatchesXTotalCountHeader(t *testing.T) {
	bh := mockBatchHeaderWeb()
	entry := mockWEBEntryDetail()
	// build the batch
	batch := ach.NewBatchWEB(bh)
	batch.SetID(batch.Header.ID)
	batch.AddEntry(entry)

	counter := getBatchesResponse{
		Batches: []ach.Batcher{batch},
		Err:     nil,
	}

	w := httptest.NewRecorder()
	encodeResponse(context.Background(), w, counter)
	resp := w.Result()
	defer resp.Body.Close()

	actual, ok := resp.Header["X-Total-Count"]
	if !ok {
		t.Fatal("should have count")
	}
	if actual[0] != "1" {
		t.Errorf("should be 1, got %v", actual[0])
	}
}

func TestRouting__CORSHeaders(t *testing.T) {
	withCORSAllowOrigins(t, "https://api.moov.io")

	ctx := context.TODO()
	req := httptest.NewRequest("GET", "/files/create", nil)
	req.Header.Set("Origin", "https://api.moov.io")

	ctx = saveCORSHeadersIntoContext()(ctx, req)

	w := httptest.NewRecorder()
	respondWithSavedCORSHeaders()(ctx, w)
	w.Flush()

	if w.Code != http.StatusOK {
		t.Errorf("expected no status code, but got %d", w.Code)
	}
	if v := w.Header().Get("Content-Type"); v != "" {
		t.Errorf("expected no Content-Type, but got %q", v)
	}

	// check CORS headers
	if v := w.Header().Get("Access-Control-Allow-Origin"); v != "https://api.moov.io" {
		t.Errorf("got %q", v)
	}
	if v := w.Header().Get("Access-Control-Allow-Methods"); v == "" {
		t.Error("missing Access-Control-Allow-Methods")
	}
	if v := w.Header().Get("Access-Control-Allow-Headers"); v == "" {
		t.Error("missing Access-Control-Allow-Headers")
	}
	if v := w.Header().Get("Access-Control-Allow-Credentials"); v == "" {
		t.Error("missing Access-Control-Allow-Credentials")
	}
}

func TestRouting__CORSRejectsUnlistedOrigin(t *testing.T) {
	withCORSAllowOrigins(t, "https://moov.io")

	w := httptest.NewRecorder()
	moovhttp.SetAccessControlAllowHeaders(w, "https://evil.example")
	if v := w.Header().Get("Access-Control-Allow-Origin"); v != "" {
		t.Errorf("expected no ACAO for unlisted origin, got %q", v)
	}
	if v := w.Header().Get("Access-Control-Allow-Credentials"); v != "" {
		t.Errorf("expected no credentials header, got %q", v)
	}
}

func TestPreflightHandler(t *testing.T) {
	withCORSAllowOrigins(t, "https://moov.io")

	options := []httptransport.ServerOption{
		httptransport.ServerBefore(saveCORSHeadersIntoContext()),
		httptransport.ServerAfter(respondWithSavedCORSHeaders()),
	}

	handler := preflightHandler(options)

	// Make our pre-flight request
	w := httptest.NewRecorder()
	r := httptest.NewRequest("OPTIONS", "/files/create", nil)
	r.Header.Set("Origin", "https://moov.io")

	// Make the request
	handler.ServeHTTP(w, r)
	w.Flush()

	// Check response
	if v := w.Header().Get("Access-Control-Allow-Origin"); v != "https://moov.io" {
		t.Errorf("got %s", v)
	}
	if v := w.Header().Get("Access-Control-Allow-Methods"); v == "" {
		t.Error("missing Access-Control-Allow-Methods")
	}
	if v := w.Header().Get("Access-Control-Allow-Headers"); v == "" {
		t.Error("missing Access-Control-Allow-Headers")
	}
	if v := w.Header().Get("Access-Control-Allow-Credentials"); v == "" {
		t.Error("missing Access-Control-Allow-Credentials")
	}
}

func TestRouting_savedCORSOriginIsReadBack(t *testing.T) {
	withCORSAllowOrigins(t, "https://moov.io")

	t.Run("allowed origin", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/files", nil)
		req.Header.Set("Origin", "https://moov.io")
		ctx := saveCORSHeadersIntoContext()(context.Background(), req)

		w := httptest.NewRecorder()
		respondWithSavedCORSHeaders()(ctx, w)

		if v := w.Header().Get("Access-Control-Allow-Origin"); v != "https://moov.io" {
			t.Errorf("Access-Control-Allow-Origin: %s", v)
		}
	})

	t.Run("empty origin", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/files", nil)
		ctx := saveCORSHeadersIntoContext()(context.Background(), req)

		w := httptest.NewRecorder()
		respondWithSavedCORSHeaders()(ctx, w)

		if v := w.Header().Get("Access-Control-Allow-Origin"); v != "" {
			t.Errorf("Access-Control-Allow-Origin: %s", v)
		}
	})

	t.Run("nothing saved", func(t *testing.T) {
		w := httptest.NewRecorder()
		respondWithSavedCORSHeaders()(context.Background(), w)

		if v := w.Header().Get("Access-Control-Allow-Origin"); v != "" {
			t.Errorf("Access-Control-Allow-Origin: %s", v)
		}
	})
}
