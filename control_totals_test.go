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
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/moov-io/base"
	"github.com/stretchr/testify/require"
)

// handComputedFile is a file whose control records were added up by hand. None of the
// numbers come from this package.
//
//	batch 1, PPD mixed:  credit 10.01, debits 25.50 + 3.99 = 29.49
//	  hash  23138010 + 12104288 + 23138010              =  58380308
//	batch 2, CCD credits: 100000.07 + 0.01 = 100000.08, one addenda record
//	  hash  12104288 + 23138010                         =  35242298
//	batch 3, PPD mixed:  debit 5.00, same header fields as batch 1
//	  hash  12104288                                    =  12104288
//
//	file: debits  29.49 + 5.00      = 34.49
//	      credits 10.01 + 100000.08 = 100010.09
//	      hash    58380308 + 35242298 + 12104288 = 105726894
//	      entry and addenda records 3 + 3 + 1 = 7
//	      lines 2 (file) + 6 (batches) + 7 = 15, so 2 blocks and 5 lines of padding
//
// Each line has 94 characters, and some end with spaces. Don't let an editor remove them.
const handComputedFile = `101 231380104 1210428822612150000A094101Federal Reserve Bank   My Bank Name                   
5200ACME Corporation                    121042882 PPDPAYROLL         261215   1121042880000001
6222313801041111111111       0000001001ID-1           Alice Example           0121042880000001
6271210428822222222222       0000002550ID-2           Bob Example             0121042880000002
6372313801043333333333       0000000399ID-3           Carol Example           0121042880000003
82000000030058380308000000002949000000001001121042882                          121042880000001
5220ACME Corporation                    121042882 CCDVENDOR PAY      261215   1121042880000002
6321210428824444444444       0010000007ID-4           Delta Example Inc       1121042880000004
705Invoice 1001                                                                    00010000004
6222313801045555555555       0000000001ID-5           Echo Example LLC        0121042880000005
82200000030035242298000000000000000010000008121042882                          121042880000002
5200ACME Corporation                    121042882 PPDPAYROLL         261215   1121042880000003
6271210428826666666666       0000000500ID-6           Frank Example           0121042880000006
82000000010012104288000000000500000000000000121042882                          121042880000003
9000003000002000000070105726894000000003449000010001009                                       
9999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999
9999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999
9999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999
9999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999
9999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999
`

func readHandComputedFile(t *testing.T) *File {
	t.Helper()
	for i, line := range strings.Split(strings.TrimSuffix(handComputedFile, "\n"), "\n") {
		require.Len(t, line, 94, "line %d of handComputedFile, were trailing spaces removed?", i+1)
	}
	file, err := NewReader(strings.NewReader(handComputedFile)).Read()
	require.NoError(t, err)
	require.NoError(t, file.Validate())
	return &file
}

func writeFileString(t *testing.T, file *File) string {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, NewWriter(&buf).Write(file))
	return buf.String()
}

// moneyLine is what must survive when entries are moved between batches and files.
type moneyLine struct {
	trace, rdfi, account string
	side                 string // "C" or "D"
	amount, addenda      int
}

type moneyTally struct {
	entries       map[moneyLine]int
	count         int // entries
	records       int // entries and addenda
	debit, credit int
	hash          int
}

// tallyMoney adds up the entries of the files. It only reads entry fields, so it doesn't depend
// on the control records or on how the package calculates them. It also checks that the control
// records of each file agree.
func tallyMoney(t *testing.T, files ...*File) moneyTally {
	t.Helper()

	total := moneyTally{entries: make(map[moneyLine]int)}
	for _, file := range files {
		var sum moneyTally
		add := func(code, amount, addenda int, trace, rdfi, account string) {
			line := moneyLine{trace: trace, rdfi: rdfi, account: strings.TrimSpace(account), amount: amount, addenda: addenda}
			// Transaction codes ending in 1-4 are credits, 5-9 are debits.
			if digit := code % 10; digit >= 1 && digit <= 4 {
				line.side = "C"
				sum.credit += amount
			} else {
				line.side = "D"
				sum.debit += amount
			}
			total.entries[line]++
			sum.count++
			sum.records += 1 + addenda

			var routing int
			_, err := fmt.Sscanf(rdfi, "%8d", &routing)
			require.NoError(t, err)
			sum.hash += routing
		}
		for _, b := range file.Batches {
			for _, e := range b.GetEntries() {
				add(e.TransactionCode, e.Amount, e.addendaCount(), e.TraceNumber, e.RDFIIdentification, e.DFIAccountNumber)
			}
		}
		for _, b := range file.IATBatches {
			for _, e := range b.Entries {
				add(e.TransactionCode, e.Amount, e.addendaCount(), e.TraceNumber, e.RDFIIdentification, e.DFIAccountNumber)
			}
		}

		require.Equal(t, sum.records, file.Control.EntryAddendaCount)
		require.Equal(t, sum.debit, file.Control.TotalDebitEntryDollarAmountInFile)
		require.Equal(t, sum.credit, file.Control.TotalCreditEntryDollarAmountInFile)
		require.Equal(t, sum.hash%10_000_000_000, file.Control.EntryHash)

		total.count += sum.count
		total.records += sum.records
		total.debit += sum.debit
		total.credit += sum.credit
		total.hash += sum.hash
	}
	return total
}

func TestControlTotals_HandComputed(t *testing.T) {
	file := readHandComputedFile(t)

	// Rebuild every control record. The output must be the same text, padding included.
	for _, b := range file.Batches {
		b.SetControl(NewBatchControl())
		require.NoError(t, b.Create())
	}
	file.Control = NewFileControl()
	require.NoError(t, file.Create())
	require.Equal(t, handComputedFile, writeFileString(t, file))

	got := tallyMoney(t, file)
	require.Equal(t, 6, got.count)
	require.Equal(t, 7, got.records)
	require.Equal(t, 3449, got.debit)
	require.Equal(t, 10001009, got.credit)
	require.Equal(t, 105726894, got.hash)
}

func TestControlTotals_HandComputedOffset(t *testing.T) {
	file := readHandComputedFile(t)

	batch, ok := file.Batches[0].(*BatchPPD)
	require.True(t, ok)
	batch.WithOffset(&Offset{
		RoutingNumber: "121042882",
		AccountNumber: "7777777777",
		AccountType:   OffsetChecking,
		Description:   "OF",
	})

	// Creating the batch again must replace the offsets, not add to them.
	for i := 0; i < 2; i++ {
		require.NoError(t, batch.Create())
		require.NoError(t, file.Create())
		require.NoError(t, file.Validate())

		// The credit of 10.01 gets a debit offset and the debits of 29.49 get a credit offset.
		// Both sides are then 10.01 + 29.49 = 39.50.
		bc := batch.GetControl()
		require.Equal(t, 3950, bc.TotalDebitEntryDollarAmount)
		require.Equal(t, 3950, bc.TotalCreditEntryDollarAmount)
		require.Equal(t, 5, bc.EntryAddendaCount)
		require.Equal(t, 82588884, bc.EntryHash) // 58380308 + 12104288 + 12104288

		// File: debits 39.50 + 5.00, credits 39.50 + 100000.08, hash 105726894 + 24208576.
		// 17 lines still fit in 2 blocks.
		require.Equal(t, 4450, file.Control.TotalDebitEntryDollarAmountInFile)
		require.Equal(t, 10003958, file.Control.TotalCreditEntryDollarAmountInFile)
		require.Equal(t, 9, file.Control.EntryAddendaCount)
		require.Equal(t, 129935470, file.Control.EntryHash)
		require.Equal(t, 2, file.Control.BlockCount)
	}
}

// The entry hash keeps the 10 rightmost digits. 433 entries for 23138010 add up to 10018758330,
// which is one digit too long. The hash must wrap the same way in one batch, across batches and
// after a merge.
func TestControlTotals_EntryHashOver10Digits(t *testing.T) {
	newFile := func(t *testing.T, entriesPerBatch ...int) *File {
		t.Helper()
		file := NewFile()
		file.SetHeader(mockFileHeader())
		seq := 0
		for _, n := range entriesPerBatch {
			bh := mockBatchPPDHeader()
			bh.CompanyEntryDescription = fmt.Sprintf("RUN %d", seq) // keep the batches apart
			b := NewBatchPPD(bh)
			for i := 0; i < n; i++ {
				seq++
				e := mockPPDEntryDetail()
				e.SetRDFI("231380104")
				e.Amount = 1
				e.SetTraceNumber(bh.ODFIIdentification, seq)
				b.AddEntry(e)
			}
			require.NoError(t, b.Create())
			file.AddBatch(b)
		}
		require.NoError(t, file.Create())
		require.NoError(t, file.Validate())
		return file
	}

	t.Run("one batch", func(t *testing.T) {
		file := newFile(t, 433)
		require.Equal(t, 18758330, file.Batches[0].GetControl().EntryHash)
		require.Equal(t, 18758330, file.Control.EntryHash)
		require.Equal(t, "0018758330", file.Control.String()[21:31])
	})

	t.Run("two batches", func(t *testing.T) {
		file := newFile(t, 432, 1)
		require.Equal(t, 9995620320, file.Batches[0].GetControl().EntryHash) // 10018758330 - 23138010
		require.Equal(t, 23138010, file.Batches[1].GetControl().EntryHash)
		require.Equal(t, 18758330, file.Control.EntryHash)

		merged, err := MergeFiles([]*File{file})
		require.NoError(t, err)
		require.Len(t, merged, 1)
		require.Equal(t, 18758330, merged[0].Control.EntryHash)
	})
}

func TestControlTotals_Tampered(t *testing.T) {
	cases := []struct {
		name     string
		old, new string
		// a second change, for cases that need one
		old2, new2 string
		// where the change must be noticed, and the calculated and stored values in the error
		field    string
		readErr  error
		validErr error
	}{
		{
			name: "entry amount one cent higher",
			old:  "1111111111       0000001001", new: "1111111111       0000001002",
			field:   "TotalCreditEntryDollarAmount",
			readErr: NewErrBatchCalculatedControlEquality(1002, 1001),
		},
		{
			name: "debit turned into a credit",
			old:  "627121042882222222", new: "622121042882222222",
			field:   "TotalDebitEntryDollarAmount",
			readErr: NewErrBatchCalculatedControlEquality(399, 2949), // 3.99 is left
		},
		{
			name: "entry sent to another bank",
			old:  "6222313801041111111111", new: "6221210428821111111111",
			field:   "EntryHash",
			readErr: NewErrBatchCalculatedControlEquality(47346586, 58380308), // 58380308 - 23138010 + 12104288
		},
		{
			name: "addenda record removed",
			old:  "705Invoice 1001" + strings.Repeat(" ", 68) + "00010000004\n", new: "",
			field:   "EntryAddendaCount",
			readErr: NewErrBatchCalculatedControlEquality(2, 3),
		},
		{
			name: "file control debit total",
			old:  "0105726894000000003449", new: "0105726894000000003448",
			validErr: NewErrFileCalculatedControlEquality("TotalDebitEntryDollarAmountInFile", 3449, 3448),
		},
		{
			name: "file control credit total",
			old:  "000000003449000010001009", new: "000000003449000010001010",
			validErr: NewErrFileCalculatedControlEquality("TotalCreditEntryDollarAmountInFile", 10001009, 10001010),
		},
		{
			name: "file control entry hash",
			old:  "000000070105726894", new: "000000070105726895",
			validErr: NewErrFileCalculatedControlEquality("EntryHash", 105726894, 105726895),
		},
		{
			name: "file control entry and addenda count",
			old:  "000000070105726894", new: "000000080105726894",
			validErr: NewErrFileCalculatedControlEquality("EntryAddendaCount", 7, 8),
		},
		{
			name: "file control batch count",
			old:  "9000003000002", new: "9000004000002",
			validErr: NewErrFileCalculatedControlEquality("BatchCount", 3, 4),
		},
		{
			// The batch balances again after changing the entry and its control, the file doesn't.
			name: "entry amount and batch control together",
			old:  "0000000500ID-6", new: "0000000600ID-6",
			old2: "0012104288000000000500", new2: "0012104288000000000600",
			validErr: NewErrFileCalculatedControlEquality("TotalDebitEntryDollarAmountInFile", 3549, 3449),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, 1, strings.Count(handComputedFile, tc.old))
			contents := strings.Replace(handComputedFile, tc.old, tc.new, 1)
			if tc.old2 != "" {
				require.Equal(t, 1, strings.Count(contents, tc.old2))
				contents = strings.Replace(contents, tc.old2, tc.new2, 1)
			}

			file, err := NewReader(strings.NewReader(contents)).Read()
			if tc.readErr != nil {
				// base.Has only compares error types, so take out the batch error and compare its values.
				var errs base.ErrorList
				require.ErrorAs(t, err, &errs)
				var batchErrs []BatchError
				for _, e := range errs {
					var batchErr *BatchError
					if errors.As(e, &batchErr) {
						batchErrs = append(batchErrs, *batchErr)
					}
				}
				require.Len(t, batchErrs, 1, "got %v", err)
				require.Equal(t, tc.field, batchErrs[0].FieldName)
				require.Equal(t, tc.readErr, batchErrs[0].Err)
				return
			}
			// The reader checks each batch. File totals are checked by Validate.
			require.NoError(t, err)
			require.Equal(t, tc.validErr, file.Validate())
			require.Equal(t, tc.validErr, file.ValidateTotals())
			require.ErrorIs(t, NewWriter(&bytes.Buffer{}).Write(&file), tc.validErr)
		})
	}
}

// TestMoneyConservation checks that no operation on a file creates, drops or changes an entry.
func TestMoneyConservation(t *testing.T) {
	fixture := func(name string) func(t *testing.T) *File {
		return func(t *testing.T) *File {
			t.Helper()
			file, err := readACHFilepath(filepath.Join("test", "testdata", name))
			require.NoError(t, err)
			require.NoError(t, file.Validate())
			return file
		}
	}

	files := []struct {
		name       string
		read       func(t *testing.T) *File
		entries    int // lines starting with 6
		noReversal error
	}{
		{"hand computed", readHandComputedFile, 6, nil},
		{"ppd-mixedDebitCredit.ach", fixture("ppd-mixedDebitCredit.ach"), 3, nil},
		{"two-micro-deposits.ach", fixture("two-micro-deposits.ach"), 6, nil},
		{"web-debit.ach", fixture("web-debit.ach"), 6, nil},
		{"flattenBatchesMultipleBatchHeaders.ach", fixture("flattenBatchesMultipleBatchHeaders.ach"), 12, nil},
		{"flattenBatchesTraceNumberCollision.ach", fixture("flattenBatchesTraceNumberCollision.ach"), 15, nil},
		{"iat-mixedDebitCredit.ach", fixture("iat-mixedDebitCredit.ach"), 2, ErrReversingIATBatches},
		{"flattenIATBatchesMultipleBatchHeaders.ach", fixture("flattenIATBatchesMultipleBatchHeaders.ach"), 12, ErrReversingIATBatches},
		{"20180716-IAT-A17-A18.ach", fixture("20180716-IAT-A17-A18.ach"), 2, ErrReversingIATBatches},
	}

	operations := []struct {
		name string
		run  func(t *testing.T, file *File) []*File
	}{
		{"write and read", func(t *testing.T, file *File) []*File {
			out, err := NewReader(strings.NewReader(writeFileString(t, file))).Read()
			require.NoError(t, err)
			return []*File{&out}
		}},
		{"JSON round trip", func(t *testing.T, file *File) []*File {
			bs, err := json.Marshal(file)
			require.NoError(t, err)
			out, err := FileFromJSON(bs)
			require.NoError(t, err)
			return []*File{out}
		}},
		{"flatten", func(t *testing.T, file *File) []*File {
			out, err := file.FlattenBatches()
			require.NoError(t, err)
			return []*File{out}
		}},
		{"segment", func(t *testing.T, file *File) []*File {
			credits, debits, err := file.SegmentFile(nil)
			require.NoError(t, err)
			require.Zero(t, credits.Control.TotalDebitEntryDollarAmountInFile)
			require.Zero(t, debits.Control.TotalCreditEntryDollarAmountInFile)
			return []*File{credits, debits}
		}},
		{"merge", func(t *testing.T, file *File) []*File {
			out, err := MergeFiles([]*File{file})
			require.NoError(t, err)
			require.Len(t, out, 1)
			return out
		}},
		{"merge into files of one entry", func(t *testing.T, file *File) []*File {
			// No file has room for a second entry, so each entry gets its own file. 5 lines are the
			// file header and control, the batch header and control, and the entry. An entry is never
			// split from its addenda records, so a file with some is longer than the limit.
			entries := tallyMoney(t, file).count
			out, err := MergeFilesWith([]*File{file}, Conditions{MaxLines: 5})
			require.NoError(t, err)
			require.Len(t, out, entries)
			for i := range out {
				sum := tallyMoney(t, out[i])
				require.Equal(t, 1, sum.count)
				require.Equal(t, 4+sum.records, lineCount(out[i]))
			}
			return out
		}},
		{"reverse twice", func(t *testing.T, file *File) []*File {
			before := tallyMoney(t, file)
			require.NoError(t, file.Reversal(time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)))

			// One reversal swaps the two sides and keeps the rest.
			reversed := tallyMoney(t, file)
			require.Equal(t, before.debit, reversed.credit)
			require.Equal(t, before.credit, reversed.debit)
			require.Equal(t, before.count, reversed.count)
			require.Equal(t, before.records, reversed.records)
			require.Equal(t, before.hash, reversed.hash)
			for line, n := range before.entries {
				line.side = map[string]string{"C": "D", "D": "C"}[line.side]
				require.Equal(t, n, reversed.entries[line], "%+v", line)
			}

			require.NoError(t, file.Reversal(time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)))
			return []*File{file}
		}},
	}

	for _, f := range files {
		for _, op := range operations {
			t.Run(f.name+"/"+op.name, func(t *testing.T) {
				file := f.read(t)
				if op.name == "reverse twice" && f.noReversal != nil {
					require.ErrorIs(t, file.Reversal(time.Now()), f.noReversal)
					return
				}
				want := tallyMoney(t, f.read(t))
				require.Equal(t, f.entries, want.count)

				out := op.run(t, file)
				for i := range out {
					if len(out[i].Batches)+len(out[i].IATBatches) > 0 {
						require.NoError(t, out[i].Validate())
					}
				}
				require.Equal(t, want, tallyMoney(t, out...))
			})
		}
	}
}

// Merging several files into one must add up to the same money as the files did on their own.
func TestMoneyConservation_MergeFiles(t *testing.T) {
	read := func(t *testing.T) []*File {
		t.Helper()
		var files []*File
		for _, name := range []string{"ppd-mixedDebitCredit.ach", "flattenBatchesMultipleBatchHeaders.ach", "web-debit.ach"} {
			file, err := readACHFilepath(filepath.Join("test", "testdata", name))
			require.NoError(t, err)
			files = append(files, file)
		}
		return append(files, readHandComputedFile(t))
	}
	want := tallyMoney(t, read(t)...)
	require.Equal(t, 3+12+6+6, want.count)

	for _, conditions := range []Conditions{
		{},
		{MaxLines: 10},
		{MaxDollarAmount: 200000000}, // the largest entry
		{MaxLines: 12, MaxDollarAmount: 200000000},
	} {
		t.Run(fmt.Sprintf("%+v", conditions), func(t *testing.T) {
			out, err := MergeFilesWith(read(t), conditions)
			require.NoError(t, err)
			require.NotEmpty(t, out)
			require.Equal(t, want, tallyMoney(t, out...))

			for _, file := range out {
				require.NoError(t, file.Validate())
				if conditions.MaxLines > 0 {
					require.LessOrEqual(t, lineCount(file), conditions.MaxLines)
				}
				if limit := int(conditions.MaxDollarAmount); limit > 0 {
					require.LessOrEqual(t, file.Control.TotalDebitEntryDollarAmountInFile, limit)
					require.LessOrEqual(t, file.Control.TotalCreditEntryDollarAmountInFile, limit)
				}
			}
		})
	}
}

// Segmenting and reversing a file look at each transaction code. A code they don't know would be
// left out of both segments, or not be reversed, without an error.
func TestMoneyConservation_TransactionCodes(t *testing.T) {
	// LoanPrenoteCredit and LoanZeroDollarRemittanceCredit have no debit code, so they are not listed.
	pairs := []struct{ credit, debit int }{
		{21, 26}, {22, 27}, {23, 28}, {24, 29}, // checking
		{31, 36}, {32, 37}, {33, 38}, {34, 39}, // savings
		{41, 46}, {42, 47}, {43, 48}, {44, 49}, // general ledger
		{51, 56}, {52, 55}, // loan
	}
	// Give every entry an amount, also prenotes and zero-dollar entries, so that a lost one shows up.
	opts := &ValidateOpts{AllowInvalidAmounts: true}

	newFile := func(t *testing.T, credit, debit int) *File {
		t.Helper()
		bh := mockBatchCCDHeader()
		bh.ServiceClassCode = MixedDebitsAndCredits
		b := NewBatchCCD(bh)
		for i, code := range []int{credit, debit} {
			e := mockCCDEntryDetail()
			e.TransactionCode = code
			e.Amount = 100 + i // credit of 1.00, debit of 1.01
			e.SetTraceNumber(bh.ODFIIdentification, i+1)
			b.AddEntry(e)
		}
		b.SetValidation(opts)
		require.NoError(t, b.Create())

		file := NewFile()
		file.SetHeader(mockFileHeader())
		file.SetValidation(opts)
		file.AddBatch(b)
		require.NoError(t, file.Create())
		require.NoError(t, file.Validate())
		return file
	}

	for _, pair := range pairs {
		t.Run(fmt.Sprintf("segment %d and %d", pair.credit, pair.debit), func(t *testing.T) {
			credits, debits, err := newFile(t, pair.credit, pair.debit).SegmentFile(nil)
			require.NoError(t, err)
			require.Equal(t, 100, credits.Control.TotalCreditEntryDollarAmountInFile)
			require.Equal(t, 0, credits.Control.TotalDebitEntryDollarAmountInFile)
			require.Equal(t, 0, debits.Control.TotalCreditEntryDollarAmountInFile)
			require.Equal(t, 101, debits.Control.TotalDebitEntryDollarAmountInFile)
		})

		t.Run(fmt.Sprintf("reverse %d and %d", pair.credit, pair.debit), func(t *testing.T) {
			file := newFile(t, pair.credit, pair.debit)
			require.NoError(t, file.Reversal(time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)))
			require.NoError(t, file.Validate())

			entries := file.Batches[0].GetEntries()
			require.Len(t, entries, 2)
			require.Equal(t, pair.debit, entries[0].TransactionCode)
			require.Equal(t, pair.credit, entries[1].TransactionCode)
			require.Equal(t, 101, file.Control.TotalCreditEntryDollarAmountInFile)
			require.Equal(t, 100, file.Control.TotalDebitEntryDollarAmountInFile)
		})
	}
}
