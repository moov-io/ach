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

// TestAddenda99Dishonored__DefaultValidatesReturnCode checks that Validate
// checks the dishonored return reason code when no ValidateOpts are set.
func TestAddenda99Dishonored__DefaultValidatesReturnCode(t *testing.T) {
	for _, code := range []string{"R61", "R62", "R67", "R68", "R69", "R70"} {
		addenda99 := mockAddenda99Dishonored()
		addenda99.DishonoredReturnReasonCode = code
		require.NoError(t, addenda99.Validate(), code)
	}

	for _, code := range []string{"R01", "R60", "R63", "R71", "R77", "", "XYZ"} {
		// no ValidateOpts: the dishonored return code must be checked
		addenda99 := mockAddenda99Dishonored()
		addenda99.DishonoredReturnReasonCode = code
		require.ErrorIs(t, addenda99.Validate(), ErrAddenda99DishonoredReturnCode, code)

		// explicit CustomReturnCodes opt-out skips the check
		addenda99.SetValidation(&ValidateOpts{CustomReturnCodes: true})
		require.NoError(t, addenda99.Validate(), code)
	}
}
