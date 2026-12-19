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
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestFileCreditReversal(t *testing.T) {
	file, err := ReadJSONFile(filepath.Join("test", "testdata", "ppd-valid.json"))
	require.NoError(t, err)

	effectiveEntryDate := time.Now().In(time.UTC)
	err = file.Reversal(effectiveEntryDate)
	require.NoError(t, err)

	b1 := file.Batches[0]
	require.Equal(t, "REVERSAL", b1.GetHeader().CompanyEntryDescription)

	entries := b1.GetEntries()
	require.Len(t, entries, 1)
	require.Equal(t, CheckingDebit, entries[0].TransactionCode)
}

func TestFileDebitReversal(t *testing.T) {
	file, err := ReadFile(filepath.Join("test", "testdata", "ppd-debit.ach"))
	require.NoError(t, err)

	effectiveEntryDate := time.Now().In(time.UTC)
	err = file.Reversal(effectiveEntryDate)
	require.NoError(t, err)

	b1 := file.Batches[0]
	require.Equal(t, "REVERSAL", b1.GetHeader().CompanyEntryDescription)

	entries := b1.GetEntries()
	require.Len(t, entries, 1)
	require.Equal(t, CheckingCredit, entries[0].TransactionCode)
}

func TestReversal_GL(t *testing.T) {
	// Debit
	file, err := ReadFile(filepath.Join("test", "testdata", "gl-debit.ach"))
	require.NoError(t, err)

	b1 := file.Batches[0]
	entries := b1.GetEntries()
	require.Len(t, entries, 1)
	require.Equal(t, GLDebit, entries[0].TransactionCode)

	// Reverse
	effectiveEntryDate := time.Now().In(time.UTC)
	err = file.Reversal(effectiveEntryDate)
	require.NoError(t, err)

	b1 = file.Batches[0]
	require.Equal(t, "REVERSAL", b1.GetHeader().CompanyEntryDescription)

	entries = b1.GetEntries()
	require.Len(t, entries, 1)
	require.Equal(t, GLCredit, entries[0].TransactionCode)

	// Reverse the REVERSAL
	err = file.Reversal(effectiveEntryDate)
	require.NoError(t, err)

	b1 = file.Batches[0]
	require.Equal(t, "REVERSAL", b1.GetHeader().CompanyEntryDescription)

	entries = b1.GetEntries()
	require.Len(t, entries, 1)
	require.Equal(t, GLDebit, entries[0].TransactionCode)
}

func TestReversal_LoanCredit(t *testing.T) {
	// Credit
	file, err := ReadFile(filepath.Join("test", "testdata", "loan-credit.ach"))
	require.NoError(t, err)

	b1 := file.Batches[0]
	entries := b1.GetEntries()
	require.Len(t, entries, 1)
	require.Equal(t, LoanCredit, entries[0].TransactionCode)

	// Reverse
	effectiveEntryDate := time.Now().In(time.UTC)
	err = file.Reversal(effectiveEntryDate)
	require.NoError(t, err)

	b1 = file.Batches[0]
	require.Equal(t, "REVERSAL", b1.GetHeader().CompanyEntryDescription)

	entries = b1.GetEntries()
	require.Len(t, entries, 1)
	require.Equal(t, LoanDebit, entries[0].TransactionCode)
	require.Equal(t, DebitsOnly, b1.GetHeader().ServiceClassCode)
	require.NoError(t, file.Validate())

	// Reverse the REVERSAL
	err = file.Reversal(effectiveEntryDate)
	require.NoError(t, err)

	b1 = file.Batches[0]
	require.Equal(t, "REVERSAL", b1.GetHeader().CompanyEntryDescription)

	entries = b1.GetEntries()
	require.Len(t, entries, 1)
	require.Equal(t, LoanCredit, entries[0].TransactionCode)
	require.Equal(t, CreditsOnly, b1.GetHeader().ServiceClassCode)
	require.Equal(t, CreditsOnly, b1.GetControl().ServiceClassCode)
	require.NoError(t, file.Validate())
}

func TestReversal_IAT(t *testing.T) {
	file, err := ReadFile(filepath.Join("test", "testdata", "iat-debit.ach"))
	require.NoError(t, err)
	require.Len(t, file.IATBatches, 1)

	creationDate := file.Header.FileCreationDate
	transactionCode := file.IATBatches[0].Entries[0].TransactionCode

	err = file.Reversal(time.Now())
	require.ErrorIs(t, err, ErrReversingIATBatches)

	// The file is left as it was
	require.Equal(t, creationDate, file.Header.FileCreationDate)
	require.Equal(t, transactionCode, file.IATBatches[0].Entries[0].TransactionCode)
}

func TestReversal_ADV(t *testing.T) {
	for _, name := range []string{"adv.ach", "flattenADVBatchesMultipleBatchHeaders.ach"} {
		t.Run(name, func(t *testing.T) {
			file, err := ReadFile(filepath.Join("test", "testdata", name))
			require.NoError(t, err)
			require.NotEmpty(t, file.Batches)

			creationDate := file.Header.FileCreationDate

			err = file.Reversal(time.Now())
			require.ErrorIs(t, err, ErrReversingADVBatches)

			// The file is left as it was
			require.Equal(t, creationDate, file.Header.FileCreationDate)
		})
	}
}

func TestReversal_TEL(t *testing.T) {
	file := NewFile()
	file.Header = mockFileHeader()

	batch := mockBatchTEL(t)
	file.AddBatch(batch)

	err := file.Create()
	require.NoError(t, err)

	err = file.Reversal(time.Now())
	require.NoError(t, err)

	err = file.Create()
	require.NoError(t, err)

	err = file.Validate()
	require.NoError(t, err)
}

// Debit-only SEC types must still validate after File.Reversal
func TestReversal_DebitOnlySECTypes(t *testing.T) {
	tests := []struct {
		name  string
		batch func(*testing.T) Batcher
	}{
		{"ARC", func(t *testing.T) Batcher { return mockBatchARC(t) }},
		{"BOC", func(t *testing.T) Batcher { return mockBatchBOC(t) }},
		{"POP", func(t *testing.T) Batcher { return mockBatchPOP(t) }},
		{"RCK", func(t *testing.T) Batcher { return mockBatchRCK(t) }},
		{"XCK", func(t *testing.T) Batcher { return mockBatchXCK(t) }},
		{"TRC", func(t *testing.T) Batcher { return mockBatchTRC(t) }},
		{"TRX", func(t *testing.T) Batcher { return mockBatchTRX(t) }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			file := NewFile()
			file.Header = mockFileHeader()
			file.AddBatch(tc.batch(t))

			err := file.Create()
			require.NoError(t, err)
			require.NoError(t, file.Validate())

			err = file.Reversal(time.Now())
			require.NoError(t, err)

			err = file.Create()
			require.NoError(t, err)

			err = file.Validate()
			require.NoError(t, err)
		})
	}
}

// CIE entries are credits, and Nacha allows a CIE debit only as a reversal (R35).
// The expected values come from test/ach-cie-read/cie-credit.ach: one $1,000,000.00
// checking credit (22) to RDFI 23138010 in a credits only (220) batch.
func TestReversal_CIE(t *testing.T) {
	file, err := ReadFile(filepath.Join("test", "ach-cie-read", "cie-credit.ach"))
	require.NoError(t, err)
	require.NoError(t, file.Validate())

	require.NoError(t, file.Reversal(time.Date(2026, time.December, 21, 0, 0, 0, 0, time.UTC)))
	require.NoError(t, file.Validate())

	// Write the reversal and read it back, so the checks below are about the
	// file that would be sent.
	var buf bytes.Buffer
	require.NoError(t, NewWriter(&buf).Write(file))
	reversed, err := NewReader(&buf).Read()
	require.NoError(t, err)
	require.NoError(t, reversed.Validate())

	require.Len(t, reversed.Batches, 1)
	batch := reversed.Batches[0]
	require.IsType(t, &BatchCIE{}, batch)

	bh := batch.GetHeader()
	require.Equal(t, "REVERSAL", bh.CompanyEntryDescription)
	require.Equal(t, "261221", bh.EffectiveEntryDate)
	require.Equal(t, DebitsOnly, bh.ServiceClassCode)

	entries := batch.GetEntries()
	require.Len(t, entries, 1)
	require.Equal(t, CheckingDebit, entries[0].TransactionCode)
	require.Equal(t, 100000000, entries[0].Amount)
	require.Equal(t, "121042880000001", entries[0].TraceNumber)

	bc := batch.GetControl()
	require.Equal(t, DebitsOnly, bc.ServiceClassCode)
	require.Equal(t, 2, bc.EntryAddendaCount)
	require.Equal(t, 23138010, bc.EntryHash)
	require.Equal(t, 100000000, bc.TotalDebitEntryDollarAmount)
	require.Equal(t, 0, bc.TotalCreditEntryDollarAmount)

	require.Equal(t, 1, reversed.Control.BatchCount)
	require.Equal(t, 2, reversed.Control.EntryAddendaCount)
	require.Equal(t, 23138010, reversed.Control.EntryHash)
	require.Equal(t, 100000000, reversed.Control.TotalDebitEntryDollarAmountInFile)
	require.Equal(t, 0, reversed.Control.TotalCreditEntryDollarAmountInFile)
}

func TestReversal_LeftoverDebit(t *testing.T) {
	file := NewFile()
	file.Header = mockFileHeader()
	file.AddBatch(mockBatchARC(t))

	require.NoError(t, file.Create())
	require.NoError(t, file.Reversal(time.Now()))
	require.NoError(t, file.Create())
	require.NoError(t, file.Validate())

	batch, ok := file.Batches[0].(*BatchARC)
	require.True(t, ok)

	entries := batch.GetEntries()
	require.NotEmpty(t, entries)
	entries[0].TransactionCode = CheckingDebit

	invalid := batch.InvalidEntries()
	require.NotEmpty(t, invalid)
	require.ErrorIs(t, invalid[0].Error, ErrBatchCreditOnly)
}

func TestBatch_IsReversal(t *testing.T) {
	require.False(t, (&Batch{}).IsReversal())

	batch := mockBatchARC(t)

	require.False(t, batch.IsReversal())

	// Nacha spells it in capitals and left justified, so the comparison has to
	// survive both a different case and the padding a fixed-width file carries.
	for _, description := range []string{"REVERSAL", "reversal", "  REVERSAL  "} {
		batch.GetHeader().CompanyEntryDescription = description
		require.True(t, batch.IsReversal(), description)
	}

	batch.GetHeader().CompanyEntryDescription = "REVERSALS"
	require.False(t, batch.IsReversal())
}

func TestReversal_AllCreditCodes(t *testing.T) {
	cases := []struct {
		credit int
		debit  int
	}{
		{CheckingReturnNOCCredit, CheckingReturnNOCDebit},
		{CheckingCredit, CheckingDebit},
		{CheckingPrenoteCredit, CheckingPrenoteDebit},
		{CheckingZeroDollarRemittanceCredit, CheckingZeroDollarRemittanceDebit},
		{SavingsReturnNOCCredit, SavingsReturnNOCDebit},
		{SavingsCredit, SavingsDebit},
		{SavingsPrenoteCredit, SavingsPrenoteDebit},
		{SavingsZeroDollarRemittanceCredit, SavingsZeroDollarRemittanceDebit},
		{GLReturnNOCCredit, GLReturnNOCDebit},
		{GLCredit, GLDebit},
		{GLPrenoteCredit, GLPrenoteDebit},
		{GLZeroDollarRemittanceCredit, GLZeroDollarRemittanceDebit},
		{LoanReturnNOCCredit, LoanReturnNOCDebit},
		{LoanCredit, LoanDebit},
	}
	for _, tc := range cases {
		file, err := ReadJSONFile(filepath.Join("test", "testdata", "ppd-valid.json"))
		require.NoError(t, err)
		file.Batches[0].GetEntries()[0].TransactionCode = tc.credit

		require.NoError(t, file.Reversal(time.Now().In(time.UTC)))

		b1 := file.Batches[0]
		require.Equal(t, tc.debit, b1.GetEntries()[0].TransactionCode, "credit code %d", tc.credit)
		require.Equal(t, DebitsOnly, b1.GetHeader().ServiceClassCode, "credit code %d", tc.credit)
	}
}
