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
	"testing"

	"github.com/stretchr/testify/require"
)

func TestReduceExtendedCharacters(t *testing.T) {
	out := ReduceExtendedCharacters("ÁáÈÇÏÑÖÜ àäçïõñöûý")
	require.Equal(t, "AaECINOU aacionouy", out)

	out = ReduceExtendedCharacters("0123456789 abcdefghijklmnopqrstuvwxyz ABCDEFGHIJKLMNOPQRSTUVWXYZ")
	require.Equal(t, "0123456789 abcdefghijklmnopqrstuvwxyz ABCDEFGHIJKLMNOPQRSTUVWXYZ", out)

	out = ReduceExtendedCharacters(`Rachel-Anne LØHeureux`)
	require.Equal(t, "Rachel-Anne L0Heureux", out)

	out = ReduceExtendedCharacters(`À ÿ`) // Extended Latin Alphabet
	require.Equal(t, "A y", out)

	out = ReduceExtendedCharacters(`¢ ¬ ¦ ±   Ø`) // allowed by moov-io/ach
	require.Equal(t, "      0", out)

	// Real world examples
	out = ReduceExtendedCharacters("D'Amador") // allowed by moov-io/ach
	require.Equal(t, "D'Amador", out)

	out = ReduceExtendedCharacters("L'Allier") // now allowed by moov-io/ach
	require.Equal(t, "L'Allier", out)

	// Different quote-like characters
	out = ReduceExtendedCharacters("D’Amador") // Right single quotation mark
	require.Equal(t, "D'Amador", out)

	out = ReduceExtendedCharacters("L‘Allier") // Left single quotation mark
	require.Equal(t, "L'Allier", out)

	out = ReduceExtendedCharacters("“O” Brien") // Left and right double quotation marks
	require.Equal(t, `"O" Brien`, out)

	out = ReduceExtendedCharacters(`6" PIPE CO`) // ASCII double quote is unchanged
	require.Equal(t, `6" PIPE CO`, out)

	out = ReduceExtendedCharacters("Smith′s") // Prime
	require.Equal(t, "Smith's", out)

	// Additional quote-like characters
	out = ReduceExtendedCharacters("García‵s") // Reversed prime
	require.Equal(t, "Garcia's", out)

	out = ReduceExtendedCharacters("López´s") // Acute accent
	require.Equal(t, "Lopez's", out)

	out = ReduceExtendedCharacters("Jean｀s") // Fullwidth grave accent
	require.Equal(t, "Jean's", out)

	out = ReduceExtendedCharacters("A″device") // Double prime
	require.Equal(t, "A\"device", out)

	// Test typical names with apostrophes from different cultures
	out = ReduceExtendedCharacters("O'Neill") // Irish
	require.Equal(t, "O'Neill", out)

	out = ReduceExtendedCharacters("O'Connor") // Irish with regular apostrophe
	require.Equal(t, "O'Connor", out)

	out = ReduceExtendedCharacters("D'Angelo") // Italian
	require.Equal(t, "D'Angelo", out)

	out = ReduceExtendedCharacters("M'Baku") // African
	require.Equal(t, "M'Baku", out)

	out = ReduceExtendedCharacters("Al-Qāhirah") // Arabic transliteration with macron
	require.Equal(t, "Al-Qahirah", out)

	out = ReduceExtendedCharacters("McDonald's") // Possessive form
	require.Equal(t, "McDonald's", out)

	out = ReduceExtendedCharacters("McDonald’s") // Possessive with curly apostrophe
	require.Equal(t, "McDonald's", out)
}
