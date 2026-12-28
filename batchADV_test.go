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
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/moov-io/base"
	"github.com/stretchr/testify/require"
)

// mockBatchADVHeader creates a ADV batch header
func mockBatchADVHeader() *BatchHeader {
	bh := NewBatchHeader()
	bh.ServiceClassCode = AutomatedAccountingAdvices
	bh.StandardEntryClassCode = ADV
	bh.CompanyName = "Your Company, inc"
	bh.CompanyIdentification = "121042882"
	bh.CompanyEntryDescription = "Accounting"
	bh.ODFIIdentification = "12104288"
	bh.OriginatorStatusCode = 0
	bh.EffectiveEntryDate = time.Now().AddDate(0, 0, 1).Format("060102") // YYMMDD
	return bh
}

// mockBatchADV creates a ADV batch
func mockBatchADV(t testing.TB) *BatchADV {
	mockBatch := NewBatchADV(mockBatchADVHeader())
	mockBatch.AddADVEntry(mockADVEntryDetail())
	require.NoError(t, mockBatch.Create())
	return mockBatch
}

// testBatchADVHeader creates a ADV batch header
func testBatchADVHeader(t testing.TB) {
	batch, _ := NewBatch(mockBatchADVHeader())
	_, ok := batch.(*BatchADV)
	if !ok {
		t.Error("Expecting BatchADV")
	}
}

// TestBatchADVHeader tests creating a ADV batch header
func TestBatchADVHeader(t *testing.T) {
	testBatchADVHeader(t)
}

// BenchmarkBatchADVHeader benchmark creating a ADV batch header
func BenchmarkBatchADVHeader(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testBatchADVHeader(b)
	}
}

// TestBatchADVAddendum99 validates Addenda99 returns an error
func TestBatchADVAddendum99(t *testing.T) {
	mockBatch := NewBatchADV(mockBatchADVHeader())
	mockBatch.AddADVEntry(mockADVEntryDetail())
	mockAddenda99 := mockAddenda99()
	mockAddenda99.TypeCode = "05"
	mockBatch.GetADVEntries()[0].Category = CategoryReturn
	mockBatch.GetADVEntries()[0].Addenda99 = mockAddenda99
	err := mockBatch.Create()
	if !base.Match(err, ErrAddendaTypeCode) {
		t.Errorf("%T: %s", err, err)
	}
}

// testBatchADVSEC validates that the standard entry class code is ADV for batchADV
func testBatchADVSEC(t testing.TB) {
	mockBatch := mockBatchADV(t)
	mockBatch.Header.StandardEntryClassCode = RCK
	err := mockBatch.Validate()
	if !base.Match(err, ErrBatchSECType) {
		t.Errorf("%T: %s", err, err)
	}
}

// TestBatchADVSEC tests validating that the standard entry class code is ADV for batchADV
func TestBatchADVSEC(t *testing.T) {
	testBatchADVSEC(t)
}

// BenchmarkBatchADVSEC benchmarks validating that the standard entry class code is ADV for batch ADV
func BenchmarkBatchADVSEC(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testBatchADVSEC(b)
	}
}

// testBatchADVServiceClassCode validates ServiceClassCode
func testBatchADVServiceClassCode(t testing.TB) {
	mockBatch := mockBatchADV(t)
	// Batch Header information is required to Create a batch.
	mockBatch.GetHeader().ServiceClassCode = 220
	err := mockBatch.Create()
	if !base.Match(err, ErrBatchServiceClassCode) {
		t.Errorf("%T: %s", err, err)
	}
}

// TestBatchADVServiceClassCode tests validating ServiceClassCode
func TestBatchADVServiceClassCode(t *testing.T) {
	testBatchADVServiceClassCode(t)
}

// BenchmarkBatchADVServiceClassCode benchmarks validating ServiceClassCode
func BenchmarkBatchADVServiceClassCode(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testBatchADVServiceClassCode(b)
	}
}

// TestBatchADVAddendum99Category validates Addenda99 returns an error
func TestBatchADVAddendum99Category(t *testing.T) {
	mockBatch := NewBatchADV(mockBatchADVHeader())
	mockBatch.AddADVEntry(mockADVEntryDetail())
	mockAddenda99 := mockAddenda99()
	mockBatch.GetADVEntries()[0].Category = CategoryForward
	mockBatch.GetADVEntries()[0].Addenda99 = mockAddenda99
	err := mockBatch.Create()
	if !base.Match(err, ErrBatchAddendaCategory) {
		t.Errorf("%T: %s", err, err)
	}
}

// TestBatchADVInvalidTransactionCode validates TransactionCode
func TestBatchADVInvalidTransactionCode(t *testing.T) {
	mockBatch := mockBatchADV(t)
	// Batch Header information is required to Create a batch.
	mockBatch.GetADVEntries()[0].TransactionCode = CheckingCredit
	err := mockBatch.Create()
	if !base.Match(err, ErrBatchTransactionCode) {
		t.Errorf("%T: %s", err, err)
	}
}

// TestADVMaximumEntries validates maximum entries for an ADV ACH file
func TestADVMaximumEntries(t *testing.T) {
	entry := mockADVEntryDetail()
	entry.AddendaRecordIndicator = 0
	batch := NewBatchADV(mockBatchADVHeader())
	batch.SetHeader(mockBatchADVHeader())

	for i := 0; i < 10000; i++ {
		batch.AddADVEntry(entry)
	}
	err := batch.Create()
	if !base.Match(err, ErrBatchADVCount) {
		t.Errorf("%T: %s", err, err)
	}
}

// TestBatchADVOriginatorStatusCode validates the originator status code
func TestBatchADVOriginatorStatusCode(t *testing.T) {
	mockBatch := mockBatchADV(t)
	mockBatch.Header.OriginatorStatusCode = 1
	err := mockBatch.Create()
	if !base.Match(err, ErrOrigStatusCode) {
		t.Errorf("%T: %s", err, err)
	}
}

// TestBatchADV_JSONRoundTrip validates that OriginatorStatusCode=0 is preserved
// through JSON serialization/deserialization (issue #1725)
func TestBatchADV_JSONRoundTrip(t *testing.T) {
	mockBatch := mockBatchADV(t)

	// Verify initial state - ADV requires OriginatorStatusCode=0
	require.Equal(t, 0, mockBatch.GetHeader().OriginatorStatusCode)
	require.Equal(t, 0, mockBatch.GetADVEntries()[0].AddendaRecordIndicator)

	// Create file with ADV batch
	file := NewFile()
	file.Header = staticFileHeader()
	file.AddBatch(mockBatch)

	// Marshal to JSON
	bs, err := json.Marshal(file)
	require.NoError(t, err)

	// Verify JSON contains originatorStatusCode field (not omitted)
	require.Contains(t, string(bs), `"originatorStatusCode":0`)
	require.Contains(t, string(bs), `"addendaRecordIndicator":0`)

	// Unmarshal back
	read, err := FileFromJSON(bs)
	require.NoError(t, err)

	// Verify OriginatorStatusCode=0 is preserved
	require.Equal(t, 1, len(read.Batches))
	require.Equal(t, 0, read.Batches[0].GetHeader().OriginatorStatusCode,
		"OriginatorStatusCode should be preserved as 0 after JSON round-trip")

	// Verify AddendaRecordIndicator=0 is preserved
	advBatch, ok := read.Batches[0].(*BatchADV)
	require.True(t, ok, "Expected BatchADV type")
	require.Equal(t, 0, advBatch.GetADVEntries()[0].AddendaRecordIndicator,
		"AddendaRecordIndicator should be preserved as 0 after JSON round-trip")

	// Validate the file still passes validation
	require.NoError(t, read.Validate())
}

func TestBatchADV_InvalidEntriesCreditSummary(t *testing.T) {
	batch := mockBatchADV(t)
	batch.ADVEntries[0].TransactionCode = CreditSummary
	require.Empty(t, batch.InvalidEntries())
}

func TestBatchADV_CheckTransactionCode(t *testing.T) {
	accept78 := func(code int) error {
		if code == 78 {
			return nil
		}
		return fmt.Errorf("rejected code %d", code)
	}

	batch := mockBatchADV(t)
	entry := batch.GetADVEntries()[0]
	entry.TransactionCode = 78
	entry.SetValidation(&ValidateOpts{CheckTransactionCode: accept78})
	require.Empty(t, batch.InvalidEntries())

	entry.TransactionCode = CreditForDebitsOriginated
	invalid := batch.InvalidEntries()
	require.Len(t, invalid, 1)
	require.ErrorContains(t, invalid[0].Error, "rejected code 81")

	// A hook set only on the batch is not consulted. InvalidEntries uses the
	// entry's own opts, and Validate still rejects the code in entry.Validate.
	batchOnly := mockBatchADV(t)
	batchOnly.GetADVEntries()[0].TransactionCode = 78
	batchOnly.SetValidation(&ValidateOpts{CheckTransactionCode: accept78})
	invalid = batchOnly.InvalidEntries()
	require.Len(t, invalid, 1)
	require.ErrorIs(t, invalid[0].Error, ErrBatchTransactionCode)
	require.ErrorContains(t, batchOnly.Validate(), "batch #1 (ADV) FieldError TransactionCode 78 is an invalid Transaction Code")

	// Without the hook, a non-ADV code is still rejected.
	plain := mockBatchADV(t)
	plain.GetADVEntries()[0].TransactionCode = 78
	invalid = plain.InvalidEntries()
	require.Len(t, invalid, 1)
	require.ErrorIs(t, invalid[0].Error, ErrBatchTransactionCode)

	// BatchADV.Validate must surface the hook. File validation calls it for each batch.
	rejected := mockBatchADV(t)
	rejected.GetADVEntries()[0].SetValidation(&ValidateOpts{
		CheckTransactionCode: func(code int) error {
			return fmt.Errorf("code %d is invalid", code)
		},
	})
	require.ErrorContains(t, rejected.Validate(), "code 81 is invalid")

	created := NewBatchADV(mockBatchADVHeader())
	custom := mockADVEntryDetail()
	custom.TransactionCode = 78
	custom.SetValidation(&ValidateOpts{CheckTransactionCode: accept78})
	created.AddADVEntry(custom)
	require.NoError(t, created.Create())
}

// TestBatchADV_BuildKeepsACHOperatorData ensures rebuilding doesn't replace the ACH Operator Data with the Company Name
func TestBatchADV_BuildKeepsACHOperatorData(t *testing.T) {
	batch := mockBatchADV(t)
	require.Equal(t, batch.Header.CompanyName, batch.ADVControl.ACHOperatorData)

	// longer than the 16 characters of Company Name
	batch.ADVControl.ACHOperatorData = "ACH Operator 01234"
	require.NoError(t, batch.Create())
	require.Equal(t, "ACH Operator 01234", batch.ADVControl.ACHOperatorData)

	file := NewFile()
	file.SetHeader(mockFileHeader())
	file.Header.FileIDModifier = "A"
	file.AddBatch(batch)
	require.NoError(t, file.Create())

	bs, err := json.Marshal(file)
	require.NoError(t, err)
	decoded, err := FileFromJSON(bs)
	require.NoError(t, err)
	require.Equal(t, "ACH Operator 01234", decoded.Batches[0].GetADVControl().ACHOperatorData)
}

// TestBatchADV_ACHOperatorDataLength ensures operator data that doesn't fit is rejected instead of truncated
func TestBatchADV_ACHOperatorDataLength(t *testing.T) {
	batch := mockBatchADV(t)

	batch.ADVControl.ACHOperatorData = strings.Repeat("A", 19)
	require.NoError(t, batch.Create())

	batch.ADVControl.ACHOperatorData = strings.Repeat("A", 20)
	require.ErrorContains(t, batch.Create(), ErrExceedsFieldLength.Error())

	// a long Company Name is cut to fit, as it's not operator data that was set
	batch = mockBatchADV(t)
	batch.ADVControl.ACHOperatorData = ""
	batch.Header.CompanyName = strings.Repeat("B", 25)
	require.NoError(t, batch.Create())
	require.Equal(t, strings.Repeat("B", 19), batch.ADVControl.ACHOperatorData)
}
