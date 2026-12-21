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
	"fmt"
	"strings"
	"testing"

	"github.com/moov-io/base"
	"github.com/stretchr/testify/require"
)

func mockAddenda98() *Addenda98 {
	addenda98 := NewAddenda98()
	addenda98.ChangeCode = "C01"
	addenda98.OriginalTrace = "12345"
	addenda98.OriginalDFI = "9101298"
	addenda98.CorrectedData = "1918171614"
	addenda98.TraceNumber = "91012980000088"

	return addenda98
}

func TestAddenda98_LookupChangecode(t *testing.T) {
	if code := LookupChangeCode(""); code != nil {
		t.Error("expected nil ChangeCode")
	}
	if code := LookupChangeCode("C05"); code == nil {
		t.Error("expected ChangeCode")
	} else {
		if code.Code != "C05" {
			t.Errorf("code.Code=%s", code.Code)
		}
		if code.Reason != "Incorrect transaction code" {
			t.Errorf("code.Reason=%s", code.Reason)
		}
	}
	if code := LookupChangeCode("C64"); code == nil {
		t.Error("expected ChangeCode")
	}
	if code := LookupChangeCode("C99"); code != nil {
		t.Errorf("expected nil: %#v", code)
	}
}

func testAddenda98Parse(t testing.TB) {
	addenda98 := NewAddenda98()
	line := "798C01099912340000015      091012981918171614                                  091012980000088"
	addenda98.Parse(line)
	// walk the Addenda98 struct
	if addenda98.TypeCode != "98" {
		t.Errorf("expected %v got %v", "98", addenda98.TypeCode)
	}
	if addenda98.ChangeCode != "C01" {
		t.Errorf("expected %v got %v", "C01", addenda98.ChangeCode)
	}
	if addenda98.OriginalTrace != "099912340000015" {
		t.Errorf("expected %v got %v", "099912340000015", addenda98.OriginalTrace)
	}
	if addenda98.OriginalDFI != "09101298" {
		t.Errorf("expected %s got %s", "09101298", addenda98.OriginalDFI)
	}
	if addenda98.CorrectedData != "1918171614" {
		t.Errorf("expected %v got %v", "1918171614", addenda98.CorrectedData)
	}
	if addenda98.TraceNumber != "091012980000088" {
		t.Errorf("expected %v got %v", "091012980000088", addenda98.TraceNumber)
	}
}

func TestAddenda98Parse(t *testing.T) {
	testAddenda98Parse(t)
}

func BenchmarkAddenda98Parse(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testAddenda98Parse(b)
	}
}

func testAddenda98String(t testing.TB) {
	addenda98 := NewAddenda98()
	line := "798C01099912340000015      091012981918171614                                  091012980000088"
	addenda98.Parse(line)

	if addenda98.String() != line {
		t.Errorf("\n expected: %v\n got     : %v", line, addenda98.String())
	}
}

func TestAddenda98String(t *testing.T) {
	testAddenda98String(t)
}

func BenchmarkAddenda98String(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testAddenda98String(b)
	}
}

func testAddenda98ValidTypeCode(t testing.TB) {
	addenda98 := mockAddenda98()
	addenda98.TypeCode = "05"
	err := addenda98.Validate()
	if !base.Match(err, ErrAddendaTypeCode) {
		t.Errorf("%T: %s", err, err)
	}
}

func TestAddenda98ValidTypeCode(t *testing.T) {
	testAddenda98ValidTypeCode(t)
}

func BenchmarkAddenda98ValidTypeCode(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testAddenda98ValidTypeCode(b)
	}
}

func testAddenda98ValidCorrectedData(t testing.TB) {
	addenda98 := mockAddenda98()
	addenda98.CorrectedData = ""
	err := addenda98.Validate()
	if !base.Match(err, ErrAddenda98CorrectedData) {
		t.Errorf("%T: %s", err, err)
	}
}

func TestAddenda98ValidCorrectedData(t *testing.T) {
	testAddenda98ValidCorrectedData(t)
}

func BenchmarkAddenda98ValidCorrectedData(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testAddenda98ValidCorrectedData(b)
	}
}

func testAddenda98ValidateTrue(t testing.TB) {
	addenda98 := mockAddenda98()
	addenda98.ChangeCode = "C13"
	err := addenda98.Validate()
	// no error expected
	if !base.Match(err, nil) {
		t.Errorf("%T: %s", err, err)
	}
}

func TestAddenda98ValidateTrue(t *testing.T) {
	testAddenda98ValidateTrue(t)
}

func BenchmarkAddenda98ValidateTrue(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testAddenda98ValidateTrue(b)
	}
}

func testAddenda98ValidateChangeCodeFalse(t testing.TB) {
	addenda98 := mockAddenda98()
	addenda98.ChangeCode = "C55"
	err := addenda98.Validate()
	if !base.Match(err, ErrAddenda98ChangeCode) {
		t.Errorf("%T: %s", err, err)
	}
}

func TestAddenda98ValidateChangeCodeFalse(t *testing.T) {
	testAddenda98ValidateChangeCodeFalse(t)
}

func BenchmarkAddenda98ValidateChangeCodeFalse(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testAddenda98ValidateChangeCodeFalse(b)
	}
}

func testAddenda98OriginalTraceField(t testing.TB) {
	addenda98 := mockAddenda98()
	exp := "000000000012345"
	if addenda98.OriginalTraceField() != exp {
		t.Errorf("expected %v received %v", exp, addenda98.OriginalTraceField())
	}
}

func TestAddenda98OriginalTraceField(t *testing.T) {
	testAddenda98OriginalTraceField(t)
}

func BenchmarkAddenda98OriginalTraceField(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testAddenda98OriginalTraceField(b)
	}
}

func testAddenda98OriginalDFIField(t testing.TB) {
	addenda98 := mockAddenda98()
	exp := "09101298"
	if addenda98.OriginalDFIField() != exp {
		t.Errorf("expected %v received %v", exp, addenda98.OriginalDFIField())
	}
}

func TestAddenda98OriginalDFIField(t *testing.T) {
	testAddenda98OriginalDFIField(t)
}

func BenchmarkAddenda98OriginalDFIField(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testAddenda98OriginalDFIField(b)
	}
}

func testAddenda98CorrectedDataField(t testing.TB) {
	addenda98 := mockAddenda98()
	exp := "1918171614                   " // 29 char
	if addenda98.CorrectedDataField() != exp {
		t.Errorf("expected %v received %v", exp, addenda98.CorrectedDataField())
	}
}

func TestAddenda98CorrectedDataField(t *testing.T) {
	testAddenda98CorrectedDataField(t)
}

func BenchmarkAddenda98CorrectedDataField(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testAddenda98CorrectedDataField(b)
	}
}

func testAddenda98TraceNumberField(t testing.TB) {
	addenda98 := mockAddenda98()
	exp := "091012980000088"
	if addenda98.TraceNumberField() != exp {
		t.Errorf("expected %v received %v", exp, addenda98.TraceNumberField())
	}
}

func TestAddenda98TraceNumberField(t *testing.T) {
	testAddenda98TraceNumberField(t)
}

func BenchmarkAddenda98TraceNumberField(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testAddenda98TraceNumberField(b)
	}
}

func TestAddenda98__ChangeCodeField(t *testing.T) {
	addenda98 := mockAddenda98()
	if addenda98.ChangeCode != "C01" {
		t.Errorf("addenda98.ChangeCode=%s", addenda98.ChangeCode)
	}
	if code := addenda98.ChangeCodeField(); code == nil {
		t.Fatal("nil Addenda98.ChangeCodeField")
	} else {
		if code.Code != "C01" {
			t.Errorf("code.Code=%s", code.Code)
		}
		if code.Reason != "Incorrect bank account number" {
			t.Errorf("code.Reason=%s", code.Reason)
		}
	}

	// verify another change code
	addenda98.ChangeCode = "C07"
	if code := addenda98.ChangeCodeField(); code == nil {
		t.Fatal("nil Addenda98.ChangeCodeField")
	} else {
		if code.Code != "C07" {
			t.Errorf("code.Code=%s", code.Code)
		}
	}

	// invalid change code
	addenda98.ChangeCode = "C99"
	if code := addenda98.ChangeCodeField(); code != nil {
		t.Errorf("unexpected change code: %v", code)
	}
}

// testAddenda98TypeCodeNil validates TypeCode is ""
func testAddenda98TypeCodeNil(t testing.TB) {
	addenda98 := mockAddenda98()
	addenda98.TypeCode = ""
	err := addenda98.Validate()
	if !base.Match(err, ErrConstructor) {
		t.Errorf("%T: %s", err, err)
	}
}

// TestAddenda98TypeCodeES tests TypeCode is ""
func TestAddenda98TypeCodeNil(t *testing.T) {
	testAddenda98TypeCodeNil(t)
}

// BenchmarkAddenda98TypeCodeNil benchmarks TypeCode is ""
func BenchmarkAddenda98TypeCodeNil(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testAddenda98TypeCodeNil(b)
	}
}

// TestAddenda98RuneCountInString validates RuneCountInString
func TestAddenda98RuneCountInString(t *testing.T) {
	addenda98 := NewAddenda98()
	var line = "798"
	addenda98.Parse(line)

	if addenda98.CorrectedData != "" {
		t.Error("Parsed with an invalid RuneCountInString not equal to 94")
	}
}

func TestCorrectedData__first(t *testing.T) {
	if v := first(2, ""); v != "" {
		t.Errorf("got='%s'", v)
	}
	if v := first(2, "    "); v != "" {
		t.Errorf("got='%s'", v)
	}
	if v := first(3, "22"); v != "22" {
		t.Errorf("got='%s'", v)
	}
	if v := first(17, "   123   "); v != "123" {
		t.Errorf("got='%s'", v)
	}
	if v := first(17, "123456789   "); v != "123456789" {
		t.Errorf("got='%s'", v)
	}
}

func TestCorrectedData__ParseCorrectedData(t *testing.T) {
	run := func(code, data string, options ...correctedDataOption) *CorrectedData {
		add := NewAddenda98()
		add.ChangeCode = code
		add.CorrectedData = data
		return add.ParseCorrectedData(options...)
	}

	cases := []struct {
		changeCode    string
		correctedData string
		options       []correctedDataOption

		expected *CorrectedData
	}{
		{
			changeCode:    "C01",
			correctedData: "123456789       ",
			expected:      &CorrectedData{AccountNumber: "123456789"},
		},
		{
			changeCode:    "C02",
			correctedData: "987654320  ",
			expected:      &CorrectedData{RoutingNumber: "987654320"},
		},
		{
			changeCode:    "C03",
			correctedData: "987654320   123456",
			expected: &CorrectedData{
				AccountNumber: "123456",
				RoutingNumber: "987654320",
			},
		},
		{
			changeCode:    "C03",
			correctedData: "987654320              123456",
			expected: &CorrectedData{
				AccountNumber: "123456",
				RoutingNumber: "987654320",
			},
		},
		{
			changeCode:    "C04",
			correctedData: "Jane Doe",
			expected: &CorrectedData{
				Name: "Jane Doe",
			},
		},
		{
			changeCode:    "C05",
			correctedData: "22  other",
			expected: &CorrectedData{
				TransactionCode: 22,
			},
		},
		{
			changeCode:    "C06",
			correctedData: "123456789                22",
			expected: &CorrectedData{
				AccountNumber:   "123456789",
				TransactionCode: 22,
			},
		},
		// Corrected Data positions are characters, not bytes
		{
			changeCode:    "C01",
			correctedData: "1234567890123456Ñ",
			expected:      &CorrectedData{AccountNumber: "1234567890123456Ñ"},
		},
		{
			changeCode:    "C04",
			correctedData: "José Ángel Núñez Peñas",
			expected:      &CorrectedData{Name: "José Ángel Núñez Peñas"},
		},
		{
			changeCode:    "C06",
			correctedData: "1234567890123456Ñ   22",
			expected: &CorrectedData{
				AccountNumber:   "1234567890123456Ñ",
				TransactionCode: 22,
			},
		},
		{
			changeCode:    "C07",
			correctedData: "9876543201234567890123456Ñ22",
			expected: &CorrectedData{
				RoutingNumber:   "987654320",
				AccountNumber:   "1234567890123456Ñ",
				TransactionCode: 22,
			},
		},
		{
			changeCode:    "C09",
			correctedData: "Identificación Núm 123",
			expected:      &CorrectedData{Identification: "Identificación Núm 123"},
		},
		{
			changeCode:    "C07",
			correctedData: "987654320  12345  22",
			expected: &CorrectedData{
				RoutingNumber:   "987654320",
				AccountNumber:   "12345",
				TransactionCode: 22,
			},
		},
		{
			changeCode:    "C07",
			correctedData: "9876543201242415    22",
			expected: &CorrectedData{
				RoutingNumber:   "987654320",
				AccountNumber:   "1242415",
				TransactionCode: 22,
			},
		},
		{
			changeCode:    "C07",
			correctedData: "9876543201242415           22",
			expected: &CorrectedData{
				RoutingNumber:   "987654320",
				AccountNumber:   "1242415",
				TransactionCode: 22,
			},
		},
		{
			// a 17 character account number leaves no space before the transaction code
			changeCode:    "C07",
			correctedData: "98765432012345678901234567" + "22",
			expected: &CorrectedData{
				RoutingNumber:   "987654320",
				AccountNumber:   "12345678901234567",
				TransactionCode: 22,
			},
		},
		{
			changeCode:    "C07",
			correctedData: "1234",
			expected:      nil,
		},
		{
			changeCode:    "C07",
			correctedData: "1234",
			options:       []correctedDataOption{PartialCorrectedData()},
			expected: &CorrectedData{
				RoutingNumber: "1234     ",
			},
		},
		{
			changeCode:    "C07",
			correctedData: "987654320 1234 1234 1234",
			expected:      nil,
		},
		{
			changeCode:    "C07",
			correctedData: "987654320 1234 1234 1234",
			options:       []correctedDataOption{PartialCorrectedData()},
			expected: &CorrectedData{
				AccountNumber:   "1234",
				RoutingNumber:   "987654320",
				TransactionCode: 1234,
			},
		},
		{
			changeCode:    "C09",
			correctedData: "21345678    ",
			expected: &CorrectedData{
				Identification: "21345678",
			},
		},
		{
			changeCode:    "C99",
			correctedData: "    ",
			expected:      nil,
		},
		{
			changeCode:    "C99",
			correctedData: "    ",
			options:       []correctedDataOption{PartialCorrectedData()},
			expected:      nil,
		},
	}

	for _, tc := range cases {
		name := fmt.Sprintf("%s/%s", tc.changeCode, strings.TrimSpace(tc.correctedData))

		t.Run(name, func(t *testing.T) {
			got := run(tc.changeCode, tc.correctedData, tc.options...)
			require.Equal(t, tc.expected, got)
		})
	}

}

func TestCorrectedData__C07FullLengthAccountNumber(t *testing.T) {
	// Nacha Appendix Five: for C07 the routing number is in positions 1-9 of the
	// Corrected Data, the DFI Account Number in 10-26 and the Transaction Code in 27-28.
	line := "798C07121042880000001      12104288" +
		"231380104" + "12345678901234567" + "32" + " " +
		strings.Repeat(" ", 15) + "091000010000001"
	require.Len(t, line, 94)

	addenda98 := NewAddenda98()
	addenda98.Parse(line)
	require.NoError(t, addenda98.Validate())
	require.Equal(t, line, addenda98.String())

	data := addenda98.ParseCorrectedData()
	require.NotNil(t, data)
	require.Equal(t, CorrectedData{
		RoutingNumber:   "231380104",
		AccountNumber:   "12345678901234567",
		TransactionCode: 32,
	}, *data)
}

func TestCorrectedData__WriteCorrectionData(t *testing.T) {
	data := &CorrectedData{AccountNumber: "12345"}
	require.Equal(t, "12345                        ", WriteCorrectionData("C01", data))

	data = &CorrectedData{RoutingNumber: "987654320"}
	require.Equal(t, "987654320                    ", WriteCorrectionData("C02", data))

	data = &CorrectedData{AccountNumber: "123", RoutingNumber: "987654320"}
	require.Equal(t, "987654320                 123", WriteCorrectionData("C03", data))

	data = &CorrectedData{Name: "Jane Doe"}
	require.Equal(t, "Jane Doe                     ", WriteCorrectionData("C04", data))

	data = &CorrectedData{TransactionCode: 22}
	require.Equal(t, "22                           ", WriteCorrectionData("C05", data))

	data = &CorrectedData{AccountNumber: "5421", TransactionCode: 27}
	require.Equal(t, "5421                27       ", WriteCorrectionData("C06", data))

	data = &CorrectedData{RoutingNumber: "987654320", AccountNumber: "5421", TransactionCode: 32}
	require.Equal(t, "9876543205421             32 ", WriteCorrectionData("C07", data))

	data = &CorrectedData{Identification: "FooBar"}
	require.Equal(t, "FooBar                       ", WriteCorrectionData("C09", data))

}

func TestCorrectedData__WriteCorrectionDataTransactionCode(t *testing.T) {
	// Nacha Appendix Five (Part 5.3 Table of Change Codes): for C06 the Transaction Code
	// is in positions 21-22 of the Corrected Data, for C07 it is in positions 27-28.
	// The Corrected Data starts at position 36 of the Addenda98 record.
	cases := []struct {
		code string
		data CorrectedData
		pos  int // record position of the Transaction Code
	}{
		{"C06", CorrectedData{AccountNumber: "5421", TransactionCode: 27}, 56},
		{"C06", CorrectedData{AccountNumber: "12345678901234567", TransactionCode: 27}, 56},
		{"C07", CorrectedData{RoutingNumber: "231380104", AccountNumber: "5421", TransactionCode: 32}, 62},
		{"C07", CorrectedData{RoutingNumber: "231380104", AccountNumber: "12345678901234567", TransactionCode: 32}, 62},
		// An account number may hold a space; at 17 characters nothing but the
		// positions separates it from the Transaction Code
		{"C06", CorrectedData{AccountNumber: "12345678 90123456", TransactionCode: 27}, 56},
		{"C07", CorrectedData{RoutingNumber: "231380104", AccountNumber: "12345678 90123456", TransactionCode: 32}, 62},
	}
	for _, tc := range cases {
		t.Run(tc.code+"/"+tc.data.AccountNumber, func(t *testing.T) {
			addenda98 := NewAddenda98()
			addenda98.ChangeCode = tc.code
			addenda98.OriginalTrace = "121042880000001"
			addenda98.OriginalDFI = "12104288"
			addenda98.CorrectedData = WriteCorrectionData(tc.code, &tc.data)
			addenda98.TraceNumber = "091000010000001"

			line := addenda98.String()
			require.Len(t, line, 94)
			require.Equal(t, fmt.Sprint(tc.data.TransactionCode), line[tc.pos-1:tc.pos+1])

			read := NewAddenda98()
			read.Parse(line)
			require.NoError(t, read.Validate())
			got := read.ParseCorrectedData()
			require.NotNil(t, got)
			require.Equal(t, tc.data, *got)
		})
	}
}

func TestCorrectedData__WriteCorrectionDataLeftJustifiesAccount(t *testing.T) {
	// The DFI Account Number is left justified, so leading spaces don't move the
	// Transaction Code out of its positions
	require.Equal(t, "1234                27       ", WriteCorrectionData("C06", &CorrectedData{AccountNumber: "    1234", TransactionCode: 27}))
	require.Equal(t, "2313801041234             32 ", WriteCorrectionData("C07", &CorrectedData{RoutingNumber: "231380104", AccountNumber: "    1234", TransactionCode: 32}))

	for _, code := range []string{"C06", "C07"} {
		addenda98 := NewAddenda98()
		addenda98.ChangeCode = code
		addenda98.OriginalTrace = "121042880000001"
		addenda98.OriginalDFI = "12104288"
		addenda98.CorrectedData = WriteCorrectionData(code, &CorrectedData{RoutingNumber: "231380104", AccountNumber: "    1234", TransactionCode: 27})
		addenda98.TraceNumber = "091000010000001"

		read := NewAddenda98()
		read.Parse(addenda98.String())
		got := read.ParseCorrectedData()
		require.NotNil(t, got, code)
		require.Equal(t, "1234", got.AccountNumber, code)
		require.Equal(t, 27, got.TransactionCode, code)
	}
}

func TestIATCorrectedData(t *testing.T) {
	t.Run("C01", func(t *testing.T) {
		addenda98 := NewAddenda98()
		line := "798C01123456780000001      34567891227-13569                                   345678910963842"
		addenda98.Parse(line)

		require.Equal(t, "98", addenda98.TypeCode)
		require.Equal(t, "C01", addenda98.ChangeCode)
		require.Equal(t, "123456780000001", addenda98.OriginalTrace)
		require.Equal(t, "34567891", addenda98.OriginalDFI)

		correctedData := "227-13569"
		require.Equal(t, correctedData, addenda98.CorrectedData)
		require.Equal(t, "345678910963842", addenda98.TraceNumber)

		//
		expected := correctedData + strings.Repeat(" ", 29-len(correctedData))
		require.Equal(t, expected, addenda98.CorrectedDataField())
		require.Equal(t, line, addenda98.String())

		//
		expected = correctedData + strings.Repeat(" ", 35-len(correctedData))
		require.Equal(t, expected, addenda98.IATCorrectedDataField())
		require.Equal(t, line, addenda98.String())
	})

	t.Run("C07", func(t *testing.T) {
		addenda98 := NewAddenda98()
		line := "798C07123456780000001      34567891227-13569                                   345678910963842"
		addenda98.Parse(line)

		data := &CorrectedData{RoutingNumber: "987654320", AccountNumber: "5421", TransactionCode: 32}
		addenda98.CorrectedData = WriteCorrectionData("C07", data)
		require.Equal(t, "9876543205421             32 ", addenda98.CorrectedDataField())
		require.Equal(t, "9876543205421             32       ", addenda98.IATCorrectedDataField())

		parsed := addenda98.ParseCorrectedData()
		require.NotNil(t, parsed)
		require.Equal(t, *data, *parsed)

		// Now with 32 at the end
		line = "798C07123456780000001      345678919876543205421                    32         345678910963842"
		addenda98.Parse(line)
		require.Equal(t, "9876543205421                    32", addenda98.IATCorrectedDataField())

		parsed = addenda98.ParseCorrectedData()
		require.NotNil(t, parsed)
		require.Equal(t, *data, *parsed)
	})
}

func TestIATCorrectedData__String(t *testing.T) {
	// IAT Notification of Change addenda carry Corrected Data in positions 36-70,
	// then a 9 character reserved field (71-79) before the Trace Number.
	lines := []string{
		// C01 with a 31 character foreign account number
		"798C01091000010000001      23138010MT84MALT011000012345MTLCAST001S             231380100000001",
		// C04 with a 33 character name, position 65 is a space
		"798C04091000010000001      23138010INTERNATIONAL TRADING COMPANY LTD           231380100000001",
		// Transaction Code at the end of the IAT Corrected Data
		"798C07123456780000001      345678919876543205421                    32         345678910963842",
	}
	for _, line := range lines {
		t.Run(line[3:6], func(t *testing.T) {
			require.Len(t, line, 94)

			addenda98 := NewAddenda98()
			addenda98.Parse(line)
			require.NoError(t, addenda98.Validate())
			require.Equal(t, line[35:70], addenda98.IATCorrectedDataField())
			require.Equal(t, line, addenda98.String())
		})
	}
}
