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
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// The files below debit $25.00 and $10.00 from two accounts at 23138010. The offset credits their sum to
// an account at 12104288, so by hand:
//
//	debits  2500 + 1000 = 3500
//	credits 3500
//	hash    23138010 + 23138010 + 12104288 = 58380308

func testOffset(account string) *Offset {
	return &Offset{
		RoutingNumber: "121042882",
		AccountNumber: account,
		AccountType:   OffsetChecking,
		Description:   "OF",
	}
}

func offsetTestEntry(secCode, account, name string, amount, seq int) *EntryDetail {
	ed := NewEntryDetail()
	ed.TransactionCode = CheckingDebit
	ed.SetRDFI("231380104")
	ed.DFIAccountNumber = account
	ed.Amount = amount
	if secCode == CTX {
		ed.SetCATXAddendaRecords(0)
		ed.SetCATXReceivingCompany(name)
	} else {
		ed.IndividualName = name
	}
	ed.SetTraceNumber("12104288", seq)
	return ed
}

// offsetTestFile returns a file with one batch. Its offset, which can be nil, is already applied.
func offsetTestFile(t *testing.T, secCode string, off *Offset, entries ...*EntryDetail) *File {
	t.Helper()

	bh := NewBatchHeader()
	bh.ServiceClassCode = MixedDebitsAndCredits
	bh.CompanyName = "ACME Corporation"
	bh.CompanyIdentification = "121042882"
	bh.StandardEntryClassCode = secCode
	bh.CompanyEntryDescription = "INVOICES"
	bh.EffectiveEntryDate = "261224"
	bh.ODFIIdentification = "12104288"
	batch, err := NewBatch(bh)
	require.NoError(t, err)
	for _, entry := range entries {
		batch.AddEntry(entry)
	}
	batch.WithOffset(off)
	require.NoError(t, batch.Create())

	file := NewFile()
	file.SetHeader(mockFileHeader())
	file.Header.FileCreationDate = "261223"
	file.Header.FileCreationTime = "1200"
	file.AddBatch(batch)
	require.NoError(t, file.Create())
	require.NoError(t, file.Validate())
	return file
}

func offsetTestEntries(secCode string) []*EntryDetail {
	return []*EntryDetail{
		offsetTestEntry(secCode, "111", "Ann Example", 2500, 1),
		offsetTestEntry(secCode, "222", "Bob Example", 1000, 2),
	}
}

func readOffsetTestFile(t *testing.T, contents string, opts *ValidateOpts) *File {
	t.Helper()
	r := NewReader(strings.NewReader(contents))
	r.SetValidation(opts)
	file, err := r.Read()
	require.NoError(t, err)
	return &file
}

func throughNacha(t *testing.T, file *File) *File {
	t.Helper()
	return readOffsetTestFile(t, writeFileString(t, file), nil)
}

func throughJSON(t *testing.T, file *File) *File {
	t.Helper()
	bs, err := json.Marshal(file)
	require.NoError(t, err)
	out, err := FileFromJSON(bs)
	require.NoError(t, err)
	return out
}

// applyOffset sets the offset on the only batch and builds the batch and the file again.
func applyOffset(t *testing.T, file *File, off *Offset) {
	t.Helper()
	require.Len(t, file.Batches, 1)
	file.Batches[0].WithOffset(off)
	require.NoError(t, file.Batches[0].Create())
	require.NoError(t, file.Create())
	require.NoError(t, file.Validate())
}

type offsetTestLine struct {
	code    int
	account string
	amount  int
	trace   string
}

// requireOffsetTestFile checks the entries of the only batch and the control records.
func requireOffsetTestFile(t *testing.T, file *File, hash, debit, credit int, expected ...offsetTestLine) {
	t.Helper()

	require.Len(t, file.Batches, 1)
	entries := file.Batches[0].GetEntries()
	got := make([]offsetTestLine, 0, len(entries))
	for _, ed := range entries {
		got = append(got, offsetTestLine{ed.TransactionCode, ed.DFIAccountNumber, ed.Amount, ed.TraceNumber})
	}
	require.Equal(t, expected, got)

	bc := file.Batches[0].GetControl()
	require.Equal(t, hash, bc.EntryHash)
	require.Equal(t, debit, bc.TotalDebitEntryDollarAmount)
	require.Equal(t, credit, bc.TotalCreditEntryDollarAmount)
	require.Equal(t, len(expected), bc.EntryAddendaCount)
	require.Equal(t, hash, file.Control.EntryHash)
	require.Equal(t, debit, file.Control.TotalDebitEntryDollarAmountInFile)
	require.Equal(t, credit, file.Control.TotalCreditEntryDollarAmountInFile)
	require.Equal(t, len(expected), file.Control.EntryAddendaCount)
}

func TestOffset__ReplacedAfterRead(t *testing.T) {
	balanced := []offsetTestLine{
		{CheckingDebit, "111", 2500, "121042880000001"},
		{CheckingDebit, "222", 1000, "121042880000002"},
		{CheckingCredit, "999", 3500, "121042880000003"},
	}

	routes := []struct {
		name  string
		steps []func(*testing.T, *File) *File
	}{
		{"in memory", nil},
		{"nacha", []func(*testing.T, *File) *File{throughNacha}},
		{"json", []func(*testing.T, *File) *File{throughJSON}},
		{"json twice", []func(*testing.T, *File) *File{throughJSON, throughJSON}},
		{"nacha then json", []func(*testing.T, *File) *File{throughNacha, throughJSON}},
		{"json then nacha", []func(*testing.T, *File) *File{throughJSON, throughNacha}},
	}
	for _, secCode := range []string{PPD, CCD, CTX} {
		for _, route := range routes {
			t.Run(secCode+" "+route.name, func(t *testing.T) {
				original := offsetTestFile(t, secCode, testOffset("999"), offsetTestEntries(secCode)...)
				requireOffsetTestFile(t, original, 58380308, 3500, 3500, balanced...)
				contents := writeFileString(t, original)

				file := original
				for _, step := range route.steps {
					file = step(t, file)
					// Reading alone must not change the entries
					requireOffsetTestFile(t, file, 58380308, 3500, 3500, balanced...)
				}

				// The same offset again gives the same file
				applyOffset(t, file, testOffset("999"))
				requireOffsetTestFile(t, file, 58380308, 3500, 3500, balanced...)
				require.Equal(t, contents, writeFileString(t, file))

				// Another account replaces the old one
				applyOffset(t, file, testOffset("888"))
				requireOffsetTestFile(t, file, 58380308, 3500, 3500,
					balanced[0], balanced[1], offsetTestLine{CheckingCredit, "888", 3500, "121042880000003"})

				// Without the $10.00 debit the offset is $25.00: 23138010 + 12104288 = 35242298
				file.Batches[0].DeleteEntries(func(ed *EntryDetail) bool { return ed.DFIAccountNumber == "222" })
				applyOffset(t, file, testOffset("888"))
				requireOffsetTestFile(t, file, 35242298, 2500, 2500,
					balanced[0], offsetTestLine{CheckingCredit, "888", 2500, "121042880000002"})
			})
		}
	}
}

// An offset can have the CTX layout, with a Number of Addenda Records before the name.
func TestOffset__ReplacedWithAddendaCount(t *testing.T) {
	entries := offsetTestEntries(CTX)
	old := offsetTestEntry(CTX, "999", "OFFSET", 3500, 3)
	old.TransactionCode = CheckingCredit
	old.SetRDFI("121042882")
	require.Equal(t, "0000OFFSET            ", old.IndividualName)

	file := throughNacha(t, offsetTestFile(t, CTX, nil, append(entries, old)...))
	applyOffset(t, file, testOffset("999"))
	requireOffsetTestFile(t, file, 58380308, 3500, 3500,
		offsetTestLine{CheckingDebit, "111", 2500, "121042880000001"},
		offsetTestLine{CheckingDebit, "222", 1000, "121042880000002"},
		offsetTestLine{CheckingCredit, "999", 3500, "121042880000003"},
	)
}

// Entries of customers with a similar name are payments. They must stay and be part of the offset.
func TestOffset__SimilarNamesAreKept(t *testing.T) {
	cases := []struct{ secCode, name string }{
		{PPD, "OFFSET CORP"},
		{PPD, "OFFSETS"},
		{PPD, "MY OFFSET"},
		{PPD, "0000OFFSET"}, // only CTX and ATX have a count
		{CTX, "OFFSET CORP"},
		{CTX, "OFFSETS"},
	}
	for _, tc := range cases {
		t.Run(tc.secCode+" "+tc.name, func(t *testing.T) {
			entries := []*EntryDetail{
				offsetTestEntry(tc.secCode, "111", "Ann Example", 2500, 1),
				offsetTestEntry(tc.secCode, "222", tc.name, 1000, 2),
			}
			file := throughNacha(t, offsetTestFile(t, tc.secCode, nil, entries...))
			applyOffset(t, file, testOffset("999"))
			requireOffsetTestFile(t, file, 58380308, 3500, 3500,
				offsetTestLine{CheckingDebit, "111", 2500, "121042880000001"},
				offsetTestLine{CheckingDebit, "222", 1000, "121042880000002"},
				offsetTestLine{CheckingCredit, "999", 3500, "121042880000003"},
			)
		})
	}
}

// Without WithOffset an offset that was read is an entry like any other.
func TestOffset__KeptWithoutWithOffset(t *testing.T) {
	for _, secCode := range []string{PPD, CTX} {
		t.Run(secCode, func(t *testing.T) {
			contents := writeFileString(t, offsetTestFile(t, secCode, testOffset("999"), offsetTestEntries(secCode)...))

			file := readOffsetTestFile(t, contents, nil)
			applyOffset(t, file, nil)
			require.Equal(t, contents, writeFileString(t, file))
			require.Equal(t, contents, writeFileString(t, throughJSON(t, file)))
		})
	}
}

func TestOffset__AddendaAfterRead(t *testing.T) {
	original := offsetTestFile(t, PPD, testOffset("999"), offsetTestEntries(PPD)...)
	addenda := NewAddenda05()
	addenda.PaymentRelatedInformation = "offset note"
	offset := original.Batches[0].GetEntries()[2]
	offset.AddAddenda05(addenda)
	offset.AddendaRecordIndicator = 1
	applyOffset(t, original, testOffset("999"))
	contents := writeFileString(t, original)

	for name, opts := range map[string]*ValidateOpts{
		"default":         nil,
		"preserve spaces": {PreserveSpaces: true}, // the account number keeps its padding too
	} {
		t.Run(name, func(t *testing.T) {
			file := readOffsetTestFile(t, contents, opts)
			applyOffset(t, file, testOffset("999"))
			require.Equal(t, contents, writeFileString(t, file))

			file = readOffsetTestFile(t, contents, opts)
			file.Batches[0].WithOffset(testOffset("888"))
			require.ErrorContains(t, file.Batches[0].Create(), "cannot preserve addenda for a changed offset account")
			require.Len(t, file.Batches[0].GetEntries(), 3)
		})
	}
}

// Reading a CTX offset with addenda from JSON adds the count, which gives the name "0001OFFSET". It must
// still be found. Its replacement has no count, so the batch is refused, as it is without JSON.
func TestOffset__CTXAddendaFromJSON(t *testing.T) {
	file := offsetTestFile(t, CTX, testOffset("999"), offsetTestEntries(CTX)...)
	addenda := NewAddenda05()
	addenda.PaymentRelatedInformation = "offset note"
	offset := file.Batches[0].GetEntries()[2]
	offset.AddAddenda05(addenda)
	offset.AddendaRecordIndicator = 1

	bs, err := json.Marshal(file)
	require.NoError(t, err)
	got, err := FileFromJSON(bs)
	require.ErrorContains(t, err, "AddendaCount")
	require.Len(t, got.Batches, 1)
	require.Len(t, got.Batches[0].GetEntries(), 3)
	require.Equal(t, 3500, got.Batches[0].GetControl().TotalDebitEntryDollarAmount)
	require.Equal(t, 3500, got.Batches[0].GetControl().TotalCreditEntryDollarAmount)
}

// Other CTX receivers still get their Number of Addenda Records when JSON leaves it out.
func TestOffset__CTXReceiverWithAddendaFromJSON(t *testing.T) {
	cases := []struct{ name, expected string }{
		{"Offset", "0001Offset            "},
		{"The Offset", "0001The Offset        "},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			entry := offsetTestEntry(CTX, "111", tc.name, 2500, 1)
			addenda := NewAddenda05()
			addenda.PaymentRelatedInformation = "invoice 1"
			entry.AddAddenda05(addenda)
			entry.SetCATXAddendaRecords(1)
			file := offsetTestFile(t, CTX, nil, entry)

			entry.IndividualName = tc.name
			got := throughJSON(t, file)
			require.Equal(t, tc.expected, got.Batches[0].GetEntries()[0].IndividualName)
		})
	}
}
