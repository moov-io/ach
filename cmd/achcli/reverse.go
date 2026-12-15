// Copyright 2026 The Moov Authors
// Use of this source code is governed by an Apache License
// license that can be found in the LICENSE file.

package main

import (
	"errors"
	"fmt"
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
	if len(paths) != 1 {
		return fmt.Errorf("-reverse requires exactly one ACH file, found %d", len(paths))
	}
	when, err := time.Parse("060102", effectiveEntryDate)
	if err != nil {
		return fmt.Errorf("-reverse needs an effective entry date as YYMMDD, got %q", effectiveEntryDate)
	}

	file, err := readIncomingFile(paths[0], opts)
	if err != nil {
		return fmt.Errorf("%s: %w", paths[0], err)
	}
	// Reversal recalculates the file control, so check the original totals first.
	if err := file.Validate(); err != nil {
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
	return writeFormat(reformatAs, file)
}
