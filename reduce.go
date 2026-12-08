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
	"sync"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

var (
	// Only keep a small set of characters that need explicit replacement
	extendedCharacterReplacer = strings.NewReplacer(
		`Ø`, "0", // Slash-zero
		` `, " ", // Non-breaking space
		`¢`, "", // Cent Sign
		`¬`, "", //  Negation
		`¦`, "", //  Pipe
		`±`, "", // Plus or Minus Sign
	)
)

// ReduceExtendedCharacters maps input toward ASCII for Nacha fields. It removes accents,
// flattens quote-like characters to ASCII quotes, replaces Ø with 0 and non-breaking space
// with space, and drops ¢ ¬ ¦ ±. Characters it cannot map are returned unchanged and invalid
// UTF-8 becomes U+FFFD; pass the result to ValidateAlphanumeric to find them.
func ReduceExtendedCharacters(input string) string {
	// UTF-8 normalization
	chain := getTransformChain()
	defer putTransformChain(chain)

	// None of the chained transformers fail on complete input, so the error is always nil.
	result, _, _ := transform.String(chain, input)
	return extendedCharacterReplacer.Replace(result)
}

var (
	transformChainPool = sync.Pool{
		New: func() any {
			return newTransformChain()
		},
	}
)

func newTransformChain() transform.Transformer {
	// Remove non-spacing marks (accents, etc.)
	nonspacingMarksRemover := runes.Remove(runes.In(unicode.Mn)) // Mn: nonspacing marks

	// Create a quote transformer that maps all quote-like characters to ASCII equivalents
	quoteMapper := runes.Map(func(r rune) rune {
		// ASCII (including ' and ") is already valid
		if r <= 0x7E {
			return r
		}

		// Special handling for double prime (must check before the quotation mark check)
		if r == '\u2033' { // Double prime ″
			return '"' // ASCII double quote
		}

		// Check if it's a single quote-like character
		if unicode.In(r, unicode.Quotation_Mark) ||
			r == '\u2032' || // Prime ′
			r == '\u2035' || // Reversed prime ‵
			r == '\u00B4' || // Acute accent ´
			r == '\uFF40' { // Fullwidth grave accent ｀

			// Determine if it's more like a single quote or double quote
			if r == '\u201C' || r == '\u201D' { // Left/right double quotation mark " "
				return '"' // ASCII double quote
			}

			return '\'' // ASCII single quote/apostrophe
		}

		return r
	})

	return transform.Chain(norm.NFD, nonspacingMarksRemover, quoteMapper, norm.NFC)
}

func getTransformChain() transform.Transformer {
	t, ok := transformChainPool.Get().(transform.Transformer)
	if !ok {
		return newTransformChain()
	}
	return t
}

func putTransformChain(t transform.Transformer) {
	t.Reset()
	transformChainPool.Put(t)
}
