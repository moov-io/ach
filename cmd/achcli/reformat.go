// Copyright 2019 The Moov Authors
// Use of this source code is governed by an Apache License
// license that can be found in the LICENSE file.

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/moov-io/ach"
)

func reformat(as string, filepath string, validateOpts *ach.ValidateOpts) error {
	file, err := readIncomingFile(filepath, validateOpts)
	if err != nil {
		return err
	}
	return writeFormat(os.Stdout, as, file)
}

func writeFormat(out io.Writer, as string, file *ach.File) error {
	switch as {
	case "ach":
		w := ach.NewWriter(out)
		if err := w.Write(file); err != nil {
			return err
		}

	case "json":
		if err := json.NewEncoder(out).Encode(file); err != nil {
			return err
		}

	default:
		return fmt.Errorf("unknown format %s", as)
	}
	return nil
}

func readIncomingFile(path string, validateOpts *ach.ValidateOpts) (*ach.File, error) {
	bs, err := readInput(path)
	if err != nil {
		return nil, err
	}
	if json.Valid(bs) {
		return readJsonFile(bs, validateOpts)
	}
	return readACHFile(bs, validateOpts)
}
