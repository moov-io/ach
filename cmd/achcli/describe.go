// Copyright 2020 The Moov Authors
// Use of this source code is governed by an Apache License
// license that can be found in the LICENSE file.

package main

import (
	"bytes"
	"fmt"
	"os"

	"github.com/moov-io/ach"
	"github.com/moov-io/ach/cmd/achcli/describe"
)

func dumpFiles(paths []string, validateOpts *ach.ValidateOpts) error {
	files := make([]*ach.File, len(paths))
	for i := range paths {
		f, err := readIncomingFile(paths[i], validateOpts)
		if err != nil {
			fmt.Printf("WARN: problem reading %s:\n %v\n\n", paths[i], err)
		}
		if f != nil {
			files[i] = f
		}
	}

	if *flagMerge {
		valid := make([]*ach.File, 0, len(files))
		for _, f := range files {
			if f != nil {
				valid = append(valid, f)
			}
		}
		merged, err := ach.MergeFiles(valid)
		if err != nil {
			fmt.Printf("ERROR: merging files: %v\n", err)
		}
		fmt.Printf("Describing %d file(s) merged into %d file(s)\n", len(valid), len(merged))
		files = merged
	}

	if *flagFlatten {
		for i := range files {
			if files[i] == nil {
				continue
			}
			file, err := files[i].FlattenBatches()
			if err != nil {
				fmt.Printf("ERROR: problem flattening file: %v\n", err)
			}
			if file != nil {
				files[i] = file
			}
		}
	}

	for i := range files {
		if i > 0 && len(files) > 1 {
			fmt.Println("") // extra newline between multiple ACH files
		}
		if !*flagMerge {
			fmt.Printf("Describing ACH file '%s'\n\n", paths[i])
		}
		if files[i] != nil {
			describe.File(os.Stdout, files[i], &describe.Opts{
				Options:       maskOptions(),
				PrettyAmounts: *flagPretty || *flagPrettyAmounts,
			})
		} else {
			fmt.Printf("nil ACH file in position %d\n", i)
		}
	}

	return nil
}

func readACHFile(input []byte, validateOpts *ach.ValidateOpts) (*ach.File, error) {
	r := ach.NewReader(bytes.NewReader(input))
	r.SetValidation(validateOpts)
	f, err := r.Read()
	return &f, err
}

func readJsonFile(input []byte, validateOpts *ach.ValidateOpts) (*ach.File, error) {
	return ach.FileFromJSONWith(input, validateOpts)
}
