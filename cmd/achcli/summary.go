// Copyright 2026 The Moov Authors
// Use of this source code is governed by an Apache License
// license that can be found in the LICENSE file.

package main

import (
	"encoding/json"
	"io"

	"github.com/moov-io/ach"
)

type controlSummary struct {
	BatchCount        int `json:"batchCount"`
	EntryAddendaCount int `json:"entryAddendaCount"`
	TotalDebitCents   int `json:"totalDebitCents"`
	TotalCreditCents  int `json:"totalCreditCents"`
}

func writeControlSummary(w io.Writer, file *ach.File) error {
	control := file.Control
	if adv := file.ADVControl; adv != (ach.ADVFileControl{}) {
		return json.NewEncoder(w).Encode(controlSummary{
			BatchCount:        adv.BatchCount,
			EntryAddendaCount: adv.EntryAddendaCount,
			TotalDebitCents:   adv.TotalDebitEntryDollarAmountInFile,
			TotalCreditCents:  adv.TotalCreditEntryDollarAmountInFile,
		})
	}
	return json.NewEncoder(w).Encode(controlSummary{
		BatchCount:        control.BatchCount,
		EntryAddendaCount: control.EntryAddendaCount,
		TotalDebitCents:   control.TotalDebitEntryDollarAmountInFile,
		TotalCreditCents:  control.TotalCreditEntryDollarAmountInFile,
	})
}
