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
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// valueBatcher is a Batcher whose values can't be compared with ==.
type valueBatcher struct {
	Batcher
	tags []string
}

func removeTestEntry(account string, amount, seq int) *EntryDetail {
	ed := NewEntryDetail()
	ed.TransactionCode = CheckingCredit
	ed.SetRDFI("231380104")
	ed.DFIAccountNumber = account
	ed.Amount = amount
	ed.IndividualName = "Receiver " + account
	ed.SetTraceNumber("12104288", seq)
	return ed
}

func removeTestBatch(t *testing.T, secCode string, entries ...*EntryDetail) Batcher {
	t.Helper()
	bh := NewBatchHeader()
	bh.ServiceClassCode = CreditsOnly
	bh.CompanyName = "ACME Corporation"
	bh.CompanyIdentification = "121042882"
	bh.StandardEntryClassCode = secCode
	bh.CompanyEntryDescription = "PAYMENTS"
	bh.EffectiveEntryDate = "261224"
	bh.ODFIIdentification = "12104288"
	batch, err := NewBatch(bh)
	require.NoError(t, err)
	for _, entry := range entries {
		batch.AddEntry(entry)
	}
	require.NoError(t, batch.Create())
	return batch
}

func removeTestFile(t *testing.T, batches ...Batcher) *File {
	t.Helper()
	file := NewFile()
	file.SetHeader(mockFileHeader())
	for _, batch := range batches {
		file.AddBatch(batch)
	}
	require.NoError(t, file.Create())
	require.NoError(t, file.Validate())
	return file
}

// invoiceBatch pays $100.00 to the same vendor each time. Only the invoice and trace number differ.
func invoiceBatch(t *testing.T, invoice string, seq int) Batcher {
	t.Helper()
	entry := removeTestEntry("111", 10000, seq)
	addenda := NewAddenda05()
	addenda.PaymentRelatedInformation = invoice
	entry.AddAddenda05(addenda)
	entry.AddendaRecordIndicator = 1
	return removeTestBatch(t, CCD, entry)
}

func returnTestBatch(t *testing.T, seq int) Batcher {
	t.Helper()
	entry := removeTestEntry("111", 10000, seq)
	entry.TransactionCode = CheckingReturnNOCCredit
	entry.Category = CategoryReturn
	entry.Addenda99 = mockAddenda99()
	entry.AddendaRecordIndicator = 1
	return removeTestBatch(t, PPD, entry)
}

func nocTestBatch(t *testing.T, seq int) Batcher {
	t.Helper()
	entry := removeTestEntry("111", 0, seq)
	entry.TransactionCode = CheckingReturnNOCCredit
	entry.Category = CategoryNOC
	entry.Addenda98 = mockAddenda98()
	entry.AddendaRecordIndicator = 1
	return removeTestBatch(t, COR, entry)
}

// requireSameBatches checks that got has exactly these objects, in this order.
func requireSameBatches(t *testing.T, got []Batcher, expected ...Batcher) {
	t.Helper()
	require.Len(t, got, len(expected))
	for i := range expected {
		require.Same(t, expected[i], got[i], "batch at index %d", i)
	}
}

func TestBatch__EqualRepeatedEntries(t *testing.T) {
	batch := func(entries ...*EntryDetail) Batcher { return removeTestBatch(t, PPD, entries...) }
	a := func(seq int) *EntryDetail { return removeTestEntry("111", 2500, seq) }
	b := func(seq int) *EntryDetail { return removeTestEntry("222", 100, seq) }
	c := func(seq int) *EntryDetail { return removeTestEntry("333", 200, seq) }
	d := func(seq int) *EntryDetail { return removeTestEntry("444", 70000, seq) }
	e := func(seq int) *EntryDetail { return removeTestEntry("555", 80000, seq) }

	cases := []struct {
		name     string
		one, two Batcher
		expected bool
	}{
		{"same entry twice", batch(a(1), a(2)), batch(a(3), a(4)), true},
		{"another order", batch(a(1), b(2), a(3)), batch(b(1), a(2), a(3)), true},
		{"other entries next to a repeated one", batch(a(1), a(2), b(3), c(4)), batch(a(1), a(2), d(3), e(4)), false},
		{"repeated on one side", batch(a(1), a(2)), batch(a(1), b(2)), false},
		{"repeated a different number of times", batch(a(1), a(2), b(3)), batch(a(1), b(2), b(3)), false},
		{"other length", batch(a(1), a(2)), batch(a(1)), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.expected, tc.one.Equal(tc.two))
			require.Equal(t, tc.expected, tc.two.Equal(tc.one))
			require.True(t, tc.one.Equal(tc.one))
			require.True(t, tc.two.Equal(tc.two))
		})
	}
}

func TestFile__RemoveBatchOnlyGiven(t *testing.T) {
	t.Run("equal batches", func(t *testing.T) {
		for i := range 3 {
			batches := []Batcher{invoiceBatch(t, "invoice 1", 1), invoiceBatch(t, "invoice 2", 2), invoiceBatch(t, "invoice 3", 3)}
			require.True(t, batches[0].Equal(batches[1]))
			file := removeTestFile(t, batches...)

			file.RemoveBatch(batches[i])
			expected := make([]Batcher, 0, len(batches)-1)
			for j := range batches {
				if j != i {
					expected = append(expected, batches[j])
				}
			}
			requireSameBatches(t, file.Batches, expected...)

			// Two payments of $100.00 are left
			require.NoError(t, file.Create())
			require.NoError(t, file.Validate())
			require.Equal(t, 20000, file.Control.TotalCreditEntryDollarAmountInFile)
		}
	})

	t.Run("nothing differs", func(t *testing.T) {
		first, second := invoiceBatch(t, "invoice 1", 1), invoiceBatch(t, "invoice 1", 1)
		file := NewFile()
		file.AddBatch(first)
		file.AddBatch(second)
		file.RemoveBatch(second)
		requireSameBatches(t, file.Batches, first)
	})

	t.Run("repeated entry", func(t *testing.T) {
		repeated := removeTestBatch(t, PPD, removeTestEntry("111", 2500, 1), removeTestEntry("111", 2500, 2))
		other := removeTestBatch(t, PPD, removeTestEntry("222", 100, 3))
		file := removeTestFile(t, repeated, other)
		file.RemoveBatch(repeated)
		requireSameBatches(t, file.Batches, other)
	})

	t.Run("different batch with the same repeated entry", func(t *testing.T) {
		first := removeTestBatch(t, PPD, removeTestEntry("111", 2500, 1), removeTestEntry("111", 2500, 2), removeTestEntry("222", 100, 3), removeTestEntry("333", 200, 4))
		second := removeTestBatch(t, PPD, removeTestEntry("111", 2500, 5), removeTestEntry("111", 2500, 6), removeTestEntry("444", 70000, 7), removeTestEntry("555", 80000, 8))
		file := removeTestFile(t, first, second)
		file.RemoveBatch(first)
		requireSameBatches(t, file.Batches, second)
	})

	t.Run("ADV", func(t *testing.T) {
		adv := mockBatchADV(t)
		file := NewFile()
		file.AddBatch(adv)
		file.RemoveBatch(adv)
		require.Empty(t, file.Batches)
	})

	t.Run("returns", func(t *testing.T) {
		first, second := returnTestBatch(t, 1), returnTestBatch(t, 2)
		file := removeTestFile(t, first, second)
		file.RemoveBatch(second)
		requireSameBatches(t, file.Batches, first)
		requireSameBatches(t, file.ReturnEntries, first)
	})

	t.Run("return that isn't in ReturnEntries", func(t *testing.T) {
		first, second := returnTestBatch(t, 1), returnTestBatch(t, 2)
		file := removeTestFile(t, first)
		file.Batches = append(file.Batches, second)
		file.RemoveBatch(second)
		requireSameBatches(t, file.Batches, first)
		requireSameBatches(t, file.ReturnEntries, first)
	})

	t.Run("notifications of change", func(t *testing.T) {
		first, second := nocTestBatch(t, 1), nocTestBatch(t, 2)
		file := removeTestFile(t, first, second)
		file.RemoveBatch(second)
		requireSameBatches(t, file.Batches, first)
		requireSameBatches(t, file.NotificationOfChange, first)
	})

	t.Run("while ranging", func(t *testing.T) {
		keep := removeTestBatch(t, PPD, removeTestEntry("222", 100, 4))
		file := removeTestFile(t, invoiceBatch(t, "invoice 1", 1), invoiceBatch(t, "invoice 2", 2), invoiceBatch(t, "invoice 3", 3), keep)
		for _, batch := range file.Batches {
			if batch.GetHeader().StandardEntryClassCode == CCD {
				file.RemoveBatch(batch)
			}
		}
		requireSameBatches(t, file.Batches, keep)
	})

	t.Run("added twice", func(t *testing.T) {
		batch, other := invoiceBatch(t, "invoice 1", 1), invoiceBatch(t, "invoice 2", 2)
		file := NewFile()
		file.AddBatch(batch)
		file.AddBatch(other)
		file.AddBatch(batch)
		file.RemoveBatch(batch)
		requireSameBatches(t, file.Batches, other)
	})
}

// A copy, such as a batch from the same file read again, removes one batch.
func TestFile__RemoveBatchCopy(t *testing.T) {
	t.Run("only one is equal", func(t *testing.T) {
		batch, other := invoiceBatch(t, "invoice 1", 1), removeTestBatch(t, PPD, removeTestEntry("222", 100, 2))
		file := removeTestFile(t, batch, other)
		file.RemoveBatch(invoiceBatch(t, "invoice 1", 7)) // other trace number
		requireSameBatches(t, file.Batches, other)
	})

	t.Run("trace number decides", func(t *testing.T) {
		first, second := invoiceBatch(t, "invoice 1", 1), invoiceBatch(t, "invoice 2", 2)
		file := removeTestFile(t, first, second)
		wanted := invoiceBatch(t, "invoice 2", 2)
		require.Equal(t, first.GetHeader().BatchNumber, wanted.GetHeader().BatchNumber) // the batch number says first
		file.RemoveBatch(wanted)
		requireSameBatches(t, file.Batches, first)
	})

	t.Run("trace number decides in another order", func(t *testing.T) {
		pair := func(seq1, seq2 int) Batcher {
			return removeTestBatch(t, PPD, removeTestEntry("111", 2500, seq1), removeTestEntry("111", 2500, seq2))
		}
		first, second, wanted := pair(1, 2), pair(3, 4), pair(3, 4)
		file := removeTestFile(t, first, second)
		slices.Reverse(wanted.GetEntries())
		require.Equal(t, first.GetHeader().BatchNumber, wanted.GetHeader().BatchNumber) // the batch number says first
		file.RemoveBatch(wanted)
		requireSameBatches(t, file.Batches, first)
	})

	t.Run("then the batch number", func(t *testing.T) {
		first, second := invoiceBatch(t, "invoice 1", 1), invoiceBatch(t, "invoice 2", 1)
		contents := writeFileString(t, removeTestFile(t, first, second))
		read := func() *File {
			file, err := NewReader(strings.NewReader(contents)).Read()
			require.NoError(t, err)
			return &file
		}
		file, again := read(), read()
		expected := file.Batches[0]
		file.RemoveBatch(again.Batches[1])
		requireSameBatches(t, file.Batches, expected)
	})

	t.Run("then the first", func(t *testing.T) {
		first, second := invoiceBatch(t, "invoice 1", 1), invoiceBatch(t, "invoice 2", 2)
		file := removeTestFile(t, first, second)
		wanted := invoiceBatch(t, "invoice 3", 3)
		wanted.GetHeader().BatchNumber = 9
		file.RemoveBatch(wanted)
		requireSameBatches(t, file.Batches, second)
	})

	t.Run("return", func(t *testing.T) {
		first, second := returnTestBatch(t, 1), returnTestBatch(t, 2)
		file := removeTestFile(t, first, second)
		file.RemoveBatch(returnTestBatch(t, 2))
		requireSameBatches(t, file.Batches, first)
		requireSameBatches(t, file.ReturnEntries, first)
	})

	t.Run("return without its category", func(t *testing.T) {
		returned := returnTestBatch(t, 1)
		file := removeTestFile(t, returned)
		wanted := returnTestBatch(t, 1)
		wanted.GetEntries()[0].Category = CategoryForward
		require.Equal(t, CategoryReturn, returned.Category())
		require.Equal(t, CategoryForward, wanted.Category())
		file.RemoveBatch(wanted)
		require.Empty(t, file.Batches)
		require.Empty(t, file.ReturnEntries)
	})

	t.Run("batcher that can't be compared", func(t *testing.T) {
		first := valueBatcher{Batcher: invoiceBatch(t, "invoice 1", 1), tags: []string{"a"}}
		second := valueBatcher{Batcher: invoiceBatch(t, "invoice 2", 2), tags: []string{"b"}}
		file := NewFile()
		file.AddBatch(first)
		file.AddBatch(second)
		require.NotPanics(t, func() { file.RemoveBatch(second) })
		require.Equal(t, []Batcher{first}, file.Batches)
	})

	t.Run("not in the file", func(t *testing.T) {
		first, second := invoiceBatch(t, "invoice 1", 1), returnTestBatch(t, 2)
		file := removeTestFile(t, first, second)
		file.RemoveBatch(removeTestBatch(t, CCD, removeTestEntry("111", 10001, 1)))
		requireSameBatches(t, file.Batches, first, second)
		requireSameBatches(t, file.ReturnEntries, second)
	})
}
