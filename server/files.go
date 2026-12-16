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
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/moov-io/ach"
	"github.com/moov-io/base"
	moovhttp "github.com/moov-io/base/http"
	"github.com/moov-io/base/log"

	"github.com/docker/go-units"
	"github.com/go-kit/kit/endpoint"
	"github.com/go-kit/kit/metrics/prometheus"
	"github.com/gorilla/mux"
	stdprometheus "github.com/prometheus/client_golang/prometheus"
)

var (
	filesCreated = prometheus.NewCounterFrom(stdprometheus.CounterOpts{
		Name: "ach_files_created",
		Help: "The number of ACH files created",
	}, []string{"destination", "origin"})

	filesDeleted = prometheus.NewCounterFrom(stdprometheus.CounterOpts{
		Name: "ach_files_deleted",
		Help: "The number of ACH files deleted",
	}, nil)
)

type createFileRequest struct {
	File         *ach.File
	parseError   error
	requestID    string
	validateOpts *ach.ValidateOpts
}

type createFileResponse struct {
	ID   string    `json:"id"`
	File *ach.File `json:"file"`

	Err error `json:"error"`
}

func (r createFileResponse) error() error { return r.Err }

func createFileEndpoint(s Service, r Repository, logger log.Logger) endpoint.Endpoint {
	return func(_ context.Context, request interface{}) (interface{}, error) {
		req, ok := request.(createFileRequest)
		if !ok {
			return createFileResponse{Err: ErrFoundABug}, ErrFoundABug
		}

		if req.File == nil {
			return createFileResponse{Err: ErrMissingFile}, ErrMissingFile
		}

		// record a metric for files created
		if req.File != nil && req.File.Header.ImmediateDestination != "" && req.File.Header.ImmediateOrigin != "" {
			filesCreated.With("destination", req.File.Header.ImmediateDestination, "origin", req.File.Header.ImmediateOrigin).Add(1)
		}

		// Create a random file ID if none was provided
		if req.File.ID == "" {
			req.File.ID = base.ID()
		}

		if req.validateOpts != nil {
			req.File.SetValidation(req.validateOpts)
		}

		err := r.StoreFile(req.File)
		if logger != nil {
			logger := logger.With(log.Fields{
				"files":     log.String("createFile"),
				"requestID": log.String(req.requestID),
			})
			if err != nil {
				logger.Error().LogError(err)
			} else {
				logger.Info().Log("create file")
			}
		}

		resp := createFileResponse{
			ID:   req.File.ID,
			File: req.File,
			Err:  err,
		}
		// A file that was not stored because its ID exists is the more important error.
		if req.parseError != nil && !errors.Is(err, ErrAlreadyExists) {
			resp.Err = req.parseError
		}

		return resp, nil
	}
}

func decodeCreateFileRequest(_ context.Context, request *http.Request) (interface{}, error) {
	var r io.Reader
	req := createFileRequest{
		File:      ach.NewFile(),
		requestID: moovhttp.GetRequestID(request),
	}

	body, validateOpts, err := readValidateOpts(request)
	if err != nil {
		return nil, err
	}
	req.validateOpts = validateOpts

	bs, err := readBody(body)
	if err != nil {
		return nil, err
	}

	if json.Valid(bs) {
		// Read body as ACH file in JSON
		f, err := ach.FileFromJSONWith(bs, req.validateOpts)
		if f != nil {
			req.File = f
		}
		req.parseError = err
	} else {
		// Attempt parsing body as an ACH File
		r = bytes.NewReader(bs)
		achReader := ach.NewReader(r)
		achReader.SetValidation(req.validateOpts)

		f, err := achReader.Read()
		req.File = &f
		req.parseError = err
	}

	// Set the fileID from the request
	fileID, ok := mux.Vars(request)["fileID"]
	if ok && fileID != "" && fileID != "create" {
		if req.File != nil {
			req.File.ID = fileID
		}
	}

	return req, nil
}

const defaultMaxBodySize int64 = 10 * 1024 * 1024 // 10MB

// ErrRequestBodyTooLarge is returned when an HTTP request body exceeds MaxBodySize.
var ErrRequestBodyTooLarge = errors.New("request body too large")

// maxBodySize is the maximum number of bytes read from an HTTP request body.
// Override with ACH_MAX_BODY_SIZE (see ParseMaxBodySize / SetMaxBodySize).
var maxBodySize = defaultMaxBodySize

// SetMaxBodySize overrides the maximum HTTP request body size in bytes.
// Values less than or equal to zero are ignored.
func SetMaxBodySize(size int64) {
	if size > 0 {
		maxBodySize = size
	}
}

// MaxBodySize returns the current maximum HTTP request body size in bytes.
func MaxBodySize() int64 {
	return maxBodySize
}

// ParseMaxBodySize parses a human-friendly size string into bytes using
// github.com/docker/go-units (binary units: KB/MB/GB are 1024-based).
// Plain integers are bytes. Examples: "12MB", "12M", "13107200", "1GB".
func ParseMaxBodySize(v string) (int64, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0, fmt.Errorf("empty body size")
	}
	n, err := units.RAMInBytes(v)
	if err != nil {
		return 0, fmt.Errorf("parsing body size %q: %w", v, err)
	}
	if n <= 0 {
		return 0, fmt.Errorf("body size must be positive: %d", n)
	}
	return n, nil
}

// ConfigureMaxBodySizeFromEnv reads ACH_MAX_BODY_SIZE and applies it when set.
// Returns the configured size and true when the env var was present and valid.
func ConfigureMaxBodySizeFromEnv() (int64, error) {
	v := os.Getenv("ACH_MAX_BODY_SIZE")
	if v == "" {
		return maxBodySize, nil
	}
	size, err := ParseMaxBodySize(v)
	if err != nil {
		return maxBodySize, err
	}
	SetMaxBodySize(size)
	return size, nil
}

func readBody(body io.ReadCloser) ([]byte, error) {
	defer body.Close()

	// Read one byte past the limit so we can reject oversized bodies instead of
	// silently truncating with io.LimitReader (which would leave a partial parse
	// that createFileEndpoint could still store).
	r := io.LimitReader(body, maxBodySize+1)

	bs, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("reading request body: %w", err)
	}
	if int64(len(bs)) > maxBodySize {
		return nil, fmt.Errorf("%w: max %d bytes", ErrRequestBodyTooLarge, maxBodySize)
	}
	return bs, nil
}

func decodeJSONBody(body io.ReadCloser, v any) error {
	bs, err := readBody(body)
	if err != nil {
		return err
	}
	return json.NewDecoder(bytes.NewReader(bs)).Decode(v)
}

type getFilesRequest struct {
	requestID string
}

type getFilesResponse struct {
	Files []*ach.File `json:"files"`
	Err   error       `json:"error"`
}

func (r getFilesResponse) count() int { return len(r.Files) }

func (r getFilesResponse) error() error { return r.Err }

func getFilesEndpoint(s Service) endpoint.Endpoint {
	return func(_ context.Context, _ interface{}) (interface{}, error) {
		return getFilesResponse{
			Files: s.GetFiles(),
			Err:   nil,
		}, nil
	}
}

func decodeGetFilesRequest(_ context.Context, r *http.Request) (interface{}, error) {
	return getFilesRequest{
		requestID: moovhttp.GetRequestID(r),
	}, nil
}

type getFileRequest struct {
	ID string

	requestID string
}

type getFileResponse struct {
	File *ach.File `json:"file"`
	Err  error     `json:"error"`
}

func (r getFileResponse) error() error { return r.Err }

func getFileEndpoint(s Service, logger log.Logger) endpoint.Endpoint {
	return func(_ context.Context, request interface{}) (interface{}, error) {
		req, ok := request.(getFileRequest)
		if !ok {
			return getFileResponse{Err: ErrFoundABug}, ErrFoundABug
		}

		f, err := s.GetFile(req.ID)

		if logger != nil {
			logger := logger.With(log.Fields{
				"files":     log.String("getFile"),
				"requestID": log.String(req.requestID),
			})
			if err != nil {
				logger.Error().LogError(err)
			} else {
				logger.Info().Log("get file")
			}
		}

		return getFileResponse{
			File: f,
			Err:  err,
		}, nil
	}
}

func decodeGetFileRequest(_ context.Context, r *http.Request) (interface{}, error) {
	vars := mux.Vars(r)
	id, ok := vars["id"]
	if !ok {
		return nil, ErrBadRouting
	}
	return getFileRequest{
		ID:        id,
		requestID: moovhttp.GetRequestID(r),
	}, nil
}

type deleteFileRequest struct {
	ID string

	requestID string
}

type deleteFileResponse struct {
	Err error `json:"err"`
}

// MarshalJSON returns the error under both "err" and "error". The "err" key is older and stays
// so existing clients keep working. The "error" key matches the other responses.
func (r deleteFileResponse) MarshalJSON() ([]byte, error) {
	var msg *string
	if r.Err != nil {
		s := r.Err.Error()
		msg = &s
	}
	return json.Marshal(struct {
		Err   *string `json:"err"`
		Error *string `json:"error"`
	}{msg, msg})
}

func (r deleteFileResponse) error() error { return r.Err }

func deleteFileEndpoint(s Service, logger log.Logger) endpoint.Endpoint {
	return func(_ context.Context, request interface{}) (interface{}, error) {
		req, ok := request.(deleteFileRequest)
		if !ok {
			return deleteFileResponse{Err: ErrFoundABug}, ErrFoundABug
		}

		filesDeleted.Add(1)

		err := s.DeleteFile(req.ID)

		if logger != nil {
			logger := logger.With(log.Fields{
				"files":     log.String("deleteFile"),
				"requestID": log.String(req.requestID),
			})
			if err != nil {
				logger.Error().LogError(err)
			} else {
				logger.Info().Log("delete file")
			}
		}

		return deleteFileResponse{
			Err: err,
		}, nil
	}
}

func decodeDeleteFileRequest(_ context.Context, r *http.Request) (interface{}, error) {
	vars := mux.Vars(r)
	id, ok := vars["id"]
	if !ok {
		return nil, ErrBadRouting
	}
	return deleteFileRequest{
		ID:        id,
		requestID: moovhttp.GetRequestID(r),
	}, nil
}

type buildFileRequest struct {
	ID string

	requestID string
}

type buildFileResponse struct {
	File *ach.File `json:"file"`
	Err  error     `json:"error"`
}

func (v buildFileResponse) error() error { return v.Err }

func buildFileEndpoint(s Service, r Repository, logger log.Logger) endpoint.Endpoint {
	return func(_ context.Context, request interface{}) (interface{}, error) {
		req, ok := request.(buildFileRequest)
		if !ok {
			return buildFileResponse{Err: ErrFoundABug}, ErrFoundABug
		}

		file, err := s.BuildFile(req.ID)

		logger := logger.With(log.Fields{
			"files":     log.String("buildFile"),
			"fileID":    log.String(req.ID),
			"requestID": log.String(req.requestID),
		})
		if err != nil {
			logger.Error().LogError(err)
		} else {
			logger.Info().Log("build file")
		}

		return buildFileResponse{
			File: file,
			Err:  err,
		}, nil
	}
}

func decodeBuildFileRequest(_ context.Context, r *http.Request) (interface{}, error) {
	vars := mux.Vars(r)
	id, ok := vars["id"]
	if !ok {
		return nil, ErrBadRouting
	}
	return buildFileRequest{
		ID:        id,
		requestID: moovhttp.GetRequestID(r),
	}, nil
}

type getFileContentsRequest struct {
	ID string

	requestID string

	lineEnding string
}

type getFileContentsResponse struct {
	Err error `json:"error"`
}

func (v getFileContentsResponse) error() error { return v.Err }

func getFileContentsEndpoint(s Service, logger log.Logger) endpoint.Endpoint {
	return func(_ context.Context, request interface{}) (interface{}, error) {
		req, ok := request.(getFileContentsRequest)
		if !ok {
			return getFileContentsResponse{Err: ErrFoundABug}, ErrFoundABug
		}

		opts := &ach.WriteOpts{LineEnding: req.lineEnding}
		r, err := s.GetFileContents(req.ID, opts)

		if logger != nil {
			logger := logger.With(log.Fields{
				"files":      log.String("getFileContents"),
				"requestID":  log.String(req.requestID),
				"lineEnding": log.String(req.lineEnding),
			})
			if err != nil {
				logger.Error().LogError(err)
			} else {
				logger.Info().Log("get file contents")
			}
		}
		if err != nil {
			return getFileContentsResponse{Err: err}, nil
		}

		return r, nil
	}
}

func decodeGetFileContentsRequest(_ context.Context, r *http.Request) (interface{}, error) {
	vars := mux.Vars(r)
	id, ok := vars["id"]
	if !ok {
		return nil, ErrBadRouting
	}
	return getFileContentsRequest{
		ID:         id,
		requestID:  moovhttp.GetRequestID(r),
		lineEnding: GetLineEnding(r),
	}, nil
}

// Inspects the `X-Line-Ending` header. If it is a valid value (CRLF | LF), returns the line ending associated
// with the selected enum value. Otherwise, defaults to Unix-style newline characters.
func GetLineEnding(r *http.Request) string {
	header := r.Header.Get("X-Line-Ending")
	if header == "CRLF" {
		return "\r\n"
	}
	return "\n"
}

type validateFileRequest struct {
	ID        string
	requestID string

	opts *ach.ValidateOpts

	// validateTotals also checks the stored file and batch control totals,
	// even when opts.SkipAll is set.
	validateTotals bool
}

type validateFileResponse struct {
	Err error `json:"error"`
}

func (v validateFileResponse) error() error { return v.Err }

func validateFileEndpoint(s Service, logger log.Logger) endpoint.Endpoint {
	return func(_ context.Context, request interface{}) (interface{}, error) {
		req, ok := request.(validateFileRequest)
		if !ok {
			return validateFileResponse{Err: ErrFoundABug}, ErrFoundABug
		}

		err := s.ValidateFile(req.ID, req.opts)
		if err == nil && req.validateTotals {
			err = validateFileTotals(s, req.ID)
		}
		if logger != nil {
			logger := logger.With(log.Fields{
				"files":     log.String("validateFile"),
				"requestID": log.String(req.requestID),
			})
			if err != nil {
				logger.Error().LogError(err)
			} else {
				logger.Info().Log("validate file")
			}
		}
		if err != nil { // wrap err with context
			err = fmt.Errorf("%v: %v", errInvalidFile, err)
		}
		return validateFileResponse{err}, nil
	}
}

// validateFileTotals compares the stored file and batch control records against
// values calculated from the batches and entries. It does not modify the file.
func validateFileTotals(s Service, id string) error {
	f, err := s.GetFile(id)
	if err != nil {
		return fmt.Errorf("problem reading file %s: %w", id, err)
	}
	return f.ValidateTotals()
}

func decodeValidateFileRequest(_ context.Context, r *http.Request) (interface{}, error) {
	vars := mux.Vars(r)
	id, ok := vars["id"]
	if !ok {
		return nil, ErrBadRouting
	}

	req := validateFileRequest{
		ID:        id,
		requestID: moovhttp.GetRequestID(r),
	}

	_, validateOpts, err := readValidateOpts(r)
	if err != nil {
		return nil, err
	}
	req.opts = validateOpts

	req.validateTotals, err = readValidateTotals(r)
	if err != nil {
		return nil, err
	}

	return req, nil
}

type balanceFileRequest struct {
	fileID    string
	offset    *ach.Offset
	requestID string
}

type balanceFileResponse struct {
	FileID string `json:"id"`
	Err    error  `json:"error"`
}

func balanceFileEndpoint(s Service, r Repository, logger log.Logger) endpoint.Endpoint {
	return func(_ context.Context, request interface{}) (interface{}, error) {
		req, ok := request.(balanceFileRequest)
		if !ok {
			return balanceFileResponse{Err: ErrFoundABug}, ErrFoundABug
		}
		balancedFile, err := s.BalanceFile(req.fileID, req.offset)
		if balancedFile != nil && logger != nil {
			logger := logger.With(log.Fields{
				"files":     log.String("balance file created " + balancedFile.ID),
				"requestID": log.String(req.requestID),
			})
			if err != nil {
				logger.Error().LogError(err)
			} else {
				logger.Info().Log("balance file")
			}
		}
		if err != nil {
			if logger != nil {
				logger := logger.With(log.Fields{
					"files":     log.String(fmt.Sprintf("problem balancing %s: %v", req.fileID, err)),
					"requestID": log.String(req.requestID),
				})
				if err != nil {
					logger.Error().LogError(err)
				} else {
					logger.Info().Log("balance file")
				}

			}
			return balanceFileResponse{Err: err}, err
		}
		return balanceFileResponse{
			FileID: balancedFile.ID,
		}, nil
	}
}

func decodeBalanceFileRequest(_ context.Context, r *http.Request) (interface{}, error) {
	vars := mux.Vars(r)
	fileID, ok := vars["fileID"]
	if !ok {
		return nil, ErrBadRouting
	}

	var off ach.Offset
	if err := decodeJSONBody(r.Body, &off); err != nil {
		if errors.Is(err, ErrRequestBodyTooLarge) {
			return nil, err
		}
		return nil, badRequest(fmt.Errorf("balance file: reading offset json: %w", err))
	}
	if off.RoutingNumber == "" || off.AccountNumber == "" || string(off.AccountType) == "" {
		return nil, badRequest(errors.New("missing some offset json fields: routingNumber, accountNumber and accountType are required"))
	}
	switch off.AccountType {
	case ach.OffsetChecking, ach.OffsetSavings:
	default:
		return nil, badRequest(errors.New("unknown offset account type: accountType must be checking or savings"))
	}
	return balanceFileRequest{
		fileID:    fileID,
		offset:    &off,
		requestID: moovhttp.GetRequestID(r),
	}, nil
}

type segmentFileIDRequest struct {
	fileID    string
	requestID string

	opts *ach.SegmentFileConfiguration
}

type segmentedFilesResponse struct {
	CreditFileID string    `json:"creditFileID"`
	CreditFile   *ach.File `json:"creditFile"`

	DebitFileID string    `json:"debitFileID"`
	DebitFile   *ach.File `json:"debitFile"`

	Err error `json:"error"`
}

func segmentFileIDEndpoint(s Service, r Repository, logger log.Logger) endpoint.Endpoint {
	return func(_ context.Context, request interface{}) (interface{}, error) {
		req, ok := request.(segmentFileIDRequest)
		if !ok {
			return segmentedFilesResponse{Err: ErrFoundABug}, ErrFoundABug
		}

		creditFile, debitFile, err := s.SegmentFileID(req.fileID, req.opts)

		if logger != nil {
			logger.With(log.Fields{
				"files":     log.String("segmentFileID"),
				"requestID": log.String(req.requestID),
			})
			if err != nil {
				logger.Error().LogError(err)
			} else {
				logger.Info().Log("segment fileID")
			}
		}
		if err != nil {
			return segmentedFilesResponse{Err: err}, err
		}

		var resp segmentedFilesResponse

		if creditFile.ID != "" {
			err = r.StoreFile(creditFile)
			if logger != nil && err != nil {
				logger.With(log.Fields{
					"files":     log.String("storeCreditFile"),
					"requestID": log.String(req.requestID),
				}).LogError(err)
			}
			resp.CreditFile = creditFile
			resp.CreditFileID = creditFile.ID
		}

		if debitFile.ID != "" {
			err = r.StoreFile(debitFile)
			if logger != nil && err != nil {
				logger.With(log.Fields{
					"files":     log.String("storeDebitFile"),
					"requestID": log.String(req.requestID),
				}).LogError(err)
			}
			resp.DebitFile = debitFile
			resp.DebitFileID = debitFile.ID
		}

		resp.Err = err

		return resp, nil
	}
}

func decodeSegmentFileIDRequest(_ context.Context, r *http.Request) (interface{}, error) {
	vars := mux.Vars(r)
	fileID, ok := vars["fileID"]
	if !ok {
		return nil, ErrBadRouting
	}

	req := segmentFileIDRequest{
		fileID:    fileID,
		requestID: moovhttp.GetRequestID(r),
	}

	var opts ach.SegmentFileConfiguration
	err := decodeJSONBody(r.Body, &opts)
	if errors.Is(err, ErrRequestBodyTooLarge) {
		return nil, err
	}
	if err == nil {
		req.opts = &opts
	}

	return req, nil
}

type segmentFileRequest struct {
	File      *ach.File
	requestID string

	opts         *ach.SegmentFileConfiguration
	validateOpts *ach.ValidateOpts
}

func segmentFileEndpoint(s Service, r Repository, logger log.Logger) endpoint.Endpoint {
	return func(_ context.Context, request interface{}) (interface{}, error) {
		req, ok := request.(segmentFileRequest)
		if !ok {
			return segmentedFilesResponse{Err: ErrFoundABug}, ErrFoundABug
		}

		if req.File != nil && req.validateOpts != nil {
			req.File.SetValidation(req.validateOpts)
		}

		creditFile, debitFile, err := s.SegmentFile(req.File, req.opts)
		if logger != nil {
			logger.With(log.Fields{
				"files":     log.String("segmentFile"),
				"requestID": log.String(req.requestID),
			})
			if err != nil {
				logger.Error().LogError(err)
			} else {
				logger.Info().Log("segment file")
			}
		}
		if err != nil {
			return segmentedFilesResponse{Err: err}, err
		}

		var resp segmentedFilesResponse

		if creditFile.ID != "" {
			err = r.StoreFile(creditFile)
			if logger != nil && err != nil {
				logger.With(log.Fields{
					"files":     log.String("storeCreditFile"),
					"requestID": log.String(req.requestID),
				}).LogError(err)
			}
			resp.CreditFile = creditFile
			resp.CreditFileID = creditFile.ID
		}

		if debitFile.ID != "" {
			err = r.StoreFile(debitFile)
			if logger != nil && err != nil {
				logger.With(log.Fields{
					"files":     log.String("storeDebitFile"),
					"requestID": log.String(req.requestID),
				}).LogError(err)
			}
			resp.DebitFile = debitFile
			resp.DebitFileID = debitFile.ID
		}

		resp.Err = err

		return resp, nil
	}
}

func decodeSegmentFileRequest(_ context.Context, r *http.Request) (interface{}, error) {
	var file *ach.File

	var wrapper struct {
		Opts         *ach.SegmentFileConfiguration `json:"opts"`
		ValidateOpts *ach.ValidateOpts             `json:"validateOpts"`
	}

	bs, err := readBody(r.Body)
	if err != nil {
		if errors.Is(err, ErrRequestBodyTooLarge) {
			return nil, err
		}
		return nil, badRequest(fmt.Errorf("segment file: %w", err))
	}
	if len(bytes.TrimSpace(bs)) == 0 {
		return nil, badRequest(fmt.Errorf("segment file: %w", ErrMissingFile))
	}

	if json.Valid(bs) {
		kv := make(map[string]json.RawMessage)

		err := json.NewDecoder(bytes.NewReader(bs)).Decode(&kv)
		if err != nil {
			return nil, badRequest(fmt.Errorf("segment file: reading request json: %w", err))
		}

		if vv, exists := kv["opts"]; vv != nil && exists {
			err = json.Unmarshal(vv, &wrapper.Opts)
			if err != nil {
				return nil, badRequest(fmt.Errorf("segment file: reading opts: %w", err))
			}
		}
		if vv, exists := kv["validateOpts"]; vv != nil && exists {
			err = json.Unmarshal(vv, &wrapper.ValidateOpts)
			if err != nil {
				return nil, badRequest(fmt.Errorf("segment file: reading validateOpts: %w", err))
			}
		}
		if vv, exists := kv["file"]; exists && !isJSONNull(vv) {
			file, err = ach.FileFromJSONWith(vv, wrapper.ValidateOpts)
			if err != nil {
				return nil, badRequest(fmt.Errorf("segment file: reading file: %w", err))
			}
		}
	} else {
		ff, err := ach.NewReader(bytes.NewReader(bs)).Read()
		if err != nil {
			return nil, badRequest(fmt.Errorf("segment file: reading file: %w", err))
		}
		file = &ff
	}

	if file == nil {
		return nil, badRequest(fmt.Errorf("segment file: %w: the json body needs a file field", ErrMissingFile))
	}

	return segmentFileRequest{
		File:         file,
		requestID:    moovhttp.GetRequestID(r),
		opts:         wrapper.Opts,
		validateOpts: wrapper.ValidateOpts,
	}, nil
}

// isJSONNull returns true when raw is the JSON value null.
func isJSONNull(raw json.RawMessage) bool {
	return bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

type flattenBatchesRequest struct {
	fileID    string
	requestID string
}

type flattenBatchesResponse struct {
	ID   string    `json:"id"`
	File *ach.File `json:"file"`
	Err  error     `json:"error"`
}

func flattenBatchesEndpoint(s Service, r Repository, logger log.Logger) endpoint.Endpoint {
	return func(_ context.Context, request interface{}) (interface{}, error) {
		req, ok := request.(flattenBatchesRequest)
		if !ok {
			return flattenBatchesResponse{Err: ErrFoundABug}, ErrFoundABug
		}
		flattenFile, err := s.FlattenBatches(req.fileID)
		if logger != nil {
			logger := logger.With(log.Fields{
				"files":     log.String("FlattenBatches"),
				"requestID": log.String(req.requestID),
			})
			if err != nil {
				logger.Error().LogError(err)
			} else {
				logger.Info().Log("flatten batches")
			}
		}
		if err != nil {
			return flattenBatchesResponse{Err: err}, err
		}
		if flattenFile.ID != "" {
			err = r.StoreFile(flattenFile)
			if logger != nil {
				logger := logger.With(log.Fields{
					"files":     log.String("storeFlattenFile"),
					"requestID": log.String(req.requestID),
				})
				if err != nil {
					logger.Error().LogError(err)
				} else {
					logger.Info().Log("flatten batches")
				}
			}
		}
		return flattenBatchesResponse{
			ID:   flattenFile.ID,
			File: flattenFile,
			Err:  err,
		}, nil
	}
}

func decodeFlattenBatchesRequest(_ context.Context, r *http.Request) (interface{}, error) {
	vars := mux.Vars(r)
	fileID, ok := vars["fileID"]
	if !ok {
		return nil, ErrBadRouting
	}
	return flattenBatchesRequest{
		fileID:    fileID,
		requestID: moovhttp.GetRequestID(r),
	}, nil
}

type mergeFilesRequest struct {
	FileIDs []string    `json:"fileIDs"`
	Files   []*ach.File `json:"files"`

	Conditions *ach.Conditions `json:"conditions"`

	RequestID string `json:"requestID"`
}

type mergeFilesResponse struct {
	Files []*ach.File `json:"files"`
	Err   error       `json:"error"`
}

func mergeFilesEndpoint(s Service, r Repository, logger log.Logger) endpoint.Endpoint {
	return func(_ context.Context, request interface{}) (interface{}, error) {
		req, ok := request.(mergeFilesRequest)
		if !ok {
			return mergeFilesResponse{Err: ErrFoundABug}, ErrFoundABug
		}

		merged, err := s.MergeFiles(req.FileIDs, req.Files, req.Conditions)
		if logger != nil {
			logger := logger.With(log.Fields{
				"file_ids":  log.Strings(req.FileIDs),
				"requestID": log.String(req.RequestID),
			})
			if err != nil {
				logger.Error().LogError(err)
			} else {
				logger.Info().Log("merging files")
			}
		}
		if err != nil {
			return mergeFilesResponse{Err: err}, err
		}

		for idx := range merged {
			err := r.StoreFile(merged[idx])
			if logger != nil {
				logger := logger.With(log.Fields{
					"file_ids":  log.Strings(req.FileIDs),
					"requestID": log.String(req.RequestID),
				})
				if err != nil {
					logger.Error().LogError(err)
				} else {
					logger.Info().Logf("merge created file %s", merged[idx].ID)
				}
			}
		}

		return mergeFilesResponse{
			Files: merged,
		}, nil
	}
}

func decodeMergeFilesRequest(_ context.Context, r *http.Request) (interface{}, error) {
	var req mergeFilesRequest
	err := decodeJSONBody(r.Body, &req)
	if err != nil {
		if errors.Is(err, ErrRequestBodyTooLarge) {
			return nil, err
		}
		return nil, badRequest(fmt.Errorf("decoding merge files json: %w", err))
	}

	req.RequestID = cmp.Or(req.RequestID, moovhttp.GetRequestID(r))

	return req, nil
}

type reverseFileRequest struct {
	fileID             string
	effectiveEntryDate time.Time
	requestID          string
}

type reverseFileResponse struct {
	ID   string    `json:"id"`
	File *ach.File `json:"file"`
	Err  error     `json:"error"`
}

func (r reverseFileResponse) error() error { return r.Err }

func reverseFileEndpoint(s Service, r Repository, logger log.Logger) endpoint.Endpoint {
	return func(_ context.Context, request interface{}) (interface{}, error) {
		req, ok := request.(reverseFileRequest)
		if !ok {
			return reverseFileResponse{Err: ErrFoundABug}, ErrFoundABug
		}

		reversedFile, err := s.ReverseFile(req.fileID, req.effectiveEntryDate)
		if logger != nil {
			logger := logger.With(log.Fields{
				"files":     log.String("ReverseFile"),
				"requestID": log.String(req.requestID),
			})
			if err != nil {
				logger.Error().LogError(err)
			} else {
				logger.Info().Log("reverse file")
			}
		}
		if err != nil {
			return reverseFileResponse{Err: err}, err
		}

		if reversedFile.ID != "" {
			err = r.StoreFile(reversedFile)
			if logger != nil && err != nil {
				logger.With(log.Fields{
					"files":     log.String("storeReversedFile"),
					"requestID": log.String(req.requestID),
				}).LogError(err)
			}
		}

		return reverseFileResponse{
			ID:   reversedFile.ID,
			File: reversedFile,
			Err:  err,
		}, nil
	}
}

func decodeReverseFileRequest(_ context.Context, r *http.Request) (interface{}, error) {
	vars := mux.Vars(r)
	fileID, ok := vars["fileID"]
	if !ok {
		return nil, ErrBadRouting
	}

	req := reverseFileRequest{
		fileID:    fileID,
		requestID: moovhttp.GetRequestID(r),
	}

	var body struct {
		EffectiveEntryDate base.Time `json:"effectiveEntryDate"`
	}
	if err := decodeJSONBody(r.Body, &body); err != nil && err != io.EOF {
		if errors.Is(err, ErrRequestBodyTooLarge) {
			return nil, err
		}
		return nil, fmt.Errorf("parsing reverse request: %w", err)
	}

	if body.EffectiveEntryDate.IsZero() {
		req.effectiveEntryDate = time.Now().In(time.UTC)
	} else {
		req.effectiveEntryDate = body.EffectiveEntryDate.Time
	}

	return req, nil
}
