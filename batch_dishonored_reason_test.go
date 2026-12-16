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

// TestBatchDishonoredInvalidReasonCode checks that field inclusion
// rejects a dishonored return whose Addenda99Dishonored carries a code
// that is not a dishonored return reason code.
func TestBatchDishonoredInvalidReasonCode(t *testing.T) {
	batch := NewBatchWEB(mockBatchWEBHeader())
	entry := mockWEBEntryDetail()
	entry.Category = CategoryDishonoredReturn
	entry.AddendaRecordIndicator = 1
	entry.Addenda99Dishonored = mockAddenda99Dishonored()
	batch.AddEntry(entry)
	require.NoError(t, batch.Create())
	require.NoError(t, batch.isFieldInclusion())

	entry.Addenda99Dishonored.DishonoredReturnReasonCode = "R01"

	err := batch.isFieldInclusion()
	require.ErrorIs(t, err, ErrAddenda99DishonoredReturnCode)

	err = batch.Validate()
	require.ErrorIs(t, err, ErrAddenda99DishonoredReturnCode)
}
