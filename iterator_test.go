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
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/moov-io/base"
	"github.com/stretchr/testify/require"
)

func TestIterator(t *testing.T) {
	t.Run("valid PPD file", func(t *testing.T) {
		where := filepath.Join("test", "testdata", "ppd-mixedDebitCredit.ach")

		file := openFile(t, where, nil)
		iter := iteratorFromFile(t, where, nil)

		ensureFileEqualsIterator(t, file, iter)
	})

	t.Run("more valid files", func(t *testing.T) {
		paths := []string{
			filepath.Join("test", "testdata", "two-micro-deposits.ach"),
			filepath.Join("test", "testdata", "web-debit.ach"),
			filepath.Join("test", "testdata", "20110805A.ach"),
		}
		for i := range paths {
			t.Logf("checking %s", paths[i])

			file := openFile(t, paths[i], nil)
			iter := iteratorFromFile(t, paths[i], nil)
			ensureFileEqualsIterator(t, file, iter)
		}
	})

	t.Run("bh-ed-ad-bh-ed-ad-ed-ad", func(t *testing.T) {
		paths := []string{
			filepath.Join("test", "testdata", "bh-ed-ad-bh-ed-ad-ed-ad.ach"),
		}
		for i := range paths {
			t.Logf("checking %s", paths[i])

			file := openFile(t, paths[i], nil)
			iter := iteratorFromFile(t, paths[i], nil)
			ensureFileEqualsIterator(t, file, iter)
		}
	})

	t.Run("NextEntry skips IAT batches", func(t *testing.T) {
		path := filepath.Join("test", "testdata", "iat-debit.ach")

		iter := iteratorFromFile(t, path, nil)

		entries := collectEntries(t, iter)
		require.Empty(t, entries)
	})

	t.Run("return examples", func(t *testing.T) {
		paths := []string{
			filepath.Join("test", "testdata", "return-WEB.ach"),
			filepath.Join("test", "testdata", "return-no-batch-controls.ach"),
			filepath.Join("test", "testdata", "return-no-file-header-control.ach"),
		}

		for i := range paths {
			t.Logf("checking %s", paths[i])

			file := openFile(t, paths[i], nil)
			iter := iteratorFromFile(t, paths[i], nil)
			ensureFileEqualsIterator(t, file, iter)
		}
	})

	t.Run("return without batch header or control", func(t *testing.T) {
		path := filepath.Join("test", "testdata", "return-no-batch-header.ach")

		iter := iteratorFromFile(t, path, nil)

		entries := collectEntries(t, iter)
		require.Len(t, entries, 2)

		// Check first EntryDetail
		ed := entries[0]
		require.Equal(t, "091400606", ed.RDFIIdentification+ed.CheckDigit)
		require.Equal(t, "Paul Jones            ", ed.IndividualName)
		require.Equal(t, "091000017611242", ed.TraceNumber)

		require.Nil(t, ed.Addenda98)
		require.Equal(t, "R01", ed.Addenda99.ReturnCode)
		require.Equal(t, "091400600000001", ed.Addenda99.OriginalTrace)
		require.Equal(t, "091000017611242", ed.Addenda99.TraceNumber)

		// Check second EntryDetail
		ed = entries[1]
		require.Equal(t, "231380104", ed.RDFIIdentification+ed.CheckDigit)
		require.Equal(t, "Best Co. #23          ", ed.IndividualName)
		require.Equal(t, "121042880000001", ed.TraceNumber)

		require.Equal(t, "C01", ed.Addenda98.ChangeCode)
		require.Equal(t, "1918171614", ed.Addenda98.CorrectedData)
		require.Equal(t, "121042880000001", ed.Addenda98.OriginalTrace)
		require.Equal(t, "091012980000088", ed.Addenda98.TraceNumber)
		require.Nil(t, ed.Addenda99)
	})

	t.Run("custom return codes", func(t *testing.T) {
		where := filepath.Join("test", "testdata", "return-PPD-custom-reason-code.ach")

		opts := &ValidateOpts{
			CustomReturnCodes: true,
		}
		file := openFile(t, where, opts)
		iter := iteratorFromFile(t, where, opts)

		ensureFileEqualsIterator(t, file, iter)
	})

	t.Run("blank file", func(t *testing.T) {
		iter := NewIterator(strings.NewReader(""))

		entries := collectEntries(t, iter)
		require.Empty(t, entries)
	})

	t.Run("short lines and has padding", func(t *testing.T) {
		fd, err := os.Open(filepath.Join("test", "testdata", "short-line.ach"))
		require.NoError(t, err)
		t.Cleanup(func() { fd.Close() })

		iter := NewIterator(fd)

		entries := collectEntries(t, iter)
		require.Len(t, entries, 1)
	})

	t.Run("whitespace in file", func(t *testing.T) {
		firstBytes, err := os.ReadFile(filepath.Join(filepath.Join("test", "testdata", "bh-ed-ad-bh-ed-ad-ed-ad.ach")))
		require.NoError(t, err)

		secondBytes, err := os.ReadFile(filepath.Join(filepath.Join("test", "testdata", "return-no-file-header-control.ach")))
		require.NoError(t, err)

		checkBytes := func(t *testing.T, data []byte) {
			t.Helper()

			iter := NewIterator(bytes.NewReader(data))

			entries := collectEntries(t, iter)
			require.Len(t, entries, 4)
		}

		t.Run("first then second", func(t *testing.T) {
			data := append(firstBytes, append([]byte("\n  \n"), secondBytes...)...)
			checkBytes(t, data)
		})

		t.Run("second then first", func(t *testing.T) {
			data := append(secondBytes, append([]byte("\n  \n"), firstBytes...)...)
			checkBytes(t, data)
		})
	})

	t.Run("allSpaces", func(t *testing.T) {
		require.True(t, allSpaces("\n"))
		require.True(t, allSpaces("\n \r\n"))

		require.False(t, allSpaces(""))
		require.False(t, allSpaces("abc"))
	})

	t.Run("max lines error", func(t *testing.T) {
		// Create a simple ACH file content
		content := `101 121042882 2313801042308080808A094101Federal Reserve Bank   My Bank Name
5220ACME Corporation                    121042882 PPDPAYROLL         000000   1121042880000001
622121042882123456789        0100000000ABC##jvkdjfuiwnWade Arnold             1121042880000001
82200000020012104288000000000000000100000000121042882                          121042880000001
90000010000010000000100042882000000000000000010000
9999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999
9999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999`

		iter := NewIterator(strings.NewReader(content))
		iter.SetMaxLines(5) // Set low max lines to trigger error

		// Collect entries but expect error
		var entries []*EntryDetail
		for {
			bh, ed, err := iter.NextEntry()
			if err != nil {
				// Expect max lines error
				require.Contains(t, err.Error(), "maximum")
				break
			}
			if bh == nil && ed == nil {
				break
			}
			if bh != nil && ed != nil {
				entries = append(entries, ed)
			}
		}
		require.Len(t, entries, 1)
	})

	t.Run("truncated addenda record", func(t *testing.T) {
		// A 1-character addenda line must be padded to RecordLength. parseAddenda
		// slices [1:3] and panics on the raw input.
		content := `101 121042882 2313801042308080808A094101Federal Reserve Bank   My Bank Name
5220ACME Corporation                    121042882 PPDPAYROLL         000000   1121042880000001
622121042882123456789        0100000000ABC##jvkdjfuiwnWade Arnold             1121042880000001
7
82200000020012104288000000000000000100000000121042882                          121042880000001
90000010000010000000100042882000000000000000010000`

		iter := NewIterator(strings.NewReader(content))
		header, entry, err := iter.NextEntry()
		require.NoError(t, err)
		require.NotNil(t, header)
		require.NotNil(t, entry)
		require.Equal(t, "121042880000001", entry.TraceNumber)
		require.Empty(t, entry.Addenda05)

		header, entry, err = iter.NextEntry()
		require.NoError(t, err)
		require.Nil(t, header)
		require.Nil(t, entry)
	})

	t.Run("line longer than the scanner buffer", func(t *testing.T) {
		// Records are read at most RecordLength characters at a time, as Reader.Read does,
		// so a line over bufio.MaxScanTokenSize doesn't stop the scanner.
		content := `101 121042882 2313801042308080808A094101Federal Reserve Bank   My Bank Name
5220ACME Corporation                    121042882 PPDPAYROLL         000000   1121042880000001
622121042882123456789        0100000000ABC##jvkdjfuiwnWade Arnold             1121042880000001
` + strings.Repeat("9", bufio.MaxScanTokenSize+1) + "\n"

		iter := NewIterator(strings.NewReader(content))
		entries := collectEntries(t, iter)
		require.Len(t, entries, 1)
		require.Equal(t, "121042880000001", entries[0].TraceNumber)
	})

	t.Run("read error", func(t *testing.T) {
		// A read error must be returned instead of a clean end of file.
		content := `101 121042882 2313801042308080808A094101Federal Reserve Bank   My Bank Name
5220ACME Corporation                    121042882 PPDPAYROLL         000000   1121042880000001
`
		readErr := errors.New("read failed")
		iter := NewIterator(io.MultiReader(strings.NewReader(content), iotest.ErrReader(readErr)))

		_, _, err := iter.NextEntry()
		require.ErrorIs(t, err, readErr)
	})

	t.Run("read error returned with data", func(t *testing.T) {
		// The iterator stops at the error before it parses the records that came with it.
		raw, err := os.ReadFile(filepath.Join("test", "testdata", "ppd-debit.ach"))
		require.NoError(t, err)
		readErr := errors.New("read failed")
		iter := NewIterator(&dataErrReader{data: raw, err: readErr})

		bh, ed, err := iter.NextEntry()
		require.ErrorIs(t, err, readErr)
		require.Nil(t, bh)
		require.Nil(t, ed)
	})

	t.Run("read error with later records still buffered", func(t *testing.T) {
		// Header and entry arrive in a successful Read. The following records
		// (addenda or batch control) arrive with a read error. Do not return the entry.
		path := filepath.Join("test", "testdata", "ppd-debit.ach")
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		records := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
		require.GreaterOrEqual(t, len(records), 4)
		require.True(t, strings.HasPrefix(records[2], "6"))
		readErr := errors.New("read failed")
		iter := NewIterator(&splitErrReader{
			prefix: []byte(strings.Join(records[:3], "\n") + "\n"),
			rest:   []byte(strings.Join(records[3:], "\n") + "\n"),
			err:    readErr,
		})

		bh, ed, err := iter.NextEntry()
		require.ErrorIs(t, err, readErr)
		require.Nil(t, bh)
		require.Nil(t, ed)
	})

	t.Run("fixed-width file", func(t *testing.T) {
		where := filepath.Join("test", "testdata", "ppd-debit-fixedLength.ach")

		file := openFile(t, where, nil)
		iter := iteratorFromFile(t, where, nil)

		ensureFileEqualsIterator(t, file, iter)
	})

	t.Run("fixed-width file larger than the scanner buffer", func(t *testing.T) {
		batch := NewBatchPPD(mockBatchPPDHeader())
		for n := 1; n <= 1000; n++ {
			entry := mockPPDEntryDetail()
			entry.SetTraceNumber(batch.GetHeader().ODFIIdentification, n)
			batch.AddEntry(entry)
		}
		require.NoError(t, batch.Create())

		f := NewFile()
		f.SetHeader(mockFileHeader())
		f.AddBatch(batch)
		require.NoError(t, f.Create())

		var buf bytes.Buffer
		require.NoError(t, NewWriter(&buf).Write(f))
		content := strings.ReplaceAll(buf.String(), "\n", "")
		require.Greater(t, len(content), bufio.MaxScanTokenSize)

		file, err := NewReader(strings.NewReader(content)).Read()
		require.NoError(t, err)
		require.Len(t, file.Batches[0].GetEntries(), 1000)

		ensureFileEqualsIterator(t, &file, NewIterator(strings.NewReader(content)))
	})

	t.Run("fixed-width file with multibyte characters", func(t *testing.T) {
		bs, err := os.ReadFile(filepath.Join("test", "testdata", "ppd-debit-fixedLength.ach"))
		require.NoError(t, err)

		// Swap one ASCII letter for a multibyte UTF-8 character, keeping the single line's
		// rune count an exact multiple of the 94-character record length. Validation is
		// skipped since NACHA field rules reject non-ASCII characters outright.
		data := strings.Replace(string(bs), "achdestname", "achdestnáme", 1)
		require.NotEqual(t, string(bs), data)

		iter := NewIterator(strings.NewReader(data))
		iter.SetValidation(&ValidateOpts{SkipAll: true})

		_, _, err = iter.NextEntry()
		require.NoError(t, err)

		header := iter.GetHeader()
		require.NotNil(t, header)
		require.Equal(t, "achdestnáme", header.ImmediateDestinationName)
	})

	t.Run("get header and control", func(t *testing.T) {
		iter := iteratorFromFile(t, filepath.Join("test", "testdata", "ppd-mixedDebitCredit.ach"), nil)

		// Consume all entries
		entries := collectEntries(t, iter)
		require.Len(t, entries, 3)

		header := iter.GetHeader()
		require.NotNil(t, header)
		require.Equal(t, "231380104", header.ImmediateDestination)

		control := iter.GetControl()
		require.NotNil(t, control)
		require.Equal(t, 3, control.EntryAddendaCount)
	})
}

func openFile(t *testing.T, where string, opts *ValidateOpts) *File {
	t.Helper()

	fd, err := os.Open(where)
	require.NoError(t, err)

	t.Cleanup(func() { fd.Close() })

	r := NewReader(fd)
	r.SetValidation(opts)

	file, err := r.Read()
	if err != nil {
		if !base.Has(err, ErrFileHeader) {
			require.NoError(t, err)
			return nil
		}
	}
	return &file
}

func iteratorFromFile(t *testing.T, where string, opts *ValidateOpts) *Iterator {
	t.Helper()

	fd, err := os.Open(where)
	require.NoError(t, err)

	t.Cleanup(func() { fd.Close() })

	iter := NewIterator(fd)
	if opts != nil {
		iter.SetValidation(opts)
	}
	return iter
}

func ensureFileEqualsIterator(t *testing.T, file *File, iter *Iterator) {
	t.Helper()

	for i := range file.Batches {
		bh := file.Batches[i].GetHeader()
		entries := file.Batches[i].GetEntries()
		for j := range entries {
			ed := entries[j]

			ibh, ied, err := iter.NextEntry()
			require.NoError(t, err, "iterator batch[%d], entry[%d] error: %v", i, j, err)

			if ibh != nil && ied == nil {
				t.Fatal("Iterator returned BatchHeader with nil EntryDetail")
			}

			require.True(t, bh.Equal(ibh), "batch[%d] headers", i)
			require.Equal(t, ed, ied, "batch[%d] entry[%d] details", i, j)

			require.Equal(t, ed.Addenda02, ied.Addenda02)
			require.Equal(t, ed.Addenda05, ied.Addenda05)

			require.Equal(t, ed.Addenda98, ied.Addenda98)
			require.Equal(t, ed.Addenda98Refused, ied.Addenda98Refused)

			require.Equal(t, ed.Addenda99, ied.Addenda99)
			require.Equal(t, ed.Addenda99Contested, ied.Addenda99Contested)
			require.Equal(t, ed.Addenda99Dishonored, ied.Addenda99Dishonored)
		}
	}
}

func ensureFileEqualsIATIterator(t *testing.T, file *File, iter *Iterator) {
	t.Helper()

	for i := range file.IATBatches {
		bh := file.IATBatches[i].GetHeader()
		entries := file.IATBatches[i].GetEntries()
		for j := range entries {
			ibh, ied, err := iter.NextIATEntry()
			require.NoError(t, err, "iterator IAT batch[%d], entry[%d] error: %v", i, j, err)
			require.NotNil(t, ibh, "IAT batch[%d] entry[%d] header", i, j)
			require.NotNil(t, ied, "IAT batch[%d] entry[%d] details", i, j)

			require.True(t, bh.Equal(ibh), "IAT batch[%d] headers", i)
			// Compares the addenda too: Addenda10 to Addenda18, Addenda98 and Addenda99.
			require.Equal(t, entries[j], ied, "IAT batch[%d] entry[%d] details", i, j)
		}
	}

	bh, ed, err := iter.NextIATEntry()
	require.NoError(t, err)
	require.Nil(t, bh)
	require.Nil(t, ed)
}

func collectEntries(t *testing.T, iter *Iterator) []*EntryDetail {
	t.Helper()

	var entries []*EntryDetail
	for {
		bh, ed, err := iter.NextEntry()
		if err != nil {
			t.Fatal(err)
		}
		if bh == nil && ed == nil {
			break
		}
		if bh != nil && ed == nil {
			t.Fatal("Iterator returned BatchHeader with nil EntryDetail")
		}
		if bh != nil && ed != nil {
			entries = append(entries, ed)
		}
	}
	return entries
}

func TestIterator_MultipleAddenda(t *testing.T) {
	for _, count := range []int{1, 2, 5} {
		t.Run(fmt.Sprintf("addenda-%d", count), func(t *testing.T) {
			batch := NewBatchCTX(mockBatchCTXHeader())
			for n := 1; n <= 2; n++ {
				entry := mockCTXEntryDetail()
				entry.SetTraceNumber(batch.GetHeader().ODFIIdentification, n)
				entry.SetCATXAddendaRecords(count)
				entry.AddendaRecordIndicator = 1
				for j := 0; j < count; j++ {
					addenda := NewAddenda05()
					addenda.PaymentRelatedInformation = fmt.Sprintf("Invoice %d-%d", n, j+1)
					entry.AddAddenda05(addenda)
				}
				batch.AddEntry(entry)
			}
			require.NoError(t, batch.Create())
			file := NewFile()
			file.SetHeader(mockFileHeader())
			file.AddBatch(batch)
			require.NoError(t, file.Create())
			var buf bytes.Buffer
			require.NoError(t, NewWriter(&buf).Write(file))

			parsed, err := NewReader(bytes.NewReader(buf.Bytes())).Read()
			require.NoError(t, err)
			require.Len(t, parsed.Batches[0].GetEntries(), 2)
			for _, entry := range parsed.Batches[0].GetEntries() {
				require.Len(t, entry.Addenda05, count)
			}
			for _, layout := range []string{"complete", "EOF after addenda", "blank lines between addenda", "truncated addenda between records"} {
				t.Run(layout, func(t *testing.T) {
					data := buf.String()
					if layout == "EOF after addenda" {
						data = strings.SplitN(data, "\n8", 2)[0]
					} else if layout == "blank lines between addenda" {
						data = strings.ReplaceAll(data, "\n7", "\n\n  \n7")
					} else if layout == "truncated addenda between records" {
						data = strings.Replace(data, "\n7", "\n7\n7", 1)
					}
					iter := NewIterator(strings.NewReader(data))
					for _, expected := range parsed.Batches[0].GetEntries() {
						header, entry, err := iter.NextEntry()
						require.NoError(t, err)
						require.NotNil(t, header)
						require.NotNil(t, entry)
						require.Equal(t, expected.TraceNumber, entry.TraceNumber)
						require.Equal(t, expected.Amount, entry.Amount)
						require.Len(t, entry.Addenda05, count)
						for j, addenda := range expected.Addenda05 {
							require.Equal(t, addenda.PaymentRelatedInformation, entry.Addenda05[j].PaymentRelatedInformation)
							require.Equal(t, addenda.SequenceNumber, entry.Addenda05[j].SequenceNumber)
							require.Equal(t, addenda.EntryDetailSequenceNumber, entry.Addenda05[j].EntryDetailSequenceNumber)
						}
						if layout == "blank lines between addenda" || layout == "truncated addenda between records" {
							// Extra lines bump LineNumber, so compare the rest of the record.
							expected = entryWithoutLineNumbers(expected)
							entry = entryWithoutLineNumbers(entry)
						}
						require.Equal(t, expected, entry)
					}
					header, entry, err := iter.NextEntry()
					require.NoError(t, err)
					require.Nil(t, header)
					require.Nil(t, entry)
				})
			}
		})
	}
}

func entryWithoutLineNumbers(ed *EntryDetail) *EntryDetail {
	if ed == nil {
		return nil
	}
	cp := *ed
	cp.LineNumber = 0
	if len(ed.Addenda05) == 0 {
		return &cp
	}
	cp.Addenda05 = make([]*Addenda05, len(ed.Addenda05))
	for i, a := range ed.Addenda05 {
		ac := *a
		ac.LineNumber = 0
		cp.Addenda05[i] = &ac
	}
	return &cp
}

func TestIterator_IAT(t *testing.T) {
	t.Run("IAT files", func(t *testing.T) {
		paths := []string{
			filepath.Join("test", "testdata", "iat-debit.ach"),
			filepath.Join("test", "testdata", "iat-mixedDebitCredit.ach"),
			filepath.Join("test", "testdata", "iat-addenda98.ach"),
			filepath.Join("test", "testdata", "iat-addenda99.ach"),
			filepath.Join("test", "testdata", "20180713-IAT.ach"),
			filepath.Join("test", "testdata", "20180716-IAT-A17.ach"),
			filepath.Join("test", "testdata", "20180716-IAT-A17-A18.ach"),
			filepath.Join("test", "testdata", "flattenIATBatchesMultipleBatchHeaders.ach"),
			filepath.Join("test", "ach-iat-read", "iat-credit.ach"),
		}
		for _, path := range paths {
			t.Run(filepath.Base(path), func(t *testing.T) {
				file := openFile(t, path, nil)
				require.NotEmpty(t, file.IATBatches)

				ensureFileEqualsIATIterator(t, file, iteratorFromFile(t, path, nil))
			})
		}
	})

	t.Run("IAT and other batches in one file", func(t *testing.T) {
		path := filepath.Join("test", "testdata", "20110805A.ach")
		file := openFile(t, path, nil)
		require.NotEmpty(t, file.Batches)
		require.NotEmpty(t, file.IATBatches)

		// Each method reads its own kind of batch and skips the other.
		iter := iteratorFromFile(t, path, nil)
		ensureFileEqualsIterator(t, file, iter)
		bh, ed, err := iter.NextEntry()
		require.NoError(t, err)
		require.Nil(t, bh)
		require.Nil(t, ed)

		ensureFileEqualsIATIterator(t, file, iteratorFromFile(t, path, nil))
	})

	t.Run("file without IAT batches", func(t *testing.T) {
		iter := iteratorFromFile(t, filepath.Join("test", "testdata", "ppd-debit.ach"), nil)

		bh, ed, err := iter.NextIATEntry()
		require.NoError(t, err)
		require.Nil(t, bh)
		require.Nil(t, ed)
	})

	t.Run("no line breaks", func(t *testing.T) {
		path := filepath.Join("test", "testdata", "20180716-IAT-A17-A18.ach")
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		data := strings.ReplaceAll(string(raw), "\n", "")

		file, err := NewReader(strings.NewReader(data)).Read()
		require.NoError(t, err)
		require.NotEmpty(t, file.IATBatches)

		ensureFileEqualsIATIterator(t, &file, NewIterator(strings.NewReader(data)))
	})

	t.Run("invalid IAT entry", func(t *testing.T) {
		iter := iteratorFromFile(t, filepath.Join("test", "testdata", "iat-invalidEntryDetail.ach"), nil)

		bh, ed, err := iter.NextIATEntry()
		require.Error(t, err)
		require.Nil(t, bh)
		require.Nil(t, ed)
	})

	t.Run("max lines error", func(t *testing.T) {
		iter := iteratorFromFile(t, filepath.Join("test", "testdata", "iat-debit.ach"), nil)
		iter.SetMaxLines(3)

		_, _, err := iter.NextIATEntry()
		require.ErrorIs(t, err, ErrFileTooLong)
	})

	t.Run("read error returned with data", func(t *testing.T) {
		raw, err := os.ReadFile(filepath.Join("test", "testdata", "iat-debit.ach"))
		require.NoError(t, err)
		readErr := errors.New("read failed")
		iter := NewIterator(&dataErrReader{data: raw, err: readErr})

		bh, ed, err := iter.NextIATEntry()
		require.ErrorIs(t, err, readErr)
		require.Nil(t, bh)
		require.Nil(t, ed)
	})

	t.Run("read error with addenda still buffered", func(t *testing.T) {
		// Header, IAT batch header and entry arrive in a successful Read. The addenda
		// and batch control arrive with a read error. Do not return the entry.
		path := filepath.Join("test", "testdata", "iat-debit.ach")
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		records := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
		require.GreaterOrEqual(t, len(records), 4)
		require.True(t, strings.HasPrefix(records[2], "6"))
		require.True(t, strings.HasPrefix(records[3], "7"))
		readErr := errors.New("read failed")
		iter := NewIterator(&splitErrReader{
			prefix: []byte(strings.Join(records[:3], "\n") + "\n"),
			rest:   []byte(strings.Join(records[3:], "\n") + "\n"),
			err:    readErr,
		})

		bh, ed, err := iter.NextIATEntry()
		require.ErrorIs(t, err, readErr)
		require.Nil(t, bh)
		require.Nil(t, ed)
	})

	t.Run("missing mandatory addenda", func(t *testing.T) {
		// The first of two entries lacks its Addenda10.
		path := filepath.Join("test", "testdata", "iat-mixedDebitCredit.ach")
		data := changedRecords(t, path, func(records []string) []string {
			n := slices.IndexFunc(records, func(record string) bool { return strings.HasPrefix(record, "710") })
			require.NotEqual(t, -1, n)
			return slices.Delete(records, n, n+1)
		})
		_, err := NewReader(bytes.NewReader(data)).Read()
		require.ErrorContains(t, err, "Addenda10")

		bh, ed, err := NewIterator(bytes.NewReader(data)).NextIATEntry()
		require.ErrorIs(t, err, ErrFieldInclusion)
		require.ErrorContains(t, err, "Addenda10")
		require.Nil(t, bh)
		require.Nil(t, ed)

		// Without validation the entry is returned as it is.
		iter := NewIterator(bytes.NewReader(data))
		iter.SetValidation(&ValidateOpts{SkipAll: true})
		_, ed, err = iter.NextIATEntry()
		require.NoError(t, err)
		require.Nil(t, ed.Addenda10)
		require.NotNil(t, ed.Addenda11)
	})

	t.Run("input ends within the addenda", func(t *testing.T) {
		path := filepath.Join("test", "testdata", "iat-debit.ach")
		data := changedRecords(t, path, func(records []string) []string {
			// File header, batch header, entry, Addenda10 and Addenda11.
			require.True(t, strings.HasPrefix(records[4], "711"))
			return records[:5]
		})

		_, _, err := NewIterator(bytes.NewReader(data)).NextIATEntry()
		require.ErrorIs(t, err, ErrFieldInclusion)
		require.ErrorContains(t, err, "Addenda12")
	})

	t.Run("batch control does not match", func(t *testing.T) {
		path := filepath.Join("test", "testdata", "iat-debit.ach")
		changes := map[string]func(control string) string{
			"entry hash":  func(control string) string { return control[:10] + "0000000001" + control[20:] },
			"total debit": func(control string) string { return control[:20] + "000000000001" + control[32:] },
		}
		for name, change := range changes {
			t.Run(name, func(t *testing.T) {
				data := changedRecords(t, path, func(records []string) []string {
					require.True(t, strings.HasPrefix(records[12], "822"))
					records[12] = change(records[12])
					return records
				})
				_, err := NewReader(bytes.NewReader(data)).Read()
				require.Error(t, err)

				bh, ed, err := NewIterator(bytes.NewReader(data)).NextIATEntry()
				var batchErr *BatchError
				require.ErrorAs(t, err, &batchErr)
				require.ErrorContains(t, err, "out-of-balance with batch control")
				require.Nil(t, bh)
				require.Nil(t, ed)

				// BypassBatchValidation skips the check, as it does for Reader.Read.
				opts := &ValidateOpts{BypassBatchValidation: true}
				iter := NewIterator(bytes.NewReader(data))
				iter.SetValidation(opts)
				ensureFileEqualsIATIterator(t, openFile(t, path, opts), iter)
			})
		}
	})

	t.Run("invalid batch of the other kind", func(t *testing.T) {
		// Each method skips the other kind of batch but still checks it, as Reader.Read does.
		path := filepath.Join("test", "testdata", "20110805A.ach")
		badEntryHash := func(control string) string { return control[:10] + "0000000001" + control[20:] }

		data := changedRecords(t, path, func(records []string) []string {
			n := slices.IndexFunc(records, func(record string) bool { return strings.HasPrefix(record, "8") })
			records[n] = badEntryHash(records[n]) // the first batch, which is not IAT
			return records
		})
		var batchErr *BatchError
		_, _, err := NewIterator(bytes.NewReader(data)).NextIATEntry()
		require.ErrorAs(t, err, &batchErr)
		require.ErrorContains(t, err, "(PPD) EntryHash")

		data = changedRecords(t, path, func(records []string) []string {
			n := slices.IndexFunc(records, func(record string) bool {
				return strings.HasPrefix(record, "5") && record[50:53] == IAT
			})
			n += slices.IndexFunc(records[n:], func(record string) bool { return strings.HasPrefix(record, "8") })
			records[n] = badEntryHash(records[n]) // the first IAT batch
			return records
		})
		iter := NewIterator(bytes.NewReader(data))
		for {
			bh, _, err := iter.NextEntry()
			if err != nil {
				require.ErrorAs(t, err, &batchErr)
				require.ErrorContains(t, err, "(IAT) EntryHash")
				break
			}
			require.NotNil(t, bh, "NextEntry ended without an error")
		}
	})

	t.Run("invalid IAT control is not returned on a later call", func(t *testing.T) {
		// A control record that fails its own Validate is rejected before Reader
		// clears IATCurrentBatch. Continuing must not yield the withheld last entry.
		path := filepath.Join("test", "testdata", "iat-debit.ach")
		data := changedRecords(t, path, func(records []string) []string {
			require.True(t, strings.HasPrefix(records[12], "822"))
			records[12] = "8999" + records[12][4:]
			return records
		})
		iter := NewIterator(bytes.NewReader(data))

		bh, ed, err := iter.NextIATEntry()
		require.Error(t, err)
		require.ErrorContains(t, err, "ServiceClassCode")
		require.Nil(t, bh)
		require.Nil(t, ed)

		bh, ed, err = iter.NextIATEntry()
		require.NoError(t, err)
		require.Nil(t, bh)
		require.Nil(t, ed)
	})

	t.Run("invalid later entry is not mixed into an earlier entry", func(t *testing.T) {
		// After a valid entry, a second entry that fails Validate must not be
		// applied as addenda onto the first entry on a later call.
		path := filepath.Join("test", "testdata", "iat-mixedDebitCredit.ach")
		data := changedRecords(t, path, func(records []string) []string {
			require.True(t, strings.HasPrefix(records[13], "622"))
			records[13] = "690" + records[13][3:]
			return records
		})
		iter := NewIterator(bytes.NewReader(data))

		bh, ed, err := iter.NextIATEntry()
		require.NoError(t, err)
		require.NotNil(t, bh)
		require.NotNil(t, ed)
		require.Equal(t, CheckingDebit, ed.TransactionCode)
		require.Equal(t, "BEK Solutions", strings.TrimSpace(ed.Addenda11.OriginatorName))
		first := ed

		bh, ed, err = iter.NextIATEntry()
		require.Error(t, err)
		require.Nil(t, bh)
		require.Nil(t, ed)

		bh, ed, err = iter.NextIATEntry()
		require.Error(t, err)
		require.ErrorContains(t, err, "addenda outside of entry")
		require.Nil(t, bh)
		require.Nil(t, ed)
		require.Equal(t, "BEK Enterprises", strings.TrimSpace(first.Addenda10.Name))
		require.Equal(t, "BEK Solutions", strings.TrimSpace(first.Addenda11.OriginatorName))
	})
}

// changedRecords returns the records of the file at path after change, one per line.
func changedRecords(t *testing.T, path string, change func(records []string) []string) []byte {
	t.Helper()

	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	records := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	return []byte(strings.Join(change(records), "\n") + "\n")
}

// dataErrReader returns its data and err from the same Read call, as an io.Reader may.
type dataErrReader struct {
	data []byte
	err  error
}

func (r *dataErrReader) Read(p []byte) (int, error) {
	n := copy(p, r.data)
	r.data = r.data[n:]
	return n, r.err
}

// splitErrReader returns prefix with no error, then rest with err.
type splitErrReader struct {
	prefix []byte
	rest   []byte
	err    error
}

func (r *splitErrReader) Read(p []byte) (int, error) {
	if len(r.prefix) > 0 {
		n := copy(p, r.prefix)
		r.prefix = r.prefix[n:]
		return n, nil
	}
	n := copy(p, r.rest)
	r.rest = r.rest[n:]
	return n, r.err
}
