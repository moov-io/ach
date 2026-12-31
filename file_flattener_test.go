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
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFlattenFile(t *testing.T) {
	// Represent a file as groupings of trace numbers (or, hackily, amounts for ADV entries)
	getFileStructure := func(file *File) [][]string {
		var fileStructure [][]string
		for _, batcher := range file.Batches {
			var batchStructure []string
			for _, entry := range batcher.GetEntries() {
				batchStructure = append(batchStructure, entry.TraceNumber)
			}
			for _, entry := range batcher.GetADVEntries() {
				batchStructure = append(batchStructure, strconv.Itoa(entry.Amount))
			}
			fileStructure = append(fileStructure, batchStructure)
		}
		for _, batch := range file.IATBatches {
			var batchStructure []string
			for _, entry := range batch.Entries {
				batchStructure = append(batchStructure, entry.TraceNumber)
			}
			fileStructure = append(fileStructure, batchStructure)
		}

		return fileStructure
	}

	testCases := []struct {
		label string

		inputFixtureName string

		inputStructure     [][]string
		flattenedStructure [][]string
	}{
		{
			label:            "Single batch",
			inputFixtureName: "flattenBatchesOneBatchHeader.ach",
			inputStructure: [][]string{
				{"121042880000001", "121042880000002", "121042880000003"},
			},
			flattenedStructure: [][]string{
				{"121042880000001", "121042880000002", "121042880000003"},
			},
		},
		{
			label:            "Multiple batches (no trace collision)",
			inputFixtureName: "flattenBatchesMultipleBatchHeaders.ach",
			inputStructure: [][]string{
				{"121042880000001", "121042880000002", "121042880000003"},
				{"121042880000004", "121042880000005", "121042880000006"},
				{"121042880000007", "121042880000008", "121042880000009"},
				{"121042880000010", "121042880000011", "121042880000012"},
			},
			flattenedStructure: [][]string{
				{"121042880000001", "121042880000002", "121042880000003", "121042880000004", "121042880000005", "121042880000006"},
				{"121042880000007", "121042880000008", "121042880000009"},
				{"121042880000010", "121042880000011", "121042880000012"},
			},
		},
		{
			label:            "Trace number collision",
			inputFixtureName: "flattenBatchesTraceNumberCollision.ach",
			inputStructure: [][]string{
				{"121042880000001", "121042880000002", "121042880000022"},
				{"121042880000001", "121042880000002", "121042880000003"},
				{"121042880000004", "121042880000005", "121042880000006"},
				{"121042880000007", "121042880000008", "121042880000009"},
				{"121042880000010", "121042880000011", "121042880000012"},
			},
			flattenedStructure: [][]string{
				{"121042880000001", "121042880000002", "121042880000004", "121042880000005", "121042880000006", "121042880000022"},
				{"121042880000001", "121042880000002", "121042880000003"},
				{"121042880000007", "121042880000008", "121042880000009"},
				{"121042880000010", "121042880000011", "121042880000012"},
			},
		},
		{
			label:            "IAT batches",
			inputFixtureName: "flattenIATBatchesMultipleBatchHeaders.ach",
			inputStructure: [][]string{
				{"231380100000001", "231380100000002", "231380100000003"},
				{"231380100000004", "231380100000005", "231380100000006"},
				{"231380100000007", "231380100000008", "231380100000009"},
				{"231380100000010", "231380100000011", "231380100000012"},
			},
			flattenedStructure: [][]string{
				{"231380100000001", "231380100000002", "231380100000003", "231380100000004", "231380100000005", "231380100000006"},
				{"231380100000007", "231380100000008", "231380100000009", "231380100000010", "231380100000011", "231380100000012"},
			},
		},
		{
			label:            "ADV batches",
			inputFixtureName: "flattenADVBatchesMultipleBatchHeaders.ach",
			inputStructure: [][]string{
				{"50001", "50002", "50003"},
				{"50004", "50005", "50006"},
				{"50007", "50008", "50009"},
				{"50010", "50011", "50012"},
			},
			flattenedStructure: [][]string{
				{"50001", "50002", "50003", "50004", "50005", "50006"},
				{"50007", "50008", "50009", "50010", "50011", "50012"},
			},
		},
		{
			label:            "Micro deposits",
			inputFixtureName: "two-micro-deposits.ach",
			inputStructure: [][]string{
				{"121042886829038", "121042886829039", "121042886829040"},
				{"121042889211556", "121042889211557", "121042889211558"},
			},
			flattenedStructure: [][]string{
				{"121042886829038", "121042886829039", "121042886829040", "121042889211556", "121042889211557", "121042889211558"},
			},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.label, func(t *testing.T) {
			inputRaw, err := os.Open(filepath.Join("test", "testdata", testCase.inputFixtureName))
			require.NoError(t, err)
			defer inputRaw.Close()
			inputFile, err := NewReader(inputRaw).Read()
			require.NoError(t, err)

			batchNumbers := func(file *File) []int {
				numbers := make([]int, 0, len(file.Batches)+len(file.IATBatches))
				for _, batch := range file.Batches {
					numbers = append(numbers, batch.GetHeader().BatchNumber)
				}
				for _, batch := range file.IATBatches {
					numbers = append(numbers, batch.Header.BatchNumber)
				}
				return numbers
			}
			inputBatchNumbers := batchNumbers(&inputFile)

			flattenedFile, err := Flatten(&inputFile)
			require.NoError(t, err)

			require.Equal(t, inputBatchNumbers, batchNumbers(&inputFile))
			if testCase.inputFixtureName == "flattenBatchesMultipleBatchHeaders.ach" {
				require.NoError(t, inputFile.Validate())
			}

			inputFileStructureJson, _ := json.MarshalIndent(getFileStructure(&inputFile), "", "  ")
			flattenedFileStructureJson, _ := json.MarshalIndent(getFileStructure(flattenedFile), "", "  ")
			expectedInputFileStructureJson, _ := json.MarshalIndent(testCase.inputStructure, "", "  ")
			expectedFlattenedFileStructureJson, _ := json.MarshalIndent(testCase.flattenedStructure, "", "  ")

			if string(inputFileStructureJson) != string(expectedInputFileStructureJson) {
				t.Fatalf(
					"Input file structure doesn't match expectation. \n\nActual:\n%s\n\nExpected:\n%s",
					string(inputFileStructureJson),
					string(expectedInputFileStructureJson),
				)
			}

			if string(flattenedFileStructureJson) != string(expectedFlattenedFileStructureJson) {
				t.Fatalf(
					"Flattened file structure doesn't match expectation. \n\nActual:\n%s\n\nExpected:\n%s",
					string(flattenedFileStructureJson),
					string(expectedFlattenedFileStructureJson),
				)
			}

			// Ensure that every entry from the input file is present in the flattened file, and is associated with the same batch header
			getEntrySignatures := func(file File) []string {
				var entrySignatureSet []string
				for _, batcher := range file.Batches {
					for _, entry := range batcher.GetEntries() {
						entrySignatureSet = append(entrySignatureSet, fmt.Sprintf("%s|%s", batcher.GetHeader().String()[4:87], entry.String()))
					}
					for _, entry := range batcher.GetADVEntries() {
						entrySignatureSet = append(entrySignatureSet, fmt.Sprintf("%s|%s", batcher.GetHeader().String()[4:87], entry.String()[:90]))
					}
				}
				for _, batch := range file.IATBatches {
					for _, entry := range batch.Entries {
						entrySignatureSet = append(entrySignatureSet, fmt.Sprintf("%s|%s", batch.Header.String()[4:87], entry.String()))
					}
				}

				sort.Strings(entrySignatureSet)
				return entrySignatureSet
			}

			if strings.Join(getEntrySignatures(inputFile), ", ") != strings.Join(getEntrySignatures(*flattenedFile), ", ") {
				t.Fatal("Discrepancy between input and flattened file entry signatures")
			}
		})
	}
}

func TestFlattenFile_ValidateOpts(t *testing.T) {
	file, err := ReadFile(filepath.Join("test", "testdata", "ppd-debit.ach"))
	require.NoError(t, err)

	file.SetValidation(&ValidateOpts{
		SkipAll: true,
	})

	file, err = Flatten(file)
	require.NoError(t, err)
	require.NotNil(t, file)

	opts := file.GetValidation()
	require.NotNil(t, opts)
	require.True(t, opts.SkipAll)
}

func TestFlattenFile_PropagatesValidationToBatches(t *testing.T) {
	// Create a file with multiple WEB batches that have entries with empty IndividualName
	// This tests that AllowEmptyIndividualName is propagated from file to batches during flatten

	file := NewFile()
	file.SetHeader(mockFileHeader())

	// Create two batches with the same header (so they'll be flattened together)
	// but with entries that have empty IndividualName
	for i := 0; i < 2; i++ {
		bh := NewBatchHeader()
		bh.ServiceClassCode = MixedDebitsAndCredits
		bh.CompanyName = "Test Company"
		bh.CompanyIdentification = "1234567890"
		bh.StandardEntryClassCode = WEB
		bh.CompanyEntryDescription = "Test"
		bh.ODFIIdentification = "12104288"

		batch, err := NewBatch(bh)
		require.NoError(t, err)

		// Set validation to allow empty names during batch creation
		batch.SetValidation(&ValidateOpts{
			AllowEmptyIndividualName: true,
		})

		// Add entry with empty IndividualName (only spaces)
		entry := NewEntryDetail()
		entry.TransactionCode = CheckingCredit
		entry.RDFIIdentification = "12345678"
		entry.CheckDigit = "0"
		entry.DFIAccountNumber = "123456789"
		entry.Amount = 100000
		entry.IndividualName = "                      " // 22 spaces - empty name
		entry.TraceNumber = fmt.Sprintf("121042880000%03d", i+1)
		entry.IdentificationNumber = "location1234567"

		batch.AddEntry(entry)
		require.NoError(t, batch.Create())

		file.AddBatch(batch)
	}

	require.NoError(t, file.Create())

	// Now set validation on the file and flatten
	file.SetValidation(&ValidateOpts{
		AllowEmptyIndividualName: true,
	})

	// Flatten should succeed because validation is propagated to batches
	flattenedFile, err := Flatten(file)
	require.NoError(t, err)
	require.NotNil(t, flattenedFile)

	// Verify we have one batch (two were merged)
	require.Equal(t, 1, len(flattenedFile.Batches))

	// Verify the batch has both entries
	require.Equal(t, 2, len(flattenedFile.Batches[0].GetEntries()))

	// Verify entries still have empty names
	for _, entry := range flattenedFile.Batches[0].GetEntries() {
		require.Equal(t, "                      ", entry.IndividualName)
	}

	// Verify file-level validation was preserved
	opts := flattenedFile.GetValidation()
	require.NotNil(t, opts)
	require.True(t, opts.AllowEmptyIndividualName)
}

func TestFlattenFile_ValidationPropagationFailsWithoutOpts(t *testing.T) {
	// This test verifies that without AllowEmptyIndividualName,
	// flattening batches with empty names will fail

	file := NewFile()
	file.SetHeader(mockFileHeader())

	// Create batch with empty IndividualName
	bh := NewBatchHeader()
	bh.ServiceClassCode = MixedDebitsAndCredits
	bh.CompanyName = "Test Company"
	bh.CompanyIdentification = "1234567890"
	bh.StandardEntryClassCode = WEB
	bh.CompanyEntryDescription = "Test"
	bh.ODFIIdentification = "12104288"

	batch, err := NewBatch(bh)
	require.NoError(t, err)

	// Initially allow empty names to create the batch
	batch.SetValidation(&ValidateOpts{
		AllowEmptyIndividualName: true,
	})

	entry := NewEntryDetail()
	entry.TransactionCode = CheckingCredit
	entry.RDFIIdentification = "12345678"
	entry.CheckDigit = "0"
	entry.DFIAccountNumber = "123456789"
	entry.Amount = 100000
	entry.IndividualName = "                      " // 22 spaces - empty name
	entry.TraceNumber = "121042880000001"
	entry.IdentificationNumber = "location1234567"

	batch.AddEntry(entry)
	require.NoError(t, batch.Create())

	file.AddBatch(batch)
	require.NoError(t, file.Create())

	// Don't set validation on file (or set it without AllowEmptyIndividualName)
	file.SetValidation(&ValidateOpts{})

	// Flatten should fail because validation is not allowing empty names
	_, err = Flatten(file)
	require.Error(t, err)
	require.Contains(t, err.Error(), "IndividualName")
}

func TestFlatten_DifferentEffectiveDatesStaySeparate(t *testing.T) {
	file := NewFile()
	file.SetHeader(mockFileHeader())

	h1 := mockBatchPPDHeader()
	h1.EffectiveEntryDate = "300101"
	h2 := mockBatchPPDHeader()
	h2.EffectiveEntryDate = "300102"

	for i, h := range []*BatchHeader{h1, h2} {
		b := NewBatchPPD(h)
		e := mockPPDEntryDetail()
		e.SetTraceNumber(h.ODFIIdentification, i+1)
		b.AddEntry(e)
		require.NoError(t, b.Create())
		file.AddBatch(b)
	}
	require.NoError(t, file.Create())

	flat, err := Flatten(file)
	require.NoError(t, err)
	require.Len(t, flat.Batches, 2)
}

func TestFlatten_DifferentODFIsStaySeparate(t *testing.T) {
	odfis := []string{"12104288", "12104289"} // only the last digit is different
	traces := []string{"121042880000001", "121042890000002"}

	t.Run("batch", func(t *testing.T) {
		file := NewFile()
		file.SetHeader(mockFileHeader())
		for i, odfi := range odfis {
			bh := mockBatchPPDHeader()
			bh.CompanyName = "CAFÉ" // longer in bytes than in characters
			bh.ODFIIdentification = odfi
			b := NewBatchPPD(bh)
			ed := mockPPDEntryDetail()
			ed.SetTraceNumber(odfi, i+1)
			b.AddEntry(ed)
			require.NoError(t, b.Create())
			file.AddBatch(b)
		}
		require.NoError(t, file.Create())

		flat, err := Flatten(file)
		require.NoError(t, err)
		require.Len(t, flat.Batches, 2)
		for i, odfi := range odfis {
			require.Equal(t, odfi, flat.Batches[i].GetHeader().ODFIIdentification)
			require.Equal(t, traces[i], flat.Batches[i].GetEntries()[0].TraceNumber)
		}
	})

	t.Run("IAT batch", func(t *testing.T) {
		file := NewFile()
		file.SetHeader(mockFileHeader())
		for i, odfi := range odfis {
			bh := mockIATBatchHeaderFF()
			bh.OriginatorIdentification = "CAFÉ"
			bh.ODFIIdentification = odfi
			b := NewIATBatch(bh)
			ed := mockIATEntryDetailWithAddendas()
			ed.SetTraceNumber(odfi, i+1)
			b.AddEntry(ed)
			require.NoError(t, b.Create())
			file.AddIATBatch(b)
		}
		require.NoError(t, file.Create())

		flat, err := Flatten(file)
		require.NoError(t, err)
		require.Len(t, flat.IATBatches, 2)
		for i, odfi := range odfis {
			require.Equal(t, odfi, flat.IATBatches[i].Header.ODFIIdentification)
			require.Equal(t, traces[i], flat.IATBatches[i].Entries[0].TraceNumber)
		}
	})
}

func TestFlatten_DuplicateOfMergedTraceNumberStaysSeparate(t *testing.T) {
	// The first two batches are merged. The third one repeats a trace number that the
	// flattened batch only has since that merge.
	sequences := []int{1, 2, 2}

	t.Run("batch", func(t *testing.T) {
		flat, err := Flatten(mockFileWithPPDBatches(t, sequences...))
		require.NoError(t, err)
		require.Len(t, flat.Batches, 2)
		require.Len(t, flat.Batches[0].GetEntries(), 2)
		require.Len(t, flat.Batches[1].GetEntries(), 1)
	})

	t.Run("IAT batch", func(t *testing.T) {
		file := NewFile()
		file.SetHeader(mockFileHeader())
		for _, seq := range sequences {
			b := NewIATBatch(mockIATBatchHeaderFF())
			ed := mockIATEntryDetailWithAddendas()
			ed.SetTraceNumber(b.Header.ODFIIdentification, seq)
			b.AddEntry(ed)
			require.NoError(t, b.Create())
			file.AddIATBatch(b)
		}
		require.NoError(t, file.Create())

		flat, err := Flatten(file)
		require.NoError(t, err)
		require.Len(t, flat.IATBatches, 2)
		require.Len(t, flat.IATBatches[0].Entries, 2)
		require.Len(t, flat.IATBatches[1].Entries, 1)
	})
}

// mockFileWithPPDBatches creates a file with one single-entry batch for each trace number sequence
func mockFileWithPPDBatches(t testing.TB, sequences ...int) *File {
	t.Helper()

	file := NewFile()
	file.SetHeader(mockFileHeader())
	for _, seq := range sequences {
		b := NewBatchPPD(mockBatchPPDHeader())
		ed := mockPPDEntryDetail()
		ed.SetTraceNumber(b.Header.ODFIIdentification, seq)
		b.AddEntry(ed)
		require.NoError(t, b.Create())
		file.AddBatch(b)
	}
	require.NoError(t, file.Create())
	return file
}

func BenchmarkFlatten_ManyBatches(b *testing.B) {
	for _, n := range []int{1000, 2000, 4000, 8000} {
		sequences := make([]int, n)
		for i := range sequences {
			sequences[i] = i + 1
		}
		file := mockFileWithPPDBatches(b, sequences...)

		b.Run(strconv.Itoa(n), func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				_, err := Flatten(file)
				require.NoError(b, err)
			}
		})
	}
}

func TestFlattenFile_PreserveBatchNumbers(t *testing.T) {
	cases := []struct {
		fixture   string
		unordered bool
		want      []int
	}{
		{"ppd-debit.ach", false, []int{1}},
		{"flattenBatchesMultipleBatchHeaders.ach", false, []int{1, 3, 4}},
		{"flattenIATBatchesMultipleBatchHeaders.ach", false, []int{1, 3}},
		{"flattenIATBatchesMultipleBatchHeaders.ach", true, []int{1, 3}},
		{"flattenADVBatchesMultipleBatchHeaders.ach", false, []int{1, 3}},
		{"flattenADVBatchesMultipleBatchHeaders.ach", true, []int{1, 3}},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("%s/unordered=%v", tc.fixture, tc.unordered), func(t *testing.T) {
			fd, err := os.Open(filepath.Join("test", "testdata", tc.fixture))
			require.NoError(t, err)
			defer fd.Close()

			r := NewReader(fd)
			r.SetValidation(&ValidateOpts{PreserveBatchNumbers: true, AllowUnorderedBatchNumbers: tc.unordered})
			file, err := r.Read()
			require.NoError(t, err)

			flat, err := Flatten(&file)
			require.NoError(t, err)
			require.NoError(t, flat.Validate())

			// Each flattened batch keeps the lowest batch number of the batches it consumed
			var headers, controls []int
			for _, b := range flat.Batches {
				headers = append(headers, b.GetHeader().BatchNumber)
				if b.GetHeader().StandardEntryClassCode == ADV {
					controls = append(controls, b.GetADVControl().BatchNumber)
				} else {
					controls = append(controls, b.GetControl().BatchNumber)
				}
			}
			for _, b := range flat.IATBatches {
				headers = append(headers, b.GetHeader().BatchNumber)
				controls = append(controls, b.GetControl().BatchNumber)
			}
			require.Equal(t, tc.want, headers)
			require.Equal(t, tc.want, controls)
		})
	}
}
