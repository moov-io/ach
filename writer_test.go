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
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/moov-io/base"

	"github.com/stretchr/testify/require"
)

// testPPDWrite writes a PPD ACH file
func testPPDWrite(t testing.TB) {
	file := NewFile().SetHeader(mockFileHeader())
	entry := mockEntryDetail()
	entry.AddendaRecordIndicator = 1
	entry.AddAddenda05(mockAddenda05())
	batch := NewBatchPPD(mockBatchPPDHeader())
	batch.SetHeader(mockBatchHeader())
	batch.AddEntry(entry)
	if err := batch.Create(); err != nil {
		t.Fatal(err)
	}
	file.AddBatch(batch)

	if err := file.Create(); err != nil {
		t.Errorf("%T: %s", err, err)
	}
	if err := file.Validate(); err != nil {
		t.Errorf("%T: %s", err, err)
	}

	b := &bytes.Buffer{}
	f := NewWriter(b)

	if err := f.Write(file); err != nil {
		t.Errorf("%T: %s", err, err)
	}

	// Verify we output the expected number of lines
	require.Equal(t, 10, strings.Count(b.String(), "\n"))

	r := NewReader(strings.NewReader(b.String()))
	_, err := r.Read()
	if err != nil {
		t.Errorf("%T: %s", err, err)
	}
	if err = r.File.Validate(); err != nil {
		t.Errorf("%T: %s", err, err)
	}
}

// TestPPDWrite tests writing a PPD ACH file
func TestPPDWrite(t *testing.T) {
	testPPDWrite(t)
}

// BenchmarkPPDWrite benchmarks validating writing a PPD ACH file
func BenchmarkPPDWrite(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testPPDWrite(b)
	}
}

func BenchmarkLargeWEBWrite(b *testing.B) {
	b.ReportAllocs()

	b.StopTimer()
	for i := 0; i < b.N; i++ {
		file, err := readACHFilepath(filepath.Join("test", "testdata", "ppd-debit.ach"))
		require.NoError(b, err)
		require.NoError(b, file.Create())

		populateFileWithMockBatches(b, 100, file)
		err = file.Create()
		if err != nil {
			b.Fatal(err)
		}

		b.StartTimer()
		err = NewWriter(io.Discard).Write(file)
		b.StopTimer()
		if err != nil {
			b.Fatal(err)
		}
	}
}

// testFileWriteErr validates error for file write
func testFileWriteErr(t testing.TB) {
	file := NewFile().SetHeader(mockFileHeader())
	entry := mockEntryDetail()
	entry.AddendaRecordIndicator = 1
	entry.AddAddenda05(mockAddenda05())
	batch := NewBatchPPD(mockBatchPPDHeader())
	batch.SetHeader(mockBatchHeader())
	batch.AddEntry(entry)
	if err := batch.Create(); err != nil {
		t.Fatal(err)
	}
	if err := batch.Validate(); err != nil {
		t.Errorf("%T: %s", err, err)
	}
	file.AddBatch(batch)

	if err := file.Create(); err != nil {
		t.Errorf("%T: %s", err, err)
	}
	if err := file.Validate(); err != nil {
		t.Errorf("%T: %s", err, err)
	}

	file.Batches[0].GetControl().EntryAddendaCount = 10

	b := &bytes.Buffer{}
	f := NewWriter(b)

	err := f.Write(file)
	if !base.Match(err, NewErrBatchCalculatedControlEquality(10, 2)) {
		t.Errorf("%T: %s", err, err)
	}
}

// TestFileWriteErr tests validating error for file write
func TestFileWriteErr(t *testing.T) {
	testFileWriteErr(t)
}

// BenchmarkFileWriteErr benchmarks error for file write
func BenchmarkFileWriteErr(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testFileWriteErr(b)
	}
}

// testIATWrite writes a IAT ACH file
func testIATWrite(t testing.TB) {
	file := NewFile().SetHeader(mockFileHeader())
	iatBatch := IATBatch{}
	iatBatch.SetHeader(mockIATBatchHeaderFF())
	iatBatch.AddEntry(mockIATEntryDetail())
	iatBatch.Entries[0].Addenda10 = mockAddenda10()
	iatBatch.Entries[0].Addenda11 = mockAddenda11()
	iatBatch.Entries[0].Addenda12 = mockAddenda12()
	iatBatch.Entries[0].Addenda13 = mockAddenda13()
	iatBatch.Entries[0].Addenda14 = mockAddenda14()
	iatBatch.Entries[0].Addenda15 = mockAddenda15()
	iatBatch.Entries[0].Addenda16 = mockAddenda16()
	iatBatch.Entries[0].AddAddenda17(mockAddenda17())
	iatBatch.Entries[0].AddAddenda17(mockAddenda17B())
	iatBatch.Entries[0].AddAddenda18(mockAddenda18())
	iatBatch.Entries[0].AddAddenda18(mockAddenda18B())
	iatBatch.Entries[0].AddAddenda18(mockAddenda18C())
	iatBatch.Entries[0].AddAddenda18(mockAddenda18D())
	iatBatch.Entries[0].AddAddenda18(mockAddenda18E())
	if err := iatBatch.Create(); err != nil {
		t.Fatal(err)
	}
	file.AddIATBatch(iatBatch)

	iatBatch2 := IATBatch{}
	iatBatch2.SetHeader(mockIATBatchHeaderFF())
	iatBatch2.GetHeader().ServiceClassCode = DebitsOnly
	iatBatch2.AddEntry(mockIATEntryDetail())
	iatBatch2.GetEntries()[0].TransactionCode = CheckingDebit
	iatBatch2.GetEntries()[0].Amount = 2000
	iatBatch2.Entries[0].Addenda10 = mockAddenda10()
	iatBatch2.Entries[0].Addenda11 = mockAddenda11()
	iatBatch2.Entries[0].Addenda12 = mockAddenda12()
	iatBatch2.Entries[0].Addenda13 = mockAddenda13()
	iatBatch2.Entries[0].Addenda14 = mockAddenda14()
	iatBatch2.Entries[0].Addenda15 = mockAddenda15()
	iatBatch2.Entries[0].Addenda16 = mockAddenda16()
	iatBatch2.Entries[0].AddAddenda17(mockAddenda17())
	iatBatch2.Entries[0].AddAddenda17(mockAddenda17B())
	iatBatch2.Entries[0].AddAddenda18(mockAddenda18())
	iatBatch2.Entries[0].AddAddenda18(mockAddenda18B())
	iatBatch2.Entries[0].AddAddenda18(mockAddenda18C())
	iatBatch2.Entries[0].AddAddenda18(mockAddenda18D())
	iatBatch2.Entries[0].AddAddenda18(mockAddenda18E())
	if err := iatBatch2.Create(); err != nil {
		t.Fatal(err)
	}
	file.AddIATBatch(iatBatch2)

	if err := file.Create(); err != nil {
		t.Errorf("%T: %s", err, err)
	}
	if err := file.Validate(); err != nil {
		t.Errorf("%T: %s", err, err)
	}

	b := &bytes.Buffer{}
	f := NewWriter(b)

	if err := f.Write(file); err != nil {
		t.Errorf("%T: %s", err, err)
	}

	r := NewReader(strings.NewReader(b.String()))
	_, err := r.Read()
	if err != nil {
		t.Errorf("%T: %s", err, err)
	}
	if err = r.File.Validate(); err != nil {
		t.Errorf("%T: %s", err, err)
	}
}

// TestIATWrite tests writing a IAT ACH file
func TestIATWrite(t *testing.T) {
	testIATWrite(t)
}

// BenchmarkIATWrite benchmarks validating writing a IAT ACH file
func BenchmarkIATWrite(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testIATWrite(b)
	}
}

// testPPDIATWrite writes an ACH file which writing an ACH file which contains PPD and IAT entries
func testPPDIATWrite(t testing.TB) {
	file := NewFile().SetHeader(mockFileHeader())

	entry := mockEntryDetail()
	entry.AddendaRecordIndicator = 1
	entry.AddAddenda05(mockAddenda05())
	batch := NewBatchPPD(mockBatchPPDHeader())
	batch.SetHeader(mockBatchHeader())
	batch.AddEntry(entry)
	if err := batch.Create(); err != nil {
		t.Fatal(err)
	}
	file.AddBatch(batch)

	iatBatch := IATBatch{}
	iatBatch.SetHeader(mockIATBatchHeaderFF())
	iatBatch.AddEntry(mockIATEntryDetail())
	iatBatch.Entries[0].Addenda10 = mockAddenda10()
	iatBatch.Entries[0].Addenda11 = mockAddenda11()
	iatBatch.Entries[0].Addenda12 = mockAddenda12()
	iatBatch.Entries[0].Addenda13 = mockAddenda13()
	iatBatch.Entries[0].Addenda14 = mockAddenda14()
	iatBatch.Entries[0].Addenda15 = mockAddenda15()
	iatBatch.Entries[0].Addenda16 = mockAddenda16()
	iatBatch.Entries[0].AddAddenda17(mockAddenda17())
	iatBatch.Entries[0].AddAddenda17(mockAddenda17B())
	iatBatch.Entries[0].AddAddenda18(mockAddenda18())
	iatBatch.Entries[0].AddAddenda18(mockAddenda18B())
	iatBatch.Entries[0].AddAddenda18(mockAddenda18C())
	iatBatch.Entries[0].AddAddenda18(mockAddenda18D())
	iatBatch.Entries[0].AddAddenda18(mockAddenda18E())
	if err := iatBatch.Create(); err != nil {
		t.Fatal(err)
	}
	file.AddIATBatch(iatBatch)

	iatBatch2 := IATBatch{}
	iatBatch2.SetHeader(mockIATBatchHeaderFF())
	iatBatch2.GetHeader().ServiceClassCode = DebitsOnly
	iatBatch2.AddEntry(mockIATEntryDetail())
	iatBatch2.GetEntries()[0].TransactionCode = CheckingDebit
	iatBatch2.GetEntries()[0].Amount = 2000
	iatBatch2.Entries[0].Addenda10 = mockAddenda10()
	iatBatch2.Entries[0].Addenda11 = mockAddenda11()
	iatBatch2.Entries[0].Addenda12 = mockAddenda12()
	iatBatch2.Entries[0].Addenda13 = mockAddenda13()
	iatBatch2.Entries[0].Addenda14 = mockAddenda14()
	iatBatch2.Entries[0].Addenda15 = mockAddenda15()
	iatBatch2.Entries[0].Addenda16 = mockAddenda16()
	iatBatch2.Entries[0].AddAddenda17(mockAddenda17())
	iatBatch2.Entries[0].AddAddenda17(mockAddenda17B())
	iatBatch2.Entries[0].AddAddenda18(mockAddenda18())
	iatBatch2.Entries[0].AddAddenda18(mockAddenda18B())
	iatBatch2.Entries[0].AddAddenda18(mockAddenda18C())
	iatBatch2.Entries[0].AddAddenda18(mockAddenda18D())
	iatBatch2.Entries[0].AddAddenda18(mockAddenda18E())
	if err := iatBatch2.Create(); err != nil {
		t.Fatal(err)
	}
	file.AddIATBatch(iatBatch2)

	if err := file.Create(); err != nil {
		t.Errorf("%T: %s", err, err)
	}
	if err := file.Validate(); err != nil {
		t.Errorf("%T: %s", err, err)
	}

	b := &bytes.Buffer{}
	f := NewWriter(b)

	if err := f.Write(file); err != nil {
		t.Errorf("%T: %s", err, err)
	}

	r := NewReader(strings.NewReader(b.String()))
	_, err := r.Read()
	if err != nil {
		t.Errorf("%T: %s", err, err)
	}
	if err = r.File.Validate(); err != nil {
		t.Errorf("%T: %s", err, err)
	}

	var out bytes.Buffer
	w := NewWriter(&out)
	if err := w.Write(file); err != nil {
		t.Fatalf("Unexpected error: %s\n", err)
	}
	if err := w.Flush(); err != nil {
		t.Fatalf("flush: %s", err)
	}
	if out.Len() == 0 {
		t.Fatal("expected writer output")
	}
}

// TestPPDIATWrite tests writing a IAT ACH file
func TestPPDIATWrite(t *testing.T) {
	testPPDIATWrite(t)
}

// testIATReturn writes a IAT ACH Return file
func testIATReturn(t testing.TB) {
	file := NewFile().SetHeader(mockFileHeader())
	iatBatch := IATBatch{}
	iatBatch.SetHeader(mockIATBatchHeaderFF())
	iatBatch.AddEntry(mockIATEntryDetail())
	iatBatch.Entries[0].Addenda10 = mockAddenda10()
	iatBatch.Entries[0].Addenda11 = mockAddenda11()
	iatBatch.Entries[0].Addenda12 = mockAddenda12()
	iatBatch.Entries[0].Addenda13 = mockAddenda13()
	iatBatch.Entries[0].Addenda14 = mockAddenda14()
	iatBatch.Entries[0].Addenda15 = mockAddenda15()
	iatBatch.Entries[0].Addenda16 = mockAddenda16()
	iatBatch.Entries[0].Addenda99 = mockIATAddenda99()
	iatBatch.Entries[0].Category = CategoryReturn
	if err := iatBatch.Create(); err != nil {
		t.Fatal(err)
	}
	file.AddIATBatch(iatBatch)

	if err := file.Create(); err != nil {
		t.Errorf("%T: %s", err, err)
	}
	if err := file.Validate(); err != nil {
		t.Errorf("%T: %s", err, err)
	}

	b := &bytes.Buffer{}
	f := NewWriter(b)

	if err := f.Write(file); err != nil {
		t.Errorf("%T: %s", err, err)
	}

	r := NewReader(strings.NewReader(b.String()))
	_, err := r.Read()
	if err != nil {
		t.Errorf("%T: %s", err, err)
	}
	if err = r.File.Validate(); err != nil {
		t.Errorf("%T: %s", err, err)
	}

	var out bytes.Buffer
	w := NewWriter(&out)
	if err := w.Write(file); err != nil {
		t.Fatalf("Unexpected error: %s\n", err)
	}
	if err := w.Flush(); err != nil {
		t.Fatalf("flush: %s", err)
	}
	if out.Len() == 0 {
		t.Fatal("expected writer output")
	}
}

// TestIATReturn tests writing a IAT ACH Return file
func TestIATReturn(t *testing.T) {
	testIATReturn(t)
}

// BenchmarkIATReturn benchmarks validating writing a IAT ACH Return file
func BenchmarkIATReturn(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testIATReturn(b)
	}
}

// TestIATNOC writes and then reads an IAT ACH NOC
func TestIATNOC(t *testing.T) {
	file := NewFile().SetHeader(mockFileHeader())
	iatBatch := IATBatch{}
	iatBatch.SetHeader(mockIATBatchHeaderFF())
	iatBatch.Header.IATIndicator = IATCOR
	iatBatch.Header.StandardEntryClassCode = "COR"
	iatBatch.AddEntry(mockIATEntryDetail())
	iatBatch.Entries[0].TransactionCode = CheckingReturnNOCCredit
	iatBatch.Entries[0].Addenda10 = mockAddenda10()
	iatBatch.Entries[0].Addenda11 = mockAddenda11()
	iatBatch.Entries[0].Addenda12 = mockAddenda12()
	iatBatch.Entries[0].Addenda13 = mockAddenda13()
	iatBatch.Entries[0].Addenda14 = mockAddenda14()
	iatBatch.Entries[0].Addenda15 = mockAddenda15()
	iatBatch.Entries[0].Addenda16 = mockAddenda16()
	iatBatch.Entries[0].Addenda98 = mockIATAddenda98()
	iatBatch.Entries[0].Category = CategoryNOC
	if err := iatBatch.Create(); err != nil {
		t.Fatal(err)
	}
	file.AddIATBatch(iatBatch)

	if err := file.Create(); err != nil {
		t.Errorf("%T: %s", err, err)
	}
	if err := file.Validate(); err != nil {
		t.Errorf("%T: %s", err, err)
	}

	b := &bytes.Buffer{}
	f := NewWriter(b)

	if err := f.Write(file); err != nil {
		t.Errorf("%T: %s", err, err)
	}

	r := NewReader(strings.NewReader(b.String()))
	_, err := r.Read()
	if err != nil {
		t.Errorf("%T: %s", err, err)
	}
	if err = r.File.Validate(); err != nil {
		t.Errorf("%T: %s", err, err)
	}
}

// TestADVWrite writes an ADV ACH file
func TestADVWrite(t *testing.T) {
	file := NewFile().SetHeader(mockFileHeader())
	entry := mockADVEntryDetail()
	entry.AddendaRecordIndicator = 0
	batch := NewBatchADV(mockBatchADVHeader())
	batch.SetHeader(mockBatchADVHeader())
	batch.AddADVEntry(entry)
	if err := batch.Create(); err != nil {
		t.Fatal(err)
	}
	file.AddBatch(batch)

	if err := file.Create(); err != nil {
		t.Errorf("%T: %s", err, err)
	}
	if err := file.Validate(); err != nil {
		t.Errorf("%T: %s", err, err)
	}

	b := &bytes.Buffer{}
	f := NewWriter(b)

	if err := f.Write(file); err != nil {
		t.Errorf("%T: %s", err, err)
	}

	r := NewReader(strings.NewReader(b.String()))
	_, err := r.Read()
	if err != nil {
		t.Errorf("%T: %s", err, err)
	}
	if err = r.File.Validate(); err != nil {
		t.Errorf("%T: %s", err, err)
	}
}

// TestPOSWrite writes a POS ACH file
func TestPOSWrite(t *testing.T) {
	file := NewFile().SetHeader(mockFileHeader())
	entry := mockPOSEntryDetail()
	entry.AddendaRecordIndicator = 1
	entry.Addenda02 = mockAddenda02()
	posHeader := mockBatchPOSHeader()
	batch := NewBatchPOS(posHeader)
	batch.SetHeader(posHeader)
	batch.AddEntry(entry)
	if err := batch.Create(); err != nil {
		t.Fatal(err)
	}
	file.AddBatch(batch)

	if err := file.Create(); err != nil {
		t.Errorf("%T: %s", err, err)
	}
	if err := file.Validate(); err != nil {
		t.Errorf("%T: %s", err, err)
	}

	b := &bytes.Buffer{}
	f := NewWriter(b)

	if err := f.Write(file); err != nil {
		t.Errorf("%T: %s", err, err)
	}

	r := NewReader(strings.NewReader(b.String()))
	_, err := r.Read()
	if err != nil {
		t.Errorf("%T: %s", err, err)
	}
	if err = r.File.Validate(); err != nil {
		t.Errorf("%T: %s", err, err)
	}
}

// TestPOSReturnWrite writes a POS Return ACH file
func TestPOSReturnWrite(t *testing.T) {
	file := NewFile().SetHeader(mockFileHeader())
	entry := mockPOSEntryDetail()
	entry.AddendaRecordIndicator = 1
	entry.Addenda99 = mockAddenda99()
	entry.Category = CategoryReturn
	posHeader := mockBatchPOSHeader()
	batch := NewBatchPOS(posHeader)
	batch.SetHeader(posHeader)
	batch.AddEntry(entry)
	if err := batch.Create(); err != nil {
		t.Fatal(err)
	}
	file.AddBatch(batch)

	if err := file.Create(); err != nil {
		t.Errorf("%T: %s", err, err)
	}
	if err := file.Validate(); err != nil {
		t.Errorf("%T: %s", err, err)
	}

	b := &bytes.Buffer{}
	f := NewWriter(b)

	if err := f.Write(file); err != nil {
		t.Errorf("%T: %s", err, err)
	}

	r := NewReader(strings.NewReader(b.String()))
	_, err := r.Read()
	if err != nil {
		t.Errorf("%T: %s", err, err)
	}
	if err = r.File.Validate(); err != nil {
		t.Errorf("%T: %s", err, err)
	}
}

// TestPOSDishonoredReturnWrite writes a POS Return ACH file
func TestPOSDishonoredReturnWrite(t *testing.T) {
	file := NewFile().SetHeader(mockFileHeader())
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
	entry.Addenda99Dishonored = addenda99Dishonored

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
	if err := batch.Create(); err != nil {
		t.Fatal(err)
	}
	file.AddBatch(batch)

	if err := file.Create(); err != nil {
		t.Errorf("%T: %s", err, err)
	}
	if err := file.Validate(); err != nil {
		t.Errorf("%T: %s", err, err)
	}

	b := &bytes.Buffer{}
	f := NewWriter(b)

	if err := f.Write(file); err != nil {
		t.Errorf("%T: %s", err, err)
	}

	r := NewReader(strings.NewReader(b.String()))
	_, err := r.Read()
	if err != nil {
		t.Errorf("%T: %s", err, err)
	}
	if err = r.File.Validate(); err != nil {
		t.Errorf("%T: %s", err, err)
	}
}

// TestNOCWrite writes a COR NOC ACH file
func TestNOCWrite(t *testing.T) {
	file := NewFile().SetHeader(mockFileHeader())
	entry := mockCOREntryDetail()
	entry.AddendaRecordIndicator = 1
	entry.Addenda98 = mockAddenda98()
	entry.Category = CategoryNOC
	corHeader := mockBatchCORHeader()
	batch := NewBatchCOR(corHeader)
	batch.SetHeader(corHeader)
	batch.AddEntry(entry)
	if err := batch.Create(); err != nil {
		t.Fatal(err)
	}
	file.AddBatch(batch)

	if err := file.Create(); err != nil {
		t.Errorf("%T: %s", err, err)
	}
	if err := file.Validate(); err != nil {
		t.Errorf("%T: %s", err, err)
	}

	b := &bytes.Buffer{}
	f := NewWriter(b)

	if err := f.Write(file); err != nil {
		t.Errorf("%T: %s", err, err)
	}

	r := NewReader(strings.NewReader(b.String()))
	_, err := r.Read()
	if err != nil {
		t.Errorf("%T: %s", err, err)
	}
	if err = r.File.Validate(); err != nil {
		t.Errorf("%T: %s", err, err)
	}
}

// TestADVReturnWrite writes an ADV Return ACH file
func TestADVReturnWrite(t *testing.T) {
	file := NewFile().SetHeader(mockFileHeader())
	entry := mockADVEntryDetail()
	entry.AddendaRecordIndicator = 1
	entry.Addenda99 = mockAddenda99()
	entry.Category = CategoryReturn
	advHeader := mockBatchADVHeader()
	batch := NewBatchADV(advHeader)
	batch.SetHeader(advHeader)
	batch.AddADVEntry(entry)
	if err := batch.Create(); err != nil {
		t.Fatal(err)
	}
	file.AddBatch(batch)

	if err := file.Create(); err != nil {
		t.Errorf("%T: %s", err, err)
	}
	if err := file.Validate(); err != nil {
		t.Errorf("%T: %s", err, err)
	}

	b := &bytes.Buffer{}
	f := NewWriter(b)

	if err := f.Write(file); err != nil {
		t.Errorf("%T: %s", err, err)
	}

	r := NewReader(strings.NewReader(b.String()))
	_, err := r.Read()
	if err != nil {
		t.Errorf("%T: %s", err, err)
	}
	if err = r.File.Validate(); err != nil {
		t.Errorf("%T: %s", err, err)
	}
}

// testWriteWithCustomLineEnding writes an ACH file with a custom line ending
func testWriteWithCustomLineEnding(t testing.TB) {
	file := NewFile().SetHeader(mockFileHeader())
	entry := mockEntryDetail()
	entry.AddendaRecordIndicator = 1
	entry.AddAddenda05(mockAddenda05())
	batch := NewBatchPPD(mockBatchPPDHeader())
	batch.SetHeader(mockBatchHeader())
	batch.AddEntry(entry)
	if err := batch.Create(); err != nil {
		t.Fatal(err)
	}
	file.AddBatch(batch)

	if err := file.Create(); err != nil {
		t.Errorf("%T: %s", err, err)
	}
	if err := file.Validate(); err != nil {
		t.Errorf("%T: %s", err, err)
	}

	b := &bytes.Buffer{}
	f := NewWriter(b)
	// use crlf as line ending
	f.LineEnding = "\r\n"

	if err := f.Write(file); err != nil {
		t.Errorf("%T: %s", err, err)
	}

	r := NewReader(strings.NewReader(b.String()))
	_, err := r.Read()
	if err != nil {
		t.Errorf("%T: %s", err, err)
	}
	if err = r.File.Validate(); err != nil {
		t.Errorf("%T: %s", err, err)
	}
}

// TestWriteWithCustomLineEnding tests writing an ACH file with a custom line ending
func TestWriteWithCustomLineEnding(t *testing.T) {
	testWriteWithCustomLineEnding(t)
}

func TestWriteBypassValidation(t *testing.T) {
	t.Helper()

	file := mockFilePPD(t)
	file.Header.FileCreationDate = "abc" // make the file fail Nacha validation

	writer := NewWriter(&bytes.Buffer{})
	writer.BypassValidation = true

	if err := writer.Write(file); err != nil {
		t.Fatal(err)
	}
}

func TestWriter_Latin1Addenda05(t *testing.T) {
	file := NewFile().SetHeader(mockFileHeader())
	entry := mockEntryDetail()
	entry.AddendaRecordIndicator = 1
	ad := mockAddenda05()
	ad.PaymentRelatedInformation = "TXP*12345678é*94105*260901*1*100\\"
	entry.AddAddenda05(ad)

	batch := NewBatchPPD(mockBatchPPDHeader())
	batch.SetHeader(mockBatchHeader())
	batch.AddEntry(entry)
	require.NoError(t, batch.Create())
	file.AddBatch(batch)
	require.NoError(t, file.Create())
	require.NoError(t, file.Validate())

	var buf bytes.Buffer
	require.NoError(t, NewWriter(&buf).Write(file))

	foundE9 := false
	for _, line := range bytes.Split(buf.Bytes(), []byte{'\n'}) {
		if len(line) == 0 {
			continue
		}
		require.Equal(t, 94, len(line))
		if bytes.Contains(line, []byte{0xE9}) {
			foundE9 = true
			require.False(t, bytes.Contains(line, []byte{0xC3, 0xA9}))
		}
	}
	require.True(t, foundE9, "written file must contain Latin-1 é (0xE9)")

	parsed, err := NewReader(bytes.NewReader(buf.Bytes())).Read()
	require.NoError(t, err)
	require.Equal(t, ad.PaymentRelatedInformation, parsed.Batches[0].GetEntries()[0].Addenda05[0].PaymentRelatedInformation)
}

type staticLine string

func (s staticLine) String() string { return string(s) }

func TestWriter_writeLine(t *testing.T) {
	ascii := strings.Repeat("A", 94)
	short := strings.Repeat("A", 93)
	latin1 := short + "é"
	nonLatin1 := short + "\u2019"

	tests := []struct {
		name    string
		line    string
		bypass  bool
		wantErr error
		want    []byte
	}{
		{
			name: "ASCII",
			line: ascii,
			want: []byte(ascii + "\n"),
		},
		{
			name:    "wrong length",
			line:    short,
			wantErr: ErrRecordLength,
		},
		{
			name:   "bypass wrong length",
			line:   short,
			bypass: true,
			want:   []byte(short + "\n"),
		},
		{
			name: "Latin-1",
			line: latin1,
			want: append(append(bytes.Repeat([]byte{'A'}, 93), 0xE9), '\n'),
		},
		{
			name:    "Latin-1 wrong length",
			line:    strings.Repeat("A", 92) + "é",
			wantErr: ErrRecordLength,
		},
		{
			name:    "non Latin-1",
			line:    nonLatin1,
			wantErr: ErrNonLatin1,
		},
		{
			name:   "bypass non Latin-1",
			line:   nonLatin1,
			bypass: true,
			want:   []byte(nonLatin1 + "\n"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			w := NewWriter(&buf)
			w.BypassValidation = tt.bypass
			err := w.writeLine(staticLine(tt.line))
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			require.NoError(t, w.Flush())
			require.Equal(t, tt.want, buf.Bytes())
		})
	}
}

func TestWriterLineEndingDefault(t *testing.T) {
	file, err := ReadFile(filepath.Join("test", "testdata", "ppd-debit.ach"))
	require.NoError(t, err)

	cases := []struct {
		opts *WriteOpts
		want string
	}{
		{nil, "\n"},
		{&WriteOpts{}, "\n"},
		{&WriteOpts{LineEnding: "\r\n"}, "\r\n"},
	}
	for _, tc := range cases {
		var buf bytes.Buffer
		w := NewWriterWithOpts(&buf, tc.opts)
		require.Equal(t, tc.want, w.LineEnding)
		require.NoError(t, w.Write(file))
		require.NoError(t, w.Flush())

		out := buf.String()
		require.True(t, strings.HasSuffix(out, tc.want), "%q", tc.want)
		lines := strings.Split(strings.TrimSuffix(out, tc.want), tc.want)
		require.Len(t, lines, 10, "%q", tc.want)
		for i, line := range lines {
			require.Len(t, line, 94, "line %d (%q)", i, tc.want)
		}
	}
}
