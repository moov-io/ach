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
	"crypto/rand"
	"fmt"
	"math/big"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/igrmk/treemap/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func lineCount(f *File) int {
	lines := 2 // FileHeader, FileControl
	for i := range f.Batches {
		lines += 2 // BatchHeader, BatchControl
		entries := f.Batches[i].GetEntries()
		for j := range entries {
			lines++
			if entries[j].Addenda02 != nil {
				lines++
			}
			lines += len(entries[j].Addenda05)
			if entries[j].Addenda98 != nil {
				lines++
			}
			if entries[j].Addenda98Refused != nil {
				lines++
			}
			if entries[j].Addenda99 != nil {
				lines++
			}
			if entries[j].Addenda99Dishonored != nil {
				lines++
			}
			if entries[j].Addenda99Contested != nil {
				lines++
			}
		}
	}
	for i := range f.IATBatches {
		lines += 2 // IATBatchHeader, BatchControl
		for j := range f.IATBatches[i].Entries {
			lines++
			if f.IATBatches[i].Entries[j].Addenda10 != nil {
				lines++
			}
			if f.IATBatches[i].Entries[j].Addenda11 != nil {
				lines++
			}
			if f.IATBatches[i].Entries[j].Addenda12 != nil {
				lines++
			}
			if f.IATBatches[i].Entries[j].Addenda13 != nil {
				lines++
			}
			if f.IATBatches[i].Entries[j].Addenda14 != nil {
				lines++
			}
			if f.IATBatches[i].Entries[j].Addenda15 != nil {
				lines++
			}
			if f.IATBatches[i].Entries[j].Addenda16 != nil {
				lines++
			}

			lines += len(f.IATBatches[i].Entries[j].Addenda17)
			lines += len(f.IATBatches[i].Entries[j].Addenda18)

			if f.IATBatches[i].Entries[j].Addenda98 != nil {
				lines++
			}
			if f.IATBatches[i].Entries[j].Addenda99 != nil {
				lines++
			}
		}
	}
	return lines
}

func filesAreEqual(f1, f2 *File) error {
	// File Header
	if f1.Header.ImmediateOrigin != f2.Header.ImmediateOrigin {
		return fmt.Errorf("f1.Header.ImmediateOrigin=%s vs f2.Header.ImmediateOrigin=%s", f1.Header.ImmediateOrigin, f2.Header.ImmediateOrigin)
	}
	if f1.Header.ImmediateDestination != f2.Header.ImmediateDestination {
		return fmt.Errorf("f1.Header.ImmediateDestination=%s vs f2.Header.ImmediateDestination=%s", f1.Header.ImmediateDestination, f2.Header.ImmediateDestination)
	}

	// Batches
	if len(f1.Batches) != len(f2.Batches) {
		return fmt.Errorf("len(f1.Batches)=%d vs len(f2.Batches)=%d", len(f1.Batches), len(f2.Batches))
	}
	for i := range f1.Batches {
		for j := range f2.Batches {
			if f1.Batches[i].Equal(f2.Batches[j]) {
				goto next
			}
		}
		return fmt.Errorf("unable to find batch in f2: %v", f1.Batches[i])
	next:
		// check the next batch
	}

	// IATBatches
	if len(f1.IATBatches) != len(f2.IATBatches) {
		return fmt.Errorf("len(f1.IATBatches)=%d vs len(f2.IATBatches)=%d", len(f1.IATBatches), len(f2.IATBatches))
	}

	// File Control
	if f1.Control.EntryAddendaCount != f2.Control.EntryAddendaCount {
		return fmt.Errorf("f1.Control.EntryAddendaCount=%d vs f2.Control.EntryAddendaCount=%d", f1.Control.EntryAddendaCount, f2.Control.EntryAddendaCount)
	}
	if f1.Control.TotalDebitEntryDollarAmountInFile != f2.Control.TotalDebitEntryDollarAmountInFile {
		return fmt.Errorf("f1.Control.TotalDebitEntryDollarAmountInFile=%d vs f2.Control.TotalDebitEntryDollarAmountInFile=%d", f1.Control.TotalDebitEntryDollarAmountInFile, f2.Control.TotalDebitEntryDollarAmountInFile)
	}
	if f1.Control.TotalCreditEntryDollarAmountInFile != f2.Control.TotalCreditEntryDollarAmountInFile {
		return fmt.Errorf("f1.Control.TotalCreditEntryDollarAmountInFile=%d vs f2.Control.TotalCreditEntryDollarAmountInFile=%d", f1.Control.TotalCreditEntryDollarAmountInFile, f2.Control.TotalCreditEntryDollarAmountInFile)
	}

	return nil
}

func TestMergeFiles__filesAreEqual(t *testing.T) {
	file, err := readACHFilepath(filepath.Join("test", "testdata", "ppd-debit.ach"))
	require.NoError(t, err)

	// compare a file against itself
	err = filesAreEqual(file, file)
	require.NoError(t, err)

	// break the equality
	f2 := *file
	f2.Header.ImmediateOrigin = "12"
	err = filesAreEqual(file, &f2)
	require.Error(t, err)
}

func TestMergeFiles__identity(t *testing.T) {
	file, err := readACHFilepath(filepath.Join("test", "testdata", "ppd-debit.ach"))
	require.NoError(t, err)

	out, err := MergeFiles([]*File{file})
	require.NoError(t, err)
	require.Len(t, out, 1)

	err = filesAreEqual(file, out[0])
	require.NoError(t, err)

	for _, f := range out {
		require.NoError(t, f.Validate())
	}

	t.Run("multiple", func(t *testing.T) {
		out, err := MergeFiles([]*File{file, file, file, file})
		require.NoError(t, err)
		require.Len(t, out, 1)

		for i := range out[0].Batches {
			entries := out[0].Batches[i].GetEntries()
			require.Len(t, entries, 1)
		}
		for i := range out {
			require.NoError(t, out[i].Create())
			require.NoError(t, out[i].Validate())
		}
	})
}

func TestMergeFiles__together(t *testing.T) {
	f1, err := readACHFilepath(filepath.Join("test", "testdata", "ppd-debit.ach"))
	require.NoError(t, err)

	f2, err := readACHFilepath(filepath.Join("test", "testdata", "web-debit.ach"))
	require.NoError(t, err)

	f2.Header = f1.Header // replace Header so they're merged into one file

	if len(f1.Batches) != 1 || len(f2.Batches) != 3 {
		t.Errorf("did batch counts change? f1:%d f2:%d", len(f1.Batches), len(f2.Batches))
	}

	out, err := MergeFiles([]*File{f1, f2})
	require.NoError(t, err)

	if len(out) != 1 {
		t.Errorf("got %d merged ACH files", len(out))
	}
	if len(out[0].Batches) != 4 {
		t.Errorf("got %d batches", len(out[0].Batches))
	}

	for _, f := range out {
		require.NoError(t, f.Validate())
	}
}

func TestMergeFiles__apart(t *testing.T) {
	f1, err := readACHFilepath(filepath.Join("test", "testdata", "ppd-debit.ach"))
	require.NoError(t, err)

	f2, err := readACHFilepath(filepath.Join("test", "testdata", "web-debit.ach"))
	require.NoError(t, err)

	out, err := MergeFiles([]*File{f1, f2})
	require.NoError(t, err)

	if len(out) != 2 {
		t.Errorf("got %d merged ACH files", len(out))
	}
	if len(out[0].Batches) != 1 {
		t.Errorf("got %d batches", len(out[0].Batches))
	}
	if len(out[1].Batches) != 3 {
		t.Errorf("got %d batches", len(out[1].Batches))
	}

	for _, f := range out {
		require.NoError(t, f.Validate())
	}
}

func BenchmarkLineCount(b *testing.B) {
	newACHFile := func() *File {
		// Nacha files have a max of 10,000 lines and a batch is
		// a header, entries, and control.
		batches, err := rand.Int(rand.Reader, big.NewInt(3000))
		if err != nil {
			b.Fatal(err)
		}

		file := NewFile()
		file.SetHeader(mockFileHeader())
		file.Control = mockFileControl()

		for i := 0; i < int(batches.Int64()+1); i++ {
			file.AddBatch(mockBatchPPD(b))
		}
		if err := file.Create(); err != nil {
			b.Fatal(err)
		}
		return file
	}

	for i := 0; i < b.N; i++ {
		b.StopTimer() // pause timer so we can init our ACH file
		file := newACHFile()
		b.StartTimer() // resume benchmark

		// Count lines in our file
		lineCount(file)
	}
}

func TestMergeFiles__lineCount(t *testing.T) {
	file, err := readACHFilepath(filepath.Join("test", "testdata", "ppd-debit.ach"))
	require.NoError(t, err)
	require.NoError(t, file.Create())

	if n := lineCount(file); n != 5 {
		// We've optimized small file line counts to bypass writing out the file
		// into plain text as it's costly.
		t.Errorf("did we change optimizations? n=%d", n)
	}

	// Add 100 batches to file and get a real line count
	populateFileWithMockBatches(t, 100, file)

	require.NoError(t, file.Create())

	if n := lineCount(file); n != 305 {
		t.Errorf("unexpected line count of %d", n)
	}

	// Remove BatchCount and still properly count lines
	file.Control.BatchCount = 0
	if n := lineCount(file); n != 305 {
		t.Errorf("unexpected error n=%d", n)
	}

	// Ensure merge won't create files over the line limit
	f2, err := readACHFilepath(filepath.Join("test", "testdata", "web-debit.ach"))
	require.NoError(t, err)
	f2.Header = file.Header // replace Header so they're merged into one file
	require.NoError(t, f2.Create())

	output, err := MergeFilesWith([]*File{file, f2}, Conditions{
		MaxLines: 100,
	})
	require.NoError(t, err)
	require.Len(t, output, 2)
	require.Equal(t, 100, lineCount(output[0]))
	require.Equal(t, 23, lineCount(output[1]))
}

// TestMergeFiles__splitFiles generates a file over the 10k line limit and attempts to merge
// another file into it only to come away with two files after merging.
func TestMergeFiles__splitFiles(t *testing.T) {
	file, err := readACHFilepath(filepath.Join("test", "testdata", "ppd-debit.ach"))
	require.NoError(t, err)

	file.Control = NewFileControl()
	require.NoError(t, file.Create())

	if len(file.Batches) != 1 {
		t.Fatalf("unexpected batch count of %d", len(file.Batches))
	}

	// Add a bunch of batches so it's over the line limit
	// somewhere between 3-4k Batches exceed the 10k line limit
	populateFileWithMockBatches(t, 4000, file)

	require.NoError(t, file.Create())

	// Read another file to merge
	f2, err := readACHFilepath(filepath.Join("test", "testdata", "web-debit.ach"))
	require.NoError(t, err)

	f2.Header = file.Header // replace Header so they're merged into one file
	require.NoError(t, f2.Create())

	// read a third file
	f3, err := readACHFilepath(filepath.Join("test", "testdata", "return-WEB.ach"))
	require.NoError(t, err)

	f3.Header = file.Header // replace Header so they're merged into one file
	require.NoError(t, f3.Create())

	traceNumbersBefore := countTraceNumbers(file, f2, f3)

	out, err := MergeFiles([]*File{file, f2, f3})
	if err != nil || len(out) != 1 {
		t.Fatalf("got %d files, error=%v", len(out), err)
	}
	require.Len(t, out[0].Batches, 7)

	traceNumbersAfter := countTraceNumbers(out...)
	if traceNumbersBefore != traceNumbersAfter {
		t.Fatalf("found %d of %d trace numbers", traceNumbersBefore, traceNumbersAfter)
	}

	for _, f := range out {
		if err := f.Validate(); err != nil {
			t.Fatalf("invalid file: %v", err)
		}

		min, err := f.FlattenBatches()
		require.NoError(t, err)
		require.NoError(t, min.Validate())
	}
}

func TestMergeFiles__dollarAmount(t *testing.T) {
	file, err := readACHFilepath(filepath.Join("test", "testdata", "ppd-debit.ach"))
	require.NoError(t, err)
	require.NoError(t, file.Create())

	if n := lineCount(file); n != 5 {
		// We've optimized small file line counts to bypass writing out the file
		// into plain text as it's costly.
		t.Errorf("did we change optimizations? n=%d", n)
	}

	// Add 100 batches to file and get a real line count
	populateFileWithMockBatches(t, 100, file)

	// Verify our file's contents
	require.NoError(t, file.Create())
	require.Equal(t, 305, lineCount(file))
	require.Equal(t, 101, countTraceNumbers(file))

	mergedFiles, err := MergeFilesWith([]*File{file}, Conditions{
		MaxDollarAmount: 1000000, // $10,000.00
	})
	require.NoError(t, err)
	require.Len(t, mergedFiles, 101)
	require.Equal(t, 101, countTraceNumbers(mergedFiles...))

	for i := range mergedFiles {
		// With our static cases each file has one Batch
		require.Len(t, mergedFiles[i].Batches, 1)

		entryCount := len(mergedFiles[i].Batches[0].GetEntries())
		require.Equal(t, 1, entryCount)
	}
}

func TestMergeFiles__dollarAmount2(t *testing.T) {
	file, err := readACHFilepath(filepath.Join("test", "testdata", "ppd-debit.ach"))
	require.NoError(t, err)
	require.NoError(t, file.Create())

	if n := lineCount(file); n != 5 {
		// We've optimized small file line counts to bypass writing out the file
		// into plain text as it's costly.
		t.Errorf("did we change optimizations? n=%d", n)
	}

	// Add 100 batches to file and get a real line count
	populateFileWithMockBatches(t, 100, file)

	// Verify our file's contents
	require.NoError(t, file.Create())
	require.Equal(t, 305, lineCount(file))
	require.Equal(t, 101, countTraceNumbers(file))

	mergedFiles, err := MergeFilesWith([]*File{file}, Conditions{
		MaxDollarAmount: 33_000_000_00,
	})
	require.NoError(t, err)
	require.Len(t, mergedFiles, 4)
	require.Equal(t, 101, countTraceNumbers(mergedFiles...))

	require.Len(t, mergedFiles[0].Batches, 2)
	require.Len(t, mergedFiles[1].Batches, 1)
	require.Len(t, mergedFiles[2].Batches, 1)
	require.Len(t, mergedFiles[3].Batches, 1)

	entryCount := len(mergedFiles[0].Batches[0].GetEntries())
	require.Equal(t, 1, entryCount)
	entryCount = len(mergedFiles[0].Batches[1].GetEntries())
	require.Equal(t, 32, entryCount)

	entryCount = len(mergedFiles[1].Batches[0].GetEntries())
	require.Equal(t, 33, entryCount)

	entryCount = len(mergedFiles[2].Batches[0].GetEntries())
	require.Equal(t, 33, entryCount)

	entryCount = len(mergedFiles[3].Batches[0].GetEntries())
	require.Equal(t, 2, entryCount)
}

func countTraceNumbers(files ...*File) int {
	var total int
	for f := range files {
		for b := range files[f].Batches {
			total += len(files[f].Batches[b].GetEntries())
		}
	}
	return total
}

func TestMergeFiles__invalid(t *testing.T) {
	f1, err := readACHFilepath(filepath.Join("test", "testdata", "ppd-debit.ach"))
	if err != nil {
		t.Fatal(err)
	}
	f1.Header.ImmediateOrigin = "0000000000" // make file invalid

	f2, err := readACHFilepath(filepath.Join("test", "testdata", "web-debit.ach"))
	if err != nil {
		t.Fatal(err)
	}
	f2.Header = f1.Header

	out, err := MergeFiles([]*File{f1, f2})
	if len(out) != 0 || err == nil {
		t.Errorf("expected error: len(out)=%d error=%v", len(out), err)
	}
}

func TestMerge_SameBatchAndTrace(t *testing.T) {
	f1, err := readACHFilepath(filepath.Join("test", "testdata", "ppd-debit.ach"))
	require.NoError(t, err)

	f2, err := readACHFilepath(filepath.Join("test", "testdata", "ppd-debit.ach"))
	require.NoError(t, err)
	f2.Batches[0].GetEntries()[0].IndividualName = "Other Guy"

	merged, err := MergeFiles([]*File{f1, f2})
	require.NoError(t, err)
	require.Len(t, merged, 1)
	require.Len(t, merged[0].Batches, 2)

	found := make(map[string]int)
	for i := range merged[0].Batches {
		b := merged[0].Batches[i]

		entries := b.GetEntries()
		for m := range entries {
			found[entries[m].IndividualName] += 1
		}
	}
	require.Len(t, found, 2)
	require.Equal(t, 1, found["Receiver Account Name "])
	require.Equal(t, 1, found["Other Guy"])
}

func populateFileWithMockBatches(t testing.TB, numBatches int, file *File) {
	lastBatchIdx := len(file.Batches) - 1
	var startSeq = file.Batches[lastBatchIdx].GetHeader().BatchNumber + 1
	var entryDetail = file.Batches[0].GetEntries()[0]

	for i := startSeq; i < (numBatches + startSeq); i++ {
		header := mockBatchHeader()
		header.StandardEntryClassCode = "PPD"
		header.ServiceClassCode = 225
		header.CompanyName = "Example Company"
		header.CompanyIdentification = "132465"
		header.CompanyEntryDescription = "Example Description"
		header.ODFIIdentification = "12104288"
		batch, err := NewBatch(header)
		if err != nil {
			t.Fatal(err)
		}

		ed := *entryDetail
		n, _ := strconv.Atoi(ed.TraceNumber)
		ed.TraceNumber = strconv.Itoa(n + i + 1e5)
		batch.AddEntry(&ed)

		batch.GetHeader().BatchNumber = i
		batch.GetControl().BatchNumber = i

		if err := batch.Create(); err != nil {
			t.Fatal(err)
		}

		file.AddBatch(batch)
	}
}

func TestMergeFiles__ValidateOpts(t *testing.T) {
	f1, err := readACHFilepath(filepath.Join("test", "testdata", "ppd-debit.ach"))
	require.NoError(t, err)

	f1.SetValidation(&ValidateOpts{
		CustomReturnCodes: true,
	})

	f2, err := readACHFilepath(filepath.Join("test", "testdata", "web-debit.ach"))
	require.NoError(t, err)

	f2.Header = f1.Header
	f2.SetValidation(&ValidateOpts{
		AllowInvalidAmounts: true,
	})

	merged, err := MergeFiles([]*File{f1, f2})
	require.NoError(t, err)
	require.Len(t, merged, 1)

	opts := merged[0].GetValidation()
	require.False(t, opts.SkipAll)
	require.True(t, opts.CustomReturnCodes)
	require.True(t, opts.AllowInvalidAmounts)

	// verify ValidateOpts are set on batches
	b, ok := merged[0].Batches[0].(*BatchPPD)
	require.True(t, ok)
	require.NotNil(t, b.Batch.validateOpts)
	require.False(t, b.Batch.validateOpts.SkipAll)
	require.True(t, b.Batch.validateOpts.CustomReturnCodes)
}

func TestMergeFilesHelpers(t *testing.T) {
	t.Run("pickOutFile", func(t *testing.T) {
		fh := mockFileHeader()
		var input *outFile

		output := pickOutFile(fh, input)
		require.Equal(t, fh, output.header)
		require.Empty(t, output.batches)
		require.Nil(t, output.next)

		input = &outFile{
			header: mockFileHeader(),
		}
		require.Equal(t, input, pickOutFile(fh, input))

		fh2 := mockFileHeader()
		fh2.ImmediateOrigin = "123456780"
		output = pickOutFile(fh2, input)
		require.Equal(t, output, input.next) // verify the chain continues
		require.Equal(t, fh2, output.header)
		require.Empty(t, output.batches)
		require.Nil(t, output.next)

		fh3 := mockFileHeader()
		fh3.ImmediateDestination = "123456780"
		output = pickOutFile(fh3, input)
		require.Equal(t, fh3, output.header)
	})

	t.Run("findOutBatch", func(t *testing.T) {
		bh := mockBatchPPDHeader()
		var batches []*batch
		var entry *EntryDetail

		output := findOutBatch(bh, batches, entry)
		require.Nil(t, output)

		// find the batch
		batches = append(batches, &batch{
			header:  *bh,
			entries: treemap.New[string, *EntryDetail](),
		})
		output = findOutBatch(bh, batches, entry)
		require.Equal(t, batches[0], output)

		// add an entry to the batch
		traceNumber := "123456780000001"
		batches[0].entries.Set(traceNumber, &EntryDetail{
			ID:          "1",
			TraceNumber: traceNumber,
		})
		require.True(t, batches[0].entries.Contains(traceNumber))

		// exclude the batch when the trace number is found
		output = findOutBatch(bh, batches, &EntryDetail{
			TraceNumber: traceNumber,
		})
		require.Nil(t, output)
	})
}

func TestMergeFiles_NachaMaxDollarAmount(t *testing.T) {
	file := NewFile()
	file.Header = mockFileHeader()

	bh := mockBatchPPDHeader()
	b, err := NewBatch(bh)
	require.NoError(t, err)

	for i := 0; i < 1000; i++ {
		entry := mockPPDEntryDetail()
		entry.SetTraceNumber(bh.ODFIIdentification, i)
		entry.Amount = NachaEntryAmountLimit

		b.AddEntry(entry)
	}
	require.ErrorContains(t, b.Create(), "FieldError TotalCreditEntryDollarAmount 9999999999000 does not match formatted value 999999999000")
	file.AddBatch(b)

	merged, err := MergeFiles([]*File{file})
	require.NoError(t, err)
	require.Len(t, merged, 10)

	for _, file := range merged {
		require.NoError(t, file.Create())

		require.Len(t, file.Batches, 1)
		require.Equal(t, 999999999900, file.Batches[0].GetControl().TotalCreditEntryDollarAmount)

		require.Equal(t, 999999999900, file.Control.TotalCreditEntryDollarAmountInFile)
	}
}

func TestMergeFiles__mixedDebitCreditDollarLimit(t *testing.T) {
	// Debits and credits should be limited independently (NACHA file control totals).
	// A file with $80 debit + $80 credit under a $100 max should stay in one file.
	makeFile := func(amount int, credit bool) *File {
		t.Helper()
		file := NewFile()
		file.SetHeader(staticFileHeader())

		bh := mockBatchPPDHeader()
		if credit {
			bh.ServiceClassCode = CreditsOnly
		} else {
			bh.ServiceClassCode = DebitsOnly
		}
		batch := NewBatchPPD(bh)
		entry := mockPPDEntryDetail()
		entry.Amount = amount
		if credit {
			entry.TransactionCode = CheckingCredit
		} else {
			entry.TransactionCode = CheckingDebit
		}
		entry.SetTraceNumber(bh.ODFIIdentification, amount)
		batch.AddEntry(entry)
		require.NoError(t, batch.Create())
		file.AddBatch(batch)
		require.NoError(t, file.Create())
		return file
	}

	merged, err := MergeFilesWith([]*File{
		makeFile(80_00, false),
		makeFile(80_00, true),
	}, Conditions{
		MaxDollarAmount: 100_00,
	})
	require.NoError(t, err)
	require.Len(t, merged, 1, "debit and credit sides should not share a single running total")
	require.Equal(t, 80_00, merged[0].Control.TotalDebitEntryDollarAmountInFile)
	require.Equal(t, 80_00, merged[0].Control.TotalCreditEntryDollarAmountInFile)

	// Same-side amounts that exceed the limit must still split.
	merged, err = MergeFilesWith([]*File{
		makeFile(80_00, false),
		makeFile(80_00, false),
	}, Conditions{
		MaxDollarAmount: 100_00,
	})
	require.NoError(t, err)
	require.Len(t, merged, 2)
}

func TestWouldExceedDollarAmount(t *testing.T) {
	require.False(t, wouldExceedDollarAmount(100, 50, 50, 40, "D"))
	require.True(t, wouldExceedDollarAmount(100, 70, 0, 40, "D"))
	require.False(t, wouldExceedDollarAmount(100, 70, 0, 40, "C"))
	require.True(t, wouldExceedDollarAmount(100, 0, 70, 40, "C"))
	require.False(t, wouldExceedDollarAmount(0, 0, 0, 999, "D"))
}

func TestAddEntryAmount(t *testing.T) {
	d, c := addEntryAmount(10, 20, 5, "D")
	require.Equal(t, int64(15), d)
	require.Equal(t, int64(20), c)

	d, c = addEntryAmount(10, 20, 5, "C")
	require.Equal(t, int64(10), d)
	require.Equal(t, int64(25), c)

	d, c = addEntryAmount(10, 20, 5, "")
	require.Equal(t, int64(15), d)
	require.Equal(t, int64(25), c)
}

func TestCreditOrDebitHelper(t *testing.T) {
	require.Equal(t, "C", creditOrDebit(CheckingCredit))
	require.Equal(t, "D", creditOrDebit(CheckingDebit))
	require.Equal(t, "", creditOrDebit(0))
	require.Equal(t, "", creditOrDebit(100))

	// EntryDetail.CreditOrDebit delegates to the shared helper
	ed := mockPPDEntryDetail()
	ed.TransactionCode = CheckingDebit
	require.Equal(t, creditOrDebit(ed.TransactionCode), ed.CreditOrDebit())
}

func TestNewMerger(t *testing.T) {
	f1, err := readACHFilepath(filepath.Join("test", "testdata", "ppd-debit.ach"))
	require.NoError(t, err)
	f2, err := readACHFilepath(filepath.Join("test", "testdata", "web-debit.ach"))
	require.NoError(t, err)
	f2.Header = f1.Header

	t.Run("nil opts", func(t *testing.T) {
		m := NewMerger(nil)
		require.NotNil(t, m)
		out, err := m.MergeWith([]*File{f1, f2}, Conditions{})
		require.NoError(t, err)
		require.Len(t, out, 1)
	})

	t.Run("with ValidateOpts", func(t *testing.T) {
		opts := &ValidateOpts{CustomReturnCodes: true}
		m := NewMerger(opts)
		out, err := m.MergeWith([]*File{f1}, Conditions{})
		require.NoError(t, err)
		require.Len(t, out, 1)
		// MergeWith applies opts onto each incoming file before merging
		require.NotNil(t, f1.GetValidation())
		require.True(t, f1.GetValidation().CustomReturnCodes)
	})
}

func TestMergeFilesWith_Empty(t *testing.T) {
	out, err := MergeFilesWith(nil, Conditions{})
	require.NoError(t, err)
	require.Nil(t, out)

	out, err = MergeFilesWith([]*File{}, Conditions{})
	require.NoError(t, err)
	require.Nil(t, out)
}

func TestMergeFilesWith_ADVRejected(t *testing.T) {
	adv, err := readACHFilepath(filepath.Join("test", "testdata", "adv.ach"))
	require.NoError(t, err)
	require.NotEmpty(t, adv.Batches)
	require.NotEmpty(t, adv.Batches[0].GetADVEntries())

	out, err := MergeFilesWith([]*File{adv}, Conditions{})
	require.Error(t, err)
	require.Nil(t, out)
	require.Contains(t, err.Error(), "merging ADV batches is not supported")
}

func TestWouldExceedDollarAmount_Edges(t *testing.T) {
	// max <= 0 already covered; hit the unknown-side default branch
	require.True(t, wouldExceedDollarAmount(100, 90, 0, 20, ""))
	require.True(t, wouldExceedDollarAmount(100, 0, 90, 20, "X"))
	require.False(t, wouldExceedDollarAmount(100, 50, 50, 20, ""))
	require.False(t, wouldExceedDollarAmount(-1, 0, 0, 999, "D"))
}

func TestWouldExceedDollarAmount_ExactLimit(t *testing.T) {
	cases := []struct {
		side          string
		debit, credit int64
		amount        int
		want          bool
	}{
		{"C", 0, 60, 39, false},
		{"C", 0, 60, 40, false},
		{"C", 0, 60, 41, true},
		{"D", 60, 0, 39, false},
		{"D", 60, 0, 40, false},
		{"D", 60, 0, 41, true},
		{"", 60, 60, 40, false},
		{"", 60, 60, 41, true},
	}
	for _, tc := range cases {
		got := wouldExceedDollarAmount(100, tc.debit, tc.credit, tc.amount, tc.side)
		require.Equal(t, tc.want, got, "side=%q debit=%d credit=%d amount=%d", tc.side, tc.debit, tc.credit, tc.amount)
	}
}

func TestMergeFilesWith_AddError(t *testing.T) {
	// MergeFilesWith must surface errors from outFile.add (e.g. ADV)
	ppd, err := readACHFilepath(filepath.Join("test", "testdata", "ppd-debit.ach"))
	require.NoError(t, err)
	adv, err := readACHFilepath(filepath.Join("test", "testdata", "adv.ach"))
	require.NoError(t, err)
	adv.Header = ppd.Header

	out, err := MergeFilesWith([]*File{ppd, adv}, Conditions{})
	require.Error(t, err)
	require.Nil(t, out)
	require.Contains(t, err.Error(), "ADV")
}

func TestMergeFiles_NoEntriesLostOnSplit(t *testing.T) {
	// Build several files with distinct traces and merge under tight limits;
	// every input trace must appear exactly once in the outputs.
	const filesN = 5
	const entriesPer = 10

	var inputs []*File
	wantTraces := make(map[string]int)
	for fi := 0; fi < filesN; fi++ {
		file := NewFile()
		file.SetHeader(mockFileHeader())
		bh := mockBatchPPDHeader()
		// Distinct company so batches stay separate if needed
		bh.CompanyName = fmt.Sprintf("CO-%d", fi)
		batch := NewBatchPPD(bh)
		for ei := 0; ei < entriesPer; ei++ {
			ed := mockPPDEntryDetail()
			ed.Amount = 1000 + ei
			ed.SetTraceNumber(bh.ODFIIdentification, fi*100+ei+1)
			ed.IndividualName = fmt.Sprintf("person-%d-%d", fi, ei)
			batch.AddEntry(ed)
			wantTraces[ed.TraceNumber]++
		}
		require.NoError(t, batch.Create())
		file.AddBatch(batch)
		require.NoError(t, file.Create())
		inputs = append(inputs, file)
	}

	out, err := MergeFilesWith(inputs, Conditions{
		MaxLines:        20,
		MaxDollarAmount: 5000,
	})
	require.NoError(t, err)
	require.NotEmpty(t, out)

	gotTraces := make(map[string]int)
	for _, f := range out {
		require.NoError(t, f.Validate())
		for _, b := range f.Batches {
			for _, ed := range b.GetEntries() {
				gotTraces[ed.TraceNumber]++
			}
		}
	}
	require.Equal(t, wantTraces, gotTraces, "merge split dropped or duplicated entries")
}

func TestMergeFiles_DuplicateTraceInOneBatchSeparated(t *testing.T) {
	f, err := readACHFilepath(filepath.Join("test", "testdata", "ppd-debit.ach"))
	require.NoError(t, err)

	dup := *f.Batches[0].GetEntries()[0]
	dup.IndividualName = "Other Guy"
	f.Batches[0].AddEntry(&dup)
	require.Len(t, f.Batches[0].GetEntries(), 2)

	merged, err := MergeFiles([]*File{f})
	require.NoError(t, err)
	require.Len(t, merged, 1)
	require.Len(t, merged[0].Batches, 2)

	names := make(map[string]bool)
	for _, b := range merged[0].Batches {
		for _, e := range b.GetEntries() {
			names[e.IndividualName] = true
		}
	}
	require.Len(t, names, 2)
	require.True(t, names["Other Guy"])
}

func TestMergeFiles_MaxLinesOverflowCountsNewBatch(t *testing.T) {
	file := NewFile()
	file.SetHeader(mockFileHeader())
	bh := mockBatchPPDHeader()
	batch := NewBatchPPD(bh)
	for i := 0; i < 20; i++ {
		ed := mockPPDEntryDetail()
		ed.SetTraceNumber(bh.ODFIIdentification, i+1)
		batch.AddEntry(ed)
	}
	require.NoError(t, batch.Create())
	file.AddBatch(batch)
	require.NoError(t, file.Create())

	const maxLines = 10
	out, err := MergeFilesWith([]*File{file}, Conditions{MaxLines: maxLines})
	require.NoError(t, err)
	require.Greater(t, len(out), 2)
	for _, f := range out {
		require.LessOrEqual(t, lineCount(f), maxLines)
	}
}

func TestMergeFiles_PreserveBatchNumbersOnOverflow(t *testing.T) {
	for _, tt := range []struct {
		name     string
		fixture  string
		maxLines int
	}{
		{"PPD", "ppd-mixedDebitCredit.ach", 5},
		{"IAT", "iat-mixedDebitCredit.ach", 15},
	} {
		t.Run(tt.name, func(t *testing.T) {
			file, err := readACHFilepath(filepath.Join("test", "testdata", tt.fixture))
			require.NoError(t, err)
			opts := &ValidateOpts{PreserveBatchNumbers: true}
			file.SetValidation(opts)

			out, err := MergeFilesWith([]*File{file}, Conditions{MaxLines: tt.maxLines})
			require.NoError(t, err)
			require.Greater(t, len(out), 1)
			for i, f := range out {
				require.Equal(t, 1, len(f.Batches)+len(f.IATBatches))
				for _, batch := range f.Batches {
					assert.Equal(t, i+1, batch.GetHeader().BatchNumber)
					assert.Equal(t, i+1, batch.GetControl().BatchNumber)
				}
				for _, batch := range f.IATBatches {
					assert.Equal(t, i+1, batch.GetHeader().BatchNumber)
					assert.Equal(t, i+1, batch.GetControl().BatchNumber)
				}
				require.Equal(t, opts, f.GetValidation(), "output file %d", i+1)
			}
		})
	}
}

func TestMergeFiles__IATBatchHeaderFields(t *testing.T) {
	newFile := func(t *testing.T, traceNumber string, modify func(bh *IATBatchHeader)) *File {
		t.Helper()

		bh := mockIATBatchHeaderFF()
		bh.EffectiveEntryDate = "261209"
		modify(bh)

		entry := mockIATEntryDetailWithAddendas()
		entry.TraceNumber = traceNumber

		batch := NewIATBatch(bh)
		batch.AddEntry(entry)
		require.NoError(t, batch.Create())

		file := NewFile()
		file.SetHeader(mockFileHeader())
		file.AddIATBatch(batch)
		require.NoError(t, file.Create())
		return file
	}

	cases := []struct {
		name   string
		modify func(bh *IATBatchHeader)
	}{
		{"EffectiveEntryDate", func(bh *IATBatchHeader) { bh.EffectiveEntryDate = "261215" }},
		{"ForeignExchangeReferenceIndicator", func(bh *IATBatchHeader) { bh.ForeignExchangeReferenceIndicator = 2 }},
		{"ForeignExchangeReference", func(bh *IATBatchHeader) { bh.ForeignExchangeReference = "1.2345" }},
		{"IATIndicator", func(bh *IATBatchHeader) { bh.IATIndicator = IATCOR }},
		{"SettlementDate", func(bh *IATBatchHeader) { bh.SettlementDate = "349" }},
		{"OriginatorStatusCode", func(bh *IATBatchHeader) { bh.OriginatorStatusCode = 2 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f1 := newFile(t, "231380100000001", func(*IATBatchHeader) {})
			f2 := newFile(t, "231380100000002", tc.modify)

			out, err := MergeFiles([]*File{f1, f2})
			require.NoError(t, err)
			require.Len(t, out, 1)
			require.Len(t, out[0].IATBatches, 2)

			var got []*IATBatchHeader
			for _, batch := range out[0].IATBatches {
				require.Len(t, batch.Entries, 1)
				got = append(got, batch.Header)
			}
			for _, want := range []*IATBatchHeader{f1.IATBatches[0].Header, f2.IATBatches[0].Header} {
				require.True(t, slices.ContainsFunc(got, func(bh *IATBatchHeader) bool {
					return bh.IATIndicatorField() == want.IATIndicatorField() &&
						bh.SettlementDateField() == want.SettlementDateField() &&
						bh.OriginatorStatusCode == want.OriginatorStatusCode &&
						bh.EffectiveEntryDate == want.EffectiveEntryDate &&
						bh.ForeignExchangeReferenceIndicator == want.ForeignExchangeReferenceIndicator &&
						bh.ForeignExchangeReference == want.ForeignExchangeReference
				}))
			}
			require.NoError(t, out[0].Validate())
		})
	}
}

func TestMergeFiles__BatchHeaderFields(t *testing.T) {
	newFile := func(t *testing.T, traceNumber string, modify func(bh *BatchHeader)) *File {
		t.Helper()

		bh := mockBatchPPDHeader()
		modify(bh)

		entry := mockPPDEntryDetail()
		entry.TraceNumber = traceNumber

		batch := NewBatchPPD(bh)
		batch.AddEntry(entry)
		require.NoError(t, batch.Create())

		file := NewFile()
		file.SetHeader(mockFileHeader())
		file.AddBatch(batch)
		require.NoError(t, file.Create())
		return file
	}

	cases := []struct {
		name   string
		modify func(bh *BatchHeader)
	}{
		{"CompanyDiscretionaryData", func(bh *BatchHeader) { bh.CompanyDiscretionaryData = "BONUS" }},
		{"CompanyDescriptiveDate", func(bh *BatchHeader) { bh.CompanyDescriptiveDate = "261215" }},
		{"SettlementDate", func(bh *BatchHeader) { bh.SettlementDate = "349" }},
		{"OriginatorStatusCode", func(bh *BatchHeader) { bh.OriginatorStatusCode = 2 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f1 := newFile(t, "121042880000001", func(*BatchHeader) {})
			f2 := newFile(t, "121042880000002", tc.modify)

			out, err := MergeFiles([]*File{f1, f2})
			require.NoError(t, err)
			require.Len(t, out, 1)
			require.Len(t, out[0].Batches, 2)

			var got []string
			for _, batch := range out[0].Batches {
				require.Len(t, batch.GetEntries(), 1)
				got = append(got, batch.GetHeader().String()[:87])
			}
			require.ElementsMatch(t, []string{
				f1.Batches[0].GetHeader().String()[:87],
				f2.Batches[0].GetHeader().String()[:87],
			}, got)
			require.NoError(t, out[0].Validate())
		})
	}
}

func TestMergeFiles__ValidateOptsKeepTraceNumbers(t *testing.T) {
	// The second file only validates with its own ValidateOpts, because its TraceNumber
	// starts with another ODFI. Merging must keep both TraceNumbers in either file order.
	newPPDFile := func(t *testing.T, traceNumber string, opts *ValidateOpts) *File {
		t.Helper()

		entry := mockPPDEntryDetail()
		entry.TraceNumber = traceNumber

		batch := NewBatchPPD(mockBatchPPDHeader())
		batch.SetValidation(opts)
		batch.AddEntry(entry)
		require.NoError(t, batch.Create())

		file := NewFile()
		file.SetHeader(mockFileHeader())
		file.AddBatch(batch)
		file.SetValidation(opts)
		require.NoError(t, file.Create())
		return file
	}
	newIATFile := func(t *testing.T, traceNumber string, opts *ValidateOpts) *File {
		t.Helper()

		entry := mockIATEntryDetailWithAddendas()
		entry.TraceNumber = traceNumber

		batch := NewIATBatch(mockIATBatchHeaderFF())
		batch.SetValidation(opts)
		batch.AddEntry(entry)
		require.NoError(t, batch.Create())

		file := NewFile()
		file.SetHeader(mockFileHeader())
		file.AddIATBatch(batch)
		file.SetValidation(opts)
		require.NoError(t, file.Create())
		return file
	}

	cases := []struct {
		name         string
		newFile      func(t *testing.T, traceNumber string, opts *ValidateOpts) *File
		opts         *ValidateOpts
		traceNumbers []string // without opts, with opts
	}{
		{"PPD BypassOriginValidation", newPPDFile, &ValidateOpts{BypassOriginValidation: true}, []string{"121042880000001", "987654320000009"}},
		{"PPD CustomTraceNumbers", newPPDFile, &ValidateOpts{CustomTraceNumbers: true}, []string{"121042880000001", "987654320000009"}},
		{"IAT BypassOriginValidation", newIATFile, &ValidateOpts{BypassOriginValidation: true}, []string{"231380100000001", "987654320000009"}},
		{"IAT CustomTraceNumbers", newIATFile, &ValidateOpts{CustomTraceNumbers: true}, []string{"231380100000001", "987654320000009"}},
	}
	for _, tc := range cases {
		for _, optsFirst := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/optsFirst=%v", tc.name, optsFirst), func(t *testing.T) {
				files := []*File{
					tc.newFile(t, tc.traceNumbers[0], nil),
					tc.newFile(t, tc.traceNumbers[1], tc.opts),
				}
				if optsFirst {
					slices.Reverse(files)
				}

				out, err := MergeFiles(files)
				require.NoError(t, err)
				require.Len(t, out, 1)
				require.Len(t, out[0].Batches, len(files[0].Batches))
				require.Len(t, out[0].IATBatches, len(files[0].IATBatches))

				var got []string
				for _, batch := range out[0].Batches {
					for _, entry := range batch.GetEntries() {
						got = append(got, entry.TraceNumber)
					}
				}
				for _, batch := range out[0].IATBatches {
					for _, entry := range batch.Entries {
						got = append(got, entry.TraceNumber)
					}
				}
				require.Equal(t, tc.traceNumbers, got)
				require.NoError(t, out[0].Validate())
			})
		}
	}
}

func TestMergeFiles__ValidateOptsKeepChecks(t *testing.T) {
	// The second file's ValidateOpts let it skip checks. The first file has none, so the batch
	// they share must still be checked, also when the TraceNumbers of the second file are kept.
	newPPDFile := func(t *testing.T, addenda05, indicator int, opts *ValidateOpts) *File {
		t.Helper()

		entry := mockPPDEntryDetail()
		switch {
		case opts == nil:
			entry.TraceNumber = "121042880000001"
		case opts.BypassOriginValidation || opts.CustomTraceNumbers:
			entry.TraceNumber = "987654320000009"
		default:
			// Create would number this entry 1, which then goes into a batch of its own
			entry.TraceNumber = "121042880000002"
		}
		for i := 0; i < addenda05; i++ {
			entry.AddAddenda05(mockAddenda05())
		}
		entry.AddendaRecordIndicator = indicator

		batch := NewBatchPPD(mockBatchPPDHeader())
		batch.SetValidation(opts)
		batch.AddEntry(entry)
		require.NoError(t, batch.Create())

		file := NewFile()
		file.SetHeader(mockFileHeader())
		file.AddBatch(batch)
		file.SetValidation(opts)
		require.NoError(t, file.Create())
		return file
	}
	newIATFile := func(t *testing.T, addenda17, indicator int, opts *ValidateOpts) *File {
		t.Helper()

		entry := mockIATEntryDetailWithAddendas()
		switch {
		case opts == nil:
			entry.TraceNumber = "231380100000001"
		case opts.BypassOriginValidation || opts.CustomTraceNumbers:
			entry.TraceNumber = "987654320000009"
		default:
			// Create would number this entry 1, which then goes into a batch of its own
			entry.TraceNumber = "231380100000002"
		}
		for i := 0; i < addenda17; i++ {
			entry.AddAddenda17(mockAddenda17())
		}
		entry.AddendaRecordIndicator = indicator

		batch := NewIATBatch(mockIATBatchHeaderFF())
		batch.SetValidation(opts)
		batch.AddEntry(entry)
		require.NoError(t, batch.Create())

		file := NewFile()
		file.SetHeader(mockFileHeader())
		file.AddIATBatch(batch)
		file.SetValidation(opts)
		require.NoError(t, file.Create())
		return file
	}

	ppd := func(t *testing.T, addenda05, indicator int, opts *ValidateOpts) []*File {
		return []*File{newPPDFile(t, 0, 0, nil), newPPDFile(t, addenda05, indicator, opts)}
	}
	iat := func(t *testing.T, addenda17, indicator int, opts *ValidateOpts) []*File {
		return []*File{newIATFile(t, 0, 1, nil), newIATFile(t, addenda17, indicator, opts)}
	}

	cases := []struct {
		name      string
		files     func(t *testing.T, addenda, indicator int, opts *ValidateOpts) []*File
		addenda   int
		indicator int
		opts      *ValidateOpts
		wantErr   string
	}{
		{"PPD addenda count", ppd, 2, 1, &ValidateOpts{BypassBatchValidation: true}, "AddendaCount"},
		{"PPD addenda count, keep trace number", ppd, 2, 1, &ValidateOpts{BypassBatchValidation: true, BypassOriginValidation: true}, "AddendaCount"},
		{"PPD addenda indicator", ppd, 1, 0, &ValidateOpts{CustomTraceNumbers: true}, "AddendaRecordIndicator"},
		{"IAT addenda count", iat, 3, 1, &ValidateOpts{BypassBatchValidation: true}, "Addenda17"},
		{"IAT addenda count, keep trace number", iat, 3, 1, &ValidateOpts{BypassBatchValidation: true, BypassOriginValidation: true}, "Addenda17"},
		{"IAT addenda indicator", iat, 0, 2, &ValidateOpts{CustomTraceNumbers: true}, "AddendaRecordIndicator"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			files := tc.files(t, tc.addenda, tc.indicator, tc.opts)
			_, err := MergeFiles(files)
			require.ErrorContains(t, err, tc.wantErr)
			require.Nil(t, files[0].GetValidation())
		})
	}
}

func TestMergeFiles__ValidateOptsTraceNumberLength(t *testing.T) {
	// A trace number is written with exactly 15 characters, so merging has to compare it that way.
	newPPDFile := func(t *testing.T, traceNumber string, opts *ValidateOpts) *File {
		t.Helper()
		entry := mockPPDEntryDetail()
		entry.TraceNumber = traceNumber
		batch := NewBatchPPD(mockBatchPPDHeader())
		batch.SetValidation(opts)
		batch.AddEntry(entry)

		file := NewFile()
		file.SetHeader(mockFileHeader())
		file.AddBatch(batch)
		file.SetValidation(opts)
		return file
	}
	newIATFile := func(t *testing.T, traceNumber string, opts *ValidateOpts) *File {
		t.Helper()
		entry := mockIATEntryDetailWithAddendas()
		entry.TraceNumber = traceNumber
		batch := NewIATBatch(mockIATBatchHeaderFF())
		batch.SetValidation(opts)
		batch.AddEntry(entry)

		file := NewFile()
		file.SetHeader(mockFileHeader())
		file.AddIATBatch(batch)
		file.SetValidation(opts)
		return file
	}

	kinds := []struct {
		name   string
		strict string // trace number of the file without ValidateOpts
		create func(t *testing.T, traceNumber string, opts *ValidateOpts) *File
	}{
		{"PPD", "121042880000001", newPPDFile},
		{"IAT", "231380100000001", newIATFile},
	}
	options := []struct {
		name string
		opts *ValidateOpts
	}{
		{"BypassOriginValidation", &ValidateOpts{BypassOriginValidation: true}},
		{"CustomTraceNumbers", &ValidateOpts{CustomTraceNumbers: true}},
	}
	cases := []struct {
		name         string
		traceNumbers []string
		written      []string
	}{
		{"same after padding", []string{"42", "000000000000042"}, []string{"000000000000042", "000000000000042"}},
		{"same after cutting", []string{"9999999999999991", "9999999999999992"}, []string{"999999999999999", "999999999999999"}},
		{"order after padding", []string{"10", "2"}, []string{"000000000000010", "000000000000002"}},
		{"zero", []string{"0"}, []string{"000000000000000"}},
	}
	for _, kind := range kinds {
		for _, option := range options {
			for _, tc := range cases {
				for _, optsFirst := range []bool{false, true} {
					t.Run(fmt.Sprintf("%s/%s/%s/optsFirst=%v", kind.name, option.name, tc.name, optsFirst), func(t *testing.T) {
						var files []*File
						for _, traceNumber := range tc.traceNumbers {
							files = append(files, kind.create(t, traceNumber, option.opts))
						}
						strict := kind.create(t, kind.strict, nil)
						if optsFirst {
							files = append(files, strict)
						} else {
							files = append([]*File{strict}, files...)
						}

						out, err := MergeFiles(files)
						require.NoError(t, err)
						require.Len(t, out, 1)

						var batches [][]string
						for _, batch := range out[0].Batches {
							var written []string
							for _, entry := range batch.GetEntries() {
								written = append(written, entry.TraceNumberField())
							}
							batches = append(batches, written)
						}
						for _, batch := range out[0].IATBatches {
							var written []string
							for _, entry := range batch.Entries {
								written = append(written, entry.TraceNumberField())
							}
							batches = append(batches, written)
						}
						for _, written := range batches {
							for i := 1; i < len(written); i++ {
								require.Less(t, written[i-1], written[i], "must be unique and ascending in a batch")
							}
						}
						require.ElementsMatch(t, append([]string{kind.strict}, tc.written...), slices.Concat(batches...))
					})
				}
			}
		}
	}

	// An entry without a trace number isn't valid with these options either, so there is nothing to keep.
	for _, optsFirst := range []bool{false, true} {
		t.Run(fmt.Sprintf("blank/optsFirst=%v", optsFirst), func(t *testing.T) {
			blank := newPPDFile(t, "", &ValidateOpts{CustomTraceNumbers: true})
			require.ErrorContains(t, blank.Batches[0].Create(), "TraceNumber")

			files := []*File{newPPDFile(t, "121042880000005", nil), blank}
			if optsFirst {
				slices.Reverse(files)
			}
			_, err := MergeFiles(files)
			require.ErrorContains(t, err, "TraceNumber")
		})
	}
}

func TestMergeFiles__ValidateOptsOfFirstFile(t *testing.T) {
	// The file that starts a batch gives it all of its ValidateOpts. Its own entries may need them,
	// so with BypassBatchValidation the entries added by a later file aren't checked by the merge.
	newFile := func(t *testing.T, seq int, opts *ValidateOpts) *File {
		t.Helper()
		entry := mockPPDEntryDetail()
		entry.SetTraceNumber(mockBatchPPDHeader().ODFIIdentification, seq)
		entry.AddendaRecordIndicator = 1
		entry.AddAddenda05(mockAddenda05())
		entry.AddAddenda05(mockAddenda05()) // PPD allows one
		batch := NewBatchPPD(mockBatchPPDHeader())
		batch.SetValidation(opts)
		batch.AddEntry(entry)

		file := NewFile()
		file.SetHeader(mockFileHeader())
		file.AddBatch(batch)
		file.SetValidation(opts)
		return file
	}

	bypass := &ValidateOpts{BypassBatchValidation: true}
	require.ErrorContains(t, newFile(t, 2, nil).Batches[0].Create(), "AddendaCount")

	out, err := MergeFiles([]*File{newFile(t, 1, bypass), newFile(t, 2, nil)})
	require.NoError(t, err)
	require.Len(t, out, 1)
	require.Len(t, out[0].Batches, 1)
	require.Len(t, out[0].Batches[0].GetEntries(), 2)

	_, err = MergeFiles([]*File{newFile(t, 1, nil), newFile(t, 2, bypass)})
	require.ErrorContains(t, err, "AddendaCount")
}

func TestMergeFiles__ShortTraceNumber(t *testing.T) {
	newFile := func(traceNumber string) *File {
		entry := mockPPDEntryDetail()
		entry.TraceNumber = traceNumber
		batch := NewBatchPPD(mockBatchPPDHeader())
		batch.AddEntry(entry)
		file := NewFile()
		file.SetHeader(mockFileHeader())
		file.AddBatch(batch)
		return file
	}
	_, err := MergeFiles([]*File{newFile("121042880000001"), newFile("2")})
	require.NoError(t, err)
}

func TestMergeFiles__ReplacedTraceNumbers(t *testing.T) {
	// Without options that keep them, trace numbers of another ODFI (also short ones) are replaced. The
	// new ones must be unique and ascending together with the ones that are kept, in any file order.
	const ppdODFI, iatODFI = "12104288", "23138010"

	// The ID of an entry is its original trace number
	newFile := func(odfi, traceNumber string, opts *ValidateOpts) *File {
		file := NewFile()
		file.SetHeader(mockFileHeader())
		file.SetValidation(opts)
		if odfi == ppdODFI {
			entry := mockPPDEntryDetail()
			entry.ID, entry.TraceNumber = traceNumber, traceNumber
			batch := NewBatchPPD(mockBatchPPDHeader())
			batch.AddEntry(entry)
			file.AddBatch(batch)
		} else {
			entry := mockIATEntryDetailWithAddendas()
			entry.ID, entry.TraceNumber = traceNumber, traceNumber
			batch := NewIATBatch(mockIATBatchHeaderFF())
			batch.AddEntry(entry)
			file.AddIATBatch(batch)
		}
		return file
	}
	// traceNumbers returns the trace numbers of each batch, in all files, and the IDs of all entries
	traceNumbers := func(files []*File) (out [][]string, ids map[string][]string) {
		ids = make(map[string][]string)
		for _, file := range files {
			for _, batch := range file.Batches {
				var got []string
				for _, entry := range batch.GetEntries() {
					got = append(got, entry.TraceNumber)
					ids[entry.ID] = append(ids[entry.ID], entry.TraceNumber)
				}
				out = append(out, got)
			}
			for _, batch := range file.IATBatches {
				var got []string
				for _, entry := range batch.Entries {
					got = append(got, entry.TraceNumber)
					ids[entry.ID] = append(ids[entry.ID], entry.TraceNumber)
				}
				out = append(out, got)
			}
		}
		return out, ids
	}
	var permutations func(in []string) [][]string
	permutations = func(in []string) [][]string {
		if len(in) < 2 {
			return [][]string{in}
		}
		var out [][]string
		for i := range in {
			rest := slices.Delete(slices.Clone(in), i, i+1)
			for _, p := range permutations(rest) {
				out = append(out, append([]string{in[i]}, p...))
			}
		}
		return out
	}

	bypass := &ValidateOpts{BypassOriginValidation: true}
	custom := &ValidateOpts{CustomTraceNumbers: true}

	cases := []struct {
		name     string
		in       []string // ODFI stands for the ODFI of the batch
		opts     *ValidateOpts
		optsOnly string // only the file with this trace number has opts
		maxLines int
		ppdOnly  bool
		want     [][]string
	}{
		{name: "short after kept", in: []string{"ODFI0000001", "2"}, want: [][]string{{"ODFI0000001", "ODFI0000002"}}},
		{name: "short sorts before kept as text", in: []string{"ODFI0000001", "10"}, want: [][]string{{"ODFI0000001", "ODFI0000002"}}},
		{name: "free number before kept", in: []string{"ODFI0000002", "1"}, want: [][]string{{"ODFI0000001", "ODFI0000002"}}},
		{name: "kept is not the first number", in: []string{"ODFI0000005", "2"}, want: [][]string{{"ODFI0000001", "ODFI0000005"}}},
		{name: "several short", in: []string{"ODFI0000001", "10", "2", "3"}, want: [][]string{{"ODFI0000001", "ODFI0000002", "ODFI0000003", "ODFI0000004"}}},
		{name: "several short, several kept", in: []string{"ODFI0000002", "ODFI0000007", "2", "3"}, want: [][]string{{"ODFI0000001", "ODFI0000002", "ODFI0000003", "ODFI0000007"}}},
		{name: "kept is the last number", in: []string{"ODFI9999999", "011000010000001", "987654320000001"}, want: [][]string{{"ODFI0000001", "ODFI0000002", "ODFI9999999"}}},
		// IAT batches don't accept these, also without merging
		{name: "kept isn't a number", in: []string{"ODFIZZZZZZZ", "ODFI0000001", "011000010000001", "987654320000001"}, ppdOnly: true,
			want: [][]string{{"ODFI0000001", "ODFI0000002", "ODFI0000003", "ODFIZZZZZZZ"}}},
		{name: "only short", in: []string{"10", "2"}, want: [][]string{{"ODFI0000001", "ODFI0000002"}}},
		{name: "duplicate short", in: []string{"ODFI0000001", "2", "2"}, want: [][]string{{"ODFI0000001", "ODFI0000002"}, {"ODFI0000001"}}},
		{name: "duplicate after padding", in: []string{"ODFI0000001", "2", "000000000000002"}, want: [][]string{{"ODFI0000001", "ODFI0000002"}, {"ODFI0000001"}}},
		{name: "duplicate kept", in: []string{"ODFI0000001", "ODFI0000001", "2"}, want: [][]string{{"ODFI0000001", "ODFI0000002"}, {"ODFI0000001"}}},
		{name: "lower and higher ODFI", in: []string{"ODFI0000005", "011000010000001", "987654320000001"}, want: [][]string{{"ODFI0000001", "ODFI0000002", "ODFI0000005"}}},
		{name: "new batch after MaxLines", in: []string{"ODFI0000001", "ODFI0000002", "2", "3"}, maxLines: 2, want: [][]string{{"ODFI0000001", "ODFI0000002"}, {"ODFI0000001", "ODFI0000002"}}},
		{name: "kept in the batch before MaxLines", in: []string{"ODFI0000001", "2", "987654320000001"}, maxLines: 2, want: [][]string{{"ODFI0000001", "ODFI0000002"}, {"ODFI0000001"}}},
		{name: "BypassOriginValidation", in: []string{"ODFI0000001", "2"}, opts: bypass, want: [][]string{{"000000000000002", "ODFI0000001"}}},
		{name: "CustomTraceNumbers", in: []string{"ODFI0000001", "2"}, opts: custom, want: [][]string{{"000000000000002", "ODFI0000001"}}},
		{name: "one file with options", in: []string{"ODFI0000001", "2", "987654320000009"}, opts: bypass, optsOnly: "987654320000009",
			want: [][]string{{"000000000000002", "ODFI0000001", "987654320000009"}}},
	}
	for _, odfi := range []string{ppdODFI, iatODFI} {
		for _, tc := range cases {
			if tc.ppdOnly && odfi == iatODFI {
				continue
			}
			for _, in := range permutations(tc.in) {
				t.Run(fmt.Sprintf("%s/%s/%s", odfi, tc.name, strings.Join(in, ",")), func(t *testing.T) {
					var files []*File
					for _, traceNumber := range in {
						opts := tc.opts
						if tc.optsOnly != "" && tc.optsOnly != traceNumber {
							opts = nil
						}
						files = append(files, newFile(odfi, strings.Replace(traceNumber, "ODFI", odfi, 1), opts))
					}
					var conditions Conditions
					if tc.maxLines > 0 {
						entryLines := 1
						if odfi == iatODFI {
							entryLines = 1 + files[0].IATBatches[0].Entries[0].addendaCount()
						}
						conditions.MaxLines = 4 + tc.maxLines*entryLines
					}

					out, err := MergeFilesWith(files, conditions)
					require.NoError(t, err)
					for _, file := range out {
						require.NoError(t, file.Validate())
					}

					var want [][]string
					for _, batch := range tc.want {
						var w []string
						for _, traceNumber := range batch {
							w = append(w, strings.Replace(traceNumber, "ODFI", odfi, 1))
						}
						want = append(want, w)
					}
					got, ids := traceNumbers(out)
					require.Equal(t, want, got)

					// No entry is lost or repeated, and the ones that keep their trace number still have it
					count := make(map[string]int)
					for _, traceNumber := range in {
						count[strings.Replace(traceNumber, "ODFI", odfi, 1)]++
					}
					require.Len(t, ids, len(count))
					for id, n := range count {
						require.Len(t, ids[id], n, id)
						if strings.HasPrefix(id, odfi) {
							for _, traceNumber := range ids[id] {
								require.Equal(t, id, traceNumber)
							}
						}
					}
				})
			}
		}
	}
}

func TestMergeFiles__PaddingKeepsInput(t *testing.T) {
	// Short trace numbers are only padded in the merged file. The incoming file may still be in use.
	opts := &ValidateOpts{BypassOriginValidation: true}

	ppd := mockPPDEntryDetail()
	ppd.TraceNumber = "42"
	batch := NewBatchPPD(mockBatchPPDHeader())
	batch.AddEntry(ppd)

	iat := mockIATEntryDetailWithAddendas()
	iat.TraceNumber = "42"
	iatBatch := NewIATBatch(mockIATBatchHeaderFF())
	iatBatch.AddEntry(iat)

	file := NewFile()
	file.SetHeader(mockFileHeader())
	file.SetValidation(opts)
	file.AddBatch(batch)
	file.AddIATBatch(iatBatch)

	out, err := MergeFiles([]*File{file})
	require.NoError(t, err)
	require.Len(t, out, 1)
	require.Equal(t, "000000000000042", out[0].Batches[0].GetEntries()[0].TraceNumber)
	require.Equal(t, "000000000000042", out[0].IATBatches[0].Entries[0].TraceNumber)
	require.Equal(t, "42", ppd.TraceNumber)
	require.Equal(t, "42", iat.TraceNumber)
}

func TestMergeFiles__ReplacingKeepsInput(t *testing.T) {
	// The new trace number is only set in the merged file, also when the merge fails
	newFile := func(validPPD, validIAT bool) (*File, *EntryDetail, *IATEntryDetail) {
		ppd := mockPPDEntryDetail()
		ppd.TraceNumber = "011000010000001"
		ppd.Category = CategoryReturn
		ppd.Addenda99 = mockAddenda99()
		ppd.Addenda99.TraceNumber = ppd.TraceNumber
		ppd.AddendaRecordIndicator = 1
		header := mockBatchPPDHeader()
		if !validPPD {
			header.CompanyName = ""
		}
		batch := NewBatchPPD(header)
		batch.AddEntry(ppd)

		iat := mockIATEntryDetailWithAddendas()
		iat.TraceNumber = "011000010000001"
		if !validIAT {
			iat.Addenda10 = nil
		}
		iatBatch := NewIATBatch(mockIATBatchHeaderFF())
		iatBatch.AddEntry(iat)

		file := NewFile()
		file.SetHeader(mockFileHeader())
		file.AddBatch(batch)
		file.AddIATBatch(iatBatch)
		return file, ppd, iat
	}

	cases := []struct {
		name               string
		validPPD, validIAT bool
	}{
		{"merged", true, true},
		{"invalid batch header", false, true},
		{"missing IAT addenda", true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			file, ppd, iat := newFile(tc.validPPD, tc.validIAT)
			out, err := MergeFiles([]*File{file})
			if tc.validPPD && tc.validIAT {
				require.NoError(t, err)
				require.Len(t, out, 1)
				entry := out[0].Batches[0].GetEntries()[0]
				require.Equal(t, "121042880000001", entry.TraceNumber)
				require.Equal(t, "121042880000001", entry.Addenda99.TraceNumber)
				require.Equal(t, "231380100000001", out[0].IATBatches[0].Entries[0].TraceNumber)
			} else {
				require.Error(t, err)
			}
			require.Equal(t, "011000010000001", ppd.TraceNumber)
			require.Equal(t, "011000010000001", ppd.Addenda99.TraceNumber)
			require.Equal(t, "011000010000001", iat.TraceNumber)
		})
	}
}

func TestEntryDetail__withTraceNumber(t *testing.T) {
	// Every addenda record that SetTraceNumber changes has to be changed in the copy, and only there
	newEntry := func() *EntryDetail {
		return &EntryDetail{
			TraceNumber:         "1",
			Addenda02:           &Addenda02{TraceNumber: "1"},
			Addenda98:           &Addenda98{TraceNumber: "1"},
			Addenda98Refused:    &Addenda98Refused{TraceNumber: "1"},
			Addenda99:           &Addenda99{TraceNumber: "1"},
			Addenda99Contested:  &Addenda99Contested{TraceNumber: "1"},
			Addenda99Dishonored: &Addenda99Dishonored{TraceNumber: "1"},
		}
	}
	want := newEntry()
	want.SetTraceNumber("12104288", 7)

	entry := newEntry()
	require.Equal(t, want, entry.withTraceNumber("121042880000007"))
	require.Equal(t, newEntry(), entry)
}

func TestIATEntryDetail__withTraceNumber(t *testing.T) {
	newEntry := func() *IATEntryDetail {
		return &IATEntryDetail{
			TraceNumber: "1",
			Addenda98:   &Addenda98{TraceNumber: "1"},
			Addenda99:   &Addenda99{TraceNumber: "1"},
		}
	}
	want := newEntry()
	want.SetTraceNumber("23138010", 7)
	require.Equal(t, "231380100000007", want.Addenda98.TraceNumber)
	require.Equal(t, "231380100000007", want.Addenda99.TraceNumber)

	entry := newEntry()
	require.Equal(t, want, entry.withTraceNumber("231380100000007"))
	require.Equal(t, newEntry(), entry)
}

func TestMergeFiles__ReplacingKeepsInputAddenda(t *testing.T) {
	// Batch.Create writes the sequence of the new trace number in the addenda records
	ppd := mockPPDEntryDetail()
	ppd.TraceNumber = "011000010000042"
	ppd.AddendaRecordIndicator = 1
	addenda05 := mockAddenda05()
	addenda05.EntryDetailSequenceNumber = 42
	ppd.AddAddenda05(addenda05)
	batch := NewBatchPPD(mockBatchPPDHeader())
	batch.AddEntry(ppd)

	iat := mockIATEntryDetailWithAddendas()
	iat.TraceNumber = "011000010000042"
	iat.Addenda10.EntryDetailSequenceNumber = 42
	iatBatch := NewIATBatch(mockIATBatchHeaderFF())
	iatBatch.AddEntry(iat)

	file := NewFile()
	file.SetHeader(mockFileHeader())
	file.AddBatch(batch)
	file.AddIATBatch(iatBatch)

	out, err := MergeFiles([]*File{file})
	require.NoError(t, err)
	require.Len(t, out, 1)
	require.Equal(t, 1, out[0].Batches[0].GetEntries()[0].Addenda05[0].EntryDetailSequenceNumber)
	require.Equal(t, 1, out[0].IATBatches[0].Entries[0].Addenda10.EntryDetailSequenceNumber)
	require.Equal(t, 42, ppd.Addenda05[0].EntryDetailSequenceNumber)
	require.Equal(t, 42, iat.Addenda10.EntryDetailSequenceNumber)
}
