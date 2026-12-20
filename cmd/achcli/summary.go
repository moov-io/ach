// Copyright 2026 The Moov Authors
// Use of this source code is governed by an Apache License
// license that can be found in the LICENSE file.

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"

	"github.com/moov-io/ach"
)

// summaryRequested reports whether -summary is enabled in args, read without the flag package.
func summaryRequested(args []string) bool {
	enabled := false
	for _, arg := range args {
		if arg == "--" {
			break
		}
		name, value, hasValue := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(arg, "-"), "-"), "=")
		if !strings.HasPrefix(arg, "-") || name != "summary" {
			continue
		}
		enabled = true
		if hasValue {
			enabled, _ = strconv.ParseBool(value)
		}
	}
	return enabled
}

// checkControlDigits rejects a file control record whose counts or totals are not digits.
// The reader parses such fields as 0, which can match a computed total of 0.
func checkControlDigits(input []byte, file *ach.File) error {
	record := file.Control.String()[:55]
	if file.ADVControl != (ach.ADVFileControl{}) {
		record = file.ADVControl.String()[:71]
	}
	if !bytes.Contains(input, []byte(record)) {
		return errors.New("FileControl counts and totals must be digits")
	}
	return nil
}

type controlSummary struct {
	BatchCount        int `json:"batchCount"`
	EntryAddendaCount int `json:"entryAddendaCount"`
	TotalDebitCents   int `json:"totalDebitCents"`
	TotalCreditCents  int `json:"totalCreditCents"`
}

func writeControlSummary(w io.Writer, file *ach.File) error {
	summary := controlSummary{
		BatchCount:        file.Control.BatchCount,
		EntryAddendaCount: file.Control.EntryAddendaCount,
		TotalDebitCents:   file.Control.TotalDebitEntryDollarAmountInFile,
		TotalCreditCents:  file.Control.TotalCreditEntryDollarAmountInFile,
	}
	if adv := file.ADVControl; adv != (ach.ADVFileControl{}) {
		summary = controlSummary{
			BatchCount:        adv.BatchCount,
			EntryAddendaCount: adv.EntryAddendaCount,
			TotalDebitCents:   adv.TotalDebitEntryDollarAmountInFile,
			TotalCreditCents:  adv.TotalCreditEntryDollarAmountInFile,
		}
	}
	// Encode before writing so an encoding failure leaves stdout empty.
	data, err := json.Marshal(summary)
	if err != nil {
		return err
	}
	_, err = w.Write(append(data, '\n'))
	return err
}
