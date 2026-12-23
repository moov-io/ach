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

// iatControlsFile has two IAT batches and a PPD batch. Its control records were added up by hand.
//
//	batch 1, IAT: credit 1000.00, 1 entry + 7 addenda, hash 12104288
//	batch 2, IAT: debit    20.00, 1 entry + 7 addenda, hash 12104288
//	batch 3, PPD: debit     5.00, 1 entry,             hash 12104288
//
//	file: debits 20.00 + 5.00 = 25.00, credits 1000.00
//	      entry and addenda records 8 + 8 + 1 = 17
//	      hash 3 * 12104288 = 36312864
//	      lines 2 (file) + 6 (batches) + 17 = 25, so 3 blocks
const iatControlsFile = `101 231380104 1210428822612150000A094101Federal Reserve Bank   My Bank Name                   
5220                FF3               US231380104 IATTRADEPAYMTCADUSD261215   1231380100000001
6221210428820007             0000100000231380104                              1231380100000001
710ANN000000000000100000928383-23938          BEK Enterprises                          0000001
711BEK Solutions                      15 West Place Street                             0000001
712JacobsTown*PA\                     US19305\                                         0000001
713Wells Fargo                        01121042882                         US           0000001
714Citadel Bank                       01231380104                         US           0000001
7159874654932139872121 Front Street                                                    0000001
716LetterTown*AB\                     CA*80014\                                        0000001
82200000080012104288000000000000000000100000                                   231380100000001
5225                FF3               US231380104 IATTRADEPAYMTCADUSD261215   1231380100000002
6271210428820007             0000002000231380104                              1231380100000001
710ANN000000000000002000928383-23938          BEK Enterprises                          0000001
711BEK Solutions                      15 West Place Street                             0000001
712JacobsTown*PA\                     US19305\                                         0000001
713Wells Fargo                        01121042882                         US           0000001
714Citadel Bank                       01231380104                         US           0000001
7159874654932139872121 Front Street                                                    0000001
716LetterTown*AB\                     CA*80014\                                        0000001
82250000080012104288000000002000000000000000                                   231380100000002
5225ACME Corporation                    121042882 PPDPAYROLL         261215   1121042880000003
6271210428822222222222       0000000500ID-2           Bob Example             0121042880000001
82250000010012104288000000000500000000000000121042882                          121042880000003
9000003000003000000170036312864000000002500000000100000                                       `

// iatControlsLines returns the lines of iatControlsFile without the given line numbers. The
// batch controls are lines 11, 21 and 24.
func iatControlsLines(without ...int) []string {
	var out []string
	for i, line := range strings.Split(iatControlsFile, "\n") {
		if !slices.Contains(without, i+1) {
			out = append(out, line)
		}
	}
	return out
}

func readLines(lines []string, sep string, opts *ValidateOpts) (*File, error) {
	r := NewReader(strings.NewReader(strings.Join(lines, sep)))
	r.SetValidation(opts)
	file, err := r.Read()
	return &file, err
}

func requireAmounts(t *testing.T, file *File, iat, other []int) {
	t.Helper()

	var gotIAT, gotOther []int
	for _, b := range file.IATBatches {
		for _, e := range b.Entries {
			gotIAT = append(gotIAT, e.Amount)
		}
	}
	for _, b := range file.Batches {
		for _, e := range b.GetEntries() {
			gotOther = append(gotOther, e.Amount)
		}
	}
	require.Equal(t, iat, gotIAT, "IAT amounts")
	require.Equal(t, other, gotOther, "other amounts")
}

func requireIATControlsTotals(t *testing.T, file *File) {
	t.Helper()

	require.NoError(t, file.Validate())
	require.Equal(t, 3, file.Control.BatchCount)
	require.Equal(t, 3, file.Control.BlockCount)
	require.Equal(t, 17, file.Control.EntryAddendaCount)
	require.Equal(t, 36312864, file.Control.EntryHash)
	require.Equal(t, 2500, file.Control.TotalDebitEntryDollarAmountInFile)
	require.Equal(t, 100000, file.Control.TotalCreditEntryDollarAmountInFile)
}

func TestReader__IATMissingBatchControl(t *testing.T) {
	missing := []struct {
		name  string
		lines []int
		// count is the sum of the entry and addenda counts in the batch controls that are left
		count string
	}{
		{"first IAT, before IAT", []int{11}, "9"},
		{"second IAT, before PPD", []int{21}, "9"},
		{"both IAT", []int{11, 21}, "1"},
	}
	options := []struct {
		name string
		opts *ValidateOpts
	}{
		{"default", nil},
		{"SkipAll", &ValidateOpts{SkipAll: true}},
		{"BypassBatchValidation", &ValidateOpts{BypassBatchValidation: true}},
	}
	for _, m := range missing {
		for _, o := range options {
			t.Run(m.name+"/"+o.name, func(t *testing.T) {
				file, err := readLines(iatControlsLines(m.lines...), "\n", o.opts)
				require.NoError(t, err)
				requireAmounts(t, file, []int{100000, 2000}, []int{500})
				for i := range file.IATBatches {
					require.Equal(t, o.opts, file.IATBatches[i].validateOpts)
				}

				// The file is still reported as invalid, because a batch control is missing.
				require.ErrorContains(t, file.ValidateWith(&ValidateOpts{BypassBatchValidation: true}),
					"EntryAddendaCount calculated "+m.count+" is out-of-balance with file control 17")

				// JSON and MergeFiles tabulate the batches again
				bs, err := file.MarshalJSON()
				require.NoError(t, err)
				fromJSON, err := FileFromJSON(bs)
				require.NoError(t, err)
				requireIATControlsTotals(t, fromJSON)

				merged, err := MergeFiles([]*File{file})
				require.NoError(t, err)
				require.Len(t, merged, 1)
				requireIATControlsTotals(t, merged[0])
			})
		}
	}

	t.Run("no line breaks", func(t *testing.T) {
		file, err := readLines(iatControlsLines(11, 21), "", nil)
		require.NoError(t, err)
		requireAmounts(t, file, []int{100000, 2000}, []int{500})
	})
}

func TestReader__IATMissingBatchControlLast(t *testing.T) {
	// only the IAT batches, so the second one is followed by the file control or by nothing
	lines := iatControlsLines(21, 22, 23, 24, 25)
	control := "9000002000002000000160024208576000000002000000000100000" + strings.Repeat(" ", 39)

	t.Run("before file control", func(t *testing.T) {
		file, err := readLines(append(slices.Clone(lines), control), "\n", nil)
		require.NoError(t, err)
		requireAmounts(t, file, []int{100000, 2000}, nil)
		require.ErrorContains(t, file.Validate(), "EntryAddendaCount calculated 8 is out-of-balance with file control 16")
	})

	t.Run("end of input", func(t *testing.T) {
		opts := &ValidateOpts{AllowMissingFileControl: true}
		file, err := readLines(lines, "\n", opts)
		require.NoError(t, err)
		requireAmounts(t, file, []int{100000, 2000}, nil)
		require.Equal(t, opts, file.IATBatches[1].validateOpts)
	})

	t.Run("batch control that can't be parsed", func(t *testing.T) {
		invalid := "8999" + iatControlsLines()[20][4:]
		file, err := readLines(append(slices.Clone(lines), invalid, control), "\n", nil)
		require.ErrorContains(t, err, "ServiceClassCode")
		requireAmounts(t, file, []int{100000, 2000}, nil)
	})
}

func TestReader__IATBatchControlGuards(t *testing.T) {
	all := iatControlsLines()

	t.Run("nothing missing", func(t *testing.T) {
		file, err := readLines(all, "\n", nil)
		require.NoError(t, err)
		requireAmounts(t, file, []int{100000, 2000}, []int{500})
		requireIATControlsTotals(t, file)
	})

	t.Run("PPD without control before IAT", func(t *testing.T) {
		lines := slices.Concat(all[:1], all[21:23], all[1:21], all[24:])
		file, err := readLines(lines, "\n", nil)
		require.NoError(t, err)
		requireAmounts(t, file, []int{100000, 2000}, []int{500})
	})

	t.Run("IAT header without entries before IAT", func(t *testing.T) {
		file, err := readLines(slices.Insert(slices.Clone(all), 1, all[1]), "\n", nil)
		require.NoError(t, err)
		requireAmounts(t, file, []int{100000, 2000}, []int{500})
		requireIATControlsTotals(t, file)
	})

	t.Run("IAT header without entries before PPD", func(t *testing.T) {
		file, err := readLines(slices.Insert(slices.Clone(all), 21, all[11]), "\n", nil)
		require.NoError(t, err)
		requireAmounts(t, file, []int{100000, 2000}, []int{500})
		requireIATControlsTotals(t, file)
	})

	t.Run("IAT header and control without entries", func(t *testing.T) {
		file, err := readLines(slices.Insert(slices.Clone(all), 1, all[1], all[10]), "\n", nil)
		require.ErrorContains(t, err, ErrFileBatchControlOutsideBatch.Error())
		requireAmounts(t, file, []int{100000, 2000}, []int{500})
		requireIATControlsTotals(t, file)
	})
}

func TestIterator_IATMissingBatchControl(t *testing.T) {
	for _, without := range [][]int{nil, {11}, {21}, {11, 21}} {
		input := strings.Join(iatControlsLines(without...), "\n")

		var amounts []int
		iter := NewIterator(strings.NewReader(input))
		for {
			bh, ed, err := iter.NextEntry()
			require.NoError(t, err)
			if ed == nil {
				break
			}
			require.Equal(t, PPD, bh.StandardEntryClassCode)
			amounts = append(amounts, ed.Amount)
		}
		require.Equal(t, []int{500}, amounts)
		require.Empty(t, iter.reader.File.IATBatches) // the Iterator doesn't keep batches in memory

		amounts = nil
		iter = NewIterator(strings.NewReader(input))
		for {
			_, ed, err := iter.NextIATEntry()
			require.NoError(t, err)
			if ed == nil {
				break
			}
			amounts = append(amounts, ed.Amount)
		}
		require.Equal(t, []int{100000, 2000}, amounts)
	}
}
