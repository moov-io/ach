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
	"testing"

	"github.com/stretchr/testify/require"
)

func TestValidators__checkDigit(t *testing.T) {
	cases := map[string]int{
		// invalid
		"":          -1,
		"123456":    -1,
		"1a8ab":     -1,
		"0730002a":  -1,
		"0730A002":  -1,
		"YYYYYYYYY": -1, // users often mask ABA numbers
		// valid
		"07300022": 8, // Wells Fargo - Iowa
		"10200007": 6, // Wells Fargo - Colorado
		"02601367": 3, // TD BANK NA - LEWISTON, ME
	}

	for rtn, check := range cases {
		answer := CalculateCheckDigit(rtn)
		if check != answer {
			t.Errorf("input=%s answer=%d expected=%d", rtn, answer, check)
		}
		if err := CheckRoutingNumber(fmt.Sprintf("%s%d", rtn, check)); err != nil && check >= 0 {
			t.Errorf("input=%s answer=%d expected=%d: %v", rtn, answer, check, err)
		}
	}
}

func TestValidators__CheckRoutingNumber(t *testing.T) {
	require.NoError(t, CheckRoutingNumber("073000228"))

	cases := map[string]string{
		"ABCDEFGH/": "routing number must contain only digits",
		"1234567A/": "routing number must contain only digits",
		"07300022/": "routing number must contain only digits",
		"0730002a8": "routing number must contain only digits",
		"073000221": "routing number checksum mismatch: expected 8 but got 1",
		"07300022":  "invalid routing number length of 8",
	}
	for rtn, msg := range cases {
		err := CheckRoutingNumber(rtn)
		require.Error(t, err, rtn)
		require.Contains(t, err.Error(), msg, rtn)
	}
}

func TestValidators__isCreditCardYear(t *testing.T) {
	cases := map[string]bool{
		// invalid (or out of range until 2051 or 2100-2117)
		"10": false,
		"00": false,
		"51": false,
		"17": false,
		// valid
		"20": true,
		"19": true,
		"18": true,
		"50": true,
	}
	v := validator{}
	for yy, valid := range cases {
		err := v.isCreditCardYear(yy)
		if valid && err != nil {
			t.Errorf("yy=%s failed: %v", yy, err)
		}
		if !valid && err == nil {
			t.Errorf("yy=%s should have failed", yy)
		}
	}
}

func TestValidators__validateSimpleDate(t *testing.T) {
	cases := map[string]string{
		// invalid
		"":       "",
		"01":     "",
		"001520": "", // no 15th month
		"001240": "", // no 40th Day
		"190001": "", // no 0th month
		"190100": "", // no 0th day
		"230229": "", // Feb 29th 2023 is not a leap year
		// valid
		"190101": "190101", // Jan 1st
		"201231": "201231", // Dec 31st
		"220731": "220731", // July 31st
		"350430": "350430", // April 30th
		"240229": "240229", // Feb 29th 2024 (Leap Year)
	}

	v := validator{}
	for input, expected := range cases {
		answer := v.validateSimpleDate(input)
		if expected != answer {
			t.Errorf("input=%q got=%q expected=%q", input, answer, expected)
		}
	}
}

func TestValidators__validateSimpleTime(t *testing.T) {
	cases := map[string]string{
		// invalid
		"":       "",
		"01":     "",
		"012":    "",
		"123142": "",
		// valid
		"0000": "0000",
		"0100": "0100",
		"2359": "2359",
		"1201": "1201",
		"1238": "1238",
		// hour must be 00-23
		"2400": "",
		"2900": "",
	}
	v := validator{}
	for input, expected := range cases {
		answer := v.validateSimpleTime(input)
		if expected != answer {
			t.Errorf("input=%q got=%q expected=%q", input, answer, expected)
		}
	}
}

func TestValidators__isTransactionTypeCode(t *testing.T) {
	v := validator{}

	require.NoError(t, v.isTransactionTypeCode("BUS"))
	require.NoError(t, v.isTransactionTypeCode("tax"))
	require.NoError(t, v.isTransactionTypeCode("PAY"))
	require.NoError(t, v.isTransactionTypeCode("pay"))

	require.Error(t, v.isTransactionTypeCode("ZZZ"))
	require.Error(t, v.isTransactionTypeCode("abc"))
}

func TestValidators__isAlphanumeric(t *testing.T) {
	v := validator{}

	tests := []struct {
		name      string
		checkFunc func(string) error
		shouldErr func(i int) bool
	}{
		// Ensure that ASCII characters from 0x20 to 0x7E are considered alphanumeric.
		{
			name:      "is alphanumeric",
			checkFunc: v.isAlphanumeric,
			shouldErr: func(i int) bool {
				return (i <= 0x1F || i > 0x7E) && (i < 0xC0 || i > 0xFF)
			},
		},
		// Ensure that ASCII characters from 0x41 to 0x5A are considered upper case ASCII.
		{
			name:      "is upper ascii",
			checkFunc: v.isUpperASCII,
			shouldErr: func(i int) bool {
				return i != 0x20 && (i < 0x30 || i > 0x39) && (i < 0x41 || i > 0x5A)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for i := 0; i < 255; i++ {
				chr := string(rune(i))
				err := tt.checkFunc(chr)
				shouldError := tt.shouldErr(i)

				switch chr {
				case ` `, `¢`, `¦`, `¬`, `±`: // skip valid ASCII characters
					continue

				case `Ø`: // skip characters found in real world usage
					continue
				}

				if shouldError && err == nil {
					t.Errorf("expected rune %x (%s) to be non-alphanumeric", i, chr)
				} else if !shouldError && err != nil {
					t.Errorf("expected rune %x (%s) to be alphanumeric: %v", i, chr, err)
				}
			}
		})
	}
}

func TestValidators__isAlphanumericExamples(t *testing.T) {
	v := validator{}

	validCases := []string{"Acme Corp!", `|`, `¦`, `¢`, `¬`, `±`, `ã`, `è`, `ñ`}
	for i := range validCases {
		err := v.isAlphanumeric(validCases[i])
		require.NoError(t, err, "input: %q", validCases[i])
	}

	invalidCases := []string{`©`, `®`, `§101.1`}
	for i := range invalidCases {
		err := v.isAlphanumeric(invalidCases[i])
		require.ErrorIs(t, err, ErrNonAlphanumeric, "input: %q", invalidCases[i])
	}

	// Real world examples (allowed)
	t.Run("allowed", func(t *testing.T) {
		otherCases := []string{
			"123456-9876.1234",
			"D'Amador",
		}
		for _, input := range otherCases {
			t.Run(input, func(t *testing.T) {
				err := v.isAlphanumeric(input)
				require.NoError(t, err)
			})
		}
	})

	// Real world examples (not allowed)
	t.Run("not allowed", func(t *testing.T) {
		otherCases := []string{
			"L’Allier",
		}
		for _, input := range otherCases {
			t.Run(input, func(t *testing.T) {
				err := v.isAlphanumeric(input)
				require.ErrorContains(t, err, "has non alphanumeric characters:")
			})
		}
	})
}

func TestValidators_Jan2027_Expansion(t *testing.T) {
	v := &validator{}

	// The following table lists single-byte alphameric characters that are accepted by all ACH Operators in
	// alphameric fi elds. An individual ACH Operator may accept characters other than those listed below;
	// however, for fi les exchanged between ACH Operators, the output value for such additional characters
	// is not guaranteed. Multi-byte characters are not recommended for use in an ACH Record, as the record
	// would require adjustment to ensure it does not contain more than 94 bytes.
	cases := `ÀÁÂÃÄÅÆÇÈÉÊËÌÍÎÏÑÒÓÔÕÖØÙÚÛÜÝßàáâãäåæçèéêëìíîïñòóôõöøùúûüýÿ`

	for _, c := range cases {
		err := v.isAlphanumeric(string(c))
		require.NoError(t, err)
	}
}

func TestValidators__isNonZero(t *testing.T) {
	v := &validator{}

	cases := []struct {
		input string
		err   error
	}{
		{
			input: "",
			err:   ErrOnlyZeros,
		},
		{
			input: " ",
			err:   ErrOnlyZeros,
		},
		{
			input: "0",
			err:   ErrOnlyZeros,
		},
		{
			input: "0 0",
			err:   ErrOnlyZeros,
		},
		{
			input: "    000   ",
			err:   ErrOnlyZeros,
		},
		// Valid cases
		{input: "abc"},
		{input: "000 123 a "},
	}
	for _, tc := range cases {
		t.Run(tc.input, func(t *testing.T) {
			err := v.isNonZero(tc.input)
			if tc.err == nil {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, tc.err, ErrOnlyZeros)
			}
		})
	}
}

func TestValidators__validateJulianDay(t *testing.T) {
	empty := "   "
	cases := map[string]string{
		// invalid
		"":      empty,
		"   ":   empty,
		"01":    empty,
		"01234": empty,
		"XXX":   empty,
		"000":   empty,
		"367":   empty,
		// valid
		"001": "001",
		"020": "020",
		"366": "366",
	}
	v := validator{}
	for input, valid := range cases {
		if v.validateSettlementDate(input) != valid {
			t.Errorf("julian day=%s failed", input)
		}
	}
}

func TestValidators__ValidateAlphanumeric(t *testing.T) {
	for _, s := range []string{"", "PAYROLL", "Café ±¢", " ¦¬Ø ÿ"} {
		require.NoError(t, ValidateAlphanumeric(s), s)
	}
	for _, s := range []string{"coffee☕", "咖啡", "Joe’s", "a\tb", "a\x00b", "a\xffb", "¡"} {
		err := ValidateAlphanumeric(s)
		require.ErrorIs(t, err, ErrNonAlphanumeric, s)
	}
	require.NoError(t, ValidateAlphanumeric(ReduceExtendedCharacters("Joe’s")))
}

func TestValidators__ValidateNonZero(t *testing.T) {
	for _, s := range []string{"1000", "A", " 0 1"} {
		require.NoError(t, ValidateNonZero(s), s)
	}
	for _, s := range []string{"", "    ", "0000", "0  0"} {
		require.ErrorIs(t, ValidateNonZero(s), ErrOnlyZeros, s)
	}
}
