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

package ach

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/moov-io/base"

	"github.com/stretchr/testify/require"
)

// mockFilePPD creates an ACH file with PPD batch and entry
func mockFilePPD(t testing.TB) *File {
	t.Helper()

	mockFile := NewFile()
	mockFile.ID = "fileId"
	mockFile.SetHeader(mockFileHeader())
	mockFile.Header.ID = mockFile.ID
	mockFile.Control = mockFileControl()
	mockFile.Control.ID = mockFile.ID
	mockBatch := mockBatchPPD(t)
	mockFile.AddBatch(mockBatch)

	require.NoError(t, mockFile.Create())

	require.Equal(t, mockFile.ID, mockFile.Header.ID)
	require.Equal(t, mockFile.ID, mockFile.Control.ID)

	return mockFile
}

func mockFileADV(t testing.TB) *File {
	mockFile := NewFile()
	mockFile.ID = "fileId"
	mockFile.SetHeader(mockFileHeader())
	mockFile.Header.ID = mockFile.ID
	mockFile.ADVControl = mockADVFileControl()
	mockFile.Control.ID = mockFile.ID
	mockBatchADV := mockBatchADV(t)
	mockFile.AddBatch(mockBatchADV)
	require.NoError(t, mockFile.Create())

	require.Equal(t, mockFile.ID, mockFile.Header.ID)
	require.Equal(t, mockFile.ID, mockFile.Control.ID)

	return mockFile
}

func TestFile_CreateWithoutValidation(t *testing.T) {
	file := NewFile()
	require.ErrorContains(t, file.Create(), "ImmediateDestination")

	file.SetValidation(&ValidateOpts{
		SkipAll: true,
	})
	require.NoError(t, file.Validate())
}

// testFileError validates a file error
func testFileError(t testing.TB) {
	err := &FileError{FieldName: "mock", Msg: "test message"}
	if err.Error() != "mock test message" {
		t.Error("FileError Error has changed formatting")
	}
}

// TestFileError tests validating a file error
func TestFileError(t *testing.T) {
	testFileError(t)
}

// BenchmarkFileError benchmarks validating a file error
func BenchmarkFileError(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testFileError(b)
	}
}

// TestFileEmptyError tests an empty file error
func TestFileEmptyError(t *testing.T) {
	file := &File{}
	if err := file.Create(); err == nil {
		t.Error("expected error")
	}
	err := file.Validate()
	msg := err.Error()
	if !strings.HasPrefix(msg, "ImmediateDestination") || !strings.Contains(msg, "is a mandatory field") {
		t.Errorf("got %q", err)
	}
}

// testFileBatchCount validates if calculated count is different from control
func testFileBatchCount(t testing.TB) {
	file := mockFilePPD(t)

	// More batches than the file control count.
	file.AddBatch(mockBatchPPD(t))
	err := file.Validate()
	if err != NewErrFileCalculatedControlEquality("BatchCount", 2, 1) {
		t.Errorf("%T: %s", err, err)
	}
}

// TestFileBatchCount tests validating if calculated count is different from control
func TestFileBatchCount(t *testing.T) {
	testFileBatchCount(t)
}

// BenchmarkFileBatchCount benchmarks validating if calculated count is different from control
func BenchmarkFileBatchCount(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testFileBatchCount(b)
	}
}

// testFileEntryAddenda validates an addenda entry
func testFileEntryAddenda(t testing.TB) {
	file := mockFilePPD(t)

	// more entries than the file control
	file.Control.EntryAddendaCount = 5
	err := file.Validate()
	if err != NewErrFileCalculatedControlEquality("EntryAddendaCount", 1, 5) {
		t.Errorf("%T: %s", err, err)
	}
}

// TestFileEntryAddenda tests validating an addenda entry
func TestFileEntryAddenda(t *testing.T) {
	testFileEntryAddenda(t)
}

// BenchmarkFileEntryAddenda benchmarks validating an addenda entry
func BenchmarkFileEntryAddenda(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testFileEntryAddenda(b)
	}
}

// testFileDebitAmount validates file total debit amount
func testFileDebitAmount(t testing.TB) {
	file := mockFilePPD(t)

	// inequality in total debit amount
	file.Control.TotalDebitEntryDollarAmountInFile = 63
	err := file.Validate()
	if err != NewErrFileCalculatedControlEquality("TotalDebitEntryDollarAmountInFile", 0, 63) {
		t.Errorf("%T: %s", err, err)
	}
}

// TestFileDebitAmount tests validating file total debit amount
func TestFileDebitAmount(t *testing.T) {
	testFileDebitAmount(t)
}

// BenchmarkFileDebitAmount benchmarks validating file total debit amount
func BenchmarkFileDebitAmount(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testFileDebitAmount(b)
	}
}

// testFileCreditAmount validates file total credit amount
func testFileCreditAmount(t testing.TB) {
	file := mockFilePPD(t)

	// inequality in total credit amount
	file.Control.TotalCreditEntryDollarAmountInFile = 63
	err := file.Validate()
	if err != NewErrFileCalculatedControlEquality("TotalCreditEntryDollarAmountInFile", 100000000, 63) {
		t.Errorf("%T: %s", err, err)
	}
}

// TestFileCreditAmount tests validating file total credit amount
func TestFileCreditAmount(t *testing.T) {
	testFileCreditAmount(t)
}

// BenchmarkFileCreditAmount benchmarks validating file total credit amount
func BenchmarkFileCreditAmount(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testFileCreditAmount(b)
	}
}

// testFileEntryHash validates entry hash
func testFileEntryHash(t testing.TB) {
	file := mockFilePPD(t)
	file.AddBatch(mockBatchPPD(t))
	if err := file.Create(); err != nil {
		t.Fatal(err)
	}
	file.Control.EntryHash = 63
	err := file.Validate()
	if err != NewErrFileCalculatedControlEquality("EntryHash", 46276020, 63) {
		t.Errorf("%T: %s", err, err)
	}
}

// TestFileEntryHash tests validating entry hash
func TestFileEntryHash(t *testing.T) {
	testFileEntryHash(t)
}

// BenchmarkFileEntryHash benchmarks validating entry hash
func BenchmarkFileEntryHash(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testFileEntryHash(b)
	}
}

func TestFileEntryHashOverflow(t *testing.T) {
	t.Run("Create should force a 10 digit entry hash", func(t *testing.T) {
		invalidEntryHash := 12345678912 // 11 digits
		validEntryHash := 2345678912    // 10 digits

		file := mockFilePPD(t)
		file.Batches[0].GetControl().EntryHash = invalidEntryHash
		if err := file.Create(); err != nil {
			t.Fatal(err)
		}

		if file.Control.EntryHash != validEntryHash {
			t.Fatalf("file control's entry hash: want %d, got %d", validEntryHash, invalidEntryHash)
		}
	})

	t.Run("Validate should not error on entry hash overflow", func(t *testing.T) {
		// Read a file where the calculated entry hash will overflow to 11 digits
		file, err := readACHFilepath(filepath.Join("cmd", "readACH", "201805101354.ach"))
		if err != nil {
			t.Fatal(err)
		}

		if err := file.Validate(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("Create should force a 10 digit entry hash on ADV files", func(t *testing.T) {
		// Each batch hash fits in 10 digits, but their sum does not:
		// 2 batches * 250 entries * 23138010 = 11569005000
		file := NewFile().SetHeader(mockFileHeader())
		for i := 0; i < 2; i++ {
			batch := NewBatchADV(mockBatchADVHeader())
			for j := 0; j < 250; j++ {
				batch.AddADVEntry(mockADVEntryDetail())
			}
			require.NoError(t, batch.Create())
			require.Equal(t, 5784502500, batch.GetADVControl().EntryHash)
			file.AddBatch(batch)
		}
		require.NoError(t, file.Create())
		require.Equal(t, 1569005000, file.ADVControl.EntryHash)
		require.NoError(t, file.Validate())

		var buf bytes.Buffer
		require.NoError(t, NewWriter(&buf).Write(file))
	})
}

// testFileBlockCount10 validates file block count
func testFileBlockCount10(t testing.TB) {
	file := NewFile().SetHeader(mockFileHeader())
	batch := NewBatchPPD(mockBatchPPDHeader())

	ed1 := mockEntryDetail()
	ed1.SetTraceNumber(mockBatchHeader().ODFIIdentification, 1)
	batch.AddEntry(ed1)
	ed2 := mockEntryDetail()
	ed2.SetTraceNumber(mockBatchHeader().ODFIIdentification, 2)
	batch.AddEntry(ed2)
	ed3 := mockEntryDetail()
	ed3.SetTraceNumber(mockBatchHeader().ODFIIdentification, 3)
	batch.AddEntry(ed3)
	ed4 := mockEntryDetail()
	ed4.SetTraceNumber(mockBatchHeader().ODFIIdentification, 4)
	batch.AddEntry(ed4)
	ed5 := mockEntryDetail()
	ed5.SetTraceNumber(mockBatchHeader().ODFIIdentification, 5)
	batch.AddEntry(ed5)
	ed6 := mockEntryDetail()
	ed6.SetTraceNumber(mockBatchHeader().ODFIIdentification, 6)
	batch.AddEntry(ed6)

	if err := batch.Create(); err != nil {
		t.Errorf("%T: %s", err, err)
	}
	file.AddBatch(batch)
	if err := file.Create(); err != nil {
		t.Errorf("%T: %s", err, err)
	}

	// ensure with 10 records in file we don't get 2 for a block count
	if file.Control.BlockCount != 1 {
		t.Error("BlockCount on 10 records is not equal to 1")
	}
	// make 11th record which should produce BlockCount of 2
	ed7 := mockEntryDetail()
	ed7.SetTraceNumber(mockBatchHeader().ODFIIdentification, 7)
	file.Batches[0].AddEntry(ed7)

	if err := file.Batches[0].Create(); err != nil {
		t.Fatal(err)
	} // File.Build does not re-build Batches
	if err := file.Create(); err != nil {
		t.Errorf("%T: %s", err, err)
	}
	if file.Control.BlockCount != 2 {
		t.Error("BlockCount on 11 records is not equal to 2")
	}
}

// TestFileBlockCount10 tests validating file block count
func TestFileBlockCount10(t *testing.T) {
	testFileBlockCount10(t)
}

// BenchmarkFileBlockCount10 benchmarks validating file block count
func BenchmarkFileBlockCount10(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testFileBlockCount10(b)
	}
}

// testFileBuildBadFileHeader validates a bad file header
func testFileBuildBadFileHeader(t testing.TB) {
	file := NewFile().SetHeader(FileHeader{})
	err := file.Create()
	if !base.Match(err, ErrConstructor) {
		t.Errorf("%T: %s", err, err)
	}
}

// TestFileBuildBadFileHeader tests validating a bad file header
func TestFileBuildBadFileHeader(t *testing.T) {
	testFileBuildBadFileHeader(t)
}

// BenchmarkFileBuildBadFileHeader benchmarks validating a bad file header
func BenchmarkFileBuildBadFileHeader(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testFileBuildBadFileHeader(b)
	}
}

// testFileBuildNoBatch validates a file with no batches
func testFileBuildNoBatch(t testing.TB) {
	file := NewFile().SetHeader(mockFileHeader())
	err := file.Create()
	if !base.Match(err, ErrFileNoBatches) {
		t.Errorf("%T: %s", err, err)
	}
}

// TestFileBuildNoBatch tests validating a file with no batches
func TestFileBuildNoBatch(t *testing.T) {
	testFileBuildNoBatch(t)
}

// BenchmarkFileBuildNoBatch benchmarks validating a file with no batches
func BenchmarkFileBuildNoBatch(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testFileBuildNoBatch(b)
	}
}

// testFileNotificationOfChange validates if a file contains
// BatchNOC notification of change
func testFileNotificationOfChange(t testing.TB) {
	file := NewFile().SetHeader(mockFileHeader())
	mockBatch := NewBatchPPD(mockBatchPPDHeader())
	mockBatch.AddEntry(mockPPDEntryDetailNOC())
	file.AddBatch(mockBatch)
	if err := file.Create(); err != nil {
		t.Fatal(err)
	}
	if file.NotificationOfChange[0] != mockBatch {
		t.Error("BatchCOR added to File.AddBatch should exist in NotificationOfChange")
	}
}

// TestFileNotificationOfChange tests validating if a file contains
// BatchNOC notification of change
func TestFileNotificationOfChange(t *testing.T) {
	testFileNotificationOfChange(t)
}

// BenchmarkFileNotificationOfChange benchmarks validating if a file contains
// BatchNOC notification of change
func BenchmarkFileNotificationOfChange(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testFileNotificationOfChange(b)
	}
}

// testFileReturnEntries validates file return entries
func testFileReturnEntries(t testing.TB) {
	// create or copy the entry to be returned record
	entry := mockEntryDetail()
	entry.AddendaRecordIndicator = 1
	// Add the addenda return with appropriate ReturnCode and addenda information
	entry.Addenda99 = mockAddenda99()
	entry.Category = CategoryReturn
	// create or copy the previous batch header of the item being returned
	batchHeader := mockBatchHeader()
	// create or copy the batch to be returned

	//batch, err := NewBatch(BatchParam{StandardEntryClass: batchHeader.StandardEntryClassCode})
	batch, err := NewBatch(batchHeader)

	if err != nil {
		t.Error(err.Error())
	}
	// Add the entry to be returned to the batch
	batch.AddEntry(entry)
	// Create the batch
	if err := batch.Create(); err != nil {
		t.Fatal(err)
	}
	// Add the batch to your file.
	file := NewFile().SetHeader(mockFileHeader())
	file.AddBatch(batch)
	// Create the return file
	if err := file.Create(); err != nil {
		t.Error(err.Error())
	}
}

// TestFileReturnEntries tests validating file return entries
func TestFileReturnEntries(t *testing.T) {
	testFileReturnEntries(t)
}

// BenchmarkFileReturnEntries benchmarks validating file return entries
func BenchmarkFileReturnEntries(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testFileReturnEntries(b)
	}
}

func TestFile__ValidateOptsJSON(t *testing.T) {
	file, err := ReadFile(filepath.Join("test", "testdata", "ppd-debit.ach"))
	require.NoError(t, err)

	file.SetValidation(&ValidateOpts{
		BypassOriginValidation: true,
	})

	bs, err := file.MarshalJSON()
	require.NoError(t, err)

	// zero out the file and verify we can read it all back
	file = NewFile()

	err = json.Unmarshal(bs, file)
	require.NoError(t, err)

	opts := file.GetValidation()
	require.True(t, opts.BypassOriginValidation)
	require.False(t, opts.BypassDestinationValidation)
}

func TestFileReadJSONFile(t *testing.T) {
	path := filepath.Join("test", "testdata", "ppd-valid.json")

	file, err := ReadJSONFile(path)
	require.NoError(t, err)
	require.Nil(t, file.GetValidation())

	// Ensure the file is valid
	if err := file.Create(); err != nil {
		t.Error(err)
	}
	if err := file.Validate(); err != nil {
		t.Error(err)
	}

	require.Equal(t, "1f707c97-da19-49d0-a3c9-49eebc042e68", file.ID)

	// Header
	if file.Header.ImmediateOrigin != "121042882" || file.Header.ImmediateOriginName != "Wells Fargo" {
		t.Errorf("origin=%s name=%s", file.Header.ImmediateOrigin, file.Header.ImmediateOriginName)
	}
	if file.Header.ImmediateDestination != "231380104" || file.Header.ImmediateDestinationName != "Citadel" {
		t.Errorf("destination=%s name=%s", file.Header.ImmediateDestination, file.Header.ImmediateDestinationName)
	}
	if file.Header.FileCreationTime != "0000" || file.Header.FileCreationDate != "181008" {
		t.Errorf("time=%v date=%v", file.Header.FileCreationTime, file.Header.FileCreationDate)
	}
	if v := file.Header.FileCreationTimeField(); v == "" || len(v) != 4 {
		t.Errorf("time=%v", v)
	}
	if v := file.Header.FileCreationDateField(); v != "181008" {
		t.Errorf("date=%v", v)
	}

	// Batches
	if len(file.Batches) != 1 {
		t.Errorf("got %d batches: %v", len(file.Batches), file.Batches)
	}
	batch := file.Batches[0]
	batchControl := batch.GetControl()
	if batchControl.EntryAddendaCount != 1 {
		t.Errorf("EntryAddendaCount: %d", batchControl.EntryAddendaCount)
	}

	// Control
	if file.Control.BatchCount != 1 {
		t.Errorf("BatchCount: %d", file.Control.BatchCount)
	}
	if file.Control.EntryAddendaCount != 1 {
		t.Errorf("File Control EntryAddendaCount: %d", file.Control.EntryAddendaCount)
	}
	if file.Control.TotalDebitEntryDollarAmountInFile != 0 || file.Control.TotalCreditEntryDollarAmountInFile != 100000 {
		t.Errorf("debit=%d credit=%d", file.Control.TotalDebitEntryDollarAmountInFile, file.Control.TotalCreditEntryDollarAmountInFile)
	}

	// ensure we error on struct tag unmarshal
	var f File
	bs, err := os.ReadFile(path)
	require.NoError(t, err)
	if err := json.Unmarshal(bs, &f); err != nil {
		t.Error(err)
	}
	if f.Header.ImmediateOrigin != "121042882" || f.Header.ImmediateDestination != "231380104" {
		t.Errorf("FileHeader=%#v", f.Header)
	}
	if err := f.Validate(); err != nil {
		t.Error(err)
	}

	if err := file.Validate(); err != nil {
		t.Error(err)
	}
}

func TestFileFromJSONWith(t *testing.T) {
	opts := &ValidateOpts{
		AllowZeroEntryAmount:   true,
		AllowSpecialCharacters: true,
	}

	bs, err := os.ReadFile(filepath.Join("test", "testdata", "ppd-valid-preserve-spaces.json"))
	require.NoError(t, err)

	file, err := FileFromJSONWith(bs, opts)
	require.NoError(t, err)

	found := file.GetValidation()
	require.True(t, found.PreserveSpaces)
	require.True(t, found.AllowZeroEntryAmount)
	require.True(t, found.AllowSpecialCharacters)

	// Check the entries
	entries := file.Batches[0].GetEntries()
	require.Len(t, entries, 2)

	for idx := range entries {
		found := entries[idx].validateOpts
		require.NotNil(t, found)

		require.True(t, found.PreserveSpaces)
		require.True(t, found.AllowZeroEntryAmount)
		require.True(t, found.AllowSpecialCharacters)
	}
}

// TestFile__jsonFileNoControlBlobs will read an ach.File from its JSON form, but the JSON has no
// batchControl or fileControl sub-objects.
func TestFile__jsonFileNoControlBlobs(t *testing.T) {
	path := filepath.Join("test", "testdata", "ppd-no-control-blobs-valid.json")
	bs, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	file, err := FileFromJSON(bs)
	if err != nil {
		t.Fatal(err)
	}

	if err := file.Create(); err != nil {
		t.Fatal(err)
	}
	if err := file.Validate(); err != nil {
		t.Fatal(err)
	}

	if file.ID != "adam-01" {
		t.Errorf("file.ID: %s", file.ID)
	}
}

func TestFile_overwriteDateTimeFields(t *testing.T) {
	now := time.Now()

	cases := []struct {
		fileCreationDate string
		fileCreationTime string

		expectedFileCreationDate string
		expectedFileCreationTime string
	}{
		{
			fileCreationDate: "",
			fileCreationTime: "",

			expectedFileCreationDate: now.Format("060102"),
			expectedFileCreationTime: now.Format("1504"),
		},
		{
			fileCreationDate: strings.Repeat(" ", 6),
			fileCreationTime: strings.Repeat(" ", 4),

			expectedFileCreationDate: strings.Repeat(" ", 6),
			expectedFileCreationTime: strings.Repeat(" ", 4),
		},
		{
			fileCreationDate: "261230",
			fileCreationTime: "",

			expectedFileCreationDate: "261230",
			expectedFileCreationTime: "0000",
		},
		{
			fileCreationDate: "261230",
			fileCreationTime: "1234",

			expectedFileCreationDate: "261230",
			expectedFileCreationTime: "1234",
		},
	}
	for _, tc := range cases {
		name := fmt.Sprintf("%s at %s", cmp.Or(tc.fileCreationDate, "empty"), cmp.Or(tc.fileCreationTime, "empty"))

		t.Run(name, func(t *testing.T) {
			file := mockFilePPD(t)
			file.Header.FileCreationDate = tc.fileCreationDate
			file.Header.FileCreationTime = tc.fileCreationTime

			file.overwriteDateTimeFields()

			require.Equal(t, tc.expectedFileCreationDate, file.Header.FileCreationDate)
			require.Equal(t, tc.expectedFileCreationDate, file.Header.FileCreationDateField())

			require.Equal(t, tc.expectedFileCreationTime, file.Header.FileCreationTime)
			require.Equal(t, tc.expectedFileCreationTime, file.Header.FileCreationTimeField())
		})
	}
}

func TestFile__rfc3339JSON(t *testing.T) {
	bs, err := os.ReadFile(filepath.Join("test", "testdata", "rfc3339.json"))
	if err != nil {
		t.Fatal(err)
	}
	file, err := FileFromJSON(bs)
	if err != nil {
		t.Fatal(err)
	}

	if file.ID != "rfc3339" {
		t.Fatalf("file.ID=%s", file.ID)
	}

	if file.Header.FileCreationDate != "091110" {
		t.Errorf("file.Header.FileCreationDate=%s", file.Header.FileCreationDate)
	}
	if file.Header.FileCreationTime != "2300" {
		t.Errorf("file.Header.FileCreationTime=%s", file.Header.FileCreationTime)
	}

	if len(file.Batches) != 1 {
		t.Fatalf("got %d Batches", len(file.Batches))
	}

	header := file.Batches[0].GetHeader()
	if header.CompanyDescriptiveDate != "SD2300" {
		t.Errorf("header.CompanyDescriptiveDate=%s", header.CompanyDescriptiveDate)
	}
	if header.EffectiveEntryDate != "091110" {
		t.Errorf("header.EffectiveEntryDate=%s", header.EffectiveEntryDate)
	}
}

func TestFile__iso8601JSON(t *testing.T) {
	bs, err := os.ReadFile(filepath.Join("test", "testdata", "iso8601.json"))
	if err != nil {
		t.Fatal(err)
	}
	file, err := FileFromJSON(bs)
	if err != nil {
		t.Fatal(err)
	}

	if file.ID != "iso8601" {
		t.Fatalf("file.ID=%s", file.ID)
	}

	if file.Header.FileCreationDate != "190920" {
		t.Errorf("file.Header.FileCreationDate=%s", file.Header.FileCreationDate)
	}
	if file.Header.FileCreationTime != "2114" {
		t.Errorf("file.Header.FileCreationTime=%s", file.Header.FileCreationTime)
	}

	if len(file.Batches) != 1 {
		t.Fatalf("got %d Batches", len(file.Batches))
	}

	header := file.Batches[0].GetHeader()
	if header.CompanyDescriptiveDate != "SD2114" {
		t.Errorf("header.CompanyDescriptiveDate=%s", header.CompanyDescriptiveDate)
	}
	if header.EffectiveEntryDate != "190920" {
		t.Errorf("header.EffectiveEntryDate=%s", header.EffectiveEntryDate)
	}
}

func TestFile__IATdatetimeParse(t *testing.T) {
	file, err := ReadJSONFile(filepath.Join("test", "testdata", "iat-debit.json"))
	if err != nil {
		t.Fatal(err)
	}

	if file.ID != "iat-datetime" {
		t.Fatalf("file.ID=%s", file.ID)
	}
	if len(file.IATBatches) != 1 {
		t.Errorf("got %d IAT batches", len(file.IATBatches))
	}
	if date := file.IATBatches[0].Header.EffectiveEntryDate; date != "190923" {
		t.Errorf("file.IATBatches[0].Header.EffectiveEntryDate=%s", date)
	}
}

func TestFile__IATEmptyCompanyIdentificationParse(t *testing.T) {
	file, err := ReadJSONFile(filepath.Join("test", "testdata", "iat-debit.json"))
	if err != nil {
		t.Fatal(err)
	}

	bc := file.IATBatches[0].GetControl()
	if bc == nil || bc.CompanyIdentification != "" {
		t.Errorf("file.IATBatches[0].Control.CompanyIdentification=expected no Company Identification, got %v", bc.CompanyIdentification)
	}
}

func TestFile__IATcompanyIdentificationParse(t *testing.T) {
	file, err := ReadJSONFile(filepath.Join("test", "testdata", "iat-debit-company-identification.json"))
	if err != nil {
		t.Fatal(err)
	}

	bc := file.IATBatches[0].GetControl()
	if bc == nil || bc.CompanyIdentification != "231380102" {
		t.Errorf("file.IATBatches[0].Control.CompanyIdentification=expected Company Identification 231380102, got %v", bc.CompanyIdentification)
	}
}

func TestFile__JsonBypassOrigin(t *testing.T) {
	path := filepath.Join("test", "testdata", "json-bypass-origin.json")
	opts := &ValidateOpts{
		BypassOriginValidation: true,
	}

	file, err := ReadJSONFileWith(path, opts)
	require.NoError(t, err)
	require.NoError(t, file.Validate())

	require.Equal(t, "adam-01", file.ID)
	require.Equal(t, "000000000", file.Header.ImmediateOrigin)
	require.Equal(t, "231380104", file.Header.ImmediateDestination)
	require.Equal(t, "181008", file.Header.FileCreationDate)
}

func TestFile__JsonBypassDestinationAndOrigin(t *testing.T) {
	path := filepath.Join("test", "testdata", "json-bypass-origin-and-destination.json")
	opts := &ValidateOpts{
		BypassOriginValidation:      true,
		BypassDestinationValidation: true,
	}

	file, err := ReadJSONFileWith(path, opts)
	require.NoError(t, err)
	require.NoError(t, file.Validate())

	require.Equal(t, "adam-01", file.ID)
	require.Equal(t, "000000000", file.Header.ImmediateOrigin)
	require.Equal(t, "000000000", file.Header.ImmediateDestination)
	require.Equal(t, "181008", file.Header.FileCreationDate)
}

func TestFile__datetimeParse(t *testing.T) {
	// from javascript: (new Date).toISOString()
	if ts, err := datetimeParse("2019-09-20T20:49:35.177Z"); err != nil {
		t.Error(err)
	} else {
		if v := ts.Format("060102"); v != "190920" {
			t.Errorf("got %s", v)
		}
	}

	// RFC3339 format
	if ts, err := datetimeParse("2019-09-23T09:50:52-07:00"); err != nil {
		t.Error(err)
	} else {
		if v := ts.Format("060102"); v != "190923" {
			t.Errorf("got %s", v)
		}
	}

	// other, expect zero time
	if ts, err := datetimeParse(""); !ts.IsZero() || err == nil {
		t.Errorf("ts=%v error=%v", ts, err)
	}
}

func TestFileADV__Success(t *testing.T) {
	fh := mockFileHeader()
	bh := mockBatchADVHeader()

	entryOne := mockADVEntryDetail()
	entryTwo := mockADVEntryDetail()
	entryTwo.SequenceNumber = 2

	// build the batch
	batch := NewBatchADV(bh)
	batch.AddADVEntry(entryOne)
	batch.AddADVEntry(entryTwo)
	if err := batch.Create(); err != nil {
		t.Fatalf("Unexpected error building batch: %s\n", err)
	}

	// build the file
	file := NewFile()
	file.SetHeader(fh)
	file.AddBatch(batch)
	if err := file.Create(); err != nil {
		t.Fatalf("Unexpected error building file: %s\n", err)
	}
}

func TestFileADVInvalid__StandardEntryClassCode(t *testing.T) {
	fh := mockFileHeader()

	// ADV
	bhADV := mockBatchADVHeader()
	entryADV := mockADVEntryDetail()

	// build the ADV batch
	batchADV := NewBatchADV(bhADV)
	batchADV.AddADVEntry(entryADV)

	if err := batchADV.Create(); err != nil {
		t.Fatalf("Unexpected error building batch: %s\n", err)
	}

	// PPD
	bhPPD := mockBatchPPDHeader()
	entryPPD := mockPPDEntryDetail()

	// build the PPD batch
	batchPPD, err := NewBatch(bhPPD)
	if err != nil {
		t.Fatalf("Unexpected error with NewBatch: %s\n", err)
	}
	batchPPD.AddEntry(entryPPD)

	if err := batchPPD.Create(); err != nil {
		t.Fatalf("Unexpected error building batch: %s\n", err)
	}

	// build the file
	file := NewFile()
	file.SetHeader(fh)
	file.AddBatch(batchADV)
	file.AddBatch(batchPPD)
	err = file.Create()
	if err != ErrFileADVOnly {
		t.Errorf("%T: %s", err, err)
	}
}

// TestFileADVEntryHash validates entry hash
func TestFileADVEntryHash(t *testing.T) {
	file := mockFileADV(t)
	file.AddBatch(mockBatchADV(t))
	if err := file.Create(); err != nil {
		t.Fatal(err)
	}
	file.ADVControl.EntryHash = 63
	err := file.Validate()
	if err != NewErrFileCalculatedControlEquality("EntryHash", 46276020, 63) {
		t.Errorf("%T: %s", err, err)
	}
}

// TestFileADVDebitAmount validates file total debit amount
func TestFileADVDebitAmount(t *testing.T) {
	file := mockFileADV(t)

	// inequality in total debit amount
	file.ADVControl.TotalDebitEntryDollarAmountInFile = 06
	err := file.Validate()
	if err != NewErrFileCalculatedControlEquality("TotalDebitEntryDollarAmountInFile", 0, 6) {
		t.Errorf("%T: %s", err, err)
	}
}

// TestFileADVCreditAmount validates file total credit amount
func TestFileADVCreditAmount(t *testing.T) {
	file := mockFileADV(t)

	// inequality in total credit amount
	file.ADVControl.TotalCreditEntryDollarAmountInFile = 07
	err := file.Validate()
	if err != NewErrFileCalculatedControlEquality("TotalCreditEntryDollarAmountInFile", 50000, 7) {
		t.Errorf("%T: %s", err, err)
	}
}

// TestFileADVEntryAddenda validates an addenda entry
func TestFileADVEntryAddenda(t *testing.T) {
	file := mockFileADV(t)

	// more entries than the file control
	file.ADVControl.EntryAddendaCount = 5
	err := file.Validate()
	if err != NewErrFileCalculatedControlEquality("EntryAddendaCount", 1, 5) {
		t.Errorf("%T: %s", err, err)
	}
}

// TestFileADVBatchCount validates if calculated count is different from control
func TestFileADVBatchCount(t *testing.T) {
	file := mockFileADV(t)

	// More batches than the file control count.
	file.AddBatch(mockBatchADV(t))
	err := file.Validate()
	if err != NewErrFileCalculatedControlEquality("BatchCount", 2, 1) {
		t.Errorf("%T: %s", err, err)
	}
}

// TestFileADVBlockCount10 validates file block count
func TestFileADVBlockCount10(t *testing.T) {
	file := NewFile().SetHeader(mockFileHeader())
	batchADV := NewBatchADV(mockBatchADVHeader())

	ed1 := mockADVEntryDetail()
	batchADV.AddADVEntry(ed1)

	ed2 := mockADVEntryDetail()
	ed2.SequenceNumber = 2
	batchADV.AddADVEntry(ed2)

	ed3 := mockADVEntryDetail()
	ed3.SequenceNumber = 3
	batchADV.AddADVEntry(ed3)

	ed4 := mockADVEntryDetail()
	ed4.SequenceNumber = 4
	batchADV.AddADVEntry(ed4)

	ed5 := mockADVEntryDetail()
	ed5.SequenceNumber = 5
	batchADV.AddADVEntry(ed5)

	ed6 := mockADVEntryDetail()
	ed6.SequenceNumber = 6
	batchADV.AddADVEntry(ed6)

	if err := batchADV.Create(); err != nil {
		t.Errorf("%T: %s", err, err)
	}
	file.AddBatch(batchADV)
	if err := file.Create(); err != nil {
		t.Errorf("%T: %s", err, err)
	}

	// ensure with 10 records in file we don't get 2 for a block count
	if file.ADVControl.BlockCount != 1 {
		t.Error("BlockCount on 10 records is not equal to 1")
	}
	// make 11th record which should produce BlockCount of 2
	ed7 := mockADVEntryDetail()
	ed7.SequenceNumber = 7
	file.Batches[0].AddADVEntry(ed7)

	if err := file.Batches[0].Create(); err != nil {
		t.Fatal(err)
	} // File.Build does not re-build Batches
	if err := file.Create(); err != nil {
		t.Errorf("%T: %s", err, err)
	}
	if file.ADVControl.BlockCount != 2 {
		t.Error("BlockCount on 11 records is not equal to 2")
	}
}

// TestFileADVControlValidate validates ADV File Control
func TestFileADVControlValidate(t *testing.T) {
	file := mockFileADV(t)

	file.ADVControl.TotalDebitEntryDollarAmountInFile = -100
	err := file.Validate()
	if !base.Match(err, NewErrFileCalculatedControlEquality("TotalDebitEntryDollarAmountInFile", 0, 0)) {
		t.Errorf("%T: %s", err, err)
	}
}

// TestFileControlValidate validates PPD File Control
func TestFileControlValidate(t *testing.T) {
	file := mockFilePPD(t)

	file.Control.TotalDebitEntryDollarAmountInFile = 22
	err := file.Validate()
	if !base.Match(err, NewErrFileCalculatedControlEquality("TotalDebitEntryDollarAmountInFile", 0, 22)) {
		t.Errorf("%T: %s", err, err)
	}
}

// TestBatchHeaderNil Batch Header Nil
func TestBatchHeaderNil(t *testing.T) {
	fh := mockFileHeader()
	bh := mockBatchPPDHeader()

	entryOne := mockPPDEntryDetail()

	// build the batch
	batch := NewBatchPPD(bh)
	batch.AddEntry(entryOne)

	if err := batch.Create(); err != nil {
		t.Fatalf("Unexpected error building batch: %s\n", err)
	}

	batch.Header = nil

	// build the file
	file := NewFile()
	file.SetHeader(fh)
	file.AddBatch(batch)
	if err := file.Create(); err != nil {
		t.Fatalf("Unexpected error building file: %s\n", err)
	}

}

// TestBatchControlNil Batch Control Nil
func TestBatchControlNil(t *testing.T) {
	fh := mockFileHeader()
	bh := mockBatchPPDHeader()

	entryOne := mockPPDEntryDetail()

	// build the batch
	batch := NewBatchPPD(bh)
	batch.AddEntry(entryOne)

	if err := batch.Create(); err != nil {
		t.Fatalf("Unexpected error building batch: %s\n", err)
	}

	batch.Control = nil

	// build the file
	file := NewFile()
	file.SetHeader(fh)
	file.AddBatch(batch)
	if err := file.Create(); err != nil {
		t.Fatalf("Unexpected error building file: %s\n", err)
	}

}

func TestFileReadEntriesNull(t *testing.T) {
	file, err := ReadJSONFile(filepath.Join("test", "testdata", "null-entries.json"))
	require.NoError(t, err)

	require.NotNil(t, file)
	require.NoError(t, file.Create())
	require.NoError(t, file.Validate())
}

func TestFileADV__readFromJson(t *testing.T) {
	path := filepath.Join("test", "testdata", "adv-valid.json")
	bs, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	file, err := FileFromJSON(bs)
	if err != nil {
		t.Fatal(err)
	}

	// Ensure the file is valid
	if err := file.Create(); err != nil {
		t.Error(err)
	}
	if err := file.Validate(); err != nil {
		t.Error(err)
	}

	if file.ID != "adv-01" {
		t.Errorf("file.ID: %s", file.ID)
	}

	// Header
	if file.Header.ImmediateOrigin != "121042882" || file.Header.ImmediateOriginName != "Wells Fargo" {
		t.Errorf("origin=%s name=%s", file.Header.ImmediateOrigin, file.Header.ImmediateOriginName)
	}
	if file.Header.ImmediateDestination != "231380104" || file.Header.ImmediateDestinationName != "Citadel" {
		t.Errorf("destination=%s name=%s", file.Header.ImmediateDestination, file.Header.ImmediateDestinationName)
	}
	if file.Header.FileCreationTime == "" || file.Header.FileCreationDate == "" {
		t.Errorf("time=%v date=%v", file.Header.FileCreationTime, file.Header.FileCreationDate)
	}

	// Batches
	if len(file.Batches) != 1 {
		t.Errorf("got %d batches: %v", len(file.Batches), file.Batches)
	}
	batch := file.Batches[0]
	batchADVControl := batch.GetADVControl()
	if batchADVControl.EntryAddendaCount != 1 {
		t.Errorf("EntryAddendaCount: %d", batchADVControl.EntryAddendaCount)
	}

	// Control
	if file.ADVControl.BatchCount != 1 {
		t.Errorf("BatchCount: %d", file.ADVControl.BatchCount)
	}
	if file.ADVControl.EntryAddendaCount != 1 {
		t.Errorf("File Control EntryAddendaCount: %d", file.ADVControl.EntryAddendaCount)
	}
	if file.ADVControl.TotalDebitEntryDollarAmountInFile != 0 || file.ADVControl.TotalCreditEntryDollarAmountInFile != 100000 {
		t.Errorf("debit=%d credit=%d", file.ADVControl.TotalDebitEntryDollarAmountInFile, file.ADVControl.TotalCreditEntryDollarAmountInFile)
	}

	// ensure we error on struct tag unmarshal
	var f File
	if err := json.Unmarshal(bs, &f); err != nil {
		t.Error(err)
	}
	if f.Header.ImmediateOrigin != "121042882" || f.Header.ImmediateDestination != "231380104" {
		t.Errorf("FileHeader=%#v", f.Header)
	}
	if err := f.Validate(); err != nil {
		t.Error(err)
	}

	if err := file.Validate(); err != nil {
		t.Error(err)
	}
}

func TestFile__readInvalidJson(t *testing.T) {
	path := filepath.Join("test", "testdata", "ppd-invalid.json")
	bs, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := FileFromJSON(bs); err == nil {
		t.Error("expected error")
	} else {
		if !strings.Contains(err.Error(), "problem reading File") {
			t.Fatal(err)
		}
	}

	// a file which fails .Validate()
	path = filepath.Join("test", "testdata", "ppd-invalid-EntryDetail-checkDigit.json")
	bs, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := FileFromJSON(bs); err == nil {
		t.Error("expected error")
	} else {
		if !strings.Contains(err.Error(), "batch #1 (PPD) FieldError RDFIIdentification 1 does not match calculated check digit 4") {
			t.Error(err)
		}
	}
}

func TestFileFromJSON_PPDWithOnlyADVEntries(t *testing.T) {
	bs := []byte(`{
		"fileHeader": {
			"immediateDestination": "231380104",
			"immediateOrigin": "121042882",
			"fileCreationDate": "181008",
			"fileIDModifier": "A",
			"immediateDestinationName": "Citadel",
			"immediateOriginName": "Wells Fargo"
		},
		"batches": [{
			"batchHeader": {
				"serviceClassCode": 200,
				"companyName": "Wells Fargo",
				"companyIdentification": "121042882",
				"standardEntryClassCode": "PPD",
				"companyEntryDescription": "Trans. Des",
				"effectiveEntryDate": "2018-10-09T00:00:00Z",
				"ODFIIdentification": "12104288",
				"batchNumber": 1
			},
			"advEntryDetails": [{
				"transactionCode": 81,
				"RDFIIdentification": "23138010",
				"checkDigit": "4",
				"DFIAccountNumber": "81967038518",
				"amount": 100000,
				"adviceRoutingNumber": "121042882",
				"fileIdentification": "11131",
				"individualName": "Steven Tander",
				"achOperatorRoutingNumber": "01100001",
				"julianDay": 2,
				"sequenceNumber": 1
			}]
		}]
	}`)
	_, err := FileFromJSON(bs)
	require.Error(t, err)
	require.True(t, base.Match(err, ErrBatchNoEntries), err)
}

func TestFile__readEmptyJson(t *testing.T) {
	bs := make([]byte, 0)
	_, err := FileFromJSON(bs)

	if err != nil {
		if strings.Contains(err.Error(), "no JSON data provided") {
		} else {
			t.Fatal(err)
		}
	}
}

func TestFile__readNoBatchesJson(t *testing.T) {
	path := filepath.Join("test", "testdata", "ppd-noBatches.json")
	bs, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	_, err = FileFromJSON(bs)

	if !base.Match(err, ErrConstructor) {
		t.Fatal(err)
	}
}

func TestFile__readInvalidFilesJson(t *testing.T) {
	path := filepath.Join("test", "testdata", "ppd-invalidFile.json")
	bs, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	_, err = FileFromJSON(bs)

	if !base.Match(err, ErrUpperAlpha) {
		t.Errorf("%T: %s", err, err)
	}
}

func TestFile_largeFileEntryHash(t *testing.T) {
	// To create a file
	fh := NewFileHeader()
	fh.ImmediateDestination = "231380104"
	fh.ImmediateOrigin = "121042882"
	fh.FileCreationDate = time.Now().Format("060102")
	fh.ImmediateDestinationName = "Citadel"
	fh.ImmediateOriginName = "Wells Fargo"
	file := NewFile()
	file.SetHeader(fh)

	// Create 2 Batches of SEC Code PPD

	bh := NewBatchHeader()
	bh.ServiceClassCode = MixedDebitsAndCredits
	bh.CompanyName = "Wells Fargo"
	bh.CompanyIdentification = "121042882"
	bh.StandardEntryClassCode = PPD
	bh.CompanyEntryDescription = "Trans. Description"
	bh.EffectiveEntryDate = time.Now().AddDate(0, 0, 1).Format("060102")
	bh.ODFIIdentification = "121042882"

	batch, _ := NewBatch(bh)

	// Create Entry
	entrySeq := 0
	for i := 0; i < 1250; i++ {
		entrySeq = entrySeq + 1

		entryEntrySeq := NewEntryDetail()
		entryEntrySeq.TransactionCode = CheckingCredit
		entryEntrySeq.SetRDFI("231380104")
		entryEntrySeq.DFIAccountNumber = "81967038518"
		entryEntrySeq.Amount = 100000
		entryEntrySeq.IndividualName = "Steven Tander"
		entryEntrySeq.SetTraceNumber(bh.ODFIIdentification, entrySeq)
		entryEntrySeq.IdentificationNumber = "#83738AB#"
		entryEntrySeq.Category = CategoryForward
		entryEntrySeq.AddendaRecordIndicator = 1

		// Add addenda record for an entry
		addendaEntrySeq := NewAddenda05()
		addendaEntrySeq.PaymentRelatedInformation = "bonus pay for amazing work on #OSS"
		entryEntrySeq.AddAddenda05(addendaEntrySeq)

		// Add entries
		batch.AddEntry(entryEntrySeq)

	}

	// Create the batch.
	if err := batch.Create(); err != nil {
		fmt.Printf("%T: %s", err, err)
	}

	// Add batch to the file
	file.AddBatch(batch)

	// Create the file
	if err := file.Create(); err != nil {
		t.Errorf("%T: %s", err, err)
	}
	// ensure we have a validated file structure
	if err := file.Validate(); err != nil {
		t.Errorf("Could not validate entire file: %v", err)
	}

	// Per BatchControl.Parse() and Batch.calculateEntryHash()
	// EntryHash is essentially the sum of all the RDFI routing numbers in the batch. If the sum exceeds 10 digits
	// (because you have lots of Entry Detail Records), lop off the most significant digits of the sum until there
	// are only 10.  This allows the entryHash to be 10 digits as per the ACH specification.

	testHash := 0
	for _, batch := range file.Batches {

		for _, entry := range batch.GetEntries() {

			entryRDFI, _ := strconv.Atoi(entry.RDFIIdentification)

			testHash = testHash + entryRDFI
		}

		if testHash != 28922512500 {
			t.Errorf("Expected '28922512500' Calculated Entry Hash: %d", testHash)
		}

		s := strconv.Itoa(testHash)
		ln := uint(len(s))
		if ln > 10 {
			s = s[ln-10:]
		}

		testHash, _ = strconv.Atoi(s)

		if testHash != 8922512500 {
			t.Errorf("Expected '8922512500' Calculated Entry Hash: %d", testHash)
		}
	}
}

func TestFile__RemoveBatch(t *testing.T) {
	file, err := readACHFilepath(filepath.Join("test", "testdata", "ppd-debit.ach"))
	if err != nil {
		t.Fatal(err)
	}
	if len(file.Batches) != 1 {
		t.Errorf("unexpected number of batches: %d", len(file.Batches))
	}

	// remove the batch and check
	file.RemoveBatch(file.Batches[0])
	if len(file.Batches) != 0 {
		t.Errorf("unexpected number of batches: %d", len(file.Batches))
	}

	// NOC Entries
	nocHeader := NewBatchHeader()
	nocHeader.ServiceClassCode = CreditsOnly
	nocHeader.StandardEntryClassCode = COR
	nocHeader.CompanyName = "Your Company, inc"
	nocHeader.CompanyIdentification = "121042882"
	nocHeader.CompanyEntryDescription = "Vendor Pay"
	nocHeader.ODFIIdentification = "121042882"
	noc := NewBatchCOR(nocHeader)
	nocED := mockCOREntryDetail()
	nocED.Addenda98 = mockAddenda98()
	nocED.Category = CategoryNOC
	nocED.AddendaRecordIndicator = 1
	noc.AddEntry(nocED)
	if err := noc.Create(); err != nil {
		t.Fatal(err)
	}
	file.AddBatch(noc)
	if len(file.NotificationOfChange) != 1 {
		t.Errorf("unexpected number of NOC batches: %d", len(file.NotificationOfChange))
	}
	file.RemoveBatch(noc)
	if len(file.NotificationOfChange) != 0 {
		t.Errorf("unexpected number of NOC batches: %d", len(file.NotificationOfChange))
	}

	// Returns
	file, err = readACHFilepath(filepath.Join("test", "testdata", "ppd-debit.ach"))
	if err != nil {
		t.Fatal(err)
	}
	if len(file.ReturnEntries) != 0 {
		t.Errorf("unexpected number of return entries: %d", len(file.ReturnEntries))
	}
	ppdHeader := mockBatchPPDHeader()
	ppd := NewBatchPPD(ppdHeader)
	ppdED := mockPPDEntryDetail()
	ppdED.Addenda99 = mockAddenda99()
	ppdED.Category = CategoryReturn
	ppd.AddEntry(ppdED)

	file.AddBatch(ppd)
	if len(file.ReturnEntries) != 1 {
		t.Errorf("unexpected number of return entries: %d", len(file.ReturnEntries))
	}
	file.RemoveBatch(ppd)
	if len(file.ReturnEntries) != 0 {
		t.Errorf("unexpected number of return entries: %d", len(file.ReturnEntries))
	}
}

func TestFile__SegmentFile(t *testing.T) {
	// open a file for reading. Any io.Reader Can be used
	f, err := os.Open(filepath.Join("test", "testdata", "ppd-mixedDebitCredit.ach"))

	if err != nil {
		t.Fatal(err)
	}
	r := NewReader(f)
	achFile, err := r.Read()
	if err != nil {
		t.Fatalf("Issue reading file: %+v \n", err)
	}

	// ensure we have a validated file structure
	if achFile.Validate(); err != nil {
		t.Fatalf("Could not validate entire read file: %v", err)
	}

	sfc := NewSegmentFileConfiguration()
	creditFile, debitFile, err := achFile.SegmentFile(sfc)

	if err != nil {
		t.Fatalf("Could not segment the file: %+v \n", err)
	}

	if err := creditFile.Validate(); err != nil {
		t.Fatalf("Credit file did not validate: %+v \n", err)
	}

	if err := debitFile.Validate(); err != nil {
		t.Fatalf("Debit File did not validate: %+v \n", err)
	}
}

func TestFile__SegmentFileCredit(t *testing.T) {
	f, err := os.Open(filepath.Join("test", "ach-ppd-read", "ppd-credit.ach"))
	if err != nil {
		t.Fatal(err)
	}
	r := NewReader(f)
	achFile, err := r.Read()
	if err != nil {
		t.Fatalf("Issue reading file: %+v \n", err)
	}

	// ensure we have a validated file structure
	if achFile.Validate(); err != nil {
		t.Fatalf("Could not validate entire read file: %v", err)
	}

	sfc := NewSegmentFileConfiguration()
	_, _, err = achFile.SegmentFile(sfc)

	if err != nil {
		if !base.Match(err, ErrFileNoBatches) {
			t.Errorf("%T: %s", err, err)
		}
	}
}

func TestFile__SegmentFileDebitOnly(t *testing.T) {
	f, err := os.Open(filepath.Join("test", "ach-ppd-read", "ppd-debit.ach"))
	if err != nil {
		t.Fatal(err)
	}
	r := NewReader(f)
	achFile, err := r.Read()
	if err != nil {
		t.Fatalf("Issue reading file: %+v \n", err)
	}

	// ensure we have a validated file structure
	if achFile.Validate(); err != nil {
		t.Fatalf("Could not validate entire read file: %v", err)
	}

	sfc := NewSegmentFileConfiguration()
	_, _, err = achFile.SegmentFile(sfc)

	if err != nil {
		if !base.Match(err, ErrFileNoBatches) {
			t.Errorf("%T: %s", err, err)
		}
	}

}

func TestFile__SegmentADVFile(t *testing.T) {
	bs, err := os.ReadFile(filepath.Join("test", "testdata", "adv-valid.json"))
	if err != nil {
		t.Fatal(err)
	}
	f, err := FileFromJSON(bs)
	if err != nil {
		t.Fatal(err)
	}

	creditFile, debitFile, err := f.SegmentFile(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(debitFile.Batches) != 0 {
		t.Fatalf("debitFile.Batches=%#v", debitFile.Batches)
	}
	if !creditFile.IsADV() {
		t.Errorf("creditFile.IsADV=%v", creditFile.IsADV())
	}
	if len(creditFile.Batches) != 1 {
		t.Fatalf("credit: batches=%d", len(creditFile.Batches))
	}

	creditADVEntries := creditFile.Batches[0].GetADVEntries()
	if len(creditADVEntries) != 1 {
		t.Errorf("creditADVEntries=%d", len(creditADVEntries))
	}

	entry := creditADVEntries[0]
	if entry.ID != "adv-01" {
		t.Errorf("ADV entry: %#v", entry)
	}
	if entry.TransactionCode != CreditForDebitsOriginated {
		t.Errorf("ADV entry: %#v", entry)
	}
	if entry.AdviceRoutingNumber != "121042882" {
		t.Errorf("ADV entry: %#v", entry)
	}
	if entry.FileIdentification != "11131" {
		t.Errorf("ADV entry: %#v", entry)
	}
	if entry.ACHOperatorRoutingNumber != "01100001" {
		t.Errorf("ADV entry: %#v", entry)
	}
}

func TestFile__SegmentADVFileDebit(t *testing.T) {
	bs, err := os.ReadFile(filepath.Join("test", "testdata", "adv-valid.json"))
	if err != nil {
		t.Fatal(err)
	}
	f, err := FileFromJSON(bs)
	if err != nil {
		t.Fatal(err)
	}

	// Force Batch Header and Control to ADV types
	bh := f.Batches[0].GetHeader()
	bh.ServiceClassCode = AutomatedAccountingAdvices
	f.Batches[0].SetHeader(bh)

	bc := f.Batches[0].GetControl()
	bc.ServiceClassCode = AutomatedAccountingAdvices
	f.Batches[0].SetControl(bc)

	// Force the ADVEntryDetail to Debit
	f.Batches[0].GetADVEntries()[0].TransactionCode = DebitForDebitsReceived
	f.Batches[0].GetADVControl().TotalDebitEntryDollarAmount = f.Batches[0].GetADVControl().TotalCreditEntryDollarAmount
	f.Batches[0].GetADVControl().TotalCreditEntryDollarAmount = 0
	f.ADVControl.TotalDebitEntryDollarAmountInFile = f.ADVControl.TotalCreditEntryDollarAmountInFile
	f.ADVControl.TotalCreditEntryDollarAmountInFile = 0

	creditFile, debitFile, err := f.SegmentFile(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(creditFile.Batches) != 0 {
		t.Fatalf("creditFile.Batches=%#v", creditFile.Batches)
	}
	if !debitFile.IsADV() {
		t.Fatalf("debitFile.IsADV=%v", debitFile.IsADV())
	}

	debitADVEntries := debitFile.Batches[0].GetADVEntries()

	if len(debitADVEntries) != 1 {
		t.Errorf("debitADVEntries=%d", len(debitADVEntries))
	}

	entry := debitADVEntries[0]
	if entry.ID != "adv-01" {
		t.Errorf("ADV entry: %#v", entry)
	}
	if entry.TransactionCode != DebitForDebitsReceived {
		t.Errorf("ADV entry: %#v", entry)
	}
	if entry.AdviceRoutingNumber != "121042882" {
		t.Errorf("ADV entry: %#v", entry)
	}
	if entry.FileIdentification != "11131" {
		t.Errorf("ADV entry: %#v", entry)
	}
	if entry.ACHOperatorRoutingNumber != "01100001" {
		t.Errorf("ADV entry: %#v", entry)
	}
}

func TestFile__SegmentADVFileBatchNumbers(t *testing.T) {
	advBatch := func(t *testing.T, transactionCodes ...int) *BatchADV {
		t.Helper()
		batch := NewBatchADV(mockBatchADVHeader())
		for _, code := range transactionCodes {
			entry := mockADVEntryDetail()
			entry.TransactionCode = code
			batch.AddADVEntry(entry)
		}
		require.NoError(t, batch.Create())
		return batch
	}

	cases := []struct {
		name           string
		firstBatchCode int
		creditBatches  int
		debitBatches   int
	}{
		{"credit batch then mixed batch", CreditForDebitsOriginated, 2, 1},
		{"debit batch then mixed batch", DebitForCreditsOriginated, 1, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			file := NewFile().SetHeader(mockFileHeader())
			file.AddBatch(advBatch(t, tc.firstBatchCode))
			file.AddBatch(advBatch(t, CreditForDebitsOriginated, DebitForCreditsOriginated))
			require.NoError(t, file.Create())

			creditFile, debitFile, err := file.SegmentFile(NewSegmentFileConfiguration())
			require.NoError(t, err)
			require.Len(t, creditFile.Batches, tc.creditBatches)
			require.Len(t, debitFile.Batches, tc.debitBatches)

			for _, f := range []*File{creditFile, debitFile} {
				for i, batch := range f.Batches {
					require.Equal(t, i+1, batch.GetHeader().BatchNumber)
					require.Equal(t, i+1, batch.GetADVControl().BatchNumber)
				}
				require.NoError(t, f.Validate())
			}
		})
	}
}

func TestSegmentFile_FileHeaderError(t *testing.T) {
	achFile := NewFile()

	sfc := NewSegmentFileConfiguration()
	_, _, err := achFile.SegmentFile(sfc)

	if err != nil {
		if !base.Match(err, ErrConstructor) {
			t.Errorf("%T: %s", err, err)
		}
	}
}

func TestFileSegmentFileBatchControlCreditAmount(t *testing.T) {
	// open a file for reading. Any io.Reader Can be used
	f, err := os.Open(filepath.Join("test", "testdata", "ppd-mixedDebitCredit.ach"))
	if err != nil {
		t.Fatal(err)
	}
	r := NewReader(f)
	achFile, err := r.Read()
	if err != nil {
		t.Fatalf("Issue reading file: %+v \n", err)
	}

	// ensure we have a validated file structure
	if achFile.Validate(); err != nil {
		t.Fatalf("Could not validate entire read file: %v", err)
	}

	sfc := NewSegmentFileConfiguration()
	creditFile, debitFile, err := achFile.SegmentFile(sfc)

	if err != nil {
		t.Fatalf("Could not segment the file: %+v \n", err)
	}

	if err := creditFile.Validate(); err != nil {
		t.Fatalf("Credit file did not validate: %+v \n", err)
	}

	if err := debitFile.Validate(); err != nil {
		t.Fatalf("Debit File did not validate: %+v \n", err)
	}

	if creditFile.Batches[0].GetControl().TotalCreditEntryDollarAmount != 200000000 {
		t.Errorf("expected %s received %v", "200000000", creditFile.Batches[0].GetControl().TotalCreditEntryDollarAmount)
	}
}

func TestFileSegmentFileBatchControlDebitAmount(t *testing.T) {
	// open a file for reading. Any io.Reader Can be used
	f, err := os.Open(filepath.Join("test", "testdata", "ppd-mixedDebitCredit.ach"))
	if err != nil {
		t.Fatal(err)
	}
	r := NewReader(f)
	achFile, err := r.Read()
	if err != nil {
		t.Fatalf("Issue reading file: %+v \n", err)
	}

	// ensure we have a validated file structure
	if achFile.Validate(); err != nil {
		t.Fatalf("Could not validate entire read file: %v", err)
	}

	sfc := NewSegmentFileConfiguration()
	creditFile, debitFile, err := achFile.SegmentFile(sfc)

	if err != nil {
		t.Fatalf("Could not segment the file: %+v \n", err)
	}

	if err := creditFile.Validate(); err != nil {
		t.Fatalf("Credit file did not validate: %+v \n", err)
	}

	if err := debitFile.Validate(); err != nil {
		t.Fatalf("Debit File did not validate: %+v \n", err)
	}

	if debitFile.Batches[0].GetControl().TotalDebitEntryDollarAmount != 200000000 {
		t.Errorf("expected %s received %v", "200000000", debitFile.Batches[0].GetControl().TotalDebitEntryDollarAmount)
	}
}

func TestFileSegmentFileCreditBatches(t *testing.T) {
	// open a file for reading. Any io.Reader Can be used
	f, err := os.Open(filepath.Join("test", "testdata", "ppd-mixedDebitCredit.ach"))
	if err != nil {
		t.Fatal(err)
	}
	r := NewReader(f)
	achFile, err := r.Read()
	if err != nil {
		t.Fatalf("Issue reading file: %+v \n", err)
	}

	// ensure we have a validated file structure
	if achFile.Validate(); err != nil {
		t.Fatalf("Could not validate entire read file: %v", err)
	}

	sfc := NewSegmentFileConfiguration()
	creditFile, debitFile, err := achFile.SegmentFile(sfc)

	if err != nil {
		t.Fatalf("Could not segment the file: %+v \n", err)
	}

	if err := creditFile.Validate(); err != nil {
		t.Fatalf("Credit file did not validate: %+v \n", err)
	}

	if err := debitFile.Validate(); err != nil {
		t.Fatalf("Debit File did not validate: %+v \n", err)
	}

	if len(creditFile.Batches) != 1 {
		t.Errorf("expected %s received %v", "1", len(creditFile.Batches))
	}
}

func TestFileSegmentFileDebitBatches(t *testing.T) {
	// open a file for reading. Any io.Reader Can be used
	f, err := os.Open(filepath.Join("test", "testdata", "ppd-mixedDebitCredit.ach"))
	if err != nil {
		t.Fatal(err)
	}
	r := NewReader(f)
	achFile, err := r.Read()
	if err != nil {
		t.Fatalf("Issue reading file: %+v \n", err)
	}

	// ensure we have a validated file structure
	if achFile.Validate(); err != nil {
		t.Fatalf("Could not validate entire read file: %v", err)
	}

	sfc := NewSegmentFileConfiguration()
	creditFile, debitFile, err := achFile.SegmentFile(sfc)

	if err != nil {
		t.Fatalf("Could not segment the file: %+v \n", err)
	}

	if err := creditFile.Validate(); err != nil {
		t.Fatalf("Credit file did not validate: %+v \n", err)
	}

	if err := debitFile.Validate(); err != nil {
		t.Fatalf("Debit File did not validate: %+v \n", err)
	}

	if len(debitFile.Batches) != 1 {
		t.Errorf("expected %s received %v", "1", len(debitFile.Batches))
	}
}

func TestSegmentFileCreditOnly(t *testing.T) {
	// write an ACH file into repository
	fd, err := os.Open(filepath.Join("test", "testdata", "ppd-valid.json"))
	if fd == nil {
		t.Fatalf("empty ACH file: %v", err)
	}
	defer fd.Close()
	bs, _ := io.ReadAll(fd)
	file, _ := FileFromJSON(bs)

	sfc := NewSegmentFileConfiguration()
	creditFile, debitFile, err := file.SegmentFile(sfc)

	if err != nil {
		t.Fatalf("Error: %v", err)
	}

	if len(creditFile.Batches) != 1 {
		t.Errorf("expected %s received %v", "1", len(creditFile.Batches))
	}

	if debitFile.ID != "" {
		t.Error("No Debit File")
	}
}

func TestSegmentFileDebitOnly(t *testing.T) {
	// write an ACH file into repository
	fd, err := os.Open(filepath.Join("test", "testdata", "ppd-valid-debit.json"))
	if fd == nil {
		t.Fatalf("empty ACH file: %v", err)
	}
	defer fd.Close()
	bs, _ := io.ReadAll(fd)
	file, _ := FileFromJSON(bs)

	sfc := NewSegmentFileConfiguration()
	creditFile, debitFile, err := file.SegmentFile(sfc)

	if err != nil {
		t.Fatalf("Error: %v", err)
	}

	if creditFile.ID != "" {
		t.Error("No Debit File")
	}

	if len(debitFile.Batches) != 1 {
		t.Errorf("expected %s received %v", "1", len(debitFile.Batches))
	}
}

func TestFileIATSegmentFileCreditOnly(t *testing.T) {
	// open a file for reading. Any io.Reader Can be used
	f, err := os.Open(filepath.Join("test", "ach-iat-read", "iat-credit.ach"))

	if err != nil {
		t.Fatal(err)
	}
	r := NewReader(f)
	achFile, err := r.Read()
	if err != nil {
		t.Fatalf("Issue reading file: %+v \n", err)
	}

	// ensure we have a validated file structure
	if achFile.Validate(); err != nil {
		t.Fatalf("Could not validate entire read file: %v", err)
	}

	sfc := NewSegmentFileConfiguration()
	creditFile, debitFile, err := achFile.SegmentFile(sfc)

	if err != nil {
		t.Fatalf("Could not segment the file: %+v \n", err)
	}

	if err := creditFile.Validate(); err != nil {
		t.Fatalf("Credit file did not validate: %+v \n", err)
	}

	if len(debitFile.IATBatches) > 0 {
		t.Fatalf("IATFile should not have IAT batches: %+v \n", err)
	}
}

func TestFileIATSegmentFileDebitOnly(t *testing.T) {
	// open a file for reading. Any io.Reader Can be used
	f, err := os.Open(filepath.Join("test", "testdata", "iat-debit.ach"))

	if err != nil {
		t.Fatal(err)
	}
	r := NewReader(f)
	achFile, err := r.Read()
	if err != nil {
		t.Fatalf("Issue reading file: %+v \n", err)
	}

	// ensure we have a validated file structure
	if achFile.Validate(); err != nil {
		t.Fatalf("Could not validate entire read file: %v", err)
	}

	sfc := NewSegmentFileConfiguration()
	creditFile, debitFile, err := achFile.SegmentFile(sfc)

	if err != nil {
		t.Fatalf("Could not segment the file: %+v \n", err)
	}

	if len(creditFile.IATBatches) > 0 {
		t.Fatalf("IATFile should not have IAT credit batches: %+v \n", err)
	}

	if err := debitFile.Validate(); err != nil {
		t.Fatalf("Debit file did not validate: %+v \n", err)
	}
}

// TestFileIAT__SegmentFile test segmenting and IAT File
func TestFileIAT__SegmentFile(t *testing.T) {
	// open a file for reading. Any io.Reader Can be used
	f, err := os.Open(filepath.Join("test", "testdata", "iat-mixedDebitCredit.ach"))

	if err != nil {
		t.Fatal(err)
	}
	r := NewReader(f)
	achFile, err := r.Read()
	if err != nil {
		t.Fatalf("Issue reading file: %+v \n", err)
	}

	// ensure we have a validated file structure
	if achFile.Validate(); err != nil {
		t.Fatalf("Could not validate entire read file: %v", err)
	}

	sfc := NewSegmentFileConfiguration()
	creditFile, debitFile, err := achFile.SegmentFile(sfc)

	if err != nil {
		t.Fatalf("Could not segment the file: %+v \n", err)
	}

	if err := creditFile.Validate(); err != nil {
		t.Fatalf("Credit file did not validate: %+v \n", err)
	}

	if err := debitFile.Validate(); err != nil {
		t.Fatalf("Debit File did not validate: %+v \n", err)
	}
}

// TestFile_FlattenFileOneBatchHeader
func TestFile_FlattenFileOneBatchHeader(t *testing.T) {
	// open a file for reading. Any io.Reader Can be used
	f, err := os.Open(filepath.Join("test", "testdata", "flattenBatchesOneBatchHeader.ach"))

	if err != nil {
		t.Fatal(err)
	}
	r := NewReader(f)
	achFile, err := r.Read()
	if err != nil {
		t.Fatalf("Issue reading file: %+v \n", err)
	}

	ff, err := achFile.FlattenBatches()
	if err != nil {
		t.Fatalf("Could not flatten the file: %+v \n", err)
	}
	if err := ff.Validate(); err != nil {
		t.Fatalf("Flattend file did not validate: %+v \n", err)
	}
}

// TestFileFlattenFileMultipleBatchHeaders
func TestFileFlattenFileMultipleBatchHeaders(t *testing.T) {
	// open a file for reading. Any io.Reader Can be used
	f, err := os.Open(filepath.Join("test", "testdata", "flattenBatchesMultipleBatchHeaders.ach"))

	if err != nil {
		t.Fatal(err)
	}
	r := NewReader(f)
	achFile, err := r.Read()
	if err != nil {
		t.Fatalf("Issue reading file: %+v \n", err)
	}

	ff, err := achFile.FlattenBatches()
	if err != nil {
		t.Fatalf("Could not flatten the file: %+v \n", err)
	}

	if err := ff.Validate(); err != nil {
		t.Fatalf("Flattend file did not validate: %+v \n", err)
	}
}

func TestFlattenFile_FileHeaderError(t *testing.T) {
	achFile := NewFile()

	_, err := achFile.FlattenBatches()

	if err != nil {
		if !base.Match(err, ErrConstructor) {
			t.Errorf("%T: %s", err, err)
		}
	}
}

// TestFile_FlattenFileOneIATBatchHeader
func TestFile_FlattenFileOneIATBatchHeader(t *testing.T) {
	// open a file for reading. Any io.Reader Can be used
	f, err := os.Open(filepath.Join("test", "testdata", "flattenIATBatchesOneBatchHeader.ach"))

	if err != nil {
		t.Fatal(err)
	}
	r := NewReader(f)
	achFile, err := r.Read()
	if err != nil {
		t.Fatalf("Issue reading file: %+v \n", err)
	}

	ff, err := achFile.FlattenBatches()

	if err != nil {
		t.Fatalf("Could not flatten the file: %+v \n", err)
	}

	if err := ff.Validate(); err != nil {
		t.Fatalf("Flattend file did not validate: %+v \n", err)
	}
}

// TestFileFlattenFileMultipleIATBatchHeaders
func TestFileFlattenFileMultipleIATBatchHeaders(t *testing.T) {
	// open a file for reading. Any io.Reader Can be used
	f, err := os.Open(filepath.Join("test", "testdata", "flattenIATBatchesMultipleBatchHeaders.ach"))

	if err != nil {
		t.Fatal(err)
	}
	r := NewReader(f)
	achFile, err := r.Read()
	if err != nil {
		t.Fatalf("Issue reading file: %+v \n", err)
	}

	ff, err := achFile.FlattenBatches()

	if err != nil {
		t.Fatalf("Could not flatten the file: %+v \n", err)
	}

	if err := ff.Validate(); err != nil {
		t.Fatalf("Flattend file did not validate: %+v \n", err)
	}
}

// TestFile_FlattenFileOneADVBatchHeader
func TestFile_FlattenFileOneADVBatchHeader(t *testing.T) {
	// open a file for reading. Any io.Reader Can be used
	f, err := os.Open(filepath.Join("test", "testdata", "flattenADVBatchesOneBatchHeader.ach"))

	if err != nil {
		t.Fatal(err)
	}
	r := NewReader(f)
	achFile, err := r.Read()
	if err != nil {
		t.Fatalf("Issue reading file: %+v \n", err)
	}

	ff, err := achFile.FlattenBatches()

	if err != nil {
		t.Fatalf("Could not flatten the file: %+v \n", err)
	}

	if err := ff.Validate(); err != nil {
		t.Fatalf("Flattend file did not validate: %+v \n", err)
	}
}

// TestFileFlattenFileMultipleADVBatchHeaders
func TestFileFlattenFileMultipleADVTBatchHeaders(t *testing.T) {
	// open a file for reading. Any io.Reader Can be used
	f, err := os.Open(filepath.Join("test", "testdata", "flattenADVBatchesMultipleBatchHeaders.ach"))

	if err != nil {
		t.Fatal(err)
	}
	r := NewReader(f)
	achFile, err := r.Read()
	if err != nil {
		t.Fatalf("Issue reading file: %+v \n", err)
	}

	ff, err := achFile.FlattenBatches()

	if err != nil {
		t.Fatalf("Could not flatten the file: %+v \n", err)
	}

	if err := ff.Validate(); err != nil {
		t.Fatalf("Flattend file did not validate: %+v \n", err)
	}
}

func TestFile__FlattenMicroDeposits(t *testing.T) {
	in, err := readACHFilepath(filepath.Join("test", "testdata", "two-micro-deposits.ach"))
	if err != nil {
		t.Fatal(err)
	}
	if len(in.Batches) != 2 {
		t.Fatalf("got %d batches", len(in.Batches))
	}
	if len(in.Batches[0].GetEntries()) != 3 || len(in.Batches[1].GetEntries()) != 3 {
		t.Fatal("unexpected EntryDetails in Batches")
	}

	out, err := in.FlattenBatches()
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Batches) != 1 {
		t.Fatalf("got %d batches", len(out.Batches))
	}

	entries := out.Batches[0].GetEntries()
	if len(entries) != 6 {
		t.Errorf("got %d entries", len(entries))
	}
	if err := out.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestFile__SetValidation(t *testing.T) {
	file, err := readACHFilepath(filepath.Join("test", "testdata", "web-debit.ach"))
	if err != nil {
		t.Fatal(err)
	}
	// Check before any modifications
	if err := file.Create(); err != nil {
		t.Fatal(err)
	}

	// modify Header
	file.Header.ImmediateOrigin = "123456789" // invalid routing number
	file.SetValidation(&ValidateOpts{
		BypassOriginValidation: true,
	})
	// Check we don't error
	if err := file.Create(); err != nil {
		t.Fatal(err)
	}

	// Override
	if err := file.Header.ValidateWith(&ValidateOpts{RequireABAOrigin: true}); err == nil {
		t.Error("expected error")
	}

	t.Logf("file.validateOpts=%#v", file.validateOpts)

	// nil File and set
	file = nil
	file.SetValidation(nil)
	file.SetValidation(&ValidateOpts{})
}

func TestFile__FileHeaderFormattingWithValidation(t *testing.T) {
	f := NewFile()
	f.ID = "foo"
	f.Header = mockFileHeader()
	f.AddBatch(mockBatchPPD(t))
	f.SetValidation(&ValidateOpts{
		BypassOriginValidation:      true,
		BypassDestinationValidation: true,
	})
	if err := f.Create(); err != nil {
		t.Fatal(err)
	}

	var b bytes.Buffer
	writer := NewWriter(&b)
	if err := writer.Write(f); err != nil {
		t.Fatal(err)
	}

	s, err := b.ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}

	want := fmt.Sprintf("101 %s %s", f.Header.ImmediateDestination, f.Header.ImmediateOrigin)
	if !strings.HasPrefix(s, want) {
		t.Fatalf("want \"%v\", got \"%v\"", want, s[:len(want)])
	}
}

func TestFile__AscendingBatchSequence(t *testing.T) {
	tests := []struct {
		desc        string
		sequence    []int
		expectedErr error
	}{
		{
			desc:        "success: strictly ascending",
			sequence:    []int{2, 5, 7, 9},
			expectedErr: nil,
		},
		{
			desc:        "descending then ascending",
			sequence:    []int{3, 2, 4},
			expectedErr: NewErrFileBatchNumberAscending(3, 2),
		},
		{
			desc:        "ascending then descending",
			sequence:    []int{2, 3, 2},
			expectedErr: NewErrFileBatchNumberAscending(3, 2),
		},
		{
			desc:        "equal values",
			sequence:    []int{2, 3, 3, 4},
			expectedErr: NewErrFileBatchNumberAscending(3, 3),
		},
	}

	for _, tt := range tests {
		t.Run(tt.desc, func(t *testing.T) {
			file := mockFilePPD(t)

			for _, num := range tt.sequence {
				mockBatch := mockBatchPPD(t)
				mockBatch.GetHeader().BatchNumber = num
				mockBatch.GetControl().BatchNumber = num
				file.AddBatch(mockBatch)
			}

			file.SetValidation(&ValidateOpts{PreserveBatchNumbers: true})
			if err := file.Create(); err != nil {
				t.Fatal(err)
			}

			// None of the tests should error if unordered batch numbers are allowed
			if err := file.ValidateWith(&ValidateOpts{AllowUnorderedBatchNumbers: true}); err != nil {
				t.Fatal(err)
			}

			err := file.Validate()
			if err != tt.expectedErr {
				t.Errorf("got: %v, want: %v", err, tt.expectedErr)
			}
		})
	}
}

func TestFile__IATBatchNumbersAscendApartFromDomestic(t *testing.T) {
	tests := []struct {
		desc          string
		domestic, iat []int
		expectedErr   error
	}{
		{desc: "IAT batches ascend between domestic batches", domestic: []int{1, 3}, iat: []int{2, 4}},
		{desc: "IAT batch numbers repeat", domestic: []int{1}, iat: []int{2, 2}, expectedErr: NewErrFileBatchNumberAscending(2, 2)},
		{desc: "IAT batch numbers descend", domestic: []int{1}, iat: []int{3, 2}, expectedErr: NewErrFileBatchNumberAscending(3, 2)},
		{desc: "IAT batch reuses a domestic number", domestic: []int{1, 2}, iat: []int{2}, expectedErr: NewErrFileBatchNumberAscending(2, 2)},
	}
	for _, tt := range tests {
		t.Run(tt.desc, func(t *testing.T) {
			file := NewFile()
			file.SetHeader(mockFileHeader())
			for _, num := range tt.domestic {
				batch := mockBatchPPD(t)
				batch.GetHeader().BatchNumber = num
				batch.GetControl().BatchNumber = num
				file.AddBatch(batch)
			}
			for _, num := range tt.iat {
				batch := mockIATBatch(t)
				batch.GetHeader().BatchNumber = num
				batch.GetControl().BatchNumber = num
				file.AddIATBatch(batch)
			}
			file.SetValidation(&ValidateOpts{PreserveBatchNumbers: true})
			require.NoError(t, file.Create())

			require.NoError(t, file.ValidateWith(&ValidateOpts{AllowUnorderedBatchNumbers: true}))
			require.Equal(t, tt.expectedErr, file.Validate())
		})
	}
}

func TestFile__AscendingBatchSequenceADV(t *testing.T) {
	file := mockFileADV(t)
	repeated := mockBatchADV(t)
	repeated.GetHeader().BatchNumber = file.Batches[0].GetHeader().BatchNumber
	file.AddBatch(repeated)
	file.SetValidation(&ValidateOpts{PreserveBatchNumbers: true})
	require.NoError(t, file.Create())

	require.NoError(t, file.ValidateWith(&ValidateOpts{AllowUnorderedBatchNumbers: true}))
	require.Equal(t, NewErrFileBatchNumberAscending(1, 1), file.Validate())
}

func TestFile__CreateAgainAfterAddBatch(t *testing.T) {
	batchNumbers := func(file *File) (headers, controls []int) {
		for _, batch := range file.Batches {
			headers = append(headers, batch.GetHeader().BatchNumber)
			controls = append(controls, batch.GetControl().BatchNumber)
		}
		for _, batch := range file.IATBatches {
			headers = append(headers, batch.GetHeader().BatchNumber)
			controls = append(controls, batch.GetControl().BatchNumber)
		}
		return headers, controls
	}

	t.Run("IAT batch", func(t *testing.T) {
		file := NewFile().SetHeader(mockFileHeader())
		file.AddBatch(mockBatchPPD(t))
		file.AddIATBatch(mockIATBatch(t))
		require.NoError(t, file.Create())

		// The file writes IAT batches last, so the new batch comes before
		// the IAT batch, which the first Create numbered 2.
		file.AddBatch(mockBatchPPD(t))
		require.NoError(t, file.Create())

		headers, controls := batchNumbers(file)
		require.Equal(t, []int{1, 2, 3}, headers)
		require.Equal(t, []int{1, 2, 3}, controls)
		require.Equal(t, 3, file.Control.BatchCount)
	})

	t.Run("caller set batch numbers", func(t *testing.T) {
		file := NewFile().SetHeader(mockFileHeader())
		for _, number := range []int{5, 7} {
			batch := mockBatchPPD(t)
			batch.GetHeader().BatchNumber = number
			batch.GetControl().BatchNumber = number
			file.AddBatch(batch)
		}
		iatBatch := mockIATBatch(t)
		iatBatch.GetHeader().BatchNumber = 9
		iatBatch.GetControl().BatchNumber = 9
		file.AddIATBatch(iatBatch)
		require.NoError(t, file.Create())
		require.NoError(t, file.Create())

		headers, controls := batchNumbers(file)
		require.Equal(t, []int{1, 2, 3}, headers)
		require.Equal(t, []int{1, 2, 3}, controls)
	})

	t.Run("PreserveBatchNumbers keeps caller numbers", func(t *testing.T) {
		file := NewFile().SetHeader(mockFileHeader())
		file.SetValidation(&ValidateOpts{PreserveBatchNumbers: true})
		for _, number := range []int{5, 7} {
			batch := mockBatchPPD(t)
			batch.GetHeader().BatchNumber = number
			batch.GetControl().BatchNumber = number
			file.AddBatch(batch)
		}
		iatBatch := mockIATBatch(t)
		iatBatch.GetHeader().BatchNumber = 9
		iatBatch.GetControl().BatchNumber = 9
		file.AddIATBatch(iatBatch)
		require.NoError(t, file.Create())
		require.NoError(t, file.Create())

		headers, controls := batchNumbers(file)
		require.Equal(t, []int{5, 7, 9}, headers)
		require.Equal(t, []int{5, 7, 9}, controls)
	})

	t.Run("JSON clone then add batch", func(t *testing.T) {
		file := NewFile().SetHeader(mockFileHeader())
		file.AddBatch(mockBatchPPD(t))
		file.AddIATBatch(mockIATBatch(t))
		require.NoError(t, file.Create())

		bs, err := json.Marshal(file)
		require.NoError(t, err)
		cloned, err := FileFromJSONWith(bs, &ValidateOpts{SkipAll: true})
		require.NoError(t, err)

		cloned.AddBatch(mockBatchPPD(t))
		require.NoError(t, cloned.Create())

		headers, controls := batchNumbers(cloned)
		require.Equal(t, []int{1, 2, 3}, headers)
		require.Equal(t, []int{1, 2, 3}, controls)
	})

	t.Run("default batch number 1 compacted", func(t *testing.T) {
		file := NewFile().SetHeader(mockFileHeader())
		file.AddBatch(mockBatchPPD(t))
		file.AddBatch(mockBatchPPD(t))
		file.AddIATBatch(mockIATBatch(t))
		require.NoError(t, file.Create())

		headers, controls := batchNumbers(file)
		require.Equal(t, []int{1, 2, 3}, headers)
		require.Equal(t, []int{1, 2, 3}, controls)
	})

	t.Run("read files then add batch", func(t *testing.T) {
		ppd, err := ReadFile(filepath.Join("test", "testdata", "ppd-debit.ach"))
		require.NoError(t, err)
		iat, err := ReadFile(filepath.Join("test", "testdata", "iat-debit.ach"))
		require.NoError(t, err)
		extra, err := ReadFile(filepath.Join("test", "testdata", "ppd-mixedDebitCredit.ach"))
		require.NoError(t, err)

		file := NewFile().SetHeader(ppd.Header)
		file.AddBatch(ppd.Batches[0])
		file.AddIATBatch(iat.IATBatches[0])
		file.AddBatch(extra.Batches[0])
		require.NoError(t, file.Create())

		headers, controls := batchNumbers(file)
		require.Equal(t, []int{1, 2, 3}, headers)
		require.Equal(t, []int{1, 2, 3}, controls)
	})

	t.Run("parsed descending batch numbers", func(t *testing.T) {
		file := NewFile().SetHeader(mockFileHeader())
		for _, number := range []int{3, 2, 1} {
			batch := mockBatchPPD(t)
			batch.GetHeader().BatchNumber = number
			batch.GetControl().BatchNumber = number
			file.AddBatch(batch)
		}
		require.NoError(t, file.Create())

		headers, controls := batchNumbers(file)
		require.Equal(t, []int{1, 2, 3}, headers)
		require.Equal(t, []int{1, 2, 3}, controls)
	})

	t.Run("PreserveBatchNumbers keeps descending numbers", func(t *testing.T) {
		file := NewFile().SetHeader(mockFileHeader())
		file.SetValidation(&ValidateOpts{PreserveBatchNumbers: true, AllowUnorderedBatchNumbers: true})
		for _, number := range []int{3, 2, 1} {
			batch := mockBatchPPD(t)
			batch.GetHeader().BatchNumber = number
			batch.GetControl().BatchNumber = number
			file.AddBatch(batch)
		}
		require.NoError(t, file.Create())

		headers, controls := batchNumbers(file)
		require.Equal(t, []int{3, 2, 1}, headers)
		require.Equal(t, []int{3, 2, 1}, controls)
		require.NoError(t, file.Validate())
	})
}

func TestFile_SkipValidation(t *testing.T) {
	file := mockFilePPD(t)
	file.validateOpts = &ValidateOpts{
		SkipAll: true,
	}

	file.Control.TotalDebitEntryDollarAmountInFile = 22
	err := file.Validate()
	require.NoError(t, err)

	file.validateOpts = nil
	err = file.ValidateWith(&ValidateOpts{
		SkipAll: true,
	})
	require.NoError(t, err)
}

func TestFile_ValidateOpts_Merge(t *testing.T) {
	first := &ValidateOpts{
		RequireABAOrigin: true,
		CheckTransactionCode: func(code int) error {
			return nil
		},
		CustomReturnCodes: true,
	}
	second := &ValidateOpts{
		RequireABAOrigin: false,
		PreserveSpaces:   true,
	}

	merged := first.merge(second)

	require.False(t, merged.SkipAll)                     // keep false when both are false
	require.True(t, merged.RequireABAOrigin)             // was true in first
	require.NotNil(t, merged.CheckTransactionCode)       // non-nil function
	require.NoError(t, merged.CheckTransactionCode(123)) // func always returns nil
	require.True(t, merged.CustomReturnCodes)
	require.True(t, merged.PreserveSpaces)

	// Now make sure that second's CheckTransactionCode can overwrite first's
	second.CheckTransactionCode = func(code int) error {
		return fmt.Errorf("code %d is invalid", code)
	}

	merged = first.merge(second)
	require.False(t, merged.SkipAll)               // keep false when both are false
	require.True(t, merged.RequireABAOrigin)       // was true in first
	require.NotNil(t, merged.CheckTransactionCode) // non-nil function
	require.ErrorContains(t, merged.CheckTransactionCode(123), "code 123 is invalid")
	require.True(t, merged.CustomReturnCodes)
	require.True(t, merged.PreserveSpaces)

	t.Run("empty", func(t *testing.T) {
		var empty *ValidateOpts
		full := &ValidateOpts{
			CustomReturnCodes: true,
		}

		require.Nil(t, empty.merge(empty))
		require.NotNil(t, empty.merge(full))
		require.NotNil(t, full.merge(empty))
	})
}

func TestFileJSON_ValidateOpts(t *testing.T) {
	file := mockFilePPD(t)
	file.SetValidation(&ValidateOpts{
		PreserveSpaces: true,
	})

	bs, err := json.Marshal(file)
	require.NoError(t, err)
	require.Contains(t, string(bs), `"preserveSpaces":true`)

	file, err = FileFromJSON(bs)
	require.NoError(t, err)
	require.True(t, file.GetValidation().PreserveSpaces)
}

func TestFileFromJSON_ValidateOpts(t *testing.T) {
	bs, err := os.ReadFile(filepath.Join("test", "testdata", "ppd-valid-preserve-spaces.json"))
	require.NoError(t, err)

	file, err := FileFromJSON(bs)
	require.NoError(t, err)
	require.NotNil(t, file)

	validateOpts := file.GetValidation()
	require.NotNil(t, validateOpts)
	require.True(t, validateOpts.PreserveSpaces)
}

func TestFileUnmarshal_MergeValidateOpts(t *testing.T) {
	// Create a file, set some validate opts and then unmarhsal, merging the validate opts
	file := NewFile()
	file.SetValidation(&ValidateOpts{
		AllowUnorderedBatchNumbers: true,
	})

	bs, err := os.ReadFile(filepath.Join("test", "testdata", "bypass.json"))
	require.NoError(t, err)

	err = json.Unmarshal(bs, file)
	require.NoError(t, err)

	opts := file.GetValidation()
	require.NotNil(t, opts)
	require.True(t, opts.PreserveSpaces)
	require.True(t, opts.BypassOriginValidation)
	require.True(t, opts.AllowUnorderedBatchNumbers)
	require.False(t, opts.AllowInvalidAmounts)
}

func TestFile_FlattenBatches_PreservesFileIDModifier(t *testing.T) {
	f := NewFile()
	f.SetHeader(mockFileHeader())
	f.Header.FileIDModifier = "B"
	batch1 := mockBatchPPD(t)
	f.AddBatch(batch1)

	err := f.Create()
	if err != nil {
		t.Fatal(err)
	}

	flattened, err := f.FlattenBatches()
	if err != nil {
		t.Fatal(err)
	}

	if flattened.Header.FileIDModifier != "B" {
		t.Errorf("FileIDModifier not preserved: want 'B' got %s", flattened.Header.FileIDModifier)
	}
}

func TestFileFromJSON_10DigitOrigin(t *testing.T) {
	bs, err := os.ReadFile(filepath.Join("test", "testdata", "origin10-digits.json"))
	require.NoError(t, err)

	file, err := FileFromJSON(bs)
	require.NoError(t, err)

	require.Equal(t, "B231380104", file.Header.ImmediateDestination)
	require.Equal(t, "A121042882", file.Header.ImmediateOrigin)
}

func TestFile_BypassBatchValidation(t *testing.T) {

	// By default, catching batch details error
	file := mockFilePPD(t)
	testBatch := file.Batches[0]
	entries := testBatch.GetEntries()
	entries[0].IndividualName = "testÑåṁe" // IndividualName was "Wade Arnold" in mocked entry

	err := file.Validate()
	require.Error(t, err)

	// With bypass flag, should not catch validation error
	err = file.ValidateWith(&ValidateOpts{
		BypassBatchValidation: true,
	})
	require.NoError(t, err)

	// If we change the file control, validation should then fail
	testControl := testBatch.GetControl()
	testControl.TotalCreditEntryDollarAmount = 50 // The mocked credit amount should be 100
	err = file.ValidateWith(&ValidateOpts{
		BypassBatchValidation: true,
	})
	require.Error(t, err)
}

func iatFileWithEntryAmount(t *testing.T, amount int) *File {
	t.Helper()
	file := NewFile().SetHeader(mockFileHeader())
	iat := mockIATBatch(t)
	iat.Entries[0].Amount = amount
	require.NoError(t, iat.build())
	file.AddIATBatch(iat)
	require.NoError(t, file.Create())
	return file
}

func advFileWithEntryAmount(t *testing.T, amount int) *File {
	t.Helper()
	file := NewFile().SetHeader(mockFileHeader())
	batch := NewBatchADV(mockBatchADVHeader())
	ed := mockADVEntryDetail()
	ed.Amount = amount
	batch.AddADVEntry(ed)
	require.NoError(t, batch.build())
	file.AddBatch(batch)
	require.NoError(t, file.Create())
	return file
}

func TestFile_IATAmountOverflowRejectedOnWrite(t *testing.T) {
	file := iatFileWithEntryAmount(t, 12345678901)

	require.ErrorContains(t, file.Validate(), "Amount 12345678901 does not match formatted value 2345678901")

	var buf bytes.Buffer
	require.ErrorContains(t, NewWriter(&buf).Write(file), "Amount 12345678901 does not match formatted value 2345678901")
	require.Zero(t, buf.Len())
}

func TestFile_IATAmountNegativeRejectedOnWrite(t *testing.T) {
	file := iatFileWithEntryAmount(t, -500)

	require.True(t, base.Match(file.Validate(), ErrNegativeAmount))

	var buf bytes.Buffer
	require.True(t, base.Match(NewWriter(&buf).Write(file), ErrNegativeAmount))
	require.Zero(t, buf.Len())
}

func TestFile_ADVAmountOverflowRejectedOnWrite(t *testing.T) {
	file := advFileWithEntryAmount(t, 1234567890123)

	require.ErrorContains(t, file.Validate(), "Amount 1234567890123 does not match formatted value 234567890123")

	var buf bytes.Buffer
	require.ErrorContains(t, NewWriter(&buf).Write(file), "Amount 1234567890123 does not match formatted value 234567890123")
	require.Zero(t, buf.Len())
}

func TestFile_ADVAmountNegativeRejectedOnWrite(t *testing.T) {
	file := advFileWithEntryAmount(t, -100)

	require.True(t, base.Match(file.Validate(), ErrNegativeAmount))

	var buf bytes.Buffer
	require.True(t, base.Match(NewWriter(&buf).Write(file), ErrNegativeAmount))
	require.Zero(t, buf.Len())
}

func TestFile_IATAmountOverflowBypassBatchValidation(t *testing.T) {
	file := iatFileWithEntryAmount(t, 12345678901)
	require.NoError(t, file.ValidateWith(&ValidateOpts{BypassBatchValidation: true}))
}

func TestFileFromJSON_IATAmountOverflow(t *testing.T) {
	bs, err := os.ReadFile(filepath.Join("test", "testdata", "iat-debit.json"))
	require.NoError(t, err)
	bs = bytes.Replace(bs, []byte(`"amount": 100000`), []byte(`"amount": 12345678901`), 1)

	_, err = FileFromJSON(bs)
	require.ErrorContains(t, err, "Amount 12345678901 does not match formatted value 2345678901")
}

func TestFileFromJSON_ADVAmountOverflow(t *testing.T) {
	bs, err := os.ReadFile(filepath.Join("test", "testdata", "adv-valid.json"))
	require.NoError(t, err)
	bs = bytes.Replace(bs, []byte(`"amount": 100000`), []byte(`"amount": 1234567890123`), 1)

	_, err = FileFromJSON(bs)
	require.ErrorContains(t, err, "Amount 1234567890123 does not match formatted value 234567890123")
}

// TestFile_ValidateTotals tests the ValidateTotals method
func TestFile_ValidateTotals(t *testing.T) {
	t.Run("after reading with ordinary validation disabled", func(t *testing.T) {
		input, err := os.ReadFile("test/testdata/ppd-debit-invalid-entryDetail-checkDigit.ach")
		require.NoError(t, err)
		reader := NewReader(bytes.NewReader(input))
		reader.SetValidation(&ValidateOpts{SkipAll: true})

		file, err := reader.Read()
		require.NoError(t, err)
		require.NoError(t, file.ValidateTotals())

		file.Control.TotalDebitEntryDollarAmountInFile++
		err = file.ValidateTotals()
		require.ErrorContains(t, err, "TotalDebitEntryDollarAmountInFile")

		file.Control.TotalDebitEntryDollarAmountInFile--
		file.Batches[0].GetEntries()[0].Amount++
		err = file.ValidateTotals()
		require.ErrorContains(t, err, "TotalDebitEntryDollarAmount")
	})

	t.Run("valid file with PPD batch", func(t *testing.T) {
		file := mockFilePPD(t)
		err := file.ValidateTotals()
		require.NoError(t, err)
	})

	t.Run("valid file with IAT batch", func(t *testing.T) {
		file := NewFile()
		file.SetHeader(mockFileHeader())
		iatBatch := mockIATBatch(t)
		file.AddIATBatch(iatBatch)
		require.NoError(t, file.Create())

		err := file.ValidateTotals()
		require.NoError(t, err)
	})

	t.Run("valid file with both PPD and IAT batches", func(t *testing.T) {
		file := mockFilePPD(t)
		iatBatch := mockIATBatch(t)
		file.AddIATBatch(iatBatch)
		require.NoError(t, file.Create())

		err := file.ValidateTotals()
		require.NoError(t, err)
	})

	t.Run("file entry addenda count error", func(t *testing.T) {
		file := mockFilePPD(t)
		// Corrupt the entry addenda count
		file.Control.EntryAddendaCount = 999

		err := file.ValidateTotals()
		require.Error(t, err)
		require.Contains(t, err.Error(), "EntryAddendaCount")
	})

	t.Run("file amount error", func(t *testing.T) {
		file := mockFilePPD(t)
		// Corrupt the total debit amount
		file.Control.TotalDebitEntryDollarAmountInFile = 999999

		err := file.ValidateTotals()
		require.Error(t, err)
		require.Contains(t, err.Error(), "TotalDebitEntryDollarAmountInFile")
	})

	t.Run("file entry hash error", func(t *testing.T) {
		file := mockFilePPD(t)
		// Corrupt the entry hash
		file.Control.EntryHash = 999999999

		err := file.ValidateTotals()
		require.Error(t, err)
		require.Contains(t, err.Error(), "EntryHash")
	})

	t.Run("batch ValidateTotals error", func(t *testing.T) {
		file := mockFilePPD(t)
		// Corrupt the batch entry count to trigger batch ValidateTotals error
		file.Batches[0].GetControl().EntryAddendaCount = 999

		err := file.ValidateTotals()
		require.Error(t, err)
		require.Contains(t, err.Error(), "EntryAddendaCount")
	})

	t.Run("IAT batch ValidateTotals error", func(t *testing.T) {
		file := NewFile()
		file.SetHeader(mockFileHeader())
		iatBatch := mockIATBatch(t)
		file.AddIATBatch(iatBatch)
		require.NoError(t, file.Create())

		// Corrupt the IAT batch entry count to trigger IAT batch ValidateTotals error
		file.IATBatches[0].GetControl().EntryAddendaCount = 999

		err := file.ValidateTotals()
		require.Error(t, err)
		require.Contains(t, err.Error(), "EntryAddendaCount")
	})

	t.Run("multiple batches with one invalid", func(t *testing.T) {
		file := mockFilePPD(t)
		// Add another valid batch
		file.AddBatch(mockBatchPPD(t))
		require.NoError(t, file.Create())

		// Corrupt the second batch
		file.Batches[1].GetControl().EntryAddendaCount = 999

		err := file.ValidateTotals()
		require.Error(t, err)
		require.Contains(t, err.Error(), "EntryAddendaCount")
	})

	t.Run("empty file", func(t *testing.T) {
		file := NewFile()
		file.SetHeader(mockFileHeader())
		file.Control = mockFileControl()
		file.Control.EntryAddendaCount = 0
		file.Control.TotalCreditEntryDollarAmountInFile = 0
		file.Control.TotalDebitEntryDollarAmountInFile = 0
		file.Control.EntryHash = 0
		file.Control.BatchCount = 0

		err := file.ValidateTotals()
		require.NoError(t, err)
	})

	t.Run("file with zero amounts", func(t *testing.T) {
		file := NewFile()
		file.SetHeader(mockFileHeader())

		// Create a batch with zero amounts
		bh := mockBatchPPDHeader()
		batch := NewBatchPPD(bh)
		entry := mockPPDEntryDetail()
		entry.Amount = 0
		batch.AddEntry(entry)
		batch.GetControl().EntryAddendaCount = 1
		batch.GetControl().EntryHash = batch.calculateEntryHash()
		file.AddBatch(batch)
		require.NoError(t, file.Create())

		err := file.ValidateTotals()
		require.NoError(t, err)
	})
}

// TestFile_ValidateTotals_FileControlErrors tests specific file control validation errors
func TestFile_ValidateTotals_FileControlErrors(t *testing.T) {
	t.Run("credit amount mismatch", func(t *testing.T) {
		file := mockFilePPD(t)
		// Change entry to credit and corrupt file control credit amount
		file.Batches[0].GetEntries()[0].TransactionCode = CheckingCredit
		file.Batches[0].GetEntries()[0].Amount = 100000
		require.NoError(t, file.Create())
		file.Control.TotalCreditEntryDollarAmountInFile = 999999

		err := file.ValidateTotals()
		require.Error(t, err)
		require.Contains(t, err.Error(), "TotalCreditEntryDollarAmountInFile")
	})

	t.Run("batch count mismatch", func(t *testing.T) {
		file := mockFilePPD(t)
		// Add another batch but don't update file control
		file.AddBatch(mockBatchPPD(t))
		file.Control.BatchCount = 1 // Should be 2

		err := file.ValidateTotals()
		require.Error(t, err)
	})
}

func TestFile_isBatchCount(t *testing.T) {
	t.Run("valid batch count non-ADV", func(t *testing.T) {
		file := mockFilePPD(t)
		err := file.isBatchCount(false)
		require.NoError(t, err)
	})

	t.Run("invalid batch count non-ADV", func(t *testing.T) {
		file := mockFilePPD(t)
		file.Control.BatchCount = 999
		err := file.isBatchCount(false)
		require.Error(t, err)
		require.Contains(t, err.Error(), "BatchCount")
	})

	t.Run("valid batch count ADV", func(t *testing.T) {
		file := mockFileADV(t)
		err := file.isBatchCount(true)
		require.NoError(t, err)
	})

	t.Run("invalid batch count ADV", func(t *testing.T) {
		file := mockFileADV(t)
		file.ADVControl.BatchCount = 999
		err := file.isBatchCount(true)
		require.Error(t, err)
		require.Contains(t, err.Error(), "BatchCount")
	})

	t.Run("multiple batches", func(t *testing.T) {
		file := mockFilePPD(t)
		file.AddBatch(mockBatchPPD(t))
		require.NoError(t, file.Create())

		err := file.isBatchCount(false)
		require.NoError(t, err)
	})

	t.Run("with IAT batches", func(t *testing.T) {
		file := mockFilePPD(t)
		file.AddIATBatch(mockIATBatch(t))
		require.NoError(t, file.Create())

		err := file.isBatchCount(false)
		require.NoError(t, err)

		file.Control.BatchCount = 1
		want := NewErrFileCalculatedControlEquality("BatchCount", 2, 1)
		require.ErrorIs(t, file.Validate(), want)
		require.ErrorIs(t, file.ValidateTotals(), want)
	})
}

// Check the line numbers computed by Create()
func TestFileLineNumbers(t *testing.T) {
	file := mockFilePPD(t)

	// expected line numbers:
	// 1: fh
	// 2: bh
	// 3: ed
	// 4: bc
	// 5: fc
	require.Equal(t, 1, file.Header.LineNumber)
	require.Equal(t, 2, file.Batches[0].GetHeader().LineNumber)
	require.Equal(t, 3, file.Batches[0].GetEntries()[0].LineNumber)
	require.Equal(t, 4, file.Batches[0].GetControl().LineNumber)
	require.Equal(t, 5, file.Control.LineNumber)

	// add a single entry IAT Batch (with addendas)
	newBatch := mockIATBatch(t)
	file.AddIATBatch(newBatch)
	file.Create()

	// expected line numbers:
	// 1: fh
	// 2: bh
	// 3: ed
	// 4: bc
	// 5: bh
	// 6: ed
	// 7: addenda10
	// 8: addenda11
	// 9: addenda12
	// 10: addenda13
	// 11: addenda14
	// 12: addenda15
	// 13: addenda16
	// 14: bc
	// 15: fc
	require.Equal(t, 1, file.Header.LineNumber)
	require.Equal(t, 2, file.Batches[0].GetHeader().LineNumber)
	require.Equal(t, 3, file.Batches[0].GetEntries()[0].LineNumber)
	require.Equal(t, 4, file.Batches[0].GetControl().LineNumber)
	require.Equal(t, 5, file.IATBatches[0].GetHeader().LineNumber)
	require.Equal(t, 6, file.IATBatches[0].GetEntries()[0].LineNumber)
	require.Equal(t, 7, file.IATBatches[0].GetEntries()[0].Addenda10.LineNumber)
	require.Equal(t, 8, file.IATBatches[0].GetEntries()[0].Addenda11.LineNumber)
	require.Equal(t, 9, file.IATBatches[0].GetEntries()[0].Addenda12.LineNumber)
	require.Equal(t, 10, file.IATBatches[0].GetEntries()[0].Addenda13.LineNumber)
	require.Equal(t, 11, file.IATBatches[0].GetEntries()[0].Addenda14.LineNumber)
	require.Equal(t, 12, file.IATBatches[0].GetEntries()[0].Addenda15.LineNumber)
	require.Equal(t, 13, file.IATBatches[0].GetEntries()[0].Addenda16.LineNumber)
	require.Equal(t, 14, file.IATBatches[0].GetControl().LineNumber)
	require.Equal(t, 15, file.Control.LineNumber)
}

func TestFile__SegmentFileIATPreservesPaymentInstructions(t *testing.T) {
	f, err := os.Open(filepath.Join("test", "testdata", "iat-mixedDebitCredit.ach"))
	require.NoError(t, err)
	defer f.Close()

	achFile, err := NewReader(f).Read()
	require.NoError(t, err)

	// Overlay non-default IAT header fields so a missed copy cannot match NewIATBatchHeader zeros.
	header := achFile.IATBatches[0].GetHeader()
	header.IATIndicator = IATCOR
	header.ForeignExchangeIndicator = "FV"
	header.ForeignExchangeReferenceIndicator = 1
	header.ForeignExchangeReference = "1.250000"
	header.SettlementDate = "100"
	header.OriginatorStatusCode = 1
	require.NoError(t, achFile.Validate())

	creditFile, debitFile, err := achFile.SegmentFile(NewSegmentFileConfiguration())
	require.NoError(t, err)

	for _, tc := range []struct {
		name string
		file *File
	}{
		{"credit", creditFile},
		{"debit", debitFile},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Len(t, tc.file.IATBatches, 1)
			got := tc.file.IATBatches[0].GetHeader()
			require.Equal(t, IATCOR, got.IATIndicator)
			require.Equal(t, "FV", got.ForeignExchangeIndicator)
			require.Equal(t, 1, got.ForeignExchangeReferenceIndicator)
			require.Equal(t, "1.250000", got.ForeignExchangeReference)
			require.Equal(t, "190808", got.EffectiveEntryDate)
			require.Equal(t, "100", got.SettlementDate)
			require.Equal(t, 1, got.OriginatorStatusCode)
		})
	}
}

func TestFile__SegmentFileIATKeepsTraceNumbers(t *testing.T) {
	f, err := os.Open(filepath.Join("test", "testdata", "iat-mixedDebitCredit.ach"))
	require.NoError(t, err)
	defer f.Close()

	achFile, err := NewReader(f).Read()
	require.NoError(t, err)

	// Use trace numbers which differ from what Create would generate
	entries := achFile.IATBatches[0].GetEntries()
	for i, entry := range entries {
		entry.SetTraceNumber(achFile.IATBatches[0].GetHeader().ODFIIdentification, 100+i)
	}
	require.NoError(t, achFile.IATBatches[0].Create())
	require.NoError(t, achFile.Create())

	var expected []string
	for _, entry := range entries {
		expected = append(expected, entry.TraceNumber)
	}

	creditFile, debitFile, err := achFile.SegmentFile(NewSegmentFileConfiguration())
	require.NoError(t, err)

	var original []string
	for _, entry := range achFile.IATBatches[0].GetEntries() {
		original = append(original, entry.TraceNumber)
	}
	require.Equal(t, expected, original)

	var segmented []string
	for _, file := range []*File{creditFile, debitFile} {
		require.Len(t, file.IATBatches, 1)
		for _, entry := range file.IATBatches[0].GetEntries() {
			segmented = append(segmented, entry.TraceNumber)
			require.Equal(t, entry.TraceNumber[8:], fmt.Sprintf("%07d", entry.Addenda10.EntryDetailSequenceNumber))
		}
	}
	require.ElementsMatch(t, expected, segmented)
}

func TestFileValidate_IATBatches(t *testing.T) {
	for _, invalid := range []bool{false, true} {
		t.Run(fmt.Sprintf("invalid=%v", invalid), func(t *testing.T) {
			file, err := ReadJSONFile("test/testdata/iat-debit.json")
			require.NoError(t, err)
			require.NoError(t, file.Validate())
			if invalid {
				file.IATBatches[0].Header.ISODestinationCountryCode = "ZZ"
			}

			for name, validate := range map[string]func() error{
				"Validate":     file.Validate,
				"ValidateWith": func() error { return file.ValidateWith(&ValidateOpts{}) },
				"Writer": func() error {
					var buf bytes.Buffer
					return NewWriter(&buf).Write(file)
				},
			} {
				t.Run(name, func(t *testing.T) {
					err := validate()
					if invalid {
						require.ErrorContains(t, err, "ISODestinationCountryCode")
					} else {
						require.NoError(t, err)
					}
				})
			}
			require.NoError(t, file.ValidateWith(&ValidateOpts{BypassBatchValidation: true}))
			require.NoError(t, file.ValidateWith(&ValidateOpts{SkipAll: true}))
		})
	}
}

func TestFile__SegmentFilePreservesFileHeaderCodes(t *testing.T) {
	f, err := os.Open(filepath.Join("test", "testdata", "ppd-mixedDebitCredit.ach"))
	require.NoError(t, err)
	defer f.Close()

	achFile, err := NewReader(f).Read()
	require.NoError(t, err)

	// Overlay a non-default ReferenceCode so a missed copy cannot match NewFileHeader zeros.
	achFile.Header.ReferenceCode = "REF12345"
	require.NoError(t, achFile.Validate())

	creditFile, debitFile, err := achFile.SegmentFile(NewSegmentFileConfiguration())
	require.NoError(t, err)

	for _, tc := range []struct {
		name string
		file *File
	}{
		{"credit", creditFile},
		{"debit", debitFile},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, "REF12345", tc.file.Header.ReferenceCode)
			require.Equal(t, "1", tc.file.Header.FormatCode)
		})
	}
}

func TestSegmentFileMixedBatchLoanDebit(t *testing.T) {
	file := NewFile()
	file.SetHeader(mockFileHeader())

	batch := NewBatchPPD(mockBatchPPDHeader2())
	credit := mockPPDEntryDetail2()
	batch.AddEntry(credit)
	debit := mockPPDEntryDetail2()
	debit.TransactionCode = LoanDebit
	debit.Amount = 2500
	debit.SetTraceNumber(mockBatchPPDHeader2().ODFIIdentification, 2)
	batch.AddEntry(debit)
	require.NoError(t, batch.Create())
	file.AddBatch(batch)
	require.NoError(t, file.Create())

	creditFile, debitFile, err := file.SegmentFile(NewSegmentFileConfiguration())
	require.NoError(t, err)

	require.Len(t, creditFile.Batches, 1)
	require.Len(t, creditFile.Batches[0].GetEntries(), 1)

	require.Len(t, debitFile.Batches, 1)
	entries := debitFile.Batches[0].GetEntries()
	require.Len(t, entries, 1)
	require.Equal(t, LoanDebit, entries[0].TransactionCode)
	require.Equal(t, 2500, entries[0].Amount)
	require.Equal(t, 2500, debitFile.Control.TotalDebitEntryDollarAmountInFile)
}

func TestFileFromJSON_OmitsOptionalCreateFields(t *testing.T) {
	bs, err := os.ReadFile(filepath.Join("test", "testdata", "ppd-valid.json"))
	require.NoError(t, err)

	var raw map[string]any
	require.NoError(t, json.Unmarshal(bs, &raw))
	delete(raw, "IATBatches")

	header, ok := raw["fileHeader"].(map[string]any)
	require.True(t, ok)
	delete(header, "fileCreationDate")
	delete(header, "fileCreationTime")

	out, err := json.Marshal(raw)
	require.NoError(t, err)

	file, err := FileFromJSON(out)
	require.NoError(t, err)
	require.NotNil(t, file)
	require.Empty(t, file.IATBatches)
	require.NotEmpty(t, file.Header.FileCreationDate)
	require.NotEmpty(t, file.Header.FileCreationTime)
	require.NoError(t, file.Create())
	require.NoError(t, file.Validate())
}

func TestFile__JSONKeepsMessageAuthenticationCode(t *testing.T) {
	f := mockFilePPD(t)
	f.Batches[0].GetControl().MessageAuthenticationCode = "3FE106CF"

	bs, err := json.Marshal(f)
	require.NoError(t, err)
	require.Contains(t, string(bs), `"messageAuthentication":"3FE106CF"`)

	file, err := FileFromJSON(bs)
	require.NoError(t, err)
	require.Equal(t, "3FE106CF", file.Batches[0].GetControl().MessageAuthenticationCode)

	var buf bytes.Buffer
	require.NoError(t, NewWriter(&buf).Write(file))
	lines := strings.Split(buf.String(), "\n")
	require.Equal(t, "8", lines[3][:1])
	require.Equal(t, "3FE106CF           ", lines[3][54:73])
}

func TestFileFromJSON_PPDAddenda02WithoutCategory(t *testing.T) {
	file := mockFilePPD(t)
	bs, err := json.Marshal(file)
	require.NoError(t, err)

	var raw map[string]any
	require.NoError(t, json.Unmarshal(bs, &raw))

	batches, ok := raw["batches"].([]any)
	require.True(t, ok)
	require.NotEmpty(t, batches)
	batch, ok := batches[0].(map[string]any)
	require.True(t, ok)
	entries, ok := batch["entryDetails"].([]any)
	require.True(t, ok)
	require.NotEmpty(t, entries)
	entry, ok := entries[0].(map[string]any)
	require.True(t, ok)

	delete(entry, "category")
	entry["addendaRecordIndicator"] = 1

	addendaBS, err := json.Marshal(mockAddenda02())
	require.NoError(t, err)
	var addenda map[string]any
	require.NoError(t, json.Unmarshal(addendaBS, &addenda))
	entry["addenda02"] = addenda

	out, err := json.Marshal(raw)
	require.NoError(t, err)

	_, err = FileFromJSON(out)
	require.Error(t, err)
	require.True(t, base.Match(err, ErrBatchAddendaCategory), err)
}

func TestFileFromJSON_ReturnWithoutCategory(t *testing.T) {
	src, err := readACHFilepath(filepath.Join("test", "testdata", "return-WEB.ach"))
	require.NoError(t, err)

	bs, err := json.Marshal(src)
	require.NoError(t, err)
	bs = removeJSONCategory(t, bs)

	file, err := FileFromJSON(bs)
	require.NoError(t, err)
	require.NotEmpty(t, file.Batches)
	for _, batch := range file.Batches {
		entries := batch.GetEntries()
		require.NotEmpty(t, entries)
		for _, entry := range entries {
			require.Equal(t, CategoryReturn, entry.Category)
			require.NotNil(t, entry.Addenda99)
		}
	}
	require.NoError(t, file.Validate())
}

func TestFileFromJSON_NOCWithoutCategory(t *testing.T) {
	src, err := readACHFilepath(filepath.Join("test", "testdata", "cor-example.ach"))
	require.NoError(t, err)

	bs, err := json.Marshal(src)
	require.NoError(t, err)
	bs = removeJSONCategory(t, bs)

	file, err := FileFromJSON(bs)
	require.NoError(t, err)
	require.NotEmpty(t, file.Batches)
	for _, batch := range file.Batches {
		entries := batch.GetEntries()
		require.NotEmpty(t, entries)
		for _, entry := range entries {
			require.Equal(t, CategoryNOC, entry.Category)
			require.NotNil(t, entry.Addenda98)
		}
	}
	require.NoError(t, file.Validate())
}

func TestFileFromJSON_ForwardWithoutCategory(t *testing.T) {
	src := mockFilePPD(t)
	bs, err := json.Marshal(src)
	require.NoError(t, err)
	bs = removeJSONCategory(t, bs)

	file, err := FileFromJSON(bs)
	require.NoError(t, err)
	require.NotEmpty(t, file.Batches)
	for _, batch := range file.Batches {
		for _, entry := range batch.GetEntries() {
			require.Equal(t, CategoryForward, entry.Category)
		}
	}
	require.NoError(t, file.Validate())
}

func TestDefaultEntryCategory(t *testing.T) {
	cases := []struct {
		name  string
		entry *EntryDetail
		want  string
	}{
		{"forward", &EntryDetail{}, CategoryForward},
		{"noc", &EntryDetail{Addenda98: mockAddenda98()}, CategoryNOC},
		{"refused noc", &EntryDetail{Addenda98Refused: mockAddenda98Refused()}, CategoryNOC},
		{"return", &EntryDetail{Addenda99: mockAddenda99()}, CategoryReturn},
		{"dishonored", &EntryDetail{Addenda99Dishonored: mockAddenda99Dishonored()}, CategoryDishonoredReturn},
		{"contested", &EntryDetail{Addenda99Contested: mockAddenda99Contested()}, CategoryDishonoredReturnContested},
		{"dishonored over return", &EntryDetail{Addenda99: mockAddenda99(), Addenda99Dishonored: mockAddenda99Dishonored()}, CategoryDishonoredReturn},
		{"dishonored over contested", &EntryDetail{Addenda99Dishonored: mockAddenda99Dishonored(), Addenda99Contested: mockAddenda99Contested()}, CategoryDishonoredReturn},
		{"contested over return", &EntryDetail{Addenda99: mockAddenda99(), Addenda99Contested: mockAddenda99Contested()}, CategoryDishonoredReturnContested},
	}
	for _, tc := range cases {
		require.Equal(t, tc.want, defaultEntryCategory(tc.entry), tc.name)
	}
}

func TestFileFromJSON_DishonoredWithoutCategory(t *testing.T) {
	src := mockFilePPD(t)
	entry := src.Batches[0].GetEntries()[0]
	entry.Addenda99Dishonored = mockAddenda99Dishonored()
	entry.AddendaRecordIndicator = 1
	entry.Category = CategoryDishonoredReturn
	src.SetValidation(&ValidateOpts{SkipAll: true})

	bs, err := json.Marshal(src)
	require.NoError(t, err)
	bs = removeJSONCategory(t, bs)

	file, err := FileFromJSON(bs)
	require.NoError(t, err)
	got := file.Batches[0].GetEntries()[0]
	require.Equal(t, CategoryDishonoredReturn, got.Category)
	require.NotNil(t, got.Addenda99Dishonored)
}

func TestFileFromJSON_ContestedWithoutCategory(t *testing.T) {
	src := mockFilePPD(t)
	entry := src.Batches[0].GetEntries()[0]
	entry.Addenda99Contested = mockAddenda99Contested()
	entry.AddendaRecordIndicator = 1
	entry.Category = CategoryDishonoredReturnContested
	src.SetValidation(&ValidateOpts{SkipAll: true})

	bs, err := json.Marshal(src)
	require.NoError(t, err)
	bs = removeJSONCategory(t, bs)

	file, err := FileFromJSON(bs)
	require.NoError(t, err)
	got := file.Batches[0].GetEntries()[0]
	require.Equal(t, CategoryDishonoredReturnContested, got.Category)
	require.NotNil(t, got.Addenda99Contested)
}

func removeJSONCategory(t *testing.T, bs []byte) []byte {
	t.Helper()
	var raw any
	require.NoError(t, json.Unmarshal(bs, &raw))
	removeJSONCategoryValue(raw)
	out, err := json.Marshal(raw)
	require.NoError(t, err)
	return out
}

func removeJSONCategoryValue(v any) {
	switch x := v.(type) {
	case map[string]any:
		delete(x, "category")
		for _, child := range x {
			removeJSONCategoryValue(child)
		}
	case []any:
		for _, child := range x {
			removeJSONCategoryValue(child)
		}
	}
}

func TestFileADV_ValidateBatches(t *testing.T) {
	file := mockFileADV(t)
	require.NoError(t, file.Validate())

	file.Batches[0].GetHeader().OriginatorStatusCode = 1
	require.ErrorContains(t, file.Validate(), "OriginatorStatusCode")
	require.ErrorContains(t, NewWriter(io.Discard).Write(file), "OriginatorStatusCode")

	require.NoError(t, file.ValidateWith(&ValidateOpts{BypassBatchValidation: true}))
}

func TestFileFromJSON_ADVOriginatorStatusCode(t *testing.T) {
	// adv-valid.json leaves originatorStatusCode out
	bs, err := os.ReadFile(filepath.Join("test", "testdata", "adv-valid.json"))
	require.NoError(t, err)

	file, err := FileFromJSON(bs)
	require.NoError(t, err)
	require.Equal(t, 0, file.Batches[0].GetHeader().OriginatorStatusCode)
	require.NoError(t, file.Validate())
}

func writeSegmentSource(t *testing.T, file *File) string {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, NewWriter(&buf).Write(file))
	return buf.String()
}

func readSegmentSource(t *testing.T, name string) File {
	t.Helper()
	fd, err := os.Open(name)
	require.NoError(t, err)
	defer fd.Close()
	file, err := NewReader(fd).Read()
	require.NoError(t, err)
	return file
}

// TestFile__SegmentFilePreservesSource checks that SegmentFile does not change the
// source file when it has credits-only and debits-only batches (issue #2017), and
// that Addenda02, Addenda05, Addenda98 and Addenda99 stay in the output files.
func TestFile__SegmentFilePreservesSource(t *testing.T) {
	cor := readSegmentSource(t, filepath.Join("test", "testdata", "cor-example.ach"))
	pos := readSegmentSource(t, filepath.Join("test", "ach-pos-read", "pos-debit.ach"))

	// Credits-only PPD batch with an Addenda05
	creditHeader := mockBatchPPDHeader2()
	creditHeader.ServiceClassCode = CreditsOnly
	creditBatch := NewBatchPPD(creditHeader)
	creditEntry := mockPPDEntryDetail2()
	creditEntry.Addenda05 = []*Addenda05{mockAddenda05()}
	creditEntry.AddendaRecordIndicator = 1
	creditBatch.AddEntry(creditEntry)
	require.NoError(t, creditBatch.Create())

	// Debits-only PPD batch with a return Addenda99
	debitHeader := mockBatchPPDHeader2()
	debitHeader.ServiceClassCode = DebitsOnly
	debitBatch := NewBatchPPD(debitHeader)
	debitEntry := mockPPDEntryDetail2()
	debitEntry.TransactionCode = CheckingDebit
	debitEntry.Category = CategoryReturn
	debitEntry.Addenda99 = mockAddenda99()
	debitEntry.AddendaRecordIndicator = 1
	debitBatch.AddEntry(debitEntry)
	require.NoError(t, debitBatch.Create())

	// Credits-only COR batch (Addenda98), credits-only PPD batch (Addenda05),
	// debits-only POS batch (Addenda02) and debits-only PPD return batch (Addenda99)
	file := NewFile()
	file.SetHeader(cor.Header)
	file.AddBatch(cor.Batches[0])
	file.AddBatch(creditBatch)
	file.AddBatch(pos.Batches[0])
	file.AddBatch(debitBatch)
	require.NoError(t, file.Create())
	require.NoError(t, file.Validate())

	var sourceNumbers []int
	for _, b := range file.Batches {
		sourceNumbers = append(sourceNumbers, b.GetHeader().BatchNumber)
	}
	require.Equal(t, []int{1, 2, 3, 4}, sourceNumbers)
	before := writeSegmentSource(t, file)

	credits, debits, err := file.SegmentFile(NewSegmentFileConfiguration())
	require.NoError(t, err)

	// The source file keeps its batch numbers and contents
	require.NoError(t, file.Validate())
	sourceNumbers = nil
	for _, b := range file.Batches {
		sourceNumbers = append(sourceNumbers, b.GetHeader().BatchNumber)
		require.Equal(t, b.GetHeader().BatchNumber, b.GetControl().BatchNumber)
	}
	require.Equal(t, []int{1, 2, 3, 4}, sourceNumbers)
	require.Equal(t, before, writeSegmentSource(t, file))

	// Each output file numbers its batches from 1
	require.NoError(t, credits.Validate())
	require.NoError(t, debits.Validate())
	require.Len(t, credits.Batches, 2)
	require.Len(t, debits.Batches, 2)
	for i, b := range credits.Batches {
		require.Equal(t, i+1, b.GetHeader().BatchNumber)
		require.Equal(t, i+1, b.GetControl().BatchNumber)
	}
	for i, b := range debits.Batches {
		require.Equal(t, i+1, b.GetHeader().BatchNumber)
		require.Equal(t, i+1, b.GetControl().BatchNumber)
	}

	// Addenda stay in the output files
	creditAddenda98, creditAddenda05 := 0, 0
	for _, b := range credits.Batches {
		for _, e := range b.GetEntries() {
			if e.Addenda98 != nil {
				creditAddenda98++
			}
			creditAddenda05 += len(e.Addenda05)
		}
	}
	require.Equal(t, 1, creditAddenda98)
	require.Equal(t, 1, creditAddenda05)

	debitAddenda02, debitAddenda99 := 0, 0
	for _, b := range debits.Batches {
		for _, e := range b.GetEntries() {
			if e.Addenda02 != nil {
				debitAddenda02++
			}
			if e.Addenda99 != nil {
				debitAddenda99++
			}
		}
	}
	require.Equal(t, 1, debitAddenda02)
	require.Equal(t, 1, debitAddenda99)
}

// TestFile__SegmentIATFilePreservesSource checks that SegmentFile does not change the
// source file when it has credits-only and debits-only IAT batches (issue #2017), and
// that IAT addenda 10-18, Addenda98 and Addenda99 stay in the output files.
func TestFile__SegmentIATFilePreservesSource(t *testing.T) {
	base := readSegmentSource(t, filepath.Join("test", "testdata", "20180716-IAT-A17-A18.ach"))
	noc := readSegmentSource(t, filepath.Join("test", "testdata", "iat-addenda98.ach"))
	debitFixture := readSegmentSource(t, filepath.Join("test", "testdata", "iat-debit.ach"))
	require.Len(t, base.IATBatches, 2)

	file := NewFile()
	file.SetHeader(base.Header)
	file.AddIATBatch(base.IATBatches[0]) // credits-only, Addenda10-18
	debit := base.IATBatches[1]          // debits-only, Addenda10-18
	debit.GetHeader().ServiceClassCode = DebitsOnly
	debit.GetControl().ServiceClassCode = DebitsOnly
	file.AddIATBatch(debit)
	file.AddIATBatch(noc.IATBatches[0]) // credits-only, Addenda98
	// Debits-only IAT batch with a return Addenda99. The testdata has no such batch,
	// so add the Addenda99 to the entry of iat-debit.ach here.
	debitReturn := debitFixture.IATBatches[0]
	require.Equal(t, DebitsOnly, debitReturn.GetHeader().ServiceClassCode)
	debitReturn.Entries[0].Addenda99 = mockIATAddenda99()
	debitReturn.Entries[0].Category = CategoryReturn
	// IAT returns cannot have Addenda17 or Addenda18
	debitReturn.Entries[0].Addenda17 = nil
	debitReturn.Entries[0].Addenda18 = nil
	require.NoError(t, debitReturn.Create())
	file.AddIATBatch(debitReturn)
	require.NoError(t, file.Create())
	require.NoError(t, file.Validate())

	var sourceNumbers []int
	for _, b := range file.IATBatches {
		sourceNumbers = append(sourceNumbers, b.GetHeader().BatchNumber)
	}
	require.Equal(t, []int{1, 2, 3, 4}, sourceNumbers)
	before := writeSegmentSource(t, file)

	credits, debits, err := file.SegmentFile(NewSegmentFileConfiguration())
	require.NoError(t, err)

	// The source file keeps its batch numbers and contents
	require.NoError(t, file.Validate())
	sourceNumbers = nil
	for _, b := range file.IATBatches {
		sourceNumbers = append(sourceNumbers, b.GetHeader().BatchNumber)
		require.Equal(t, b.GetHeader().BatchNumber, b.GetControl().BatchNumber)
	}
	require.Equal(t, []int{1, 2, 3, 4}, sourceNumbers)
	require.Equal(t, before, writeSegmentSource(t, file))

	// Each output file numbers its batches from 1
	require.NoError(t, credits.Validate())
	require.NoError(t, debits.Validate())
	require.Len(t, credits.IATBatches, 2)
	require.Len(t, debits.IATBatches, 2)
	for i := range credits.IATBatches {
		require.Equal(t, i+1, credits.IATBatches[i].GetHeader().BatchNumber)
		require.Equal(t, i+1, credits.IATBatches[i].GetControl().BatchNumber)
	}
	for i := range debits.IATBatches {
		require.Equal(t, i+1, debits.IATBatches[i].GetHeader().BatchNumber)
		require.Equal(t, i+1, debits.IATBatches[i].GetControl().BatchNumber)
	}

	// IAT addenda stay in the output files
	for _, tc := range []struct {
		name string
		file *File
	}{
		{"credit", credits},
		{"debit", debits},
	} {
		t.Run(tc.name, func(t *testing.T) {
			full, addenda98, addenda99 := 0, 0, 0
			for _, b := range tc.file.IATBatches {
				for _, e := range b.GetEntries() {
					if e.Addenda10 != nil && e.Addenda11 != nil && e.Addenda12 != nil && e.Addenda13 != nil &&
						e.Addenda14 != nil && e.Addenda15 != nil && e.Addenda16 != nil &&
						len(e.Addenda17) > 0 && len(e.Addenda18) > 0 {
						full++
					}
					if e.Addenda98 != nil {
						addenda98++
					}
					if e.Addenda99 != nil {
						addenda99++
					}
				}
			}
			require.Equal(t, 1, full, "entry with Addenda10-18")
			if tc.name == "credit" {
				require.Equal(t, 1, addenda98)
			} else {
				require.Equal(t, 1, addenda99)
			}
		})
	}
}

// TestFile__SegmentFilePreservesMixedAndADVSource checks that SegmentFile does not
// change the source file when it has mixed (200) batches, mixed IAT batches or ADV batches.
func TestFile__SegmentFilePreservesMixedAndADVSource(t *testing.T) {
	for _, name := range []string{
		filepath.Join("test", "testdata", "ppd-mixedDebitCredit.ach"),
		filepath.Join("test", "testdata", "iat-mixedDebitCredit.ach"),
		filepath.Join("test", "testdata", "adv.ach"),
	} {
		t.Run(filepath.Base(name), func(t *testing.T) {
			file := readSegmentSource(t, name)
			require.NoError(t, file.Validate())
			before := writeSegmentSource(t, &file)

			_, _, err := file.SegmentFile(NewSegmentFileConfiguration())
			require.NoError(t, err)

			require.NoError(t, file.Validate())
			require.Equal(t, before, writeSegmentSource(t, &file))
		})
	}
}

// segmentWrappedBatcher wraps a Batcher by embedding the Batcher interface.
type segmentWrappedBatcher struct {
	Batcher
}

// segmentUnexportedWrappedBatcher wraps a Batcher in an unexported field, and
// gets the Batcher methods from an embedded pointer to the SEC batch type.
type segmentUnexportedWrappedBatcher struct {
	*BatchPPD
	inner Batcher
}

// segmentValueWrappedBatcher is a Batcher that is a struct value, not a pointer.
// It embeds a pointer to a SEC batch and has a time.Time field.
type segmentValueWrappedBatcher struct {
	*BatchPPD
	created time.Time
}

// segmentInterfaceValueWrappedBatcher wraps a Batcher interface that holds a
// struct value.
type segmentInterfaceValueWrappedBatcher struct {
	Batcher
}

// TestFile__SegmentFilePreservesWrappedSource checks that SegmentFile does not
// change the source file when a credits-only or debits-only batch is a wrapper
// around another Batcher, and that the output keeps the wrapper type.
func TestFile__SegmentFilePreservesWrappedSource(t *testing.T) {
	debitHeader := mockBatchPPDHeader2()
	debitHeader.ServiceClassCode = DebitsOnly
	debitBatch := NewBatchPPD(debitHeader)
	debitEntry := mockPPDEntryDetail2()
	debitEntry.TransactionCode = CheckingDebit
	debitBatch.AddEntry(debitEntry)
	require.NoError(t, debitBatch.Create())

	creditHeader := mockBatchPPDHeader2()
	creditHeader.ServiceClassCode = CreditsOnly
	creditBatch := NewBatchPPD(creditHeader)
	creditEntry := mockPPDEntryDetail2()
	creditEntry.Addenda05 = []*Addenda05{mockAddenda05()}
	creditEntry.AddendaRecordIndicator = 1
	creditBatch.AddEntry(creditEntry)
	require.NoError(t, creditBatch.Create())

	wrappers := map[string]func(Batcher) Batcher{
		"embedded interface": func(b Batcher) Batcher {
			return &segmentWrappedBatcher{b}
		},
		"unexported field": func(b Batcher) Batcher {
			return &segmentUnexportedWrappedBatcher{BatchPPD: b.(*BatchPPD), inner: b}
		},
		"struct value": func(b Batcher) Batcher {
			return segmentValueWrappedBatcher{BatchPPD: b.(*BatchPPD), created: time.Now()}
		},
		"interface with struct value": func(b Batcher) Batcher {
			return &segmentInterfaceValueWrappedBatcher{segmentValueWrappedBatcher{BatchPPD: b.(*BatchPPD), created: time.Now()}}
		},
	}
	for name, wrap := range wrappers {
		t.Run(name, func(t *testing.T) {
			file := NewFile()
			file.SetHeader(mockFileHeader())
			file.AddBatch(debitBatch)
			file.AddBatch(wrap(creditBatch))
			require.NoError(t, file.Create())
			require.NoError(t, file.Validate())
			before := writeSegmentSource(t, file)

			credits, debits, err := file.SegmentFile(NewSegmentFileConfiguration())
			require.NoError(t, err)

			require.NoError(t, file.Validate())
			require.Equal(t, 2, file.Batches[1].GetHeader().BatchNumber)
			require.Equal(t, before, writeSegmentSource(t, file))

			require.Len(t, credits.Batches, 1)
			require.Len(t, debits.Batches, 1)
			source := file.Batches[1]
			output := credits.Batches[0]
			require.IsType(t, source, output)
			require.NotSame(t, source.GetHeader(), output.GetHeader())
			require.NotSame(t, source.GetControl(), output.GetControl())
			require.Len(t, output.GetEntries(), 1)
			require.NotSame(t, source.GetEntries()[0], output.GetEntries()[0])
			require.Len(t, output.GetEntries()[0].Addenda05, 1)
			require.NotSame(t, source.GetEntries()[0].Addenda05[0], output.GetEntries()[0].Addenda05[0])
		})
	}
}

// TestFile__SegmentFileMixedUnsupportedSEC checks that SegmentFile returns an
// error, and does not panic, when a mixed batch has validation options and an
// SEC code that NewBatch does not support.
func TestFile__SegmentFileMixedUnsupportedSEC(t *testing.T) {
	header := mockBatchPPDHeader2()
	header.ServiceClassCode = MixedDebitsAndCredits
	batch := NewBatchPPD(header)
	batch.AddEntry(mockPPDEntryDetail2())
	debitEntry := mockPPDEntryDetail()
	debitEntry.TransactionCode = CheckingDebit
	debitEntry.SetTraceNumber(header.ODFIIdentification, 2)
	batch.AddEntry(debitEntry)
	require.NoError(t, batch.Create())
	batch.SetValidation(&ValidateOpts{SkipAll: true})

	file := NewFile()
	file.SetHeader(mockFileHeader())
	file.SetValidation(&ValidateOpts{SkipAll: true})
	file.AddBatch(batch)
	require.NoError(t, file.Create())

	batch.GetHeader().StandardEntryClassCode = "ZZZ"
	_, _, err := file.SegmentFile(NewSegmentFileConfiguration())
	require.ErrorContains(t, err, "ZZZ")
}

func TestFileSegmentFileSingleSidedBatches(t *testing.T) {
	cases := []struct {
		name             string
		serviceClassCode int
		transactionCode  int
		credit           bool
	}{
		{"credits only", CreditsOnly, CheckingCredit, true},
		{"debits only", DebitsOnly, CheckingDebit, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bh := mockBatchPPDHeader()
			bh.ServiceClassCode = tc.serviceClassCode
			batch := NewBatchPPD(bh)
			entry := mockPPDEntryDetail()
			entry.TransactionCode = tc.transactionCode
			batch.AddEntry(entry)
			require.NoError(t, batch.Create())

			file := NewFile().SetHeader(mockFileHeader())
			file.AddBatch(batch)
			require.NoError(t, file.Create())

			creditFile, debitFile, err := file.SegmentFile(NewSegmentFileConfiguration())
			require.NoError(t, err)

			want, other := debitFile, creditFile
			if tc.credit {
				want, other = creditFile, debitFile
			}
			require.Len(t, other.Batches, 0)
			require.Len(t, want.Batches, 1)
			require.Equal(t, tc.serviceClassCode, want.Batches[0].GetHeader().ServiceClassCode)
			entries := want.Batches[0].GetEntries()
			require.Len(t, entries, 1)
			require.Equal(t, tc.transactionCode, entries[0].TransactionCode)
		})
	}
}

func TestFileSegmentADVFileEveryTransactionCode(t *testing.T) {
	cases := []struct {
		code   int
		credit bool
	}{
		{CreditForDebitsOriginated, true},
		{CreditForCreditsReceived, true},
		{CreditForCreditsRejected, true},
		{CreditSummary, true},
		{DebitForCreditsOriginated, false},
		{DebitForDebitsReceived, false},
		{DebitForDebitsRejectedBatches, false},
		{DebitSummary, false},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("%d", tc.code), func(t *testing.T) {
			batch := NewBatchADV(mockBatchADVHeader())
			entry := mockADVEntryDetail()
			entry.TransactionCode = tc.code
			batch.AddADVEntry(entry)
			require.NoError(t, batch.Create())

			file := NewFile().SetHeader(mockFileHeader())
			file.AddBatch(batch)
			require.NoError(t, file.Create())

			creditFile, debitFile, err := file.SegmentFile(NewSegmentFileConfiguration())
			require.NoError(t, err)

			want, other := debitFile, creditFile
			if tc.credit {
				want, other = creditFile, debitFile
			}
			require.Len(t, other.Batches, 0)
			require.Len(t, want.Batches, 1)
			entries := want.Batches[0].GetADVEntries()
			require.Len(t, entries, 1)
			require.Equal(t, tc.code, entries[0].TransactionCode)
		})
	}
}

func TestFile__JSONIATBatchEntries(t *testing.T) {
	bs, err := os.ReadFile(filepath.Join("test", "testdata", "iat-debit.json"))
	require.NoError(t, err)

	read := func(t *testing.T, change func(entries []any) any) (*File, error) {
		t.Helper()
		var contents map[string]any
		require.NoError(t, json.Unmarshal(bs, &contents))
		batch := contents["IATBatches"].([]any)[0].(map[string]any)
		batch["IATEntryDetails"] = change(batch["IATEntryDetails"].([]any))
		changed, err := json.Marshal(contents)
		require.NoError(t, err)
		return FileFromJSON(changed)
	}

	t.Run("null next to an entry is left out", func(t *testing.T) {
		original, err := FileFromJSON(bs)
		require.NoError(t, err)
		file, err := read(t, func(entries []any) any { return append([]any{nil}, entries...) })
		require.NoError(t, err)
		require.Len(t, file.IATBatches, 1)
		require.Len(t, file.IATBatches[0].Entries, len(original.IATBatches[0].Entries))
	})

	// A batch that can't be built is an error, so it isn't dropped from the file
	for name, entries := range map[string]any{"only null": []any{nil}, "empty": []any{}, "null list": nil} {
		t.Run(name, func(t *testing.T) {
			_, err := read(t, func([]any) any { return entries })
			require.ErrorContains(t, err, "entries must have Entry Record(s) to be built")
		})
	}
}

func TestFile__ValidateWithOverrides(t *testing.T) {
	t.Run("UnequalAddendaCounts", func(t *testing.T) {
		file := mockFilePPD(t)
		file.Control.EntryAddendaCount = 99

		// Without SetValidation, ValidateWith(opts) must honor UnequalAddendaCounts.
		require.ErrorContains(t, file.ValidateWith(&ValidateOpts{}), "EntryAddendaCount")
		require.NoError(t, file.ValidateWith(&ValidateOpts{UnequalAddendaCounts: true}))

		// When SetValidation enables UnequalAddendaCounts, ValidateWith(&ValidateOpts{}) must override it.
		file.SetValidation(&ValidateOpts{UnequalAddendaCounts: true})
		require.NoError(t, file.Validate())
		require.ErrorContains(t, file.ValidateWith(&ValidateOpts{}), "EntryAddendaCount")
	})

	t.Run("UnequalAddendaCounts ADV", func(t *testing.T) {
		batch := NewBatchADV(mockBatchADVHeader())
		batch.AddADVEntry(mockADVEntryDetail())
		require.NoError(t, batch.Create())

		file := NewFile().SetHeader(mockFileHeader())
		file.AddBatch(batch)
		require.NoError(t, file.Create())
		file.ADVControl.EntryAddendaCount = 99

		require.ErrorContains(t, file.ValidateWith(&ValidateOpts{}), "EntryAddendaCount")
		require.NoError(t, file.ValidateWith(&ValidateOpts{UnequalAddendaCounts: true}))

		file.SetValidation(&ValidateOpts{UnequalAddendaCounts: true})
		require.NoError(t, file.Validate())
		require.ErrorContains(t, file.ValidateWith(&ValidateOpts{}), "EntryAddendaCount")
	})

	t.Run("CustomTraceNumbers", func(t *testing.T) {
		file := mockFilePPD(t)
		second := mockBatchPPD(t)
		file.AddBatch(second)
		require.NoError(t, file.Create())

		// Make batch numbers descending (2, 1) while keeping each batch header/control consistent.
		file.Batches[0].GetHeader().BatchNumber = 2
		file.Batches[0].GetControl().BatchNumber = 2
		file.Batches[1].GetHeader().BatchNumber = 1
		file.Batches[1].GetControl().BatchNumber = 1

		// Without SetValidation, ValidateWith(opts) must honor CustomTraceNumbers.
		require.ErrorContains(t, file.ValidateWith(&ValidateOpts{}), "Batch numbers must be in ascending order")
		require.NoError(t, file.ValidateWith(&ValidateOpts{CustomTraceNumbers: true}))

		// When SetValidation enables CustomTraceNumbers, ValidateWith(&ValidateOpts{}) must override it.
		file.SetValidation(&ValidateOpts{CustomTraceNumbers: true})
		require.NoError(t, file.Validate())
		require.ErrorContains(t, file.ValidateWith(&ValidateOpts{}), "Batch numbers must be in ascending order")
	})
}

// TestFile__IATEntryCategoryFromAddenda checks that setIATEntryRecordType sets the
// category of an IAT entry from its addenda when the category is empty, and keeps
// a category that is already set.
func TestFile__IATEntryCategoryFromAddenda(t *testing.T) {
	cases := []struct {
		name      string
		addenda98 *Addenda98
		addenda99 *Addenda99
		category  string
		want      string
	}{
		{name: "noc", addenda98: NewAddenda98(), want: CategoryNOC},
		{name: "return", addenda99: NewAddenda99(), want: CategoryReturn},
		{name: "forward", want: CategoryForward},
		{name: "explicit category kept", addenda98: NewAddenda98(), category: CategoryForward, want: CategoryForward},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := &IATEntryDetail{
				Addenda98: tc.addenda98,
				Addenda99: tc.addenda99,
				Category:  tc.category,
			}
			setIATEntryRecordType(e)
			require.Equal(t, tc.want, e.Category)
			if tc.addenda98 != nil {
				require.Equal(t, "98", e.Addenda98.TypeCode)
			}
		})
	}
}

// TestFileFromJSON_IATWithoutCategory checks that IAT entries decoded from JSON
// without a category get the category of their addenda.
func TestFileFromJSON_IATWithoutCategory(t *testing.T) {
	cases := []struct {
		name string
		file string
		want string
	}{
		{"noc", "iat-addenda98.ach", CategoryNOC},
		{"return", "iat-addenda99.ach", CategoryReturn},
		{"forward", "20180713-IAT.ach", CategoryForward},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src, err := readACHFilepath(filepath.Join("test", "testdata", tc.file))
			require.NoError(t, err)

			bs, err := json.Marshal(src)
			require.NoError(t, err)
			bs = removeJSONCategory(t, bs)

			file, err := FileFromJSON(bs)
			require.NoError(t, err)
			require.NotEmpty(t, file.IATBatches)
			for _, batch := range file.IATBatches {
				require.NotEmpty(t, batch.Entries)
				for _, entry := range batch.Entries {
					require.Equal(t, tc.want, entry.Category)
				}
			}
			require.NoError(t, file.Validate())
		})
	}
}

func TestFileFromJSONWith__ADVValidateOpts(t *testing.T) {
	bs, err := os.ReadFile(filepath.Join("test", "testdata", "adv-valid.json"))
	require.NoError(t, err)

	file, err := FileFromJSONWith(bs, &ValidateOpts{AllowSpecialCharacters: true})
	require.NoError(t, err)
	require.NotEmpty(t, file.Batches)

	entries := file.Batches[0].GetADVEntries()
	require.NotEmpty(t, entries)

	entries[0].IndividualName = "Name\x01"
	require.NoError(t, entries[0].Validate())
}

func TestBatch__SetValidationADVControl(t *testing.T) {
	batch := mockBatchADV(t)
	batch.SetValidation(&ValidateOpts{AllowSpecialCharacters: true})

	control := batch.GetADVControl()
	control.ACHOperatorData = "Name\x01"
	require.NoError(t, control.Validate())
}

func TestFileFromJSONWith__CustomReturnCodes(t *testing.T) {
	opts := &ValidateOpts{CustomReturnCodes: true}

	t.Run("PPD", func(t *testing.T) {
		fd, err := os.Open(filepath.Join("test", "testdata", "return-PPD-custom-reason-code.ach"))
		require.NoError(t, err)
		defer fd.Close()

		r := NewReader(fd)
		r.SetValidation(opts)
		file, err := r.Read()
		require.NoError(t, err)

		bs, err := json.Marshal(&file)
		require.NoError(t, err)

		read, err := FileFromJSONWith(bs, opts)
		require.NoError(t, err)
		require.Equal(t, "R97", read.Batches[0].GetEntries()[0].Addenda99.ReturnCode)
		require.NoError(t, read.Batches[0].GetEntries()[0].Addenda99.Validate())
	})

	t.Run("ADV", func(t *testing.T) {
		bs, err := os.ReadFile(filepath.Join("test", "testdata", "adv-return.json"))
		require.NoError(t, err)

		read, err := FileFromJSONWith(bs, opts)
		require.NoError(t, err)

		addenda99 := read.Batches[0].GetADVEntries()[0].Addenda99
		require.NotNil(t, addenda99)
		addenda99.ReturnCode = "R97"
		require.NoError(t, addenda99.Validate())
	})

	t.Run("IAT", func(t *testing.T) {
		file := NewFile().SetHeader(mockFileHeader())
		batch := mockIATBatch(t)
		batch.Entries[0].Category = CategoryReturn
		batch.Entries[0].Addenda99 = mockAddenda99()
		file.AddIATBatch(batch)

		bs, err := json.Marshal(file)
		require.NoError(t, err)

		read, err := FileFromJSONWith(bs, &ValidateOpts{CustomReturnCodes: true, SkipAll: true})
		require.NoError(t, err)

		addenda99 := read.IATBatches[0].Entries[0].Addenda99
		require.NotNil(t, addenda99)
		addenda99.ReturnCode = "R97"
		require.NoError(t, addenda99.Validate())
	})
}

func TestFile__SetValidationAppliesToBatchesAndEntries(t *testing.T) {
	t.Run("BypassCompanyIdentificationMatch", func(t *testing.T) {
		file := mockFilePPD(t)
		file.Batches[0].GetControl().CompanyIdentification = "9999999999"

		require.ErrorContains(t, file.Validate(), "CompanyIdentification")

		file.SetValidation(&ValidateOpts{BypassCompanyIdentificationMatch: true})
		require.NoError(t, file.Validate())
	})

	t.Run("UnequalServiceClassCode", func(t *testing.T) {
		file := mockFilePPD(t)
		file.Batches[0].GetControl().ServiceClassCode = 200

		require.ErrorContains(t, file.Validate(), "ServiceClassCode")

		file.SetValidation(&ValidateOpts{UnequalServiceClassCode: true})
		require.NoError(t, file.Validate())
	})

	t.Run("CustomTraceNumbers", func(t *testing.T) {
		file := mockFilePPD(t)
		file.Batches[0].GetEntries()[0].TraceNumber = "123456789012345"

		require.ErrorContains(t, file.Validate(), "ODFIIdentificationField")

		file.SetValidation(&ValidateOpts{CustomTraceNumbers: true})
		require.NoError(t, file.Validate())
	})

	t.Run("AllowInvalidCheckDigit", func(t *testing.T) {
		file := mockFilePPD(t)
		file.Batches[0].GetEntries()[0].CheckDigit = "0"

		require.ErrorContains(t, file.Validate(), "check digit")

		file.SetValidation(&ValidateOpts{AllowInvalidCheckDigit: true})
		require.NoError(t, file.Validate())
	})

	t.Run("AllowSpecialCharactersAddenda", func(t *testing.T) {
		file := mockFilePPD(t)
		entry := file.Batches[0].GetEntries()[0]
		addenda := mockAddenda05()
		addenda.PaymentRelatedInformation = "Pa→yment"
		entry.Addenda05 = []*Addenda05{addenda}

		require.Error(t, entry.Addenda05[0].Validate())

		file.SetValidation(&ValidateOpts{AllowSpecialCharacters: true})
		require.NoError(t, entry.Addenda05[0].Validate())
	})

	t.Run("UnequalServiceClassCodeADV", func(t *testing.T) {
		file := mockFileADV(t)
		file.Batches[0].GetADVControl().ServiceClassCode = 200

		require.ErrorContains(t, file.Validate(), "ServiceClassCode")

		file.SetValidation(&ValidateOpts{UnequalServiceClassCode: true})
		require.NoError(t, file.Validate())
	})

	t.Run("UnequalServiceClassCodeIAT", func(t *testing.T) {
		file := NewFile()
		file.AddIATBatch(mockIATBatch(t))
		file.IATBatches[0].Control.ServiceClassCode = 200

		require.ErrorContains(t, file.IATBatches[0].Validate(), "ServiceClassCode")

		file.SetValidation(&ValidateOpts{UnequalServiceClassCode: true})
		require.NoError(t, file.IATBatches[0].Validate())
	})

	t.Run("SetValidationBeforeAddBatch", func(t *testing.T) {
		file := NewFile()
		file.SetHeader(mockFileHeader())
		file.SetValidation(&ValidateOpts{BypassCompanyIdentificationMatch: true})

		batch := mockBatchPPD(t)
		batch.GetControl().CompanyIdentification = "9999999999"
		file.AddBatch(batch)

		require.NoError(t, file.Batches[0].Validate())
	})
}

func TestFile__AddBatchKeepsBatchValidation(t *testing.T) {
	file := NewFile()
	file.SetHeader(mockFileHeader())
	file.SetValidation(&ValidateOpts{BypassCompanyIdentificationMatch: true})

	batch := mockBatchPPD(t)
	batch.SetValidation(&ValidateOpts{CustomTraceNumbers: true})
	file.AddBatch(batch)

	opts := file.Batches[0].(interface{ GetValidation() *ValidateOpts }).GetValidation()
	require.NotNil(t, opts)
	require.True(t, opts.CustomTraceNumbers)
	require.False(t, opts.BypassCompanyIdentificationMatch)
}

func TestFile__AddIATBatchKeepsBatchValidation(t *testing.T) {
	file := NewFile()
	file.SetHeader(mockFileHeader())
	file.SetValidation(&ValidateOpts{BypassCompanyIdentificationMatch: true})

	iatBatch := mockIATBatch(t)
	iatBatch.SetValidation(&ValidateOpts{CustomTraceNumbers: true})
	file.AddIATBatch(iatBatch)

	opts := file.IATBatches[0].validateOpts
	require.NotNil(t, opts)
	require.True(t, opts.CustomTraceNumbers)
	require.False(t, opts.BypassCompanyIdentificationMatch)
}

func TestFile__SegmentFileKeepsBatchValidation(t *testing.T) {
	file := mockFilePPD(t)
	file.SetValidation(&ValidateOpts{UnequalServiceClassCode: true})

	batch := file.Batches[0]
	batch.SetValidation(&ValidateOpts{CustomTraceNumbers: true})
	batch.GetEntries()[0].TraceNumber = "123456789012345"

	creditFile, debitFile, err := file.SegmentFile(nil)
	require.NoError(t, err)

	var segmented []Batcher
	if creditFile != nil {
		segmented = append(segmented, creditFile.Batches...)
	}
	if debitFile != nil {
		segmented = append(segmented, debitFile.Batches...)
	}
	require.NotEmpty(t, segmented)

	for i := range segmented {
		opts := segmented[i].(interface{ GetValidation() *ValidateOpts }).GetValidation()
		require.NotNil(t, opts, "batch %d", i)
		require.True(t, opts.CustomTraceNumbers, "batch %d lost CustomTraceNumbers", i)
		require.False(t, opts.UnequalServiceClassCode, "batch %d took the file options", i)
	}
}

func TestFile__SetBatchValidationSkipsNilADVEntry(t *testing.T) {
	batch := mockBatchADV(t)
	batch.ADVEntries = append(batch.ADVEntries, nil)

	require.NotPanics(t, func() {
		setBatchValidation(batch, &ValidateOpts{UnequalServiceClassCode: true})
	})
}

func TestFile__AddBatchKeepsEntryValidation(t *testing.T) {
	file := NewFile()
	file.SetHeader(mockFileHeader())
	file.SetValidation(&ValidateOpts{BypassCompanyIdentificationMatch: true})

	batch := mockBatchPPD(t)
	entry := batch.GetEntries()[0]
	entry.CheckDigit = "0"
	entry.SetValidation(&ValidateOpts{AllowInvalidCheckDigit: true})
	file.AddBatch(batch)

	opts := file.Batches[0].GetEntries()[0].GetValidation()
	require.NotNil(t, opts)
	require.True(t, opts.AllowInvalidCheckDigit)

	require.NoError(t, file.Create())
	require.NoError(t, file.Validate())
}

func TestFile__SegmentFileKeepsEntryValidation(t *testing.T) {
	file := mockFilePPD(t)
	file.SetValidation(&ValidateOpts{UnequalServiceClassCode: true})

	entry := file.Batches[0].GetEntries()[0]
	entry.CheckDigit = "0"
	entry.SetValidation(&ValidateOpts{AllowInvalidCheckDigit: true})
	require.NoError(t, file.Validate())

	creditFile, debitFile, err := file.SegmentFile(nil)
	require.NoError(t, err)

	var segmented []*EntryDetail
	if creditFile != nil {
		for _, batch := range creditFile.Batches {
			segmented = append(segmented, batch.GetEntries()...)
		}
	}
	if debitFile != nil {
		for _, batch := range debitFile.Batches {
			segmented = append(segmented, batch.GetEntries()...)
		}
	}
	require.NotEmpty(t, segmented)
	for i, entry := range segmented {
		opts := entry.GetValidation()
		require.NotNil(t, opts, "entry %d", i)
		require.True(t, opts.AllowInvalidCheckDigit, "entry %d lost AllowInvalidCheckDigit", i)
	}
}

func TestFile__SetValidationSkipsNilBatch(t *testing.T) {
	file := NewFile()
	file.SetHeader(mockFileHeader())
	file.Batches = []Batcher{(*Batch)(nil)}

	require.NotPanics(t, func() {
		file.SetValidation(&ValidateOpts{BypassCompanyIdentificationMatch: true})
	})
	require.NotPanics(t, func() {
		file.AddBatch((*Batch)(nil))
	})
	require.Len(t, file.Batches, 1, "the nil batch must not be appended")
}

// wrappedBatcher is a Batcher which wraps another one and does not expose
// GetValidation, the way a caller's own type might.
type wrappedBatcher struct{ Batcher }

func TestFile__AddBatchInheritsValidationOnWrapper(t *testing.T) {
	batch := mockBatchPPD(t)
	wrapped := wrappedBatcher{Batcher: batch}

	file := NewFile()
	file.SetHeader(mockFileHeader())
	file.SetValidation(&ValidateOpts{BypassCompanyIdentificationMatch: true})
	file.AddBatch(wrapped)

	// A batch which cannot be asked for its options is treated as carrying none
	// of its own, so it picks up the file's options like any other batch.
	require.Len(t, file.Batches, 1)
	opts := batch.GetValidation()
	require.NotNil(t, opts)
	require.True(t, opts.BypassCompanyIdentificationMatch)
}

func TestFile__AddIATBatchSharesCallerRecords(t *testing.T) {
	iatBatch := mockIATBatch(t)

	file := NewFile()
	file.SetHeader(mockFileHeader())
	file.SetValidation(&ValidateOpts{BypassCompanyIdentificationMatch: true})
	file.AddIATBatch(iatBatch)

	// The file holds the caller's entries, so the options reach them. This is
	// what master does and what AddBatch does, and it means a change the caller
	// makes to a record afterwards shows up in the file.
	require.Len(t, file.IATBatches, 1)
	require.Len(t, iatBatch.Entries, 1)
	require.Same(t, iatBatch.Entries[0], file.IATBatches[0].Entries[0])
	require.NotNil(t, iatBatch.Entries[0].GetValidation())

	iatBatch.Entries[0].Amount = 42
	require.Equal(t, 42, file.IATBatches[0].Entries[0].Amount)
}

func TestFile__AddBatchAndAddIATBatchTreatCallerRecordsAlike(t *testing.T) {
	ppd := mockBatchPPD(t)
	iat := mockIATBatch(t)

	file := NewFile()
	file.SetHeader(mockFileHeader())
	file.SetValidation(&ValidateOpts{BypassCompanyIdentificationMatch: true})
	file.AddBatch(ppd)
	file.AddIATBatch(iat)

	ppd.Entries[0].Amount = 42
	iat.Entries[0].Amount = 42

	require.Equal(t, 42, file.Batches[0].GetEntries()[0].Amount)
	require.Equal(t, 42, file.IATBatches[0].Entries[0].Amount)
}

func TestFileFromJSON__ReturnsAndCorrections(t *testing.T) {
	cases := []struct {
		path         string
		returns, noc int
	}{
		{filepath.Join("test", "testdata", "return-WEB.ach"), 2, 0},
		{filepath.Join("test", "testdata", "cor-example.ach"), 0, 1},
		{filepath.Join("test", "testdata", "ppd-debit.ach"), 0, 0},
	}
	for _, tc := range cases {
		t.Run(filepath.Base(tc.path), func(t *testing.T) {
			read, err := ReadFile(tc.path)
			require.NoError(t, err)
			require.Len(t, read.ReturnEntries, tc.returns)
			require.Len(t, read.NotificationOfChange, tc.noc)

			bs, err := json.Marshal(read)
			require.NoError(t, err)

			file, err := FileFromJSON(bs)
			require.NoError(t, err)
			require.Len(t, file.Batches, len(read.Batches))
			require.Len(t, file.ReturnEntries, tc.returns)
			require.Len(t, file.NotificationOfChange, tc.noc)
		})
	}
}
