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
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/moov-io/base"

	"github.com/stretchr/testify/require"
)

// batch should never be used directly.
func mockBatch(t testing.TB) *Batch {
	mockBatch := &Batch{}
	mockBatch.SetHeader(mockBatchHeader())
	mockBatch.AddEntry(mockEntryDetail())
	require.NoError(t, mockBatch.build())
	return mockBatch
}

// Batch with mismatched TraceNumber ODFI
func mockBatchInvalidTraceNumberODFI() *Batch {
	mockBatch := &Batch{}
	mockBatch.SetHeader(mockBatchHeader())
	mockBatch.AddEntry(mockEntryDetailInvalidTraceNumberODFI())
	return mockBatch
}

// EntryDetail with mismatched TraceNumber ODFI
func mockEntryDetailInvalidTraceNumberODFI() *EntryDetail {
	entry := NewEntryDetail()
	entry.TransactionCode = CheckingCredit
	entry.SetRDFI("121042882")
	entry.DFIAccountNumber = "123456789"
	entry.Amount = 100000000
	entry.IndividualName = "Wade Arnold"
	entry.SetTraceNumber("9928272", 1)
	entry.IdentificationNumber = "ABC##jvkdjfuiwn"
	entry.Category = CategoryForward
	return entry
}

// Batch with no entries
func mockBatchNoEntry() *Batch {
	mockBatch := &Batch{}
	mockBatch.SetHeader(mockBatchHeader())
	return mockBatch
}

// Invalid SEC CODE BatchHeader
func mockBatchInvalidSECHeader() *BatchHeader {
	bh := NewBatchHeader()
	bh.ServiceClassCode = CreditsOnly
	bh.StandardEntryClassCode = "NIL"
	bh.CompanyName = "ACME Corporation"
	bh.CompanyIdentification = "123456789"
	bh.CompanyEntryDescription = "PAYROLL"
	bh.EffectiveEntryDate = time.Now().AddDate(0, 0, 1).Format("060102") // YYMMDD
	bh.ODFIIdentification = "123456789"
	return bh
}

func TestBatch__MarshalJSON(t *testing.T) {
	b := mockBatch(t)
	b.WithOffset(&Offset{
		RoutingNumber: "987654320",
	})

	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(b); err != nil {
		t.Fatal(err)
	}
	if s := buf.String(); !strings.Contains(s, `"offset":{"routingNumber":"987654320"`) {
		t.Errorf("unexpected JSON: %v", s)
	}
}

// TestBatch__UnmarshalJSON reads an example File (with Batches) and attempts to unmarshal it as JSON
func TestBatch__UnmarshalJSON(t *testing.T) {
	// Make sure we don't panic with nil in the mix
	var batch *Batch
	if err := batch.UnmarshalJSON(nil); err != nil && !strings.Contains(err.Error(), "unexpected end of JSON input") {
		t.Fatal(err)
	}

	// Read file, convert to JSON
	fd, err := os.Open(filepath.Join("test", "ach-pos-read", "pos-debit.ach"))
	if err != nil {
		t.Fatal(err)
	}
	f, err := NewReader(fd).Read()
	if err != nil {
		t.Fatal(err)
	}

	bs, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}

	// Read as JSON
	file, err := FileFromJSON(bs)
	if err != nil {
		t.Fatal(err)
	}
	if file == nil {
		t.Fatal("file == nil")
	}
	if v := file.Header.FileCreationDate; v != "180614" {
		t.Errorf("got FileCreationDate of %q", v)
	}
	if v := file.Header.FileCreationTime; v != "0000" {
		t.Errorf("got FileCreationTime of %q", v)
	}
}

func TestBatch_UnmarshalOffset(t *testing.T) {
	bs, err := os.ReadFile(filepath.Join("test", "testdata", "ppd-with-offset.json"))
	require.NoError(t, err)

	file, err := FileFromJSON(bs)
	require.NoError(t, err)

	require.Len(t, file.Batches, 1)
	b, ok := file.Batches[0].(*BatchPPD)
	require.True(t, ok)
	require.NotNil(t, b.offset)

	require.Equal(t, "987654320", b.offset.RoutingNumber)
	require.Equal(t, "123123123", b.offset.AccountNumber)
	require.Equal(t, OffsetAccountType("checking"), b.offset.AccountType)
	require.Equal(t, "OFFSET", b.offset.Description)
}

// Test cases that apply to all batch types
// testBatchNumberMismatch validates BatchNumber mismatch
func testBatchNumberMismatch(t testing.TB) {
	mockBatch := mockBatch(t)
	mockBatch.GetControl().BatchNumber = 2
	err := mockBatch.verify()
	if !base.Match(err, NewErrBatchHeaderControlEquality(1, 2)) {
		t.Errorf("%T: %s", err, err)
	}
}

// TestBatchNumberMismatch tests validating BatchNumber mismatch
func TestBatchNumberMismatch(t *testing.T) {
	testBatchNumberMismatch(t)
}

// BenchmarkBatchNumberMismatch benchmarks validating BatchNumber mismatch
func BenchmarkBatchNumberMismatch(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testBatchNumberMismatch(b)
	}
}

// testCreditBatchIsBatchAmount validates Batch TotalCreditEntryDollarAmount
func testCreditBatchIsBatchAmount(t testing.TB) {
	mockBatch := mockBatch(t)
	mockBatch.SetHeader(mockBatchHeader())
	e1 := mockBatch.GetEntries()[0]
	e1.TransactionCode = CheckingCredit
	e1.Amount = 100
	e2 := mockEntryDetail()
	e2.TransactionCode = CheckingCredit
	e2.Amount = 100
	// replace last 2 of TraceNumber
	e2.TraceNumber = e1.TraceNumber[:13] + "10"
	mockBatch.AddEntry(e2)
	if err := mockBatch.build(); err != nil {
		t.Errorf("%T: %s", err, err)
	}

	mockBatch.GetControl().TotalCreditEntryDollarAmount = 1
	err := mockBatch.verify()
	if !base.Match(err, NewErrBatchCalculatedControlEquality(200, 1)) {
		t.Errorf("%T: %s", err, err)
	}
}

// TestCreditBatchIsBatchAmount test validating Batch TotalCreditEntryDollarAmount
func TestCreditBatchIsBatchAmount(t *testing.T) {
	testCreditBatchIsBatchAmount(t)
}

// BenchmarkCreditBatchIsBatchAmount benchmarks Batch TotalCreditEntryDollarAmount
func BenchmarkCreditBatchIsBatchAmount(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testCreditBatchIsBatchAmount(b)
	}

}

// testSavingsBatchIsBatchAmount validates Batch TotalDebitEntryDollarAmount
func testSavingsBatchIsBatchAmount(t testing.TB) {
	mockBatch := mockBatch(t)
	mockBatch.SetHeader(mockBatchHeader())
	e1 := mockBatch.GetEntries()[0]
	e1.TransactionCode = SavingsCredit
	e1.Amount = 100
	e2 := mockEntryDetail()
	e2.TransactionCode = SavingsDebit
	e2.Amount = 100
	// replace last 2 of TraceNumber
	e2.TraceNumber = e1.TraceNumber[:13] + "10"

	mockBatch.AddEntry(e2)
	if err := mockBatch.build(); err != nil {
		t.Errorf("%T: %s", err, err)
	}

	mockBatch.GetControl().TotalDebitEntryDollarAmount = 1
	err := mockBatch.verify()
	if !base.Match(err, NewErrBatchCalculatedControlEquality(200, 1)) {
		t.Errorf("%T: %s", err, err)
	}
}

// TestSavingsBatchIsBatchAmount tests validating Batch TotalDebitEntryDollarAmount
func TestSavingsBatchIsBatchAmount(t *testing.T) {
	testSavingsBatchIsBatchAmount(t)
}

// BenchmarkSavingsBatchIsBatchAmount benchmarks validating Batch TotalDebitEntryDollarAmount
func BenchmarkSavingsBatchIsBatchAmount(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testSavingsBatchIsBatchAmount(b)
	}
}

func testBatchIsEntryHash(t testing.TB) {
	mockBatch := mockBatch(t)
	mockBatch.GetControl().EntryHash = 1
	err := mockBatch.verify()
	if !base.Match(err, NewErrBatchCalculatedControlEquality(12104288, 1)) {
		t.Errorf("%T: %s", err, err)
	}
}

func TestBatchIsEntryHash(t *testing.T) {
	testBatchIsEntryHash(t)
}

func BenchmarkBatchIsEntryHash(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testBatchIsEntryHash(b)
	}
}

func testBatchDNEMismatch(t testing.TB) {
	bh := mockBatchHeader()
	bh.StandardEntryClassCode = DNE
	mockBatch := mockBatch(t)
	mockBatch.SetHeader(bh)
	ed := mockBatch.GetEntries()[0]
	ed.AddAddenda05(mockAddenda05())
	ed.AddAddenda05(mockAddenda05())
	mockBatch.build()

	mockBatch.GetHeader().OriginatorStatusCode = 1
	mockBatch.GetEntries()[0].TransactionCode = CheckingPrenoteCredit
	err := mockBatch.verify()
	if !base.Match(err, ErrBatchOriginatorDNE) {
		t.Errorf("%T: %s", err, err)
	}
}

func TestBatchDNEMismatch(t *testing.T) {
	testBatchDNEMismatch(t)
}

func BenchmarkBatchDNEMismatch(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testBatchDNEMismatch(b)
	}
}

func TestBatch__DNEOriginatorCheck(t *testing.T) {
	bh := mockBatchHeader()
	bh.OriginatorStatusCode = 1
	bh.StandardEntryClassCode = PPD

	batch := mockBatch(t)
	batch.SetHeader(bh)

	if err := batch.isOriginatorDNE(); err != nil {
		t.Errorf("%T: %s", err, err)
	}
}

func testBatchTraceNumberNotODFI(t testing.TB) {
	mockBatch := mockBatch(t)
	mockBatch.GetEntries()[0].SetTraceNumber("12345678", 1)
	err := mockBatch.verify()
	if !base.Match(err, NewErrBatchTraceNumberNotODFI("12104288", "12345678")) {
		t.Errorf("%T: %s", err, err)
	}
}

func TestBatchTraceNumberNotODFI(t *testing.T) {
	testBatchTraceNumberNotODFI(t)
}

func BenchmarkBatchTraceNumberNotODFI(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testBatchTraceNumberNotODFI(b)
	}
}

func testBatchEntryCountEquality(t testing.TB) {
	mockBatch := mockBatch(t)
	mockBatch.SetHeader(mockBatchHeader())
	e := mockEntryDetail()
	a := mockAddenda05()
	e.AddAddenda05(a)
	mockBatch.AddEntry(e)
	if err := mockBatch.build(); err != nil {
		t.Errorf("%T: %s", err, err)
	}

	mockBatch.GetControl().EntryAddendaCount = 1
	err := mockBatch.verify()
	if !base.Match(err, NewErrBatchCalculatedControlEquality(3, 1)) {
		t.Errorf("%T: %s", err, err)
	}

	mockBatch.SetValidation(&ValidateOpts{
		CustomTraceNumbers:   true,
		UnequalAddendaCounts: true,
	})
	require.NoError(t, mockBatch.verify())
}

func TestBatchEntryCountEquality(t *testing.T) {
	testBatchEntryCountEquality(t)
}

func BenchmarkBatchEntryCountEquality(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testBatchEntryCountEquality(b)
	}
}

func testBatchAddendaIndicator(t testing.TB) {
	mockBatch := mockBatch(t)
	mockBatch.GetEntries()[0].AddAddenda05(mockAddenda05())
	mockBatch.GetEntries()[0].AddendaRecordIndicator = 0
	mockBatch.GetControl().EntryAddendaCount = 2
	err := mockBatch.verify()
	if !base.Match(err, ErrBatchAddendaIndicator) {
		t.Errorf("%T: %s", err, err)
	}
}

func TestBatchAddendaIndicator(t *testing.T) {
	testBatchAddendaIndicator(t)
}

func testBatchAddendaRequired(t testing.TB) {
	mockBatch := mockBatch(t)
	mockBatch.GetEntries()[0].AddendaRecordIndicator = 1
	err := mockBatch.verify()
	if !base.Match(err, ErrBatchAddendaRequired) {
		t.Errorf("%T: %s", err, err)
	}
}

func TestBatchAddendaRequired(t *testing.T) {
	testBatchAddendaRequired(t)
}

func BenchmarkBatchAddendaIndicator(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testBatchAddendaIndicator(b)
	}
}

func testBatchIsAddendaSeqAscending(t testing.TB) {
	mockBatch := mockBatch(t)
	ed := mockBatch.GetEntries()[0]
	ed.AddAddenda05(mockAddenda05())
	ed.AddAddenda05(mockAddenda05())
	mockBatch.build()
	mockBatch.Entries[0].AddendaRecordIndicator = 1
	mockBatch.GetEntries()[0].Addenda05[0].SequenceNumber = 2
	mockBatch.GetEntries()[0].Addenda05[1].SequenceNumber = 1
	err := mockBatch.verify()
	if !base.Match(err, NewErrBatchAscending(2, 1)) {
		t.Errorf("%T: %s", err, err)
	}
}

func TestBatchIsAddendaSeqAscending(t *testing.T) {
	testBatchIsAddendaSeqAscending(t)
}
func BenchmarkBatchIsAddendaSeqAscending(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testBatchIsAddendaSeqAscending(b)
	}
}

func testBatchIsSequenceAscending(t testing.TB) {
	mockBatch := mockBatch(t)
	e3 := mockEntryDetail()
	e3.TraceNumber = "1"
	mockBatch.AddEntry(e3)
	mockBatch.GetControl().EntryAddendaCount = 2
	mockBatch.GetControl().TotalCreditEntryDollarAmount, mockBatch.GetControl().TotalDebitEntryDollarAmount = mockBatch.calculateBatchAmounts()
	mockBatch.GetControl().EntryHash = mockBatch.calculateEntryHash()
	err := mockBatch.verify()
	if !base.Match(err, NewErrBatchAscending(121042880000001, 1)) {
		t.Errorf("%T: %s", err, err)
	}
}

func TestBatchIsSequenceAscending(t *testing.T) {
	testBatchIsSequenceAscending(t)
}

func BenchmarkBatchIsSequenceAscending(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testBatchIsSequenceAscending(b)
	}
}

func testBatchAddendaTraceNumber(t testing.TB) {
	mockBatch := mockBatch(t)
	mockBatch.GetEntries()[0].AddAddenda05(mockAddenda05())
	if err := mockBatch.build(); err != nil {
		t.Errorf("%T: %s", err, err)
	}
	mockBatch.Entries[0].AddendaRecordIndicator = 1
	mockBatch.GetEntries()[0].Addenda05[0].EntryDetailSequenceNumber = 99
	err := mockBatch.verify()
	if !base.Match(err, NewErrBatchAscending("1", "1")) {
		t.Errorf("%T: %s", err, err)
	}
}

func TestBatchAddendaTraceNumber(t *testing.T) {
	testBatchAddendaTraceNumber(t)
}

func BenchmarkBatchAddendaTraceNumber(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testBatchAddendaTraceNumber(b)
	}
}

// testNewBatchDefault validates error for NewBatch if invalid SEC Code
func testNewBatchDefault(t testing.TB) {
	_, err := NewBatch(mockBatchInvalidSECHeader())

	if err != NewErrFileUnknownSEC("NIL") {
		t.Errorf("%T: %s", err, err)
	}
}

// TestNewBatchDefault test validating error for NewBatch if invalid SEC Code
func TestNewBatchDefault(t *testing.T) {
	testNewBatchDefault(t)
}

// BenchmarkNewBatchDefault benchmarks validating error for NewBatch if
// invalid SEC Code
func BenchmarkNewBatchDefault(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testNewBatchDefault(b)
	}
}

// testBatchCategory validates Batch Category
func testBatchCategory(t testing.TB) {
	mockBatch := mockBatch(t)
	// Add a Addenda Return to the mock batch
	entry := mockEntryDetail()
	entry.Addenda99 = mockAddenda99()
	entry.Category = CategoryReturn
	mockBatch.AddEntry(entry)

	if err := mockBatch.build(); err != nil {
		t.Errorf("%T: %s", err, err)
	}

	if mockBatch.Category() != CategoryReturn {
		t.Errorf("Addenda99 added to batch and category is %s", mockBatch.Category())
	}
}

// TestBatchCategory tests validating Batch Category
func TestBatchCategory(t *testing.T) {
	testBatchCategory(t)
}

// BenchmarkBatchCategory benchmarks validating Batch Category
func BenchmarkBatchCategory(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testBatchCategory(b)
	}
}

// testBatchCategoryForwardReturn validates Category based on EntryDetail
func testBatchCategoryForwardReturn(t testing.TB) {
	mockBatch := mockBatch(t)
	// Add a Addenda Return to the mock batch
	entry := mockEntryDetail()
	entry.Addenda99 = mockAddenda99()
	entry.Category = CategoryReturn
	// replace last 2 of TraceNumber
	entry.TraceNumber = entry.TraceNumber[:13] + "10"
	entry.AddendaRecordIndicator = 1
	mockBatch.AddEntry(entry)
	if err := mockBatch.build(); err != nil {
		t.Errorf("%T: %s", err, err)
	}
	err := mockBatch.verify()
	if !base.Match(err, NewErrBatchCategory("Return", "Forward")) {
		t.Errorf("%T: %s", err, err)
	}
}

// TestBatchCategoryForwardReturn tests validating Category based on EntryDetail
func TestBatchCategoryForwardReturn(t *testing.T) {
	testBatchCategoryForwardReturn(t)
}

// BenchmarkBatchCategoryForwardReturn benchmarks validating Category based on EntryDetail
func BenchmarkBatchCategoryForwardReturn(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testBatchCategoryForwardReturn(b)
	}
}

// Don't over write a batch trace number when building if it already exists
func testBatchTraceNumberExists(t testing.TB) {
	mockBatch := mockBatch(t)
	entry := mockEntryDetail()
	traceBefore := entry.TraceNumberField()
	mockBatch.AddEntry(entry)
	mockBatch.build()
	traceAfter := mockBatch.GetEntries()[1].TraceNumberField()
	if traceBefore != traceAfter {
		t.Errorf("Trace number was set to %v before batch.build and is now %v\n", traceBefore, traceAfter)
	}
}

func TestBatchTraceNumberExists(t *testing.T) {
	testBatchTraceNumberExists(t)
}

func BenchmarkBatchTraceNumberExists(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testBatchTraceNumberExists(b)
	}
}

func testBatchFieldInclusion(t testing.TB) {
	mockBatch := mockBatch(t)
	mockBatch.Header.ODFIIdentification = ""
	err := mockBatch.verify()
	if !base.Match(err, ErrConstructor) {
		t.Errorf("%T: %s", err, err)
	}
}

func TestBatchFieldInclusion(t *testing.T) {
	testBatchFieldInclusion(t)
}

func BenchmarkBatchFieldInclusion(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testBatchFieldInclusion(b)
	}
}

// testBatchInvalidTraceNumberODFI validates TraceNumberODFI
func testBatchInvalidTraceNumberODFI(t testing.TB) {
	mockBatch := mockBatchInvalidTraceNumberODFI()
	if err := mockBatch.build(); err != nil {
		t.Errorf("%T: %s", err, err)
	}
}

// TestBatchInvalidTraceNumberODFI tests validating TraceNumberODFI
func TestBatchInvalidTraceNumberODFI(t *testing.T) {
	testBatchInvalidTraceNumberODFI(t)
}

// BenchmarkBatchInvalidTraceNumberODFI benchmarks validating TraceNumberODFI
func BenchmarkBatchInvalidTraceNumberODFI(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testBatchInvalidTraceNumberODFI(b)
	}
}

// testBatchNoEntry validates error for a batch with no entries
func testBatchNoEntry(t testing.TB) {
	mockBatch := mockBatchNoEntry()
	err := mockBatch.build()
	if !base.Match(err, ErrBatchNoEntries) {
		t.Errorf("%T: %s", err, err)
	}

	// test verify
	err = mockBatch.verify()
	if !base.Match(err, ErrBatchNoEntries) {
		t.Errorf("%T: %s", err, err)
	}
}

// TestBatchNoEntry tests validating error for a batch with no entries
func TestBatchNoEntry(t *testing.T) {
	testBatchNoEntry(t)
}

func TestBatchWrongKindEntries(t *testing.T) {
	t.Run("PPD with only ADVEntries", func(t *testing.T) {
		b := &Batch{}
		b.SetHeader(mockBatchHeader())
		b.AddADVEntry(mockADVEntryDetail())
		require.True(t, base.Match(b.verify(), ErrBatchNoEntries))
		require.True(t, base.Match(b.build(), ErrBatchNoEntries))
	})
	t.Run("ADV with only Entries", func(t *testing.T) {
		b := &Batch{}
		b.SetHeader(mockBatchADVHeader())
		b.AddEntry(mockEntryDetail())
		require.True(t, base.Match(b.verify(), ErrBatchNoEntries))
		require.True(t, base.Match(b.build(), ErrBatchNoEntries))
	})
}

// BenchmarkBatchNoEntry benchmarks validating error for a batch with no entries
func BenchmarkBatchNoEntry(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testBatchNoEntry(b)
	}
}

// testBatchControl validates BatchControl ODFIIdentification
func testBatchControl(t testing.TB) {
	mockBatch := mockBatch(t)
	mockBatch.Control.ODFIIdentification = ""
	err := mockBatch.verify()
	if !base.Match(err, NewErrBatchHeaderControlEquality("12104288", "")) {
		t.Errorf("%T: %s", err, err)
	}
}

// TestBatchControl tests validating BatchControl ODFIIdentification
func TestBatchControl(t *testing.T) {
	testBatchControl(t)
}

// BenchmarkBatchControl benchmarks validating BatchControl ODFIIdentification
func BenchmarkBatchControl(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testBatchControl(b)
	}
}

// testIATBatch validates an IAT batch returns an error for batch
func testIATBatch(t testing.TB) {
	bh := NewBatchHeader()
	bh.ServiceClassCode = CreditsOnly
	bh.StandardEntryClassCode = IAT
	bh.CompanyName = "ACME Corporation"
	bh.CompanyIdentification = "123456789"
	bh.CompanyEntryDescription = "PAYROLL"
	bh.EffectiveEntryDate = time.Now().AddDate(0, 0, 1).Format("060102") // YYMMDD
	bh.ODFIIdentification = "123456789"

	_, err := NewBatch(bh)

	if err != ErrFileIATSEC {
		t.Errorf("%T: %s", err, err)
	}
}

// TestIATBatch tests validating an IAT batch returns an error for batch
func TestIATBatch(t *testing.T) {
	testIATBatch(t)
}

// BenchmarkIATBatch benchmarks validating an IAT batch returns an error for batch
func BenchmarkIATBatch(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testIATBatch(b)
	}
}

func TestBatchInvalidServiceClassCode(t *testing.T) {
	batch := mockBatch(t)
	require.NoError(t, batch.build())

	batch.Control.ServiceClassCode = DebitsOnly
	err := batch.verify()
	if !base.Match(err, NewErrBatchHeaderControlEquality("280", "220")) {
		t.Errorf("%T: %s", err, err)
	}

	batch.SetValidation(&ValidateOpts{
		UnequalServiceClassCode: true,
	})
	err = batch.verify()
	require.NoError(t, err)
}

// TestBatchADVInvalidServiceClassCode validates ServiceClassCode
func TestBatchADVInvalidServiceClassCode(t *testing.T) {
	mockBatch := mockBatchADV(t)
	if err := mockBatch.Create(); err != nil {
		t.Fatal(err)
	}
	mockBatch.ADVControl.ServiceClassCode = CreditsOnly
	err := mockBatch.verify()
	if !base.Match(err, NewErrBatchHeaderControlEquality("280", "220")) {
		t.Errorf("%T: %s", err, err)
	}

	mockBatch.SetValidation(&ValidateOpts{
		UnequalServiceClassCode: true,
	})
	err = mockBatch.verify()
	require.NoError(t, err)
}

// TestBatchADVInvalidODFIIdentification validates ODFIIdentification
func TestBatchADVInvalidODFIIdentification(t *testing.T) {
	mockBatch := mockBatchADV(t)
	if err := mockBatch.Create(); err != nil {
		t.Fatal(err)
	}
	mockBatch.ADVControl.ODFIIdentification = "231380104"
	err := mockBatch.verify()
	if !base.Match(err, NewErrBatchHeaderControlEquality("12104288", "231380104")) {
		t.Errorf("%T: %s", err, err)
	}
}

// TestBatchADVInvalidBatchNumber validates BatchNumber
func TestBatchADVInvalidBatchNumber(t *testing.T) {
	mockBatch := mockBatchADV(t)
	if err := mockBatch.Create(); err != nil {
		t.Fatal(err)
	}
	mockBatch.ADVControl.BatchNumber = 2
	err := mockBatch.verify()
	if !base.Match(err, NewErrBatchHeaderControlEquality("1", "2")) {
		t.Errorf("%T: %s", err, err)
	}
}

// TestBatchADVEntryAddendaCount validates EntryAddendaCount
func TestBatchADVInvalidEntryAddendaCount(t *testing.T) {
	mockBatch := mockBatchADV(t)
	if err := mockBatch.Create(); err != nil {
		t.Fatal(err)
	}
	mockBatch.ADVControl.EntryAddendaCount = CheckingCredit
	err := mockBatch.Validate()
	if !base.Match(err, NewErrBatchCalculatedControlEquality(1, 22)) {
		t.Errorf("%T: %s", err, err)
	}
}

// TestBatchADVTotalDebitEntryDollarAmount validates TotalDebitEntryDollarAmount
func TestBatchADVInvalidTotalDebitEntryDollarAmount(t *testing.T) {
	mockBatch := mockBatchADV(t)
	mockBatch.GetADVEntries()[0].TransactionCode = DebitForCreditsOriginated
	if err := mockBatch.Create(); err != nil {
		t.Fatal(err)
	}
	mockBatch.ADVControl.TotalDebitEntryDollarAmount = 2200
	err := mockBatch.Validate()
	if !base.Match(err, NewErrBatchCalculatedControlEquality(50000, 2200)) {
		t.Errorf("%T: %s", err, err)
	}
}

// TestBatchADVTotalCreditEntryDollarAmount validates TotalCreditEntryDollarAmount
func TestBatchADVInvalidTotalCreditEntryDollarAmount(t *testing.T) {
	mockBatch := mockBatchADV(t)
	if err := mockBatch.Create(); err != nil {
		t.Fatal(err)
	}
	mockBatch.ADVControl.TotalCreditEntryDollarAmount = 2200
	err := mockBatch.Validate()
	if !base.Match(err, NewErrBatchCalculatedControlEquality(50000, 2200)) {
		t.Errorf("%T: %s", err, err)
	}
}

// TestBatchADVEntryHash validates EntryHash
func TestBatchADVInvalidEntryHash(t *testing.T) {
	mockBatch := mockBatchADV(t)
	if err := mockBatch.Create(); err != nil {
		t.Fatal(err)
	}
	mockBatch.ADVControl.EntryHash = 2200233
	err := mockBatch.Validate()
	if !base.Match(err, NewErrBatchCalculatedControlEquality(23138010, 2200233)) {
		t.Errorf("%T: %s", err, err)
	}
}

// TestBatchAddenda98InvalidAddendaRecordIndicator validates AddendaRecordIndicator
func TestBatchAddenda98InvalidAddendaRecordIndicator(t *testing.T) {
	mockBatch := mockBatchCOR(t)
	mockBatch.GetEntries()[0].AddendaRecordIndicator = 0
	err := mockBatch.Create()
	if !base.Match(err, ErrBatchAddendaIndicator) {
		t.Errorf("%T: %s", err, err)
	}
}

// TestBatchAddenda02InvalidAddendaRecordIndicator validates AddendaRecordIndicator
func TestBatchAddenda02InvalidAddendaRecordIndicator(t *testing.T) {
	mockBatch := mockBatchPOS(t)
	mockBatch.GetEntries()[0].AddendaRecordIndicator = 0
	err := mockBatch.Create()
	if !base.Match(err, ErrBatchAddendaIndicator) {
		t.Errorf("%T: %s", err, err)
	}
}

// TestBatchADVCategory validates Category
func TestBatchADVCategory(t *testing.T) {
	mockBatch := mockBatchADV(t)

	entryOne := NewADVEntryDetail()
	entryOne.TransactionCode = CreditForDebitsOriginated
	entryOne.SetRDFI("231380104")
	entryOne.DFIAccountNumber = "744-5678-99"
	entryOne.Amount = 50000
	entryOne.AdviceRoutingNumber = "121042882"
	entryOne.FileIdentification = "FILE1"
	entryOne.ACHOperatorData = ""
	entryOne.IndividualName = "Name"
	entryOne.DiscretionaryData = ""
	entryOne.AddendaRecordIndicator = 0
	entryOne.ACHOperatorRoutingNumber = "01100001"
	entryOne.JulianDay = 50
	entryOne.SequenceNumber = 1
	entryOne.Category = CategoryReturn

	mockBatch.AddADVEntry(entryOne)
	err := mockBatch.Create()
	if !base.Match(err, NewErrBatchCategory("Return", "Forward")) {
		t.Errorf("%T: %s", err, err)
	}
}

// TestBatchDishonoredReturnsCategory validates Category for Returns
func TestBatchDishonoredReturnsCategory(t *testing.T) {
	entry := NewEntryDetail()
	entry.TransactionCode = CheckingDebit
	entry.SetRDFI("121042882")
	entry.DFIAccountNumber = "744-5678-99"
	entry.Amount = 25000
	entry.IdentificationNumber = "45689033"
	entry.IndividualName = "Wade Arnold"
	entry.SetTraceNumber(mockBatchPOSHeader().ODFIIdentification, 1)
	entry.DiscretionaryData = "01"
	entry.AddendaRecordIndicator = 1
	entry.Category = CategoryDishonoredReturn

	addenda99Dishonored := mockAddenda99Dishonored()
	addenda99Dishonored.TraceNumber = "231380100000001"
	entry.Addenda99Dishonored = addenda99Dishonored

	entryOne := NewEntryDetail()
	entryOne.TransactionCode = CheckingDebit
	entryOne.SetRDFI("121042882")
	entryOne.DFIAccountNumber = "744-5678-99"
	entryOne.Amount = 23000
	entryOne.IdentificationNumber = "45689033"
	entryOne.IndividualName = "Adam Decaf"
	entryOne.SetTraceNumber(mockBatchPOSHeader().ODFIIdentification, 1)
	entryOne.DiscretionaryData = "01"
	entryOne.AddendaRecordIndicator = 1
	entryOne.Category = CategoryReturn

	addenda99DishonoredOne := mockAddenda99Dishonored()
	addenda99DishonoredOne.TraceNumber = "231380100000001"
	entryOne.Addenda99Dishonored = addenda99DishonoredOne

	posHeader := NewBatchHeader()
	posHeader.ServiceClassCode = DebitsOnly
	posHeader.StandardEntryClassCode = POS
	posHeader.CompanyName = "Payee Name"
	posHeader.CompanyIdentification = "231380104"
	posHeader.CompanyEntryDescription = "ACH POS"
	posHeader.ODFIIdentification = "23138010"

	batch := NewBatchPOS(posHeader)
	batch.SetHeader(posHeader)
	batch.AddEntry(entry)
	batch.AddEntry(entryOne)

	err := batch.Create()
	if !base.Match(err, NewErrBatchCategory("Return", "DishonoredReturn")) {
		t.Errorf("%T: %s", err, err)
	}

	// Fix the entry after ensuring validation works
	entryOne.Category = CategoryDishonoredReturn

	fh := staticFileHeader()
	fh.ReferenceCode = strings.Repeat("A", 8)

	file := NewFile()
	file.SetHeader(fh)
	file.Control = mockFileControl()
	file.AddBatch(batch)

	if err := file.Create(); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	if err := NewWriter(&buf).Write(file); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join("examples", "testdata", "dishonored-return.ach")
	err = os.WriteFile(path, buf.Bytes(), 0600)
	if err != nil {
		t.Fatal(err)
	}
}

// TestBatchConvertBatchType validates ConvertBatchType
func TestBatchConvertBatchType(t *testing.T) {
	mockBatchACK := mockBatchACK(t)
	convertedACK := ConvertBatchType(mockBatchACK.Batch)
	if reflect.TypeOf(convertedACK) != reflect.TypeFor[*BatchACK]() {
		t.Error("ACK batch type is not converted correctly")
	}
	mockBatchADV := mockBatchADV(t)
	convertedADV := ConvertBatchType(mockBatchADV.Batch)
	if reflect.TypeOf(convertedADV) != reflect.TypeFor[*BatchADV]() {
		t.Error("ADV batch type is not converted correctly")
	}
	mockBatchARC := mockBatchARC(t)
	convertedARC := ConvertBatchType(mockBatchARC.Batch)
	if reflect.TypeOf(convertedARC) != reflect.TypeFor[*BatchARC]() {
		t.Error("ARC batch type is not converted correctly")
	}
	mockBatchATX := mockBatchATX(t)
	convertedATX := ConvertBatchType(mockBatchATX.Batch)
	if reflect.TypeOf(convertedATX) != reflect.TypeFor[*BatchATX]() {
		t.Error("ATX batch type is not converted correctly")
	}
	mockBatchBOC := mockBatchBOC(t)
	convertedBOC := ConvertBatchType(mockBatchBOC.Batch)
	if reflect.TypeOf(convertedBOC) != reflect.TypeFor[*BatchBOC]() {
		t.Error("BOC batch type is not converted correctly")
	}
	mockBatchCCD := mockBatchCCD(t)
	convertedCCD := ConvertBatchType(mockBatchCCD.Batch)
	if reflect.TypeOf(convertedCCD) != reflect.TypeFor[*BatchCCD]() {
		t.Error("CCD batch type is not converted correctly")
	}
	mockBatchCIE := mockBatchCIE(t)
	convertedCIE := ConvertBatchType(mockBatchCIE.Batch)
	if reflect.TypeOf(convertedCIE) != reflect.TypeFor[*BatchCIE]() {
		t.Error("CIE batch type is not converted correctly")
	}
	mockBatchCOR := mockBatchCOR(t)
	convertedCOR := ConvertBatchType(mockBatchCOR.Batch)
	if reflect.TypeOf(convertedCOR) != reflect.TypeFor[*BatchCOR]() {
		t.Error("COR batch type is not converted correctly")
	}
	mockBatchCTX := mockBatchCTX(t)
	convertedCTX := ConvertBatchType(mockBatchCTX.Batch)
	if reflect.TypeOf(convertedCTX) != reflect.TypeFor[*BatchCTX]() {
		t.Error("CTX batch type is not converted correctly")
	}
	mockBatchDNE := mockBatchDNE(t)
	convertedDNE := ConvertBatchType(mockBatchDNE.Batch)
	if reflect.TypeOf(convertedDNE) != reflect.TypeFor[*BatchDNE]() {
		t.Error("DNE batch type is not converted correctly")
	}
	mockBatchENR := mockBatchENR(t)
	convertedENR := ConvertBatchType(mockBatchENR.Batch)
	if reflect.TypeOf(convertedENR) != reflect.TypeFor[*BatchENR]() {
		t.Error("ENR batch type is not converted correctly")
	}
	mockBatchMTE := mockBatchMTE(t)
	convertedMTE := ConvertBatchType(mockBatchMTE.Batch)
	if reflect.TypeOf(convertedMTE) != reflect.TypeFor[*BatchMTE]() {
		t.Error("MTE batch type is not converted correctly")
	}
	mockBatchPOP := mockBatchPOP(t)
	convertedPOP := ConvertBatchType(mockBatchPOP.Batch)
	if reflect.TypeOf(convertedPOP) != reflect.TypeFor[*BatchPOP]() {
		t.Error("POP batch type is not converted correctly")
	}
	mockBatchPOS := mockBatchPOS(t)
	convertedPOS := ConvertBatchType(mockBatchPOS.Batch)
	if reflect.TypeOf(convertedPOS) != reflect.TypeFor[*BatchPOS]() {
		t.Error("POS batch type is not converted correctly")
	}
	mockBatchPPD := mockBatchPPD(t)
	convertedPPD := ConvertBatchType(mockBatchPPD.Batch)
	if reflect.TypeOf(convertedPPD) != reflect.TypeFor[*BatchPPD]() {
		t.Error("PPD batch type is not converted correctly")
	}
	mockBatchRCK := mockBatchRCK(t)
	convertedRCK := ConvertBatchType(mockBatchRCK.Batch)
	if reflect.TypeOf(convertedRCK) != reflect.TypeFor[*BatchRCK]() {
		t.Error("RCK batch type is not converted correctly")
	}
	mockBatchSHR := mockBatchSHR(t)
	convertedSHR := ConvertBatchType(mockBatchSHR.Batch)
	if reflect.TypeOf(convertedSHR) != reflect.TypeFor[*BatchSHR]() {
		t.Error("SHR batch type is not converted correctly")
	}
	mockBatchTEL := mockBatchTEL(t)
	convertedTEL := ConvertBatchType(mockBatchTEL.Batch)
	if reflect.TypeOf(convertedTEL) != reflect.TypeFor[*BatchTEL]() {
		t.Error("TEL batch type is not converted correctly")
	}
	mockBatchTRC := mockBatchTRC(t)
	convertedTRC := ConvertBatchType(mockBatchTRC.Batch)
	if reflect.TypeOf(convertedTRC) != reflect.TypeFor[*BatchTRC]() {
		t.Error("TRC batch type is not converted correctly")
	}
	mockBatchTRX := mockBatchTRX(t)
	convertedTRX := ConvertBatchType(mockBatchTRX.Batch)
	if reflect.TypeOf(convertedTRX) != reflect.TypeFor[*BatchTRX]() {
		t.Error("TRX batch type is not converted correctly")
	}
	mockBatchWEB := mockBatchWEB(t)
	convertedWEB := ConvertBatchType(mockBatchWEB.Batch)
	if reflect.TypeOf(convertedWEB) != reflect.TypeFor[*BatchWEB]() {
		t.Error("WEB batch type is not converted correctly")
	}
	mockBatchXCK := mockBatchXCK(t)
	convertedXCK := ConvertBatchType(mockBatchXCK.Batch)
	if reflect.TypeOf(convertedXCK) != reflect.TypeFor[*BatchXCK]() {
		t.Error("XCK batch type is not converted correctly")
	}
}

func TestBatch__ValidAmountForCodes(t *testing.T) {
	b1 := mockBatchWEB(t)

	// Standard EntryDetails should pass
	require.NoError(t, b1.Create())

	// Pre-note entries must have zero'd amounts
	require.Equal(t, 100_000_000, b1.Entries[0].Amount)
	b1.Entries[0].TransactionCode = CheckingPrenoteCredit
	require.ErrorContains(t, b1.Create(), ErrBatchAmountNonZero.Error())
	b1.Entries[0].Amount = 0
	require.NoError(t, b1.Create())

	t.Run("corrections", func(t *testing.T) {
		// NOC entries must have zero amounts
		file, err := ReadFile(filepath.Join("test", "testdata", "cor-example.ach"))
		require.NoError(t, err)
		require.NoError(t, file.Validate())

		batch, ok := file.Batches[0].(*BatchCOR)
		require.True(t, ok)
		batch.Entries[0].Amount = 12345
		require.ErrorContains(t, batch.Create(), ErrBatchAmountNonZero.Error())
	})

	t.Run("returns", func(t *testing.T) {
		// The TransactionCode of a Returned Prenote does not convey it was a prenote,
		// so ValidAmountForCodes is forced to pick between:
		//  - allow returns with zero'd amounts (would allow for invalid non-prenote returns)
		//  - force AllowInvalidAmounts to be set for zero-amount returns to be accepted
		file, err := ReadFile(filepath.Join("test", "testdata", "return-WEB.ach"))
		require.NoError(t, err)
		require.NoError(t, file.Validate())

		batch, ok := file.Batches[0].(*BatchWEB)
		require.True(t, ok)
		batch.Header.CompanyEntryDescription = "PRENOTE" // The CompanyEntryDescription doesn't matter

		// Allow zero-amount returns through
		batch.Entries[0].Amount = 0
		require.NoError(t, batch.Create())

		// Allow zero-amount returns through without CompanyEntryDescription set to PRENOTE
		batch.Header.CompanyEntryDescription = "OTHER"
		batch.Entries[0].Addenda99 = mockAddenda99()
		batch.Entries[0].TransactionCode = CheckingReturnNOCCredit
		require.NoError(t, batch.Create())
	})

	t.Run("prenote", func(t *testing.T) {
		file, err := ReadFile(filepath.Join("test", "testdata", "ppd-debit.ach"))
		require.NoError(t, err)
		require.NoError(t, file.Validate())

		batch, ok := file.Batches[0].(*BatchPPD)
		require.True(t, ok)

		batch.Header.CompanyEntryDescription = "PRENOTE"
		batch.Entries[0].Amount = 102
		batch.Entries[0].TransactionCode = CheckingPrenoteDebit
		require.ErrorContains(t, batch.Create(), ErrBatchAmountNonZero.Error())

		batch.Entries[0].Amount = 0
		require.NoError(t, batch.Create())
	})
}

func TestBatch_ValidAmountForCodes_AllowZeroEntryAmount(t *testing.T) {
	b1 := mockBatchWEB(t)

	// Standard EntryDetails should pass
	require.NoError(t, b1.Create())

	// Verify a zero amount fails
	b1.Entries[0].Amount = 0
	require.ErrorContains(t, b1.Create(), ErrBatchAmountZero.Error())

	// Bypass zero amount check
	b1.SetValidation(&ValidateOpts{
		AllowZeroEntryAmount: true,
	})
	require.NoError(t, b1.Create())
}

func TestBatch_ValidAmountForCodes_ZeroDollarRemittance(t *testing.T) {
	remittanceCodes := []int{
		CheckingZeroDollarRemittanceCredit,
		CheckingZeroDollarRemittanceDebit,
		SavingsZeroDollarRemittanceCredit,
		SavingsZeroDollarRemittanceDebit,
		GLZeroDollarRemittanceCredit,
		GLZeroDollarRemittanceDebit,
		LoanZeroDollarRemittanceCredit,
	}
	ackATXRemittance := map[int]bool{
		CheckingZeroDollarRemittanceCredit: true,
		SavingsZeroDollarRemittanceCredit:  true,
	}

	validAmount := func(sec string, code, amount int) error {
		batch := &Batch{Header: &BatchHeader{StandardEntryClassCode: sec}}
		entry := &EntryDetail{TransactionCode: code, Amount: amount}
		return batch.ValidAmountForCodes(entry)
	}

	t.Run("CCD and CTX allow zero remittance amounts", func(t *testing.T) {
		for _, sec := range []string{CCD, CTX} {
			for _, code := range remittanceCodes {
				require.NoError(t, validAmount(sec, code, 0), "sec=%s code=%d", sec, code)
			}
		}
	})

	t.Run("ACK and ATX allow zero amount only on codes 24 and 34", func(t *testing.T) {
		for _, sec := range []string{ACK, ATX} {
			for _, code := range remittanceCodes {
				err := validAmount(sec, code, 0)
				if ackATXRemittance[code] {
					require.NoError(t, err, "sec=%s code=%d", sec, code)
				} else {
					require.ErrorContains(t, err, ErrBatchAmountZero.Error(), "sec=%s code=%d", sec, code)
				}
			}
		}
	})

	t.Run("non-zero remittance amounts are rejected", func(t *testing.T) {
		for _, sec := range []string{CCD, CTX, ACK, ATX, WEB, PPD} {
			for _, code := range remittanceCodes {
				err := validAmount(sec, code, 100)
				require.ErrorContains(t, err, ErrBatchAmountNonZero.Error(), "sec=%s code=%d", sec, code)
			}
		}
	})

	t.Run("WEB and PPD still reject zero remittance amounts", func(t *testing.T) {
		for _, sec := range []string{WEB, PPD} {
			for _, code := range remittanceCodes {
				err := validAmount(sec, code, 0)
				require.ErrorContains(t, err, ErrBatchAmountZero.Error(), "sec=%s code=%d", sec, code)
			}
		}
	})

	t.Run("live entries keep existing amount rules", func(t *testing.T) {
		require.NoError(t, validAmount(CCD, CheckingCredit, 100))
		require.NoError(t, validAmount(CCD, CheckingDebit, 100))
		require.NoError(t, validAmount(WEB, CheckingCredit, 100))
		require.ErrorContains(t, validAmount(CCD, CheckingCredit, 0), ErrBatchAmountZero.Error())
		require.ErrorContains(t, validAmount(CCD, CheckingDebit, 0), ErrBatchAmountZero.Error())
		require.ErrorContains(t, validAmount(WEB, CheckingCredit, 0), ErrBatchAmountZero.Error())
	})

	t.Run("prenotes still require a zero amount", func(t *testing.T) {
		require.NoError(t, validAmount(CCD, CheckingPrenoteCredit, 0))
		require.NoError(t, validAmount(WEB, CheckingPrenoteDebit, 0))
		require.ErrorContains(t, validAmount(CCD, CheckingPrenoteCredit, 100), ErrBatchAmountNonZero.Error())
	})

	t.Run("AllowZeroEntryAmount still bypasses zero-amount rejection", func(t *testing.T) {
		batch := &Batch{
			Header:       &BatchHeader{StandardEntryClassCode: WEB},
			validateOpts: &ValidateOpts{AllowZeroEntryAmount: true},
		}
		require.NoError(t, batch.ValidAmountForCodes(&EntryDetail{TransactionCode: CheckingCredit, Amount: 0}))
		require.NoError(t, batch.ValidAmountForCodes(&EntryDetail{TransactionCode: CheckingZeroDollarRemittanceCredit, Amount: 0}))
		require.ErrorContains(t, batch.ValidAmountForCodes(&EntryDetail{TransactionCode: CheckingZeroDollarRemittanceCredit, Amount: 100}), ErrBatchAmountNonZero.Error())
	})

	t.Run("AllowInvalidAmounts still bypasses amount checks", func(t *testing.T) {
		batch := &Batch{
			Header:       &BatchHeader{StandardEntryClassCode: CCD},
			validateOpts: &ValidateOpts{AllowInvalidAmounts: true},
		}
		require.NoError(t, batch.ValidAmountForCodes(&EntryDetail{TransactionCode: CheckingZeroDollarRemittanceCredit, Amount: 100}))
		require.NoError(t, batch.ValidAmountForCodes(&EntryDetail{TransactionCode: CheckingDebit, Amount: 0}))
	})
}

func TestBatch_AllowInvalidAmounts(t *testing.T) {
	bh := &BatchHeader{
		OriginatorStatusCode:    1,
		ServiceClassCode:        MixedDebitsAndCredits,
		CompanyName:             "Test",
		CompanyIdentification:   "TEST",
		StandardEntryClassCode:  CCD,
		CompanyEntryDescription: "OTHER",
		EffectiveEntryDate:      "230417",
		ODFIIdentification:      "12345678",
		BatchNumber:             63472,
	}
	entry := &EntryDetail{
		TransactionCode:    CheckingDebit,
		RDFIIdentification: "98765432",
		CheckDigit:         "0",
		DFIAccountNumber:   "4000000013",
		Amount:             0,
		IndividualName:     "Jane Doe",
		TraceNumber:        "123456781176120",
		Category:           CategoryForward,
	}
	b, err := NewBatch(bh)
	require.NoError(t, err)
	b.AddEntry(entry)

	err = b.Create()
	require.ErrorIs(t, err, ErrBatchAmountZero)
	err = b.Validate()
	require.ErrorIs(t, err, ErrBatchAmountZero)

	// Use ValidateOpts to override malformed file
	b.SetValidation(&ValidateOpts{
		AllowInvalidAmounts: true,
	})
	require.NoError(t, b.Create())
	require.NoError(t, b.Validate())
}

func TestBatch__Equal(t *testing.T) {
	testFile := func(t *testing.T) *File {
		t.Helper()
		fd, err := os.Open(filepath.Join("test", "testdata", "ppd-debit.ach"))
		if err != nil {
			t.Fatal(err)
		}
		defer fd.Close()
		file, err := NewReader(fd).Read()
		if err != nil {
			t.Fatal(err)
		}
		return &file
	}

	firstBatch := testFile(t).Batches[0]

	// Let's check and ensure equality
	secondBatch := testFile(t).Batches[0]
	if !firstBatch.Equal(secondBatch) {
		t.Fatal("identical .Equal failed, uhh")
	}

	// nil cases
	var b *Batch
	if b.Equal(secondBatch) || secondBatch.Equal(nil) {
		t.Fatalf("b.Equal(secondBatch)=%v secondBatch.Equal(nil)=%v", b.Equal(secondBatch), secondBatch.Equal(nil))
	}

	// Now change each field in .Equal and see
	secondBatch = testFile(t).Batches[0]
	secondBatch.GetHeader().ServiceClassCode = 1
	if firstBatch.Equal(secondBatch) {
		t.Error("changed ServiceClassCode, expected not equal")
	}

	secondBatch = testFile(t).Batches[0]
	secondBatch.GetHeader().StandardEntryClassCode = "ZZZ"
	if firstBatch.Equal(secondBatch) {
		t.Error("changed StandardEntryClassCode, expected not equal")
	}

	secondBatch = testFile(t).Batches[0]
	secondBatch.GetHeader().CompanyName = "foo"
	if firstBatch.Equal(secondBatch) {
		t.Error("changed CompanyName, expected not equal")
	}

	secondBatch = testFile(t).Batches[0]
	secondBatch.GetHeader().CompanyIdentification = "new company"
	if firstBatch.Equal(secondBatch) {
		t.Error("changed CompanyIdentification, expected not equal")
	}

	secondBatch = testFile(t).Batches[0]
	secondBatch.GetHeader().EffectiveEntryDate = "1111"
	if firstBatch.Equal(secondBatch) {
		t.Error("changed EffectiveEntryDate, expected not equal")
	}

	secondBatch = testFile(t).Batches[0]
	secondBatch.GetHeader().ODFIIdentification = "12"
	if firstBatch.Equal(secondBatch) {
		t.Error("changed ODFIIdentification, expected not equal")
	}

	// Check differences in EntryDetail
	secondBatch = testFile(t).Batches[0]
	secondBatch.GetEntries()[0].TransactionCode = 1
	if firstBatch.Equal(secondBatch) {
		t.Error("changed TransactionCode, expected not equal")
	}

	secondBatch = testFile(t).Batches[0]
	secondBatch.GetEntries()[0].RDFIIdentification = "41"
	if firstBatch.Equal(secondBatch) {
		t.Error("changed RDFIIdentification, expected not equal")
	}

	secondBatch = testFile(t).Batches[0]
	secondBatch.GetEntries()[0].DFIAccountNumber = "542"
	if firstBatch.Equal(secondBatch) {
		t.Error("changed DFIAccountNumber, expected not equal")
	}

	secondBatch = testFile(t).Batches[0]
	secondBatch.GetEntries()[0].Amount = 1
	if firstBatch.Equal(secondBatch) {
		t.Error("changed Amount, expected not equal")
	}

	secondBatch = testFile(t).Batches[0]
	secondBatch.GetEntries()[0].IdentificationNumber = "99"
	if firstBatch.Equal(secondBatch) {
		t.Error("changed IdentificationNumber, expected not equal")
	}

	secondBatch = testFile(t).Batches[0]
	secondBatch.GetEntries()[0].IndividualName = "jane doe"
	if firstBatch.Equal(secondBatch) {
		t.Error("changed IndividualName, expected not equal")
	}

	secondBatch = testFile(t).Batches[0]
	secondBatch.GetEntries()[0].DiscretionaryData = "other info"
	if firstBatch.Equal(secondBatch) {
		t.Error("changed DiscretionaryData, expected not equal")
	}

	// Add another EntryDetail and make sure we fail
	secondBatch = testFile(t).Batches[0]
	secondBatch.AddEntry(secondBatch.GetEntries()[0])
	if firstBatch.Equal(secondBatch) {
		t.Error("added EntryDetail, expected not equal")
	}
}

func TestBatchABA8(t *testing.T) {
	routingNumber := "231380104"
	if v := aba8(routingNumber); v != "23138010" {
		t.Errorf("got %s", v)
	}
	// 10 digit from ACH server
	if v := aba8("0123456789"); v != "12345678" {
		t.Errorf("got %s", v)
	}
	if v := aba8(""); v != "" {
		t.Errorf("got %s", v)
	}
	if v := aba8(strings.Repeat("1", 20)); v != "" {
		t.Errorf("got %s", v)
	}
	if v := aba8("2123456789"); v != "" {
		t.Errorf("got %s", v)
	}
}

func TestBatch__lastTraceNumber(t *testing.T) {
	if n := lastTraceNumber(nil); n != 0 {
		t.Errorf("lastTraceNumber=%d", n)
	}

	var entries []*EntryDetail
	entries = append(entries, &EntryDetail{
		TraceNumber: "1241",
	})
	entries = append(entries, &EntryDetail{
		TraceNumber: "1244",
	})
	if n := lastTraceNumber(entries); n != 1244 {
		t.Errorf("lastTraceNumber=%d", n)
	}

	// invalid TraceNumber
	entries = []*EntryDetail{
		{
			TraceNumber: "AA",
		},
	}
	if n := lastTraceNumber(entries); n != 0 {
		t.Errorf("lastTraceNumber=%d", n)
	}
}

func TestBatch__CalculateBalancedOffsetCredit(t *testing.T) {
	f := mockFilePPD(t)
	b, ok := f.Batches[0].(*BatchPPD)
	if !ok {
		t.Fatalf("got %T: %#v", f.Batches[0], f.Batches[0])
	}

	b.Header.ServiceClassCode = MixedDebitsAndCredits
	b.Entries[0].TransactionCode = CheckingDebit
	if err := f.Create(); err != nil {
		t.Fatal(err)
	}
	b.WithOffset(&Offset{
		RoutingNumber: "121042882",
		AccountNumber: "123456789",
		AccountType:   OffsetChecking,
		Description:   "test offset",
	})

	if err := f.Batches[0].Create(); err != nil {
		t.Error(err)
	}
	if len(b.Entries) != 2 {
		t.Errorf("got %d Entries", len(b.Entries))
	}
	off := b.Entries[1]
	if off.Amount != b.Entries[0].Amount {
		t.Errorf("offset.Amount=%d b.Entries[0].Amount=%d", off.Amount, b.Entries[0].Amount)
	}
	if off.TransactionCode != CheckingCredit {
		t.Errorf("unexpected TransactionCode: %d", off.TransactionCode)
	}
	if b.Control.TotalDebitEntryDollarAmount != b.Control.TotalCreditEntryDollarAmount {
		t.Errorf("debits=%d credits=%d", b.Control.TotalDebitEntryDollarAmount, b.Control.TotalCreditEntryDollarAmount)
	}
}

func TestBatch__CalculateBalancedOffsetDebit(t *testing.T) {
	f := mockFilePPD(t)
	b, ok := f.Batches[0].(*BatchPPD)
	if !ok {
		t.Fatalf("got %T: %#v", f.Batches[0], f.Batches[0])
	}

	b.Header.ServiceClassCode = MixedDebitsAndCredits
	b.Entries[0].TransactionCode = CheckingCredit
	if err := f.Create(); err != nil {
		t.Fatal(err)
	}
	b.WithOffset(&Offset{
		RoutingNumber: "121042882",
		AccountNumber: "123456789",
		AccountType:   OffsetSavings,
		Description:   "test offset",
	})
	if err := b.Create(); err != nil {
		t.Error(err)
	}
	if len(b.Entries) != 2 {
		t.Fatalf("got %d Entries", len(b.Entries))
	}

	off := b.Entries[1]
	if off.Amount != b.Entries[0].Amount {
		t.Errorf("offset.Amount=%d b.Entries[0].Amount=%d", off.Amount, b.Entries[0].Amount)
	}
	if off.TransactionCode != SavingsDebit {
		t.Errorf("unexpected TransactionCode: %d", off.TransactionCode)
	}

	if b.Control.TotalDebitEntryDollarAmount != b.Control.TotalCreditEntryDollarAmount {
		t.Errorf("debits=%d credits=%d", b.Control.TotalDebitEntryDollarAmount, b.Control.TotalCreditEntryDollarAmount)
	}
}

func TestBatch__CalculateBalancedOffsetDebitAndCredit(t *testing.T) {
	off := &Offset{
		RoutingNumber: "121042882",
		AccountNumber: "123456789",
		AccountType:   OffsetSavings,
		Description:   "test offset",
	}

	// Setup a file and make our only batch a Debit
	f := mockFilePPD(t)
	b, ok := f.Batches[0].(*BatchPPD)
	if !ok {
		t.Fatalf("got %T: %#v", f.Batches[0], f.Batches[0])
	}
	b.Header.ServiceClassCode = MixedDebitsAndCredits
	b.Entries[0].TransactionCode = SavingsDebit // force one debit tx
	b.WithOffset(off)

	// Add another EntryDetail
	ed := mockEntryDetail()
	ed.Amount = 500
	ed.TraceNumber = strconv.Itoa(lastTraceNumber([]*EntryDetail{ed}) + 1)
	b.AddEntry(ed)

	if err := b.Create(); err != nil {
		t.Fatal(err)
	}

	// Append a second (Credit) Batch
	f2 := mockFilePPD(t)
	b, ok = f2.Batches[0].(*BatchPPD)
	if !ok {
		t.Fatalf("got %T: %#v", f.Batches[0], f.Batches[0])
	}
	b.Entries[0].TransactionCode = CheckingCredit // force one credit tx
	b.Entries[0].Amount += 1000
	b.Header.ServiceClassCode = MixedDebitsAndCredits
	b.WithOffset(off)
	if err := b.Create(); err != nil {
		t.Fatal(err)
	}
	f.AddBatch(b)

	// Assemble the larger File
	if err := f.Create(); err != nil {
		t.Fatal(err)
	}
	if len(f.Batches) != 2 {
		t.Errorf("expected 2 Batches, but got %d", len(f.Batches))
		for i := range f.Batches {
			t.Errorf("batch %d/%d: %#v", i+1, len(f.Batches), f.Batches[i])
			entries := f.Batches[i].GetEntries()
			for j := range entries {
				t.Errorf("  entry %d/%d: %#v", j+1, len(entries), entries[j])
			}
			t.Error("")
		}
		t.Fatal("")
	}

	// Check first batch
	b, ok = f.Batches[0].(*BatchPPD)
	require.True(t, ok)
	if len(b.Entries) != 4 {
		t.Errorf("got %d batches, expected 4", len(b.Entries))
	}
	// First EntryDetail with its offset
	if b.Entries[0].TransactionCode != SavingsDebit || b.Entries[0].Amount != 100000000 {
		t.Errorf("entry=%d TransactionCode=%d Amount=%d", 0, b.Entries[0].TransactionCode, 100000000)
	}
	if b.Entries[3].TransactionCode != SavingsCredit || b.Entries[3].Amount != 100000000 {
		t.Errorf("entry=%d TransactionCode=%d Amount=%d", 3, b.Entries[3].TransactionCode, 100000000)
	}
	// Second EntryDetail with its offset
	if b.Entries[1].TransactionCode != CheckingCredit || b.Entries[1].Amount != 500 {
		t.Errorf("entry=%d TransactionCode=%d Amount=%d", 1, b.Entries[1].TransactionCode, 100000000)
	}
	if b.Entries[2].TransactionCode != SavingsDebit || b.Entries[2].Amount != 500 {
		t.Errorf("entry=%d TransactionCode=%d Amount=%d", 2, b.Entries[2].TransactionCode, 100000000)
	}

	// Second batch
	b, ok = f.Batches[1].(*BatchPPD)
	require.True(t, ok)
	if len(b.Entries) != 2 {
		t.Errorf("got %d batches, expected 2", len(b.Entries))
	}
	if b.Entries[0].TransactionCode != CheckingCredit || b.Entries[0].Amount != 100001000 {
		t.Errorf("entry=%d TransactionCode=%d Amount=%d", 0, b.Entries[0].TransactionCode, 100000000)
	}
	if b.Entries[1].TransactionCode != SavingsDebit || b.Entries[1].Amount != 100001000 {
		t.Errorf("entry=%d TransactionCode=%d Amount=%d", 1, b.Entries[1].TransactionCode, 100000000)
	}
}

func TestBatch__upsertOffsetIdempotent(t *testing.T) {
	f := mockFilePPD(t)
	b, ok := f.Batches[0].(*BatchPPD)
	if !ok {
		t.Fatalf("got %T: %#v", f.Batches[0], f.Batches[0])
	}

	b.Header.ServiceClassCode = MixedDebitsAndCredits
	b.Entries[0].TransactionCode = CheckingCredit
	if err := f.Create(); err != nil {
		t.Fatal(err)
	}
	// create an offset and then create it again (replace via upsertOffset)
	b.WithOffset(&Offset{
		RoutingNumber: "121042882",
		AccountNumber: "123456789",
		AccountType:   OffsetSavings,
		Description:   "test offset",
	})
	if err := b.Create(); err != nil {
		t.Error(err)
	}
	if len(b.Entries) != 2 {
		t.Errorf("got %d Entries", len(b.Entries))
	}

	// Call Create / upsertOffsets again and verify idempotence
	if err := b.Create(); err != nil {
		t.Error(err)
	}
	if len(b.Entries) != 2 {
		t.Errorf("got %d Entries", len(b.Entries))
	}

	// Verify the offset EntryDetail
	off := b.Entries[1]
	if off.Amount != b.Entries[0].Amount {
		t.Errorf("offset.Amount=%d b.Entries[0].Amount=%d", off.Amount, b.Entries[0].Amount)
	}
	if off.TransactionCode != SavingsDebit {
		t.Errorf("unexpected TransactionCode: %d", off.TransactionCode)
	}

	if b.Control.TotalDebitEntryDollarAmount != b.Control.TotalCreditEntryDollarAmount {
		t.Errorf("debits=%d credits=%d", b.Control.TotalDebitEntryDollarAmount, b.Control.TotalCreditEntryDollarAmount)
	}
}

func TestBatch__upsertOffsetsPreservesAddenda(t *testing.T) {
	f := mockFilePPD(t)
	b, ok := f.Batches[0].(*BatchPPD)
	require.True(t, ok)

	b.Header.ServiceClassCode = MixedDebitsAndCredits
	b.Entries[0].TransactionCode = CheckingCredit
	require.NoError(t, f.Create())
	b.WithOffset(&Offset{
		RoutingNumber: "121042882",
		AccountNumber: "123456789",
		AccountType:   OffsetSavings,
		Description:   "test offset",
	})
	require.NoError(t, b.Create())
	require.Len(t, b.Entries, 2)

	offset := b.Entries[1]
	addenda := NewAddenda05()
	addenda.PaymentRelatedInformation = "offset note"
	offset.AddAddenda05(addenda)
	offset.AddendaRecordIndicator = 1

	require.NoError(t, b.Create())
	require.Len(t, b.Entries, 2)
	offset = b.Entries[1]
	require.Len(t, offset.Addenda05, 1)
	require.Equal(t, "offset note", offset.Addenda05[0].PaymentRelatedInformation)
	require.Equal(t, 1, offset.Addenda05[0].SequenceNumber)
	require.Equal(t, 1, offset.AddendaRecordIndicator)
	require.Equal(t, 3, b.Control.EntryAddendaCount)
}

func TestBatch__upsertOffsetsPreservesOtherAddenda(t *testing.T) {
	f := mockFilePPD(t)
	b, ok := f.Batches[0].(*BatchPPD)
	require.True(t, ok)

	b.Header.ServiceClassCode = MixedDebitsAndCredits
	b.Entries[0].TransactionCode = CheckingCredit
	require.NoError(t, f.Create())
	b.WithOffset(&Offset{
		RoutingNumber: "121042882",
		AccountNumber: "123456789",
		AccountType:   OffsetSavings,
		Description:   "test offset",
	})
	require.NoError(t, b.Create())

	offset := b.Entries[1]
	offset.Addenda99 = &Addenda99{TypeCode: "99"}
	offset.AddendaRecordIndicator = 1
	require.NoError(t, b.build())
	require.Len(t, b.Entries, 2)
	require.NotNil(t, b.Entries[1].Addenda99)
	require.Equal(t, 3, b.Control.EntryAddendaCount)
}

func TestBatch__upsertOffsetsRejectsDroppedAddenda(t *testing.T) {
	f := mockFilePPD(t)
	b, ok := f.Batches[0].(*BatchPPD)
	require.True(t, ok)

	b.Header.ServiceClassCode = MixedDebitsAndCredits
	b.Entries[0].TransactionCode = CheckingCredit
	require.NoError(t, f.Create())
	b.WithOffset(&Offset{
		RoutingNumber: "121042882",
		AccountNumber: "123456789",
		AccountType:   OffsetSavings,
		Description:   "test offset",
	})
	require.NoError(t, b.Create())

	offset := b.Entries[1]
	addenda := NewAddenda05()
	addenda.PaymentRelatedInformation = "offset note"
	offset.AddAddenda05(addenda)
	offset.AddendaRecordIndicator = 1

	// All entries are now debits, so the rebuild has no debit offset to carry the note.
	b.Entries[0].TransactionCode = CheckingDebit
	err := b.Create()
	require.ErrorContains(t, err, "cannot preserve addenda without a matching debit offset")
	require.Len(t, b.Entries, 2)
	require.Len(t, b.Entries[1].Addenda05, 1)
	require.Equal(t, "offset note", b.Entries[1].Addenda05[0].PaymentRelatedInformation)
}

func TestBatch__upsertOffsetsRejectsChangedDestination(t *testing.T) {
	f := mockFilePPD(t)
	b, ok := f.Batches[0].(*BatchPPD)
	require.True(t, ok)

	b.Header.ServiceClassCode = MixedDebitsAndCredits
	b.Entries[0].TransactionCode = CheckingCredit
	require.NoError(t, f.Create())
	b.WithOffset(&Offset{
		RoutingNumber: "121042882",
		AccountNumber: "123456789",
		AccountType:   OffsetSavings,
		Description:   "test offset",
	})
	require.NoError(t, b.Create())

	offset := b.Entries[1]
	addenda := NewAddenda05()
	addenda.PaymentRelatedInformation = "offset note"
	offset.AddAddenda05(addenda)
	offset.AddendaRecordIndicator = 1

	b.offset.AccountNumber = "987654321"
	err := b.Create()
	require.ErrorContains(t, err, "cannot preserve addenda for a changed offset account")
	require.Len(t, b.Entries, 2)
	require.Len(t, b.Entries[1].Addenda05, 1)
}

func TestBatch__upsertOffsetsErr(t *testing.T) {
	f := mockFilePPD(t)
	b, ok := f.Batches[0].(*BatchPPD)
	if !ok {
		t.Fatalf("got %T: %#v", f.Batches[0], f.Batches[0])
	}

	b.Header.ServiceClassCode = MixedDebitsAndCredits
	b.Entries[0].TransactionCode = CheckingCredit
	if err := f.Create(); err != nil {
		t.Fatal(err)
	}
	// create an offset and then create it again (replace via upsertOffset)
	b.WithOffset(&Offset{
		RoutingNumber: "121042882",
		AccountNumber: "123456789",
		AccountType:   OffsetAccountType("invalid"),
		Description:   "test offset",
	})
	if err := b.Create(); err == nil {
		t.Error("expected error")
	}

	// break the offset routing number
	b.offset.RoutingNumber = "1"
	if err := f.Batches[0].Create(); err == nil {
		t.Error("expected error")
	} else if !strings.Contains(err.Error(), "offset: invalid routing number") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestBatch__isTraceNumberODFI(t *testing.T) {
	file := mockFilePPD(t)
	batch := file.Batches[0]

	// Set invalid TraceNumber and ensure it's rejected
	if b, ok := batch.(*BatchPPD); ok {
		b.Entries[0].TraceNumber = "333333333333333" // invalid

		if err := b.isTraceNumberODFI(); err == nil {
			t.Error("expected error")
		}
	} else {
		t.Fatalf("%T %#v", batch, batch)
	}
	if err := file.Validate(); err == nil {
		t.Error("expected error")
	}
	if err := batch.Validate(); err == nil {
		t.Error("expected error")
	}

	// Set a shorter trace number (0's for routing number) and
	// ensure it's rejected as well.
	if b, ok := batch.(*BatchPPD); ok {
		b.Entries[0].TraceNumber = "3" // invalid

		if err := b.isTraceNumberODFI(); err == nil {
			t.Error("expected error")
		}
	}

	// Allow the failure with an invalid TraceNumber
	batch.SetValidation(&ValidateOpts{
		BypassOriginValidation: true,
	})

	if err := batch.Validate(); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestBatch__CustomTraceNumbers(t *testing.T) {
	file := mockFilePPD(t)

	file.Batches[0].SetValidation(&ValidateOpts{
		BypassOriginValidation: false,
		CustomTraceNumbers:     false,
	})

	batch, ok := file.Batches[0].(*BatchPPD)
	if !ok {
		t.Fatalf("unexpected batch: %T", file.Batches[0])
	}

	for i := range batch.Entries {
		batch.Entries[i].TraceNumber = "333344445"
	}

	if err := batch.build(); err != nil {
		t.Fatal(err)
	}

	if batch.Entries[0].TraceNumber != "121042880000001" {
		t.Errorf("unexpected trace number: %v", batch.Entries[0].TraceNumber)
	}
}

func TestBatch__CompanyIdentificationMismatch(t *testing.T) {
	file := mockFilePPD(t)
	batcher := file.Batches[0]
	batcher.SetValidation(&ValidateOpts{
		BypassCompanyIdentificationMatch: true,
	})

	bh := batcher.GetHeader()
	bh.CompanyIdentification = "121042882"

	bc := batcher.GetControl()
	bc.CompanyIdentification = "111111111"

	err := batcher.Validate()
	if err != nil {
		t.Fatalf("unexpected validation error: %v", err)
	}

}

func TestBatch_calculateEntryHash(t *testing.T) {
	b := &Batch{}
	b.SetHeader(mockBatchHeader())

	ed1 := mockEntryDetail()
	ed1.RDFIIdentification = "05600507"
	b.AddEntry(ed1)

	ed2 := mockEntryDetail()
	ed2.RDFIIdentification = "05140225"
	b.AddEntry(ed2)

	ed3 := mockEntryDetail()
	ed3.RDFIIdentification = "11400065"
	b.AddEntry(ed3)

	hash := b.calculateEntryHash()
	require.Equal(t, 22140797, hash)
}

func TestBatch_DeleteEntries(t *testing.T) {
	b := &Batch{}
	b.SetHeader(mockBatchHeader())

	ed1 := mockEntryDetail()
	ed1.TraceNumber = "1"
	ed1.Amount = 20
	ed2 := mockEntryDetail()
	ed2.TraceNumber = "2"
	ed2.Amount = 60
	ed3 := mockEntryDetail()
	ed3.TraceNumber = "3"
	ed3.Amount = 100

	b.AddEntry(ed1)
	b.AddEntry(ed2)
	b.AddEntry(ed3)

	require.Len(t, b.Entries, 3)

	b.DeleteEntries(func(e *EntryDetail) bool {
		return e.TraceNumber == "2"
	})

	require.Len(t, b.Entries, 2)
	require.Equal(t, "1", b.Entries[0].TraceNumber)
	require.Equal(t, "3", b.Entries[1].TraceNumber)

	b.AddEntry(ed2)

	b.DeleteEntries(func(e *EntryDetail) bool {
		return e.Amount >= 50
	})
	require.Len(t, b.Entries, 1)
	require.Equal(t, "1", b.Entries[0].TraceNumber)
}

func TestBatch_DeleteADVEntries(t *testing.T) {
	b := &Batch{}
	b.SetHeader(mockBatchHeader())

	ed1 := mockADVEntryDetail()
	ed1.ID = "1"
	ed1.Amount = 20
	ed2 := mockADVEntryDetail()
	ed2.ID = "2"
	ed2.Amount = 60
	ed3 := mockADVEntryDetail()
	ed3.ID = "3"
	ed3.Amount = 100

	b.AddADVEntry(ed1)
	b.AddADVEntry(ed2)
	b.AddADVEntry(ed3)

	require.Len(t, b.ADVEntries, 3)

	b.DeleteADVEntries(func(e *ADVEntryDetail) bool {
		return e.ID == "2"
	})

	require.Len(t, b.ADVEntries, 2)
	require.Equal(t, "1", b.ADVEntries[0].ID)
	require.Equal(t, "3", b.ADVEntries[1].ID)

	b.AddADVEntry(ed2)

	b.DeleteADVEntries(func(e *ADVEntryDetail) bool {
		return e.Amount >= 50
	})
	require.Len(t, b.ADVEntries, 1)
	require.Equal(t, "1", b.ADVEntries[0].ID)
}

func TestBatch_upsertOffsets_PanicRegression(t *testing.T) {
	batch := NewBatchWEB(&BatchHeader{
		ServiceClassCode:       MixedDebitsAndCredits,
		StandardEntryClassCode: "WEB",
		CompanyName:            "Test",
		CompanyIdentification:  "123456789",
	})

	// Add 3 normal entries
	for i := 0; i < 3; i++ {
		batch.AddEntry(&EntryDetail{
			TransactionCode:    CheckingDebit,
			RDFIIdentification: "12345678",
			Amount:             100,
			IndividualName:     "User",
		})
	}

	// Add offset as last entry (this triggered the i+i bug)
	batch.AddEntry(&EntryDetail{
		TransactionCode:    CheckingCredit,
		RDFIIdentification: "98765432",
		Amount:             300,
		IndividualName:     offsetIndividualName,
	})

	// Setup control
	batch.Control = &BatchControl{
		TotalDebitEntryDollarAmount:  300,
		TotalCreditEntryDollarAmount: 300,
		EntryAddendaCount:            4,
	}

	batch.offset = &Offset{
		RoutingNumber: "987654320",
		AccountNumber: "123456",
		AccountType:   OffsetChecking,
	}

	require.NotPanics(t, func() {
		batch.upsertOffsets()
	})

	require.Len(t, batch.Entries, 4)
}

// TestBatch_ValidateTotals tests the ValidateTotals method
func TestBatch_ValidateTotals(t *testing.T) {
	t.Run("valid batch", func(t *testing.T) {
		batch := mockBatch(t)
		err := batch.ValidateTotals()
		require.NoError(t, err)
	})

	t.Run("valid PPD batch", func(t *testing.T) {
		batch := mockBatchPPD(t)
		err := batch.ValidateTotals()
		require.NoError(t, err)
	})

	t.Run("valid ADV batch", func(t *testing.T) {
		batch := mockBatchADV(t)
		err := batch.ValidateTotals()
		require.NoError(t, err)
	})

	t.Run("entry count mismatch", func(t *testing.T) {
		batch := mockBatch(t)
		// Corrupt the entry count in control record
		batch.Control.EntryAddendaCount = 999

		err := batch.ValidateTotals()
		require.Error(t, err)
		require.Contains(t, err.Error(), "EntryAddendaCount")
	})

	t.Run("debit amount mismatch", func(t *testing.T) {
		batch := mockBatch(t)
		// Corrupt the debit amount in control record
		batch.Control.TotalDebitEntryDollarAmount = 999999

		err := batch.ValidateTotals()
		require.Error(t, err)
		require.Contains(t, err.Error(), "TotalDebitEntryDollarAmount")
	})

	t.Run("credit amount mismatch", func(t *testing.T) {
		batch := mockBatch(t)
		// Change entry to credit and corrupt credit amount
		batch.Entries[0].TransactionCode = CheckingCredit
		batch.Control.TotalCreditEntryDollarAmount = 999999

		err := batch.ValidateTotals()
		require.Error(t, err)
		require.Contains(t, err.Error(), "TotalCreditEntryDollarAmount")
	})

	t.Run("empty batch", func(t *testing.T) {
		batch := &Batch{}
		batch.SetHeader(mockBatchHeader())
		batch.Control = &BatchControl{
			EntryAddendaCount:            0,
			TotalDebitEntryDollarAmount:  0,
			TotalCreditEntryDollarAmount: 0,
		}

		err := batch.ValidateTotals()
		require.NoError(t, err)
	})

	t.Run("batch with zero amounts", func(t *testing.T) {
		batch := &Batch{}
		batch.SetHeader(mockBatchHeader())

		// Add entry with zero amount
		entry := mockEntryDetail()
		entry.Amount = 0
		batch.AddEntry(entry)
		require.NoError(t, batch.build())

		err := batch.ValidateTotals()
		require.NoError(t, err)
	})

	t.Run("multiple entries with amount mismatch", func(t *testing.T) {
		batch := &Batch{}
		batch.SetHeader(mockBatchHeader())
		batch.AddEntry(mockEntryDetail())
		batch.AddEntry(mockEntryDetail())
		require.NoError(t, batch.build())

		// Corrupt one of the entry amounts but don't update control
		originalAmount := batch.Entries[0].Amount
		batch.Entries[0].Amount = originalAmount + 100000

		err := batch.ValidateTotals()
		require.Error(t, err)
		require.Contains(t, err.Error(), "TotalCreditEntryDollarAmount")
	})

	t.Run("addenda count affects entry count", func(t *testing.T) {
		batch := &Batch{}
		batch.SetHeader(mockBatchHeader())
		entry := mockEntryDetail()
		entry.AddendaRecordIndicator = 1
		entry.AddAddenda05(mockAddenda05())
		batch.AddEntry(entry)
		require.NoError(t, batch.build())

		// Add extra addenda without updating control
		entry.AddAddenda05(mockAddenda05())

		err := batch.ValidateTotals()
		require.Error(t, err)
		require.Contains(t, err.Error(), "EntryAddendaCount")
	})

	t.Run("ADV batch entry count mismatch", func(t *testing.T) {
		batch := mockBatchADV(t)
		// Corrupt the entry count in ADV control record
		batch.ADVControl.EntryAddendaCount = 999

		err := batch.ValidateTotals()
		require.Error(t, err)
		require.Contains(t, err.Error(), "EntryAddendaCount")
	})

	t.Run("ADV batch amount mismatch", func(t *testing.T) {
		batch := mockBatchADV(t)
		// Corrupt the debit amount in ADV control record
		batch.ADVControl.TotalDebitEntryDollarAmount = 999999

		err := batch.ValidateTotals()
		require.Error(t, err)
		require.Contains(t, err.Error(), "TotalDebitEntryDollarAmount")
	})
}

func TestBatch__RecreateWithDebitAndCreditOffsets(t *testing.T) {
	f := mockFilePPD(t)
	b, ok := f.Batches[0].(*BatchPPD)
	require.True(t, ok)
	b.Header.ServiceClassCode = MixedDebitsAndCredits
	b.Entries[0].TransactionCode = SavingsDebit
	b.WithOffset(&Offset{
		RoutingNumber: "121042882",
		AccountNumber: "123456789",
		AccountType:   OffsetSavings,
		Description:   "test offset",
	})

	ed := mockEntryDetail()
	ed.Amount = 500
	ed.TraceNumber = strconv.Itoa(lastTraceNumber(b.Entries) + 1)
	b.AddEntry(ed)

	for i := 0; i < 2; i++ {
		require.NoError(t, b.Create())
		require.Len(t, b.Entries, 4)

		var debitOffsets, creditOffsets int
		for _, e := range b.Entries {
			if e.IndividualName != offsetIndividualName {
				continue
			}
			switch e.TransactionCode {
			case SavingsDebit:
				debitOffsets++
				require.Equal(t, 500, e.Amount)
			case SavingsCredit:
				creditOffsets++
				require.Equal(t, 100000000, e.Amount)
			}
		}
		require.Equal(t, 1, debitOffsets)
		require.Equal(t, 1, creditOffsets)
		require.Equal(t, 4, b.Control.EntryAddendaCount)
		require.Equal(t, 100000500, b.Control.TotalDebitEntryDollarAmount)
		require.Equal(t, 100000500, b.Control.TotalCreditEntryDollarAmount)
	}
}

func TestBatch__CreateKeepsMessageAuthenticationCode(t *testing.T) {
	b := NewBatchPPD(mockBatchPPDHeader())
	b.AddEntry(mockPPDEntryDetail())
	b.GetControl().MessageAuthenticationCode = "3FE106CF"

	for i := 0; i < 2; i++ {
		require.NoError(t, b.Create())
		require.Equal(t, "3FE106CF", b.GetControl().MessageAuthenticationCode)
		require.Equal(t, "3FE106CF           ", b.GetControl().String()[54:73])
	}
}

func TestBatch__DuplicateTraceNumber(t *testing.T) {
	cases := []struct {
		name    string
		seq     int
		wantErr bool
	}{
		{"duplicate", 1, true},
		{"ascending", 2, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := mockBatch(t)
			first := b.GetEntries()[0].TraceNumber

			e2 := mockEntryDetail()
			e2.SetTraceNumber(mockBatchHeader().ODFIIdentification, tc.seq)
			b.AddEntry(e2)
			b.GetControl().EntryAddendaCount = 2
			b.GetControl().TotalCreditEntryDollarAmount, b.GetControl().TotalDebitEntryDollarAmount = b.calculateBatchAmounts()
			b.GetControl().EntryHash = b.calculateEntryHash()

			err := b.verify()
			if tc.wantErr {
				require.True(t, base.Match(err, NewErrBatchAscending(first, e2.TraceNumber)), "got %v", err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestBatch__ADVBatchAmounts(t *testing.T) {
	cases := []struct {
		code       int
		wantCredit int
		wantDebit  int
	}{
		{CreditForDebitsOriginated, 100, 0},
		{CreditForCreditsReceived, 100, 0},
		{CreditForCreditsRejected, 100, 0},
		{CreditSummary, 100, 0},
		{DebitForCreditsOriginated, 0, 100},
		{DebitForDebitsReceived, 0, 100},
		{DebitForDebitsRejectedBatches, 0, 100},
		{DebitSummary, 0, 100},
	}
	for _, tc := range cases {
		entry := mockADVEntryDetail()
		entry.TransactionCode = tc.code
		entry.Amount = 100
		b := &Batch{ADVEntries: []*ADVEntryDetail{entry}}

		credit, debit := b.calculateADVBatchAmounts()
		require.Equal(t, tc.wantCredit, credit, "credit for code %d", tc.code)
		require.Equal(t, tc.wantDebit, debit, "debit for code %d", tc.code)
	}
}

// TestBatchAddendaFieldInclusionContested checks every return category
// (Return, Dishonored Return, Contested Dishonored Return) gets the return addenda rules.
func TestBatchAddendaFieldInclusionContested(t *testing.T) {
	categories := []string{CategoryReturn, CategoryDishonoredReturn, CategoryDishonoredReturnContested}
	for _, category := range categories {
		t.Run(category, func(t *testing.T) {
			batch := &Batch{Header: mockBatchHeader()}

			// withReturnAddenda attaches the return addenda that matches the category.
			withReturnAddenda := func(entry *EntryDetail) *EntryDetail {
				switch category {
				case CategoryReturn:
					entry.Addenda99 = mockAddenda99()
				case CategoryDishonoredReturn:
					entry.Addenda99Dishonored = mockAddenda99Dishonored()
				case CategoryDishonoredReturnContested:
					entry.Addenda99Contested = mockAddenda99Contested()
				}
				return entry
			}

			entry := mockPPDEntryDetail()
			entry.Category = category
			// no Addenda99, Addenda99Dishonored or Addenda99Contested
			require.ErrorIs(t, batch.addendaFieldInclusion(entry), ErrFieldInclusion)

			entry = mockPPDEntryDetail()
			entry.Category = category
			withReturnAddenda(entry)
			entry.Addenda02 = mockAddenda02()
			require.ErrorIs(t, batch.addendaFieldInclusion(entry), ErrBatchAddendaCategory)

			entry = mockPPDEntryDetail()
			entry.Category = category
			withReturnAddenda(entry)
			entry.Addenda98 = mockAddenda98()
			require.ErrorIs(t, batch.addendaFieldInclusion(entry), ErrBatchAddendaCategory)

			// a PPD Return cannot have an Addenda05, but a PPD dishonored or
			// contested dishonored return can
			entry = mockPPDEntryDetail()
			entry.Category = category
			withReturnAddenda(entry)
			entry.AddAddenda05(mockAddenda05())
			if category == CategoryReturn {
				require.ErrorIs(t, batch.addendaFieldInclusion(entry), ErrBatchAddendaCategory)
			} else {
				require.NoError(t, batch.addendaFieldInclusion(entry))
			}

			entry = mockPPDEntryDetail()
			entry.Category = category
			withReturnAddenda(entry)
			require.NoError(t, batch.addendaFieldInclusion(entry))
		})
	}
}
