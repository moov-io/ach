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
// If the limit is exceeded, NextEntry and NextIATEntry return an error.
// Set to 0 for no limit (default).
func (i *Iterator) SetMaxLines(max int) {
	if i.reader != nil {
		i.reader.SetMaxLines(max)
	}
}

// GetHeader returns the FileHeader record from the ACH file.
// Returns nil if NextEntry or NextIATEntry has not been called yet or if the file has no header.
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
// The batch controls of the batches that NextEntry reads entries from are not parsed or checked.
// IAT batches are skipped: use NextIATEntry to read them. A skipped batch is still validated
// as Reader.Read validates it, so an invalid one returns an error.
func (i *Iterator) NextEntry() (*BatchHeader, *EntryDetail, error) {
	for {
		more, err := i.readNextRecord()
		if err != nil || !more {
			return nil, nil, err
		}
		batch := i.reader.currentBatch
		if batch == nil {
			continue
		}
		entries := batch.GetEntries()
		if len(entries) == 0 {
			// We processed the BatchHeader, but need to find an Entry Detail record
			continue
		}
		bh, ed := batch.GetHeader(), entries[len(entries)-1]
		endBatch := func(control string) error {
			// Do nothing with the Batch Control record
			i.reader.currentBatch = nil
			return nil
		}
		if err := i.readAddenda(endBatch); err != nil {
			return nil, nil, err
		}
		return bh, ed, nil
	}
}

// NextIATEntry advances the iterator and returns the next IATEntryDetail record, with its addenda,
// along with its associated IATBatchHeader.
// Returns (nil, nil, nil) when there are no more IAT entries.
// Returns an error if the file is malformed or if the max lines limit is exceeded. Unless
// SetValidation turns batch validation off, that includes an entry without one of its mandatory
// addenda (10 to 16) and a batch control that doesn't match its batch. A batch control error is
// returned in place of the batch's last entry. Entries already returned from that batch belong
// to a batch that failed validation.
// After an error, the rest of the current IAT batch is dropped: remaining records are
// skipped or return errors, and are never attached to an entry already returned.
// Batches that are not IAT are skipped: use NextEntry to read them. A skipped batch is still
// validated as Reader.Read validates it, so an invalid one returns an error. Both methods read
// from the same input, so a file with both kinds of batches needs one Iterator for each.
func (i *Iterator) NextIATEntry() (*IATBatchHeader, *IATEntryDetail, error) {
	for {
		more, err := i.readNextRecord()
		if err != nil || !more {
			if err != nil {
				i.reader.IATCurrentBatch = IATBatch{}
			}
			return nil, nil, err
		}
		batch := &i.reader.IATCurrentBatch
		if batch.GetHeader() == nil {
			continue
		}
		entries := batch.GetEntries()
		if len(entries) == 0 {
			continue
		}
		bh, ed := batch.GetHeader(), entries[len(entries)-1]
		if err := i.readAddenda(i.endIATBatch); err != nil {
			i.reader.IATCurrentBatch = IATBatch{}
			return nil, nil, err
		}
		if err := i.checkIATAddenda(ed); err != nil {
			i.reader.IATCurrentBatch = IATBatch{}
			return nil, nil, err
		}
		return bh, ed, nil
	}
}

// endIATBatch ends the current IAT batch. Given its batch control, it validates the batch as Reader.Read does.
func (i *Iterator) endIATBatch(control string) error {
	if control == "" {
		i.reader.IATCurrentBatch = IATBatch{}
		return nil
	}
	// readLine parses the batch control, validates the batch and clears it.
	if err := i.reader.readLine(control); err != nil {
		// parseBatchControl can fail before Reader clears IATCurrentBatch.
		// Drop the batch so a later NextIATEntry cannot return the withheld last entry.
		i.reader.IATCurrentBatch = IATBatch{}
		return fmt.Errorf("reading line %d failed: %w", i.reader.lineNum, err)
	}
	return nil
}

// checkIATAddenda returns an error if ed lacks one of the addenda records that IAT entries must have.
// Reader.Read makes this check when it validates the batch, at its batch control.
func (i *Iterator) checkIATAddenda(ed *IATEntryDetail) error {
	if opts := i.reader.File.validateOpts; opts != nil && (opts.SkipAll || opts.BypassBatchValidation) {
		return nil
	}
	if err := i.reader.IATCurrentBatch.addendaFieldInclusion(ed); err != nil {
		return fmt.Errorf("reading IAT entry on line %d failed: %w", ed.LineNumber, err)
	}
	return nil
}

// nextLine returns the cached line if there is one, otherwise the next line that isn't blank.
// It returns "" at the end of the input.
func (i *Iterator) nextLine() (string, error) {
	if line := i.cachedLine; line != "" {
		i.cachedLine = "" // clear cache
		return line, nil
	}
	for i.scanner.Scan() {
		line := i.scanner.Text()
		i.reader.lineNum++
		if i.reader.maxLines > 0 && i.reader.lineNum > i.reader.maxLines {
			return "", fmt.Errorf("line %d: %w", i.reader.lineNum, ErrFileTooLong)
		}
		if line != "" && !allSpaces(line) {
			// The scanner can return records that it read along with a read error.
			// Stop at the error before parsing the record, including addenda.
			if err := i.scanner.Err(); err != nil {
				return "", fmt.Errorf("scanning line %d failed: %w", i.reader.lineNum, err)
			}
			return line, nil
		}
	}
	if err := i.scanner.Err(); err != nil {
		return "", fmt.Errorf("scanning line %d failed: %w", i.reader.lineNum+1, err)
	}
	return "", nil
}

// readNextRecord parses the next record into the reader's current batch.
// It returns false at the end of the input.
func (i *Iterator) readNextRecord() (bool, error) {
	line, err := i.nextLine()
	if err != nil || line == "" {
		return false, err
	}
	if err := i.reader.readLine(line); err != nil {
		if !base.Match(err, ErrFileEntryOutsideBatch) {
			return false, fmt.Errorf("reading line %d failed: %w", i.reader.lineNum, err)
		}
		// Fake a Batch so we can parse entries
		bh := NewBatchHeader()
		bh.StandardEntryClassCode = PPD
		i.reader.currentBatch, err = NewBatch(bh)
		if err != nil {
			return false, fmt.Errorf("faking batch for line %d failed: %w", i.reader.lineNum, err)
		}
		if i.reader.currentBatch == nil {
			return false, fmt.Errorf("failed to create %s batch: %v", bh.StandardEntryClassCode, err)
		}
		if err := i.reader.readLine(line); err != nil {
			return false, fmt.Errorf("reading line %d with fake BatchHeader failed: %w", i.reader.lineNum, err)
		}
	}
	return true, nil
}

// readAddenda reads the addenda records that follow an entry, so the entry includes every one.
// It stops before the next entry or any other record. When the entry's batch has ended, it calls endBatch
// with the batch control record, or with "" if another record follows instead.
func (i *Iterator) readAddenda(endBatch func(control string) error) error {
	for {
		line, err := i.nextLine()
		if err != nil {
			return err
		}
		switch {
		case line == "":
			return nil // end of input

		case strings.HasPrefix(line, entryDetailPos):
			i.cachedLine = line
			return nil

		case strings.HasPrefix(line, entryAddendaPos):
			// Pad or trim to RecordLength the same way Reader.Read does.
			if err := i.reader.readLine(line); err != nil {
				return fmt.Errorf("reading addenda on line %d failed: %w", i.reader.lineNum, err)
			}

		case strings.HasPrefix(line, batchControlPos):
			return endBatch(line)

		default:
			i.cachedLine = line
			return endBatch("")
		}
	}
}

func allSpaces(input string) bool {
	for _, r := range input {
		if !unicode.IsSpace(r) {
			return false
		}
	}
	return len(input) > 0
}
