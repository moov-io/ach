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

// TestBatchAddendaFieldInclusionContested checks every return category
// (Return, Dishonored Return, Contested Dishonored Return) gets the return addenda rules.
func TestBatchAddendaFieldInclusionContested(t *testing.T) {
	categories := []string{CategoryReturn, CategoryDishonoredReturn, CategoryDishonoredReturnContested}
	for _, category := range categories {
		t.Run(category, func(t *testing.T) {
			batch := &Batch{Header: mockBatchHeader()}

			// withReturnAddenda attaches the return addenda that matches the category.
			withReturnAddenda := func(entry *EntryDetail) *EntryDetail {
				switch category {
				case CategoryReturn:
					entry.Addenda99 = mockAddenda99()
				case CategoryDishonoredReturn:
					entry.Addenda99Dishonored = mockAddenda99Dishonored()
				case CategoryDishonoredReturnContested:
					entry.Addenda99Contested = mockAddenda99Contested()
				}
				return entry
			}

			entry := mockPPDEntryDetail()
			entry.Category = category
			// no Addenda99, Addenda99Dishonored or Addenda99Contested
			require.ErrorIs(t, batch.addendaFieldInclusion(entry), ErrFieldInclusion)

			entry = mockPPDEntryDetail()
			entry.Category = category
			withReturnAddenda(entry)
			entry.Addenda02 = mockAddenda02()
			require.ErrorIs(t, batch.addendaFieldInclusion(entry), ErrBatchAddendaCategory)

			entry = mockPPDEntryDetail()
			entry.Category = category
			withReturnAddenda(entry)
			entry.Addenda98 = mockAddenda98()
			require.ErrorIs(t, batch.addendaFieldInclusion(entry), ErrBatchAddendaCategory)

			// a PPD Return cannot have an Addenda05, but a PPD dishonored or
			// contested dishonored return can
			entry = mockPPDEntryDetail()
			entry.Category = category
			withReturnAddenda(entry)
			entry.AddAddenda05(mockAddenda05())
			if category == CategoryReturn {
				require.ErrorIs(t, batch.addendaFieldInclusion(entry), ErrBatchAddendaCategory)
			} else {
				require.NoError(t, batch.addendaFieldInclusion(entry))
			}

			entry = mockPPDEntryDetail()
			entry.Category = category
			withReturnAddenda(entry)
			require.NoError(t, batch.addendaFieldInclusion(entry))
		})
	}
}
