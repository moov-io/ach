// Copyright 2026 The Moov Authors
// Use of this source code is governed by an Apache License
// license that can be found in the LICENSE file.

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/moov-io/ach"
	"github.com/moov-io/ach/cmd/achcli/describe/mask"
)

// reverseFile reads the one file in paths, turns it into a reversal with the given
// EffectiveEntryDate (YYMMDD) and writes it to stdout. The format is "ach" unless
// -reformat asks for another one.
func reverseFile(effectiveEntryDate string, reformatAs string, paths []string, opts *ach.ValidateOpts) error {
	if *flagDiff || *flagFix || *flagMerge || *flagFlatten || *flagUpdateEED != "" {
		return errors.New("-reverse cannot be combined with -diff, -fix, -update-eed, -merge or -flatten")
	}
	// The reversal carries every value in full, so don't let it pass as masked.
	if maskOptions() != (mask.Options{}) {
		return errors.New("-reverse cannot be combined with -mask flags")
	}
	if *flagPretty || *flagPrettyAmounts {
		return errors.New("-reverse cannot be combined with -pretty flags")
	}
	if len(paths) != 1 {
		return fmt.Errorf("-reverse requires exactly one ACH file, found %d", len(paths))
	}
	if *flagSkipValidation {
		return errors.New("-reverse cannot be combined with -skip-validation")
	}
	if err := checkReverseOpts(opts); err != nil {
		return err
	}
	when, err := time.Parse("060102", effectiveEntryDate)
	if err != nil {
		return fmt.Errorf("-reverse needs an effective entry date as YYMMDD, got %q", effectiveEntryDate)
	}

	file, err := readFileToReverse(paths[0], opts)
	if err != nil {
		return fmt.Errorf("%s: %w", paths[0], err)
	}
	if err := file.Reversal(when); err != nil {
		return fmt.Errorf("%s: reversing file: %w", paths[0], err)
	}
	if err := file.Validate(); err != nil {
		return fmt.Errorf("%s: validating reversal: %w", paths[0], err)
	}

	if reformatAs == "" {
		reformatAs = "ach"
	}
	// Some values only fail while they are written, so don't leave a partial file on stdout.
	var out bytes.Buffer
	if err := writeFormat(&out, reformatAs, file); err != nil {
		return fmt.Errorf("%s: writing reversal: %w", paths[0], err)
	}
	_, err = out.WriteTo(os.Stdout)
	return err
}

// checkReverseOpts refuses options that turn off the check of the totals or of whole batches.
func checkReverseOpts(opts *ach.ValidateOpts) error {
	if opts != nil && (opts.SkipAll || opts.UnequalAddendaCounts || opts.BypassBatchValidation) {
		return errors.New("-reverse cannot be used with SkipAll, UnequalAddendaCounts or BypassBatchValidation")
	}
	return nil
}

// readFileToReverse reads a file and checks its original totals. This has to happen before
// the reversal, which recalculates them.
func readFileToReverse(path string, opts *ach.ValidateOpts) (*ach.File, error) {
	input, err := readInput(path)
	if err != nil {
		return nil, err
	}
	if !json.Valid(input) {
		file, err := readACHFile(input, opts)
		if err != nil {
			return nil, err
		}
		return file, file.Validate() // includes the totals
	}

	file, err := readJsonFile(input, opts)
	if err != nil {
		return nil, err
	}
	// JSON can have its own options
	if err := checkReverseOpts(file.GetValidation()); err != nil {
		return nil, err
	}
	if err := file.Validate(); err != nil {
		return nil, err
	}
	return file, checkJSONControls(input, file)
}

// checkJSONControls compares the control records in the JSON input with its batch headers and entries.
// Reading JSON replaces them, so file can't be used for that. Control records that were left out are
// not checked, and neither is the block count, which isn't checked in Nacha files either.
// Reading also skips batches whose header is null, so those are refused when they have entries.
func checkJSONControls(input []byte, file *ach.File) error {
	var original struct {
		Control *ach.FileControl `json:"fileControl"`
		Batches []*ach.Batch     `json:"batches"`

		IATBatches []ach.IATBatch `json:"iatBatches"`
	}
	if err := json.Unmarshal(input, &original); err != nil {
		return err
	}
	// Reading a batch fills in a missing control record, so look for it separately.
	var controls struct {
		Batches []struct {
			Control *ach.BatchControl `json:"batchControl"`
		} `json:"batches"`
	}
	if err := json.Unmarshal(input, &controls); err != nil {
		return err
	}

	for i, batch := range original.IATBatches {
		if batch.Header == nil && hasEntry(batch.Entries) {
			return fmt.Errorf("iatBatches[%d] has entries but no batch header", i)
		}
	}
	for i, batch := range original.Batches {
		if batch == nil {
			continue
		}
		if batch.Header == nil {
			if hasEntry(batch.Entries) || hasEntry(batch.ADVEntries) {
				return fmt.Errorf("batches[%d] has entries but no batch header", i)
			}
			continue
		}
		// Only the entries that belong to the type of the batch are validated and reversed
		if !batch.IsADV() && hasEntry(batch.ADVEntries) {
			return fmt.Errorf("batches[%d] has ADV entries but isn't an ADV batch", i)
		}
		// Reversal returns an error for ADV batches
		if controls.Batches[i].Control == nil || batch.IsADV() {
			continue
		}
		if err := checkBatchControl(batch.Header, controls.Batches[i].Control, file.GetValidation()); err != nil {
			return batch.Error("BatchControl", err)
		}
		batch.Entries = slices.DeleteFunc(batch.Entries, func(e *ach.EntryDetail) bool { return e == nil })
		if err := batch.ValidateTotals(); err != nil {
			return err
		}
	}

	if original.Control == nil || file.IsADV() {
		return nil
	}
	for _, total := range []struct {
		field                string
		calculated, original int
	}{
		{"BatchCount", file.Control.BatchCount, original.Control.BatchCount},
		{"EntryAddendaCount", file.Control.EntryAddendaCount, original.Control.EntryAddendaCount},
		{"TotalDebitEntryDollarAmountInFile", file.Control.TotalDebitEntryDollarAmountInFile, original.Control.TotalDebitEntryDollarAmountInFile},
		{"TotalCreditEntryDollarAmountInFile", file.Control.TotalCreditEntryDollarAmountInFile, original.Control.TotalCreditEntryDollarAmountInFile},
		{"EntryHash", file.Control.EntryHash, original.Control.EntryHash},
	} {
		if total.calculated != total.original {
			return ach.NewErrFileCalculatedControlEquality(total.field, total.calculated, total.original)
		}
	}
	return nil
}

// hasEntry returns true when one of the entries isn't null.
func hasEntry[E any](entries []*E) bool {
	return slices.ContainsFunc(entries, func(e *E) bool { return e != nil })
}

// checkBatchControl compares the fields that a batch header and control have in common,
// with the same options as the validation of a Nacha file.
func checkBatchControl(bh *ach.BatchHeader, bc *ach.BatchControl, opts *ach.ValidateOpts) error {
	if opts == nil {
		opts = &ach.ValidateOpts{}
	}
	switch {
	case bh.ServiceClassCode != bc.ServiceClassCode && !opts.UnequalServiceClassCode:
		return fmt.Errorf("ServiceClassCode %w", ach.NewErrBatchHeaderControlEquality(bh.ServiceClassCode, bc.ServiceClassCode))
	case bh.CompanyIdentification != bc.CompanyIdentification && !opts.BypassCompanyIdentificationMatch:
		return fmt.Errorf("CompanyIdentification %w", ach.NewErrBatchHeaderControlEquality(bh.CompanyIdentification, bc.CompanyIdentification))
	case bh.ODFIIdentification != bc.ODFIIdentification:
		return fmt.Errorf("ODFIIdentification %w", ach.NewErrBatchHeaderControlEquality(bh.ODFIIdentification, bc.ODFIIdentification))
	case bh.BatchNumber != bc.BatchNumber:
		return fmt.Errorf("BatchNumber %w", ach.NewErrBatchHeaderControlEquality(bh.BatchNumber, bc.BatchNumber))
	}
	return nil
}
