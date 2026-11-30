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
	"bufio"
	"bytes"
	"fmt"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/moov-io/base"
)

// Iterator provides a way to read an ACH file one entry at a time without loading the entire file into memory.
// It is useful for processing large ACH files efficiently.
// The iterator maintains internal state to track the current position in the file.
type Iterator struct {
	reader     *Reader
	scanner    *bufio.Scanner
	cachedLine string
}

// NewIterator creates a new Iterator for reading ACH files from the provided io.Reader.
// The iterator processes the file incrementally, returning one EntryDetail at a time.
func NewIterator(r io.Reader) *Iterator {
	reader := NewReader(strings.NewReader("")) // the input is not used, we rely on .readLine()
	reader.skipBatchAccumulation = true        // don't call .AddBatch(..)

	scanner := bufio.NewScanner(r)
	scanner.Split(scanRecords)

	out := &Iterator{
		reader:  reader,
		scanner: scanner,
	}
	return out
}

// scanRecords splits the input the way Reader.Read does: a record ends at a line break or
// after RecordLength characters. So a file without line breaks is read one record at a time,
// and no record is longer than RecordLength. Line breaks between records are skipped.
func scanRecords(data []byte, atEOF bool) (advance int, token []byte, err error) {
	start := 0
	for start < len(data) && (data[start] == '\n' || data[start] == '\r') {
		start++
	}
	rest := data[start:]

	// Most files have a line break after each record, within RecordLength+1 bytes.
	head := rest
	if len(head) > RecordLength+1 {
		head = head[:RecordLength+1]
	}
	if i := indexLineBreak(head); i >= 0 {
		return start + i + 1, rest[:i], nil
	}

	runes := 0
	for i := 0; i < len(rest); {
		c := rest[i]
		if c == '\n' || c == '\r' {
			return start + i + 1, rest[:i], nil
		}
		size := 1
		if c >= utf8.RuneSelf {
			if !atEOF && !utf8.FullRune(rest[i:]) {
				break // read more input to decode this character
			}
			_, size = utf8.DecodeRune(rest[i:])
		}
		i += size
		runes++
		if runes == RecordLength {
			return start + i, rest[:i], nil
		}
	}
	if atEOF && len(rest) > 0 {
		return len(data), rest, nil
	}
	return start, nil, nil
}

func indexLineBreak(b []byte) int {
	i := bytes.IndexByte(b, '\n')
	if j := bytes.IndexByte(b, '\r'); j >= 0 && (i < 0 || j < i) {
		i = j
	}
	return i
}

// SetValidation configures validation options for the iterator's internal reader.
// This affects how strictly the ACH file format is enforced during parsing.
func (i *Iterator) SetValidation(opts *ValidateOpts) {
	if i.reader != nil {
		i.reader.SetValidation(opts)
	}
}

// SetMaxLines limits the number of lines the iterator will process to prevent excessive memory usage or processing time.
// If the limit is exceeded, NextEntry returns an error.
// Set to 0 for no limit (default).
func (i *Iterator) SetMaxLines(max int) {
	if i.reader != nil {
		i.reader.SetMaxLines(max)
	}
}

// GetHeader returns the FileHeader record from the ACH file.
// Returns nil if NextEntry has not been called yet or if the file has no header.
func (i *Iterator) GetHeader() *FileHeader {
	if i.reader != nil {
		return &i.reader.File.Header
	}
	return nil
}

// GetControl returns the FileControl record from the ACH file.
// Returns nil if the end of the file has not been reached yet.
func (i *Iterator) GetControl() *FileControl {
	if i.reader != nil {
		return &i.reader.File.Control
	}
	return nil
}

// NextEntry advances the iterator and returns the next EntryDetail record along with its associated BatchHeader.
// Returns (nil, nil, nil) when there are no more entries.
// Returns an error if the file is malformed or if the max lines limit is exceeded.
// IAT entries are not currently supported.
func (i *Iterator) NextEntry() (*BatchHeader, *EntryDetail, error) {
start:
	// Read the file one line at a time
	line := i.cachedLine
	if line != "" {
		i.cachedLine = "" // clear cache
	} else {
		// Consume lines until we reach a non-empty line
		for i.scanner.Scan() {
			line = i.scanner.Text()
			i.reader.lineNum++
			if i.reader.maxLines > 0 && i.reader.lineNum > i.reader.maxLines {
				return nil, nil, fmt.Errorf("line %d: %w", i.reader.lineNum, ErrFileTooLong)
			}
			if allSpaces(line) {
				continue
			}
			if line != "" {
				break
			}
		}
		if err := i.scanner.Err(); err != nil {
			return nil, nil, fmt.Errorf("scanning line %d failed: %w", i.reader.lineNum+1, err)
		}
		// If we've exhausted all lines in the reader then quit
		if line == "" || allSpaces(line) {
			return nil, nil, nil
		}
	}

	if err := i.reader.readLine(line); err != nil {
		if base.Match(err, ErrFileEntryOutsideBatch) {
			// Fake a Batch so we can parse entries
			bh := NewBatchHeader()
			bh.StandardEntryClassCode = PPD
			i.reader.currentBatch, err = NewBatch(bh)
			if err != nil {
				return nil, nil, fmt.Errorf("faking batch for line %d failed: %w", i.reader.lineNum, err)
			}
			if i.reader.currentBatch == nil {
				return nil, nil, fmt.Errorf("failed to create %s batch: %v", bh.StandardEntryClassCode, err)
			}
			if err := i.reader.readLine(line); err != nil {
				return nil, nil, fmt.Errorf("reading line %d with fake BatchHeader failed: %w", i.reader.lineNum, err)
			}
		} else {
			return nil, nil, fmt.Errorf("reading line %d failed: %w", i.reader.lineNum, err)
		}
	}

	if i.reader.currentBatch != nil {
		bh := i.reader.currentBatch.GetHeader()
		entries := i.reader.currentBatch.GetEntries()
		if len(entries) > 0 {
			// Find the next entry to return and consume the file until we run out of
			// addenda records or encounter a batch control/header record.
			returnableEntry := entries[len(entries)-1]

			// Read lines so long as we encounter an addenda or batch control record
			for {
				if i.scanner.Scan() {
					foundLine := i.scanner.Text()
					i.reader.lineNum++
					if i.reader.maxLines > 0 && i.reader.lineNum > i.reader.maxLines {
						return nil, nil, fmt.Errorf("line %d: %w", i.reader.lineNum, ErrFileTooLong)
					}
					if foundLine == "" || allSpaces(foundLine) {
						continue
					}
					switch {
					case strings.HasPrefix(foundLine, entryDetailPos):
						i.cachedLine = foundLine
						return bh, returnableEntry, nil

					case strings.HasPrefix(foundLine, entryAddendaPos):
						// Pad or trim to RecordLength the same way Reader.Read does.
						if err := i.reader.readLine(foundLine); err != nil {
							return nil, nil, fmt.Errorf("reading addenda on line %d failed: %w", i.reader.lineNum, err)
						}

						// Keep reading so this entry includes every addenda record.

					case strings.HasPrefix(foundLine, batchControlPos):
						// Do nothing with the Batch Control record
						i.reader.currentBatch = nil
						return bh, returnableEntry, nil

					default:
						i.cachedLine = foundLine
						i.reader.currentBatch = nil
						return bh, returnableEntry, nil
					}
				} else {
					if err := i.scanner.Err(); err != nil {
						return nil, nil, fmt.Errorf("scanning line %d failed: %w", i.reader.lineNum+1, err)
					}
					break // quit processing if we can't read another line
				}
			}

			return bh, returnableEntry, nil
		} else {
			// We processed the BatchHeader, but need to find an Entry Detail record
			goto start
		}
	}

	goto start
}

func allSpaces(input string) bool {
	for _, r := range input {
		if !unicode.IsSpace(r) {
			return false
		}
	}
	return len(input) > 0
}
