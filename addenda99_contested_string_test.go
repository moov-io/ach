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

// TestAddenda99Contested__StringRoundTrip checks that String writes the
// Original Settlement Date and the Return Settlement Date in their own positions.
func TestAddenda99Contested__StringRoundTrip(t *testing.T) {
	addenda99 := mockAddenda99Contested()
	addenda99.OriginalSettlementDate = "201"
	addenda99.ReturnSettlementDate = "202"

	line := addenda99.String()
	require.Len(t, line, 94)

	// Original Settlement Date sits at positions 36-38, Return Settlement Date at 54-56
	require.Equal(t, "201", line[35:38])
	require.Equal(t, "202", line[53:56])

	read := NewAddenda99Contested()
	read.Parse(line)
	require.Equal(t, addenda99.OriginalSettlementDate, read.OriginalSettlementDate)
	require.Equal(t, addenda99.ReturnSettlementDate, read.ReturnSettlementDate)
	require.Equal(t, line, read.String())
}
