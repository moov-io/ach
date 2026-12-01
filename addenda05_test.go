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
	"strings"
	"testing"

	"github.com/moov-io/base"

	"github.com/stretchr/testify/require"
)

func mockAddenda05() *Addenda05 {
	addenda05 := NewAddenda05()
	addenda05.SequenceNumber = 1
	addenda05.PaymentRelatedInformation = "This is an Addenda05"
	addenda05.EntryDetailSequenceNumber = 0000001
	return addenda05
}

func TestMockAddenda05(t *testing.T) {
	addenda05 := mockAddenda05()
	if err := addenda05.Validate(); err != nil {
		t.Error("mockAddenda05 does not validate and will break other tests")
	}
	if addenda05.EntryDetailSequenceNumber != 0000001 {
		t.Error("EntryDetailSequenceNumber dependent default value has changed")
	}
}

// testParseAddenda05 parses an Addenda05 record for a PPD detail entry
func testParseAddenda05(t testing.TB) {
	addendaPPD := NewAddenda05()
	var line = "705PPD                                        DIEGO MAY                            00010000001"
	addendaPPD.Parse(line)

	r := NewReader(strings.NewReader(line))

	//Add a new BatchPPD
	r.addCurrentBatch(NewBatchPPD(mockBatchPPDHeader()))

	//Add a PPDEntryDetail
	entryDetail := mockPPDEntryDetail()

	//Add an addenda to the PPD EntryDetail
	entryDetail.AddAddenda05(addendaPPD)

	// add the PPD entry detail to the batch
	r.currentBatch.AddEntry(entryDetail)

	record := r.currentBatch.GetEntries()[0].Addenda05[0]

	if record.TypeCode != "05" {
		t.Errorf("TypeCode Expected 05 got: %v", record.TypeCode)
	}
	if record.PaymentRelatedInformationField() != "PPD                                        DIEGO MAY                            " {
		t.Errorf("PaymentRelatedInformation Expected 'PPD                                        DIEGO MAY                            ' got: %v", record.PaymentRelatedInformationField())
	}
	if record.SequenceNumberField() != "0001" {
		t.Errorf("SequenceNumber Expected '0001' got: %v", record.SequenceNumberField())
	}
	if record.EntryDetailSequenceNumberField() != "0000001" {
		t.Errorf("EntryDetailSequenceNumber Expected '0000001' got: %v", record.EntryDetailSequenceNumberField())
	}
}

// TestParseAddenda05 tests parsing an Addenda05 record for a PPD detail entry
func TestParseAddenda05(t *testing.T) {
	testParseAddenda05(t)
}

// BenchmarkParseAddenda05 benchmarks parsing an Addenda05 record for a PPD detail entry
func BenchmarkParseAddenda05(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testParseAddenda05(b)
	}
}

// testAddenda05String validates that a known parsed file can be return to a string of the same value
func testAddenda05String(t testing.TB) {
	addenda05 := NewAddenda05()
	var line = "705WEB                                        DIEGO MAY                            00010000001"
	addenda05.Parse(line)

	if addenda05.String() != line {
		t.Errorf("Strings do not match")
	}
}

// TestAddenda05 String tests validating that a known parsed file can be return to a string of the same value
func TestAddenda05String(t *testing.T) {
	testAddenda05String(t)
}

// BenchmarkAddenda05 String benchmarks validating that a known parsed file can be return to a string of the same value
func BenchmarkAddenda05String(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testAddenda05String(b)
	}
}

func TestAddenda05FieldInclusion(t *testing.T) {
	addenda05 := mockAddenda05()
	addenda05.EntryDetailSequenceNumber = -1
	err := addenda05.Validate()
	if !base.Match(err, ErrConstructor) {
		t.Errorf("%T: %s", err, err)
	}
}

func TestAddenda05SpecialCharacter(t *testing.T) {
	record := mockAddenda05()
	record.PaymentRelatedInformation = "Łomża"
	err := record.Validate()
	if err == nil {
		t.Error("Special character should have caused a validation failure")
	}

	record.SetValidation(&ValidateOpts{AllowSpecialCharacters: true})
	err = record.Validate()
	if err != nil {
		t.Error("Special character should have been allowed with override set.")
	}
}

func TestAddenda05FieldInclusionSequenceNumber(t *testing.T) {
	addenda05 := mockAddenda05()
	addenda05.SequenceNumber = 0
	err := addenda05.Validate()
	if !base.Match(err, ErrConstructor) {
		t.Errorf("%T: %s", err, err)
	}
}

func TestAddenda05PaymentRelatedInformationAlphaNumeric(t *testing.T) {
	addenda05 := mockAddenda05()
	addenda05.PaymentRelatedInformation = "®©"
	err := addenda05.Validate()
	if !base.Match(err, ErrNonAlphanumeric) {
		t.Errorf("%T: %s", err, err)
	}
}

func testAddenda05TypeCodeNil(t testing.TB) {
	addenda05 := mockAddenda05()
	addenda05.TypeCode = ""
	err := addenda05.Validate()
	if !base.Match(err, ErrConstructor) {
		t.Errorf("%T: %s", err, err)
	}
}

func TestAddenda05TypeCodeNil(t *testing.T) {
	testAddenda05TypeCodeNil(t)
}

func BenchmarkAddenda05TypeCodeNil(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testAddenda05TypeCodeNil(b)
	}
}

// testAddenda05TypeCode05 TypeCode is 05
func testAddenda05TypeCode05(t testing.TB) {
	addenda05 := mockAddenda05()
	addenda05.TypeCode = "99"
	err := addenda05.Validate()
	if !base.Match(err, ErrAddendaTypeCode) {
		t.Errorf("%T: %s", err, err)
	}
}

// TestAddenda05TypeCode05 tests TypeCode is 05
func TestAddenda05TypeCode05(t *testing.T) {
	testAddenda05TypeCode05(t)
}

// BenchmarkAddenda05TypeCode05 benchmarks TypeCode is 05
func BenchmarkAddenda05TypeCode05(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testAddenda05TypeCode05(b)
	}
}

// TestAddenda05RuneCountInString validates RuneCountInString
func TestAddenda05RuneCountInString(t *testing.T) {
	addenda05 := NewAddenda05()
	var line = "705WEB                                        DIEGO MAY                            "
	addenda05.Parse(line)

	if addenda05.PaymentRelatedInformation != "" {
		t.Error("Parsed with an invalid RuneCountInString not equal to 94")
	}
}

func TestAddenda05_PaymentRelatedInformation_Length(t *testing.T) {
	addenda05 := NewAddenda05()
	addenda05.SequenceNumber = 1
	addenda05.PaymentRelatedInformation = strings.Repeat("1", 95)

	err := addenda05.Validate()
	require.ErrorContains(t, err, "PaymentRelatedInformation")
	require.ErrorContains(t, err, "exceeds the Nacha field length")
}

// TestAddenda05_PreserveSpacesPaymentRelatedInformation verifies that leading
// and trailing whitespace in PaymentRelatedInformation is retained when
// ValidateOpts.PreserveSpaces is true.
// See: https://github.com/moov-io/ach/issues/1984
func TestAddenda05_PreserveSpacesPaymentRelatedInformation(t *testing.T) {
	// PaymentRelatedInformation is positions 4-83 (80 characters).
	// 2 leading spaces + 12-character payload + 66 trailing spaces = 80
	infoWithSpaces := "  PAYMENT INFO" + strings.Repeat(" ", 66)
	if len(infoWithSpaces) != 80 {
		t.Fatalf("test setup: infoWithSpaces length is %d, want 80", len(infoWithSpaces))
	}

	line := "705" + infoWithSpaces + "00010000001"
	if len(line) != 94 {
		t.Fatalf("test setup: line length is %d, want 94", len(line))
	}

	t.Run("PreserveSpaces=true keeps whitespace", func(t *testing.T) {
		addenda05 := NewAddenda05()
		addenda05.SetValidation(&ValidateOpts{PreserveSpaces: true})
		addenda05.Parse(line)

		if addenda05.PaymentRelatedInformation != infoWithSpaces {
			t.Errorf("PaymentRelatedInformation = %q, want %q", addenda05.PaymentRelatedInformation, infoWithSpaces)
		}
		if len(addenda05.PaymentRelatedInformation) != 80 {
			t.Errorf("PaymentRelatedInformation length = %d, want 80", len(addenda05.PaymentRelatedInformation))
		}
		if addenda05.String() != line {
			t.Errorf("String() = %q, want %q", addenda05.String(), line)
		}
	})

	t.Run("PreserveSpaces=false trims whitespace", func(t *testing.T) {
		addenda05 := NewAddenda05()
		addenda05.Parse(line)

		want := "PAYMENT INFO"
		if addenda05.PaymentRelatedInformation != want {
			t.Errorf("PaymentRelatedInformation = %q, want %q", addenda05.PaymentRelatedInformation, want)
		}
	})

	t.Run("via Reader with PreserveSpaces", func(t *testing.T) {
		r := NewReader(strings.NewReader(line))
		r.SetValidation(&ValidateOpts{PreserveSpaces: true})
		r.addCurrentBatch(NewBatchPPD(mockBatchPPDHeader()))
		entry := mockPPDEntryDetail()
		entry.AddendaRecordIndicator = 1
		r.currentBatch.AddEntry(entry)
		r.line = line
		if err := r.parseAddenda(); err != nil {
			t.Fatalf("parseAddenda: %v", err)
		}
		record := r.currentBatch.GetEntries()[0].Addenda05[0]

		if record.PaymentRelatedInformation != infoWithSpaces {
			t.Errorf("PaymentRelatedInformation = %q, want %q", record.PaymentRelatedInformation, infoWithSpaces)
		}
		if len(record.PaymentRelatedInformation) != 80 {
			t.Errorf("PaymentRelatedInformation length = %d, want 80", len(record.PaymentRelatedInformation))
		}
	})
}
