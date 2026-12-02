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

package usabbrev

import (
	"testing"
)

func TestUSAbbrev(t *testing.T) {
	if !Valid("WA") {
		t.Error("WA (Washington) is a sate")
	}
	if !Valid("GU") {
		t.Error("GU (Guam) is a territory")
	}
	if Valid("XX") {
		t.Error("XX is not a valid US state or territory")
	}
}

func TestUSAbbrevCaseInsensitive(t *testing.T) {
	for _, code := range []string{"ca", "Ny", "ut"} {
		if !Valid(code) {
			t.Errorf("expected %q to be valid", code)
		}
	}
	if Valid("ZZ") || Valid("zz") {
		t.Error("expected ZZ to be invalid")
	}
}

func TestUSAbbrev_AllStatesAndTerritories(t *testing.T) {
	codes := []string{
		"AK", "AL", "AR", "AS", "AZ", "CA", "CO", "CT", "DC", "DE",
		"FL", "GA", "GU", "HI", "IA", "ID", "IL", "IN", "KS", "KY",
		"LA", "MA", "MD", "ME", "MI", "MN", "MO", "MP", "MS", "MT",
		"NC", "ND", "NE", "NH", "NJ", "NM", "NV", "NY", "OH", "OK",
		"OR", "PA", "PR", "RI", "SC", "SD", "TN", "TX", "UT", "VA",
		"VI", "VT", "WA", "WI", "WV", "WY",
	}
	for _, code := range codes {
		if !Valid(code) {
			t.Errorf("expected %q to be a valid US state or territory", code)
		}
	}
	if !Valid("dc") {
		t.Error("expected dc (District of Columbia) to be valid")
	}
	if len(usStateAndTerritoryAbbreviations) != len(codes) {
		t.Errorf("got %d abbreviations, want %d", len(usStateAndTerritoryAbbreviations), len(codes))
	}
}
