// Copyright 2026 The Moov Authors
// Use of this source code is governed by an Apache License
// license that can be found in the LICENSE file.

package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"strconv"
	"strings"

	"github.com/moov-io/ach"
	"golang.org/x/net/html/charset"
)

// summaryRequested reports whether -summary is enabled in args, read without the flag package.
func summaryRequested(args []string) bool {
	enabled, invalid := false, false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			break
		}
		name, value, hasValue := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(arg, "-"), "-"), "=")
		if !strings.HasPrefix(arg, "-") || name != "summary" {
			if strings.HasPrefix(arg, "-") && !hasValue {
				if f := flag.CommandLine.Lookup(name); f != nil {
					if bf, ok := f.Value.(interface{ IsBoolFlag() bool }); !ok || !bf.IsBoolFlag() {
						i++
					}
				}
			}
			continue
		}
		enabled = true
		if hasValue {
			var err error
			enabled, err = strconv.ParseBool(value)
			if err != nil {
				invalid = true
			}
		}
	}
	return enabled || invalid
}

// checkControlDigits rejects a file control record whose counts or totals are not digits,
// or whose debit or credit total does not fit in an int. The reader parses such fields as 0
// or the largest int, which can match the computed total.
func checkControlDigits(input []byte, file *ach.File) error {
	line, credit, end := file.Control.LineNumber, 43, 55
	if file.ADVControl != (ach.ADVFileControl{}) {
		line, credit, end = file.ADVControl.LineNumber, 51, 71
	}
	record, err := controlRecord(input, line)
	if err != nil {
		return err
	}
	if len(record) < end {
		return errors.New("FileControl counts and totals must be digits")
	}
	for _, r := range record[1:end] {
		if r < '0' || r > '9' {
			return errors.New("FileControl counts and totals must be digits")
		}
	}
	for _, total := range [][]rune{record[31:credit], record[credit:end]} {
		if _, err := strconv.Atoi(string(total)); err != nil {
			return errors.New("FileControl debit or credit total is too large")
		}
	}
	return nil
}

// controlRecord returns the record that ach.Reader parsed as the file control at line n.
// It decodes the input like the reader and splits it at line breaks or every
// ach.RecordLength runes, skipping empty lines. The reader parses a final record that has
// no line break without counting it, so that record has the same number as the one before
// it. Of the records numbered n, the reader parsed the one that starts with "9" and is not
// padding ("99") as the file control.
func controlRecord(input []byte, n int) ([]rune, error) {
	decoded, err := charset.NewReader(bytes.NewReader(input), "text/plain")
	if err != nil {
		return nil, err
	}
	runes := bufio.NewReader(decoded)
	var record []rune
	count := 0
	for {
		r, _, err := runes.ReadRune()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if r != '\n' && r != '\r' {
			record = append(record, r)
			if len(record) < ach.RecordLength {
				continue
			}
		} else if len(record) == 0 {
			continue
		}
		if count++; count == n && isControlRecord(record) {
			return record, nil
		}
		record = record[:0]
	}
	if count == n && isControlRecord(record) {
		return record, nil
	}
	return nil, errors.New("FileControl record not found in input")
}

// isControlRecord reports whether ach.Reader parses record as a file control.
func isControlRecord(record []rune) bool {
	return len(record) > 0 && record[0] == '9' && (len(record) == 1 || record[1] != '9')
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
