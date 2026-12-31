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
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"time"
	"unsafe"

	"github.com/moov-io/base"
)

// First position of all Record Types. These codes are uniquely assigned to
// the first byte of each row in a file.
const (
	fileHeaderPos   = "1"
	batchHeaderPos  = "5"
	entryDetailPos  = "6"
	entryAddendaPos = "7"
	batchControlPos = "8"
	fileControlPos  = "9"

	// RecordLength character count of each line representing a letter in a file
	RecordLength = 94
)

// FileError is an error describing issues validating a file
type FileError struct {
	FieldName string
	Value     string
	Msg       string
}

func (e FileError) Error() string {
	return fmt.Sprintf("%s %s", e.FieldName, e.Msg)
}

// File contains the structures of a parsed ACH File.
type File struct {
	// ID is an identifier only used by the moov-io/ach HTTP server as a way to identify a file.
	ID string `json:"id"`

	Header     FileHeader     `json:"fileHeader"`
	Batches    []Batcher      `json:"batches"`
	IATBatches []IATBatch     `json:"IATBatches"`
	Control    FileControl    `json:"fileControl"`
	ADVControl ADVFileControl `json:"fileADVControl"`

	// NotificationOfChange (Notification of change) is a slice of references to BatchCOR in file.Batches
	NotificationOfChange []Batcher `json:"NotificationOfChange"`

	// ReturnEntries is a slice of references to file.Batches that contain return entries
	ReturnEntries []Batcher `json:"ReturnEntries"`

	validateOpts *ValidateOpts
}

// NewFile constructs a file template.
func NewFile() *File {
	return &File{
		Header:  NewFileHeader(),
		Control: NewFileControl(),
	}
}

type file struct {
	ID string `json:"id"`
}

type fileHeader struct {
	Header FileHeader `json:"fileHeader"`
}

type fileControl struct {
	Control FileControl `json:"fileControl"`
}

type advFileControl struct {
	ADVControl ADVFileControl `json:"advFileControl"`
}

// FileFromJSON attempts to return a *File object assuming the input is valid JSON.
//
// Callers should always check for a nil-error before using the returned file.
//
// The File returned may not be valid and an error may be returned from validation.
// Invalid files may be rejected by Financial Institutions or ACH tools.
//
// Date and Time fields in formats: RFC 3339 and ISO 8601 will be parsed and rewritten
// as their YYMMDD (year, month, day) or hhmm (hour, minute) formats.
func FileFromJSON(bs []byte) (*File, error) {
	return FileFromJSONWith(bs, nil)
}

// ReadJSONFile will consume the specified filepath and parse the contents as a JSON formatted ACH file.
func ReadJSONFile(path string) (*File, error) {
	bs, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return FileFromJSON(bs)
}

// ReadJSONFileWith will consume the specified filepath and parse the contents
// as a JSON formatted ACH file with custom ValidateOpts.
func ReadJSONFileWith(path string, opts *ValidateOpts) (*File, error) {
	bs, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return FileFromJSONWith(bs, opts)
}

// FileFromJSONWith attempts to return a *File object assuming the input is valid JSON.
//
// It allows custom validation overrides, so the file may not be Nacha compliant
// after parsing. Invalid files may be rejected by Financial Institutions or ACH tools.
//
// Callers should always check for a nil-error before using the returned file.
//
// Date and Time fields in formats: RFC 3339 and ISO 8601 will be parsed and rewritten
// as their YYMMDD (year, month, day) or hhmm (hour, minute) formats.
func FileFromJSONWith(bs []byte, opts *ValidateOpts) (*File, error) {
	if len(bs) == 0 {
		return nil, errors.New("no JSON data provided")
	}
	if !json.Valid(bs) {
		return nil, fmt.Errorf("problem reading File: %w", ErrInvalidJSON)
	}

	// Read the ValidateOpts first
	validateOpts, err := readValidateOpts(bs)
	if err != nil {
		return nil, fmt.Errorf("reading validate opts: %w", err)
	}

	out := NewFile()
	out.SetValidation(opts.merge(validateOpts))

	// read file root level
	var f file
	if err := json.NewDecoder(bytes.NewReader(bs)).Decode(&f); err != nil {
		return nil, fmt.Errorf("problem reading File: %v", err)
	}
	out.ID = f.ID

	// Read FileHeader
	header := fileHeader{
		Header: out.Header,
	}
	if err := json.NewDecoder(bytes.NewReader(bs)).Decode(&header); err != nil {
		return nil, fmt.Errorf("problem reading FileHeader: %v", err)
	}
	out.Header = header.Header

	// Build resulting file
	if err := out.setBatchesFromJSON(bs); err != nil {
		return nil, err
	}

	// Overwrite various timestamps with their ACH formatted values
	out.overwriteDateTimeFields()

	if !out.IsADV() {
		// Read FileControl
		control := fileControl{
			Control: NewFileControl(),
		}
		if err := json.NewDecoder(bytes.NewReader(bs)).Decode(&control); err != nil {
			return nil, fmt.Errorf("problem reading FileControl: %v", err)
		}
		out.Control = control.Control
	} else {
		// Read ADVFileControl
		advControl := advFileControl{
			ADVControl: NewADVFileControl(),
		}
		if err := json.NewDecoder(bytes.NewReader(bs)).Decode(&advControl); err != nil {
			return nil, fmt.Errorf("problem reading ADVFileControl: %v", err)
		}
		out.ADVControl = advControl.ADVControl
	}

	if !out.IsADV() {
		out.Control.BatchCount = len(out.Batches)
	} else {
		out.ADVControl.BatchCount = len(out.Batches)
	}

	if err := out.Create(); err != nil {
		return out, err
	}
	if err := out.Validate(); err != nil {
		return out, err
	}
	return out, nil
}

// MarshalJSON will produce a JSON blob with the ACH file's fields and validation settings.
func (f *File) MarshalJSON() ([]byte, error) {
	type Aux struct {
		File
		ValidateOpts *ValidateOpts `json:"validateOpts"`
	}
	return json.Marshal(Aux{
		File:         *f,
		ValidateOpts: f.validateOpts,
	})
}

// UnmarshalJSON parses a JSON blob with ach.FileFromJSON
func (f *File) UnmarshalJSON(p []byte) error {
	// merge any validate opts with the current file
	opts, err := readValidateOpts(p)
	if err != nil {
		return err
	}
	f.SetValidation(f.validateOpts.merge(opts))

	// Read the file
	file, err := FileFromJSONWith(p, f.validateOpts)
	if err != nil {
		return err
	}
	if file != nil {
		*f = *file
	}

	return nil
}

func readValidateOpts(p []byte) (*ValidateOpts, error) {
	type Aux struct {
		ValidateOpts *ValidateOpts `json:"validateOpts"`
	}
	var opts Aux
	err := json.Unmarshal(p, &opts)
	if err != nil {
		return nil, err
	}
	return opts.ValidateOpts, nil
}

type batchesJSON struct {
	Batches []*Batch `json:"batches"`
}

type iatBatchesJSON struct {
	IATBatches []IATBatch `json:"iatBatches"`
}

func setEntryRecordType(e *EntryDetail) {
	if e == nil {
		return
	}
	if e.Addenda02 != nil {
		e.Addenda02.TypeCode = "02"
	}
	for _, a := range e.Addenda05 {
		if a != nil {
			a.TypeCode = "05"
		}
	}
	if e.Addenda98 != nil {
		e.Addenda98.TypeCode = "98"
	}
	if e.Addenda98Refused != nil {
		e.Addenda98Refused.TypeCode = "98"
	}
	if e.Addenda99 != nil {
		e.Addenda99.TypeCode = "99"
	}
	if e.Addenda99Dishonored != nil {
		e.Addenda99Dishonored.TypeCode = "99"
	}
	if e.Addenda99Contested != nil {
		e.Addenda99Contested.TypeCode = "99"
	}

	// NewEntryDetail sets CategoryForward, but JSON decoding leaves Category
	// empty when the field is omitted. addendaFieldInclusion switches on
	// Category, and an empty value matches no case, so the inclusion checks
	// do not run. Set a default from the addenda that are present.
	if e.Category == "" {
		e.Category = defaultEntryCategory(e)
	}
}

// defaultEntryCategory returns the Category that matches the addenda on e.
// Addenda98 and Addenda98Refused are Notification of Change records.
// Addenda99 and the dishonored or contested forms are return records.
// The reader sets the same values when it parses those addenda from a file.
func defaultEntryCategory(e *EntryDetail) string {
	switch {
	case e.Addenda98 != nil || e.Addenda98Refused != nil:
		return CategoryNOC
	case e.Addenda99Dishonored != nil:
		return CategoryDishonoredReturn
	case e.Addenda99Contested != nil:
		return CategoryDishonoredReturnContested
	case e.Addenda99 != nil:
		return CategoryReturn
	default:
		return CategoryForward
	}
}

func setADVEntryRecordType(e *ADVEntryDetail) {
	if e == nil {
		return
	}
	if e.Addenda99 == nil {
		e.Category = CategoryForward
	} else if e.Category == "" {
		e.Category = CategoryReturn
	}
}

func setIATEntryRecordType(e *IATEntryDetail) {
	if e == nil {
		return
	}
	// these values need to be inferred from the json field names
	if e.Addenda10 != nil {
		e.Addenda10.TypeCode = "10"
	}
	if e.Addenda11 != nil {
		e.Addenda11.TypeCode = "11"
	}
	if e.Addenda12 != nil {
		e.Addenda12.TypeCode = "12"
	}
	if e.Addenda13 != nil {
		e.Addenda13.TypeCode = "13"
	}
	if e.Addenda14 != nil {
		e.Addenda14.TypeCode = "14"
	}
	if e.Addenda15 != nil {
		e.Addenda15.TypeCode = "15"
	}
	if e.Addenda16 != nil {
		e.Addenda16.TypeCode = "16"
	}
	for _, a := range e.Addenda17 {
		if a != nil {
			a.TypeCode = "17"
		}
	}
	for _, a := range e.Addenda18 {
		if a != nil {
			a.TypeCode = "18"
		}
	}
	if e.Addenda98 != nil {
		e.Addenda98.TypeCode = "98"
	}
	if e.Addenda99 != nil {
		e.Addenda99.TypeCode = "99"
	}

	// NewIATEntryDetail sets CategoryForward, but JSON decoding leaves
	// Category empty when the field is omitted. Set a default from the
	// addenda that are present, as the reader does for IAT NOC and returns.
	if e.Category == "" {
		switch {
		case e.Addenda98 != nil:
			e.Category = CategoryNOC
		case e.Addenda99 != nil:
			e.Category = CategoryReturn
		default:
			e.Category = CategoryForward
		}
	}
}

// setBatchesFromJson takes bs as JSON and attempts to read out all the Batches within.
//
// We have to break this out as Batcher is an interface (and can't be read by Go's
// json struct tag decoding).
func (f *File) setBatchesFromJSON(bs []byte) error {
	var batches batchesJSON
	var iatBatches iatBatchesJSON

	if err := json.Unmarshal(bs, &batches); err != nil {
		return err
	}
	// Clear out any nil batches
	for i := range f.Batches {
		if f.Batches[i] == nil {
			f.Batches = append(f.Batches[:i], f.Batches[i+1:]...)
		}
	}
	// Add new batches to file
	for i := range batches.Batches {
		if batches.Batches[i] == nil || batches.Batches[i].Header == nil {
			continue
		}

		batch := *batches.Batches[i]
		batch.SetID(batch.Header.ID)
		batch.SetValidation(f.validateOpts)

		secCode := strings.ToUpper(batch.Header.StandardEntryClassCode)

		var filteredEntries []*EntryDetail
		for _, e := range batch.Entries {
			if e == nil {
				continue
			}

			e.SetValidation(f.validateOpts)
			e.Addenda99.SetValidation(f.validateOpts)
			e.Addenda99Contested.SetValidation(f.validateOpts)
			e.Addenda99Dishonored.SetValidation(f.validateOpts)

			// these values need to be inferred from the json field names
			setEntryRecordType(e)

			if e != nil && e.secCode == "" {
				e.secCode = secCode
			}

			// A few SEC codes don't follow the standard columns so we have to smush
			// them together as the JSON doesn't support ReceivingCompany separate
			// from IndividualName.
			switch batch.GetHeader().StandardEntryClassCode {
			case ATX, CTX:
				addendaIndicator := e.AddendaRecordIndicator
				addendaField, hasCount := catxAddendaCount(e.IndividualName)

				individualName := e.IndividualName

				if addendaIndicator > 0 && addendaField == 0 {
					e.SetCATXAddendaRecords(addendaIndicator)
				}
				if addendaIndicator == 0 && addendaField > 0 {
					e.SetCATXAddendaRecords(addendaField)
				}

				if !hasCount {
					e.SetCATXReceivingCompany(individualName)
				}
			}
			filteredEntries = append(filteredEntries, e)
		}
		batch.Entries = filteredEntries
		var filteredADVEntries []*ADVEntryDetail
		for _, e := range batch.ADVEntries {
			if e == nil {
				continue
			}
			e.SetValidation(f.validateOpts)
			e.Addenda99.SetValidation(f.validateOpts)
			setADVEntryRecordType(e)
			filteredADVEntries = append(filteredADVEntries, e)
		}
		batch.ADVEntries = filteredADVEntries

		// Skip batches with no entries after filtering nulls
		if len(batch.Entries) == 0 && len(batch.ADVEntries) == 0 {
			continue
		}

		if err := batch.build(); err != nil {
			return batch.Error("Invalid Batch", err, batch.Header.ID)
		}

		// Attach a batch with the correct type. AddBatch also lists it under ReturnEntries or
		// NotificationOfChange, as when reading a Nacha formatted file.
		f.AddBatch(ConvertBatchType(batch))
	}

	if err := json.Unmarshal(bs, &iatBatches); err != nil {
		return err
	}

	// Add new iatBatches to file
	for i := range iatBatches.IATBatches {
		iatBatch := iatBatches.IATBatches[i]

		if iatBatch.Header == nil {
			continue
		}

		iatBatch.ID = iatBatch.Header.ID
		iatBatch.SetValidation(f.validateOpts)

		// Filter out nil entries, like for the other batches
		iatBatch.Entries = slices.DeleteFunc(iatBatch.Entries, func(e *IATEntryDetail) bool { return e == nil })
		for _, e := range iatBatch.Entries {
			setIATEntryRecordType(e)
			e.SetValidation(f.validateOpts)
			e.Addenda99.SetValidation(f.validateOpts)
		}

		if err := iatBatch.build(); err != nil {
			return iatBatch.Error("from JSON", err)
		}
		f.IATBatches = append(f.IATBatches, iatBatch)
	}

	return nil
}

// overwriteDateTimeFields will scan through fields in a File for Date / Time
// values which are not in their ACH format (YYMMDD, hhmm). It'll attempt to parse
// various formats and overwrite them to the expected values (YYMMDD, hhmm).
func (f *File) overwriteDateTimeFields() {
	// Sometimes FileCreationTime is empty but FileCreationDate is populated, so set Time to 0000
	if f.Header.FileCreationDate != "" && f.Header.FileCreationTime == "" {
		f.Header.FileCreationTime = "0000"
	}
	// If both Date and Time are empty use the current wall clock value
	if f.Header.FileCreationDate == "" && f.Header.FileCreationTime == "" {
		now := time.Now()
		f.Header.FileCreationTime = now.Format("1504")
		f.Header.FileCreationDate = now.Format("060102")
	}

	// File header
	if t, err := datetimeParse(f.Header.FileCreationDate); err == nil {
		f.Header.FileCreationDate = t.Format("060102")
	}
	if t, err := datetimeParse(f.Header.FileCreationTime); err == nil {
		f.Header.FileCreationTime = t.Format("1504")
	}

	// Batches
	for i := range f.Batches {
		// BatchHeader
		header := f.Batches[i].GetHeader()
		if t, err := datetimeParse(strings.TrimPrefix(header.CompanyDescriptiveDate, "SD")); err == nil {
			header.CompanyDescriptiveDate = "SD" + t.Format("1504")
		}
		if t, err := datetimeParse(header.EffectiveEntryDate); err == nil {
			header.EffectiveEntryDate = t.Format("060102")
		}
		f.Batches[i].SetHeader(header)
	}

	// TODO(adam): Addenda99 has DateOfDeath which is hard to parse and overwrite with Batcher.GetEntries() copying structs

	// IAT Batches
	for i := range f.IATBatches {
		if t, err := datetimeParse(f.IATBatches[i].Header.EffectiveEntryDate); err == nil {
			f.IATBatches[i].Header.EffectiveEntryDate = t.Format("060102")
		}
	}
}

var datetimeformats = []string{
	"2006-01-02T15:04:05.999Z", // Default javascript (new Date).toISOString()
	"2006-01-02T15:04:05Z",     // ISO 8601 without milliseconds
	time.RFC3339,               // Go default
	"01/02/2006",               // DD/MM/YYYY
}

func datetimeParse(v string) (time.Time, error) {
	for i := range datetimeformats {
		if t, err := time.Parse(datetimeformats[i], v); err == nil && !t.IsZero() {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("unknown format: %s", v)
}

// Annotate each record with the number of its corresponding line in the
// Nacha file generated by Writer.Write().
// Moov writes records in the following order:
//
// fh
// [bh, [ed + addenda], bc]
// [iatbh, [ed + addenda], iatbc]
// fc
func (f *File) annotateLineNumbers() {
	n := 1

	f.Header.LineNumber = n
	n++

	isADV := f.IsADV()
	for _, b := range f.Batches {
		n = annotateBatchLineNumbers(b, n)
	}
	for i := range f.IATBatches {
		n = annotateIATBatchLineNumbers(&f.IATBatches[i], n)
	}

	if !isADV {
		f.Control.LineNumber = n
	} else {

		f.ADVControl.LineNumber = n
	}
}

func annotateBatchLineNumbers(b Batcher, startIndex int) int {
	n := startIndex
	bh := b.GetHeader()
	if bh != nil {
		bh.LineNumber = n
		n++
	}

	isADV := bh != nil && bh.StandardEntryClassCode == ADV

	if !isADV {
		for _, ed := range b.GetEntries() {
			n = annotateEntryLineNumbers(ed, n)
		}
	} else {
		for _, ed := range b.GetADVEntries() {
			n = annotateADVEntryLineNumbers(ed, n)
		}
	}

	if !isADV {
		bc := b.GetControl()
		if bc != nil {
			bc.LineNumber = n
			n++
		}
	} else {
		bc := b.GetADVControl()
		if bc != nil {
			bc.LineNumber = n
			n++
		}
	}
	return n
}

func annotateIATBatchLineNumbers(b *IATBatch, startIndex int) int {
	n := startIndex
	bh := b.GetHeader()
	if bh != nil {
		bh.LineNumber = n
		n++
	}

	for _, ed := range b.GetEntries() {
		n = annotateIATEntryLineNumbers(ed, n)
	}

	bc := b.GetControl()
	if bc != nil {
		bc.LineNumber = n
		n++
	}
	return n
}

func annotateEntryLineNumbers(ed *EntryDetail, startIndex int) int {
	n := startIndex
	// Moov addenda order: 02, [05], 98, 98refused, 99, 99dishonored, 99contested
	if ed == nil {
		return n
	}

	ed.LineNumber = n
	n++

	if ed.Addenda02 != nil {
		ed.Addenda02.LineNumber = n
		n++
	}
	for _, addenda05 := range ed.Addenda05 {
		if addenda05 != nil {
			addenda05.LineNumber = n
			n++
		}
	}
	if ed.Addenda98 != nil {
		ed.Addenda98.LineNumber = n
		n++
	}
	if ed.Addenda98Refused != nil {
		ed.Addenda98Refused.LineNumber = n
		n++
	}
	if ed.Addenda99 != nil {
		ed.Addenda99.LineNumber = n
		n++
	}
	if ed.Addenda99Dishonored != nil {
		ed.Addenda99Dishonored.LineNumber = n
		n++
	}
	if ed.Addenda99Contested != nil {
		ed.Addenda99Contested.LineNumber = n
		n++
	}
	return n
}

func annotateADVEntryLineNumbers(ed *ADVEntryDetail, startIndex int) int {
	// Moov addenda order: 99
	n := startIndex
	if ed == nil {
		return n
	}
	ed.LineNumber = n
	n++
	if ed.Addenda99 != nil {
		ed.Addenda99.LineNumber = n
		n++
	}
	return n
}

func annotateIATEntryLineNumbers(ed *IATEntryDetail, startIndex int) int {
	n := startIndex
	// Moov addenda order: 10, 11, 12, 13, 14, 15, 16, [17], [18], 98, 99
	if ed == nil {
		return n
	}

	ed.LineNumber = n
	n++

	if ed.Addenda10 != nil {
		ed.Addenda10.LineNumber = n
		n++
	}
	if ed.Addenda11 != nil {
		ed.Addenda11.LineNumber = n
		n++
	}
	if ed.Addenda12 != nil {
		ed.Addenda12.LineNumber = n
		n++
	}
	if ed.Addenda13 != nil {
		ed.Addenda13.LineNumber = n
		n++
	}
	if ed.Addenda14 != nil {
		ed.Addenda14.LineNumber = n
		n++
	}
	if ed.Addenda15 != nil {
		ed.Addenda15.LineNumber = n
		n++
	}
	if ed.Addenda16 != nil {
		ed.Addenda16.LineNumber = n
		n++
	}
	for _, addenda17 := range ed.Addenda17 {
		if addenda17 != nil {
			addenda17.LineNumber = n
			n++
		}
	}
	for _, addenda18 := range ed.Addenda18 {
		if addenda18 != nil {
			addenda18.LineNumber = n
			n++
		}
	}
	if ed.Addenda98 != nil {
		ed.Addenda98.LineNumber = n
		n++
	}
	if ed.Addenda99 != nil {
		ed.Addenda99.LineNumber = n
		n++
	}

	return n
}

// Create will modify the File to tabulate and assemble it into a valid state.
// This includes setting any posting dates, sequence numbers, counts, and sums.
//
// Create requires a FileHeader and at least one Batch if validateOpts.AllowZeroBatches is false.
//
// Since each Batch may modify computable fields in the File, any calls to
// Batch.Create should be done before Create.
//
// To check if the File is Nacha compliant, call Validate or ValidateWith.
func (f *File) Create() error {
	opts := f.validateOpts
	if opts == nil {
		opts = &ValidateOpts{}
	}
	if !opts.SkipAll {
		// Requires a valid FileHeader to build FileControl
		if !opts.AllowMissingFileHeader {
			if err := f.Header.Validate(); err != nil {
				return err
			}
		}

		// If AllowZeroBatches is false, require at least one Batch in the new file.
		if !opts.AllowZeroBatches && (len(f.Batches) <= 0 && len(f.IATBatches) <= 0) {
			return ErrFileNoBatches
		}
	}

	if !f.IsADV() {
		// add 2 for FileHeader/control and reset if build was called twice do to error
		totalRecordsInFile := 2
		batchSeq := 1
		fileEntryAddendaCount := 0
		fileEntryHashSum := 0
		totalDebitAmount := 0
		totalCreditAmount := 0

		for i, batch := range f.Batches {
			if !f.preserveBatchNumbers() {
				f.Batches[i].GetHeader().BatchNumber = batchSeq
				f.Batches[i].GetControl().BatchNumber = batchSeq
			}
			batchSeq++
			// sum file entry and addenda records. Assume batch.Create batch properly calculated control
			fileEntryAddendaCount = fileEntryAddendaCount + batch.GetControl().EntryAddendaCount
			// add 2 for Batch header/control + entry added count
			totalRecordsInFile = totalRecordsInFile + 2 + batch.GetControl().EntryAddendaCount
			// sum hash from batch control. Assume Batch.Build properly calculated field.
			fileEntryHashSum = fileEntryHashSum + batch.GetControl().EntryHash
			totalDebitAmount = totalDebitAmount + batch.GetControl().TotalDebitEntryDollarAmount
			totalCreditAmount = totalCreditAmount + batch.GetControl().TotalCreditEntryDollarAmount
		}
		for i, iatBatch := range f.IATBatches {
			if !f.preserveBatchNumbers() {
				f.IATBatches[i].GetHeader().BatchNumber = batchSeq
				f.IATBatches[i].GetControl().BatchNumber = batchSeq
			}
			batchSeq++
			// sum file entry and addenda records. Assume batch.Create batch properly calculated control
			fileEntryAddendaCount = fileEntryAddendaCount + iatBatch.GetControl().EntryAddendaCount
			// add 2 for Batch header/control + entry added count
			totalRecordsInFile = totalRecordsInFile + 2 + iatBatch.GetControl().EntryAddendaCount
			// sum hash from batch control. Assume Batch.Build properly calculated field.
			fileEntryHashSum = fileEntryHashSum + iatBatch.GetControl().EntryHash
			totalDebitAmount = totalDebitAmount + iatBatch.GetControl().TotalDebitEntryDollarAmount
			totalCreditAmount = totalCreditAmount + iatBatch.GetControl().TotalCreditEntryDollarAmount
		}

		// create FileControl from calculated values
		fc := NewFileControl()
		fc.ID = f.ID
		fc.BatchCount = batchSeq - 1
		// blocking factor of 10 is static default value in f.Header.blockingFactor.
		if (totalRecordsInFile % 10) != 0 {
			fc.BlockCount = totalRecordsInFile/10 + 1
		} else {
			fc.BlockCount = totalRecordsInFile / 10
		}
		fc.EntryAddendaCount = fileEntryAddendaCount

		// If greater than 10 digits, truncate
		fc.EntryHash = fc.converters.leastSignificantDigits(fileEntryHashSum, 10)

		fc.TotalDebitEntryDollarAmountInFile = totalDebitAmount
		fc.TotalCreditEntryDollarAmountInFile = totalCreditAmount
		f.Control = fc
	} else {
		if err := f.createFileADV(); err != nil {
			return err
		}
	}
	f.annotateLineNumbers()
	return nil
}

func (f *File) preserveBatchNumbers() bool {
	return f.validateOpts != nil && f.validateOpts.PreserveBatchNumbers
}

// AddBatch appends a Batch to the ach.File
func (f *File) AddBatch(batch Batcher) []Batcher {
	if isNilBatcher(batch) {
		return f.Batches
	}
	if f.validateOpts != nil {
		inheritBatchValidation(batch, f.validateOpts)
	}
	if batch.Category() == CategoryNOC {
		f.NotificationOfChange = append(f.NotificationOfChange, batch)
	}
	if batch.Category() == CategoryReturn {
		f.ReturnEntries = append(f.ReturnEntries, batch)
	}
	f.Batches = append(f.Batches, batch)
	return f.Batches
}

// RemoveBatch will delete a given Batcher from an ach.File
func (f *File) RemoveBatch(batch Batcher) {
	if batch.Category() == CategoryNOC {
		for i := 0; i < len(f.NotificationOfChange); i++ {
			if f.NotificationOfChange[i].Equal(batch) {
				f.NotificationOfChange = append(f.NotificationOfChange[:i], f.NotificationOfChange[i+1:]...)
				i--
			}
		}
	}
	if batch.Category() == CategoryReturn {
		for i := 0; i < len(f.ReturnEntries); i++ {
			if f.ReturnEntries[i].Equal(batch) {
				f.ReturnEntries = append(f.ReturnEntries[:i], f.ReturnEntries[i+1:]...)
				i--
			}
		}
	}
	for i := 0; i < len(f.Batches); i++ {
		if f.Batches[i].Equal(batch) {
			f.Batches = append(f.Batches[:i], f.Batches[i+1:]...)
			i--
		}
	}
}

// AddIATBatch appends a IATBatch to the ach.File
func (f *File) AddIATBatch(iatBatch IATBatch) []IATBatch {
	if f.validateOpts != nil {
		inheritIATBatchValidation(&iatBatch, f.validateOpts)
	}
	f.IATBatches = append(f.IATBatches, iatBatch)
	return f.IATBatches
}

// SetHeader allows for header to be built.
func (f *File) SetHeader(h FileHeader) *File {
	f.Header = h
	return f
}

// Validate performs checks on each record according to Nacha guidelines.
// Validate will never modify the File.
//
// ValidateOpts may be set to bypass certain rules and will only be applied to the FileHeader.
// The underlying Batches and Entries on this File will use their own ValidateOpts if they are set.
//
// The first error encountered is returned.
func (f *File) Validate() error {
	return f.ValidateWith(f.validateOpts)
}

func (f *File) GetValidation() *ValidateOpts {
	if f == nil {
		return nil
	}
	return f.validateOpts
}

// SetValidation stores ValidateOpts on the File which are to be used to override
// the default NACHA validation rules.
func (f *File) SetValidation(opts *ValidateOpts) {
	if f == nil {
		return
	}

	f.validateOpts = opts
	f.Header.SetValidation(opts)
	for i := range f.Batches {
		setBatchValidation(f.Batches[i], opts)
	}
	for i := range f.IATBatches {
		setIATBatchValidation(&f.IATBatches[i], opts)
	}
}

// setBatchValidation stores opts on a batch and on each record inside it. File
// validation checks the batch header, entries, addenda and control records, so
// options like BypassCompanyIdentificationMatch, CustomTraceNumbers or
// AllowInvalidCheckDigit only apply when those records carry the same
// ValidateOpts as the File.
func setBatchValidation(batch Batcher, opts *ValidateOpts) {
	if isNilBatcher(batch) {
		return
	}

	batch.SetValidation(opts)

	for _, entry := range batch.GetEntries() {
		entry.SetValidation(opts)
		entry.setAddendaValidation(opts)
	}
	for _, entry := range batch.GetADVEntries() {
		if entry == nil {
			continue
		}
		entry.SetValidation(opts)
		if entry.Addenda99 != nil {
			entry.Addenda99.SetValidation(opts)
		}
	}
}

// validationRecord is a record which can report and store ValidateOpts.
type validationRecord interface {
	GetValidation() *ValidateOpts
	SetValidation(*ValidateOpts)
}

// isNilBatcher reports whether batch is nil, including a typed nil pointer
// stored in the Batcher interface, which would panic when its records are read.
func isNilBatcher(batch Batcher) bool {
	if batch == nil {
		return true
	}
	v := reflect.ValueOf(batch)
	return v.Kind() == reflect.Ptr && v.IsNil()
}

// batchHasNoValidation reports whether a batch carries no ValidateOpts of its
// own. A batch which has its own options, such as the batches SegmentFile
// clones, keeps them when it is added to a File which has options.
func batchHasNoValidation(batch Batcher) bool {
	if b, ok := batch.(interface{ GetValidation() *ValidateOpts }); ok {
		return b.GetValidation() == nil
	}
	// A batch which cannot be asked, such as a type which wraps another
	// Batcher, is treated as carrying none of its own. SetValidation is part
	// of the Batcher interface, so the options can still be stored on it.
	return true
}

// inheritValidation stores opts on a record which has none of its own.
func inheritValidation(record validationRecord, opts *ValidateOpts) {
	if record == nil || record.GetValidation() != nil {
		return
	}
	record.SetValidation(opts)
}

// inheritBatchValidation stores opts on the parts of batch which carry none of
// their own, so a batch added to a File keeps the options it was given while
// still picking up the File's for everything it left unset.
func inheritBatchValidation(batch Batcher, opts *ValidateOpts) {
	if opts == nil || isNilBatcher(batch) || !batchHasNoValidation(batch) {
		return
	}

	batch.SetValidation(opts)

	for _, entry := range batch.GetEntries() {
		inheritEntryValidation(entry, opts)
	}
	for _, entry := range batch.GetADVEntries() {
		inheritADVEntryValidation(entry, opts)
	}
}

// inheritEntryValidation stores opts on an entry and its addenda, skipping the
// records which carry options of their own.
func inheritEntryValidation(entry *EntryDetail, opts *ValidateOpts) {
	if entry == nil {
		return
	}
	inheritValidation(entry, opts)
	for _, record := range []validationRecord{
		entry.Addenda02,
		entry.Addenda99,
		entry.Addenda99Contested,
		entry.Addenda99Dishonored,
	} {
		inheritValidation(record, opts)
	}
	for _, addenda05 := range entry.Addenda05 {
		inheritValidation(addenda05, opts)
	}
}

// inheritADVEntryValidation stores opts on an ADV entry and its addenda.
func inheritADVEntryValidation(entry *ADVEntryDetail, opts *ValidateOpts) {
	if entry == nil {
		return
	}
	inheritValidation(entry, opts)
	inheritValidation(entry.Addenda99, opts)
}

// inheritIATBatchValidation stores opts on the parts of an IAT batch which carry
// none of their own.
//
// The batch's entries and addenda are the caller's records, so they are given
// the options too. AddBatch does the same for the batches it is given, and
// master shares the caller's records the same way, so the two add methods
// behave alike.
func inheritIATBatchValidation(iatBatch *IATBatch, opts *ValidateOpts) {
	if iatBatch == nil || opts == nil || iatBatch.validateOpts != nil {
		return
	}

	iatBatch.SetValidation(opts)

	for _, entry := range iatBatch.Entries {
		if entry == nil {
			continue
		}
		inheritValidation(entry, opts)
		for _, record := range []validationRecord{
			entry.Addenda10,
			entry.Addenda11,
			entry.Addenda12,
			entry.Addenda13,
			entry.Addenda14,
			entry.Addenda15,
			entry.Addenda16,
			entry.Addenda99,
		} {
			inheritValidation(record, opts)
		}
		for _, addenda17 := range entry.Addenda17 {
			inheritValidation(addenda17, opts)
		}
		for _, addenda18 := range entry.Addenda18 {
			inheritValidation(addenda18, opts)
		}
	}
}

// setIATBatchValidation stores opts on an IAT batch and on each record inside it.
func setIATBatchValidation(iatBatch *IATBatch, opts *ValidateOpts) {
	if iatBatch == nil {
		return
	}

	iatBatch.SetValidation(opts)

	for _, entry := range iatBatch.Entries {
		entry.SetValidation(opts)
		entry.setAddendaValidation(opts)
	}
}

// ValidateOpts contains specific overrides from the default set of validations
// performed on a NACHA file, records and various fields within.
type ValidateOpts struct {
	// SkipAll will disable all validation checks of a File. It has no effect when set on records.
	SkipAll bool `json:"skipAll"`

	// RequireABAOrigin can be set to enable routing number validation
	// over the ImmediateOrigin file header field.
	RequireABAOrigin bool `json:"requireABAOrigin"`

	// BypassOriginValidation can be set to skip validation for the
	// ImmediateOrigin file header field.
	//
	// This also allows for custom TraceNumbers which aren't prefixed with
	// a routing number as required by the NACHA specification.
	BypassOriginValidation bool `json:"bypassOriginValidation"`

	// BypassDestinationValidation can be set to skip validation for the
	// ImmediateDestination file header field.
	//
	// This also allows for custom TraceNumbers which aren't prefixed with
	// a routing number as required by the NACHA specification.
	BypassDestinationValidation bool `json:"bypassDestinationValidation"`

	// CheckTransactionCode allows for custom validation of TransactionCode values
	//
	// Note: Functions cannot be serialized into/from JSON, so this check cannot be used from config files.
	CheckTransactionCode func(code int) error `json:"-"`

	// CustomTraceNumbers disables Nacha specified checks of TraceNumbers:
	// - Ascending order of trace numbers within batches
	// - Trace numbers beginning with their ODFI's routing number
	// - AddendaRecordIndicator is set correctly
	CustomTraceNumbers bool `json:"customTraceNumbers"`

	// AllowZeroBatches allows the file to have zero batches
	AllowZeroBatches bool `json:"allowZeroBatches"`

	// AllowMissingFileHeader allows a file to be read without a FileHeader record.
	AllowMissingFileHeader bool `json:"allowMissingFileHeader"`

	// AllowMissingFileControl allows a file to be read without a FileControl record.
	AllowMissingFileControl bool `json:"allowMissingFileControl"`

	// BypassCompanyIdentificationMatch allows batches in which the Company Identification field
	// in the batch header and control do not match.
	BypassCompanyIdentificationMatch bool `json:"bypassCompanyIdentificationMatch"`

	// CustomReturnCodes can be set to skip validation for the Return Code field in an Addenda99
	// This allows for non-standard/deprecated return codes (e.g. R97)
	CustomReturnCodes bool `json:"customReturnCodes"`

	// UnequalServiceClassCode skips equality checks for the ServiceClassCode in each pair of BatchHeader
	// and BatchControl records.
	UnequalServiceClassCode bool `json:"unequalServiceClassCode"`

	// AllowUnorderedBatchNumebrs allows a file to be read with unordered batch numbers.
	AllowUnorderedBatchNumbers bool `json:"allowUnorderedBatchNumbers"`

	// PreserveBatchNumbers tells File.Create to leave each batch's BatchNumber as-is
	// instead of assigning 1, 2, 3, ... in write order.
	PreserveBatchNumbers bool `json:"preserveBatchNumbers"`

	// AllowInvalidCheckDigit allows the CheckDigit field in EntryDetail to differ from
	// the expected calculation
	AllowInvalidCheckDigit bool `json:"allowInvalidCheckDigit"`

	// UnequalAddendaCounts skips checking that Addenda Count fields match their expected and computed values.
	UnequalAddendaCounts bool `json:"unequalAddendaCounts"`

	// PreserveSpaces keeps the spacing before and after values that normally have spaces trimmed during parsing.
	PreserveSpaces bool `json:"preserveSpaces"`

	// AllowInvalidAmounts will skip verifying the Amount is valid for the TransactionCode and entry type.
	AllowInvalidAmounts bool `json:"allowInvalidAmounts"`

	// AllowZeroEntryAmount will skip enforcing the entry Amount to be non-zero
	AllowZeroEntryAmount bool `json:"allowZeroEntryAmount"`

	// AllowSpecialCharacters will permit a wider range of UTF-8 characters in alphanumeric fields
	AllowSpecialCharacters bool `json:"allowSpecialCharacters"`

	// AllowEmptyIndividualName will skip verifying IndividualName fields are populated
	// for SEC codes that require the field to be non-blank (and non-zero)
	AllowEmptyIndividualName bool `json:"allowEmptyIndividualName"`

	// BypassBatchValidation will skip validation for domestic, IAT, and ADV batches
	// in a file and only validate file header and control info
	BypassBatchValidation bool `json:"bypassBatchValidation"`

	// SkipFileCreationValidation will skip validation of the FileCreationTime and FileCreationDate fields in a file header
	SkipFileCreationValidation bool `json:"skipFileCreationValidation"`

	// SkipBatchHeaderCompanyValidation will bypass validation of Company fields in a BatchHeader
	SkipBatchHeaderCompanyValidation bool `json:"skipBatchHeaderCompanyValidation"`
}

// merge will combine two ValidateOpts structs and keep any non-zero field values.
func (v *ValidateOpts) merge(other *ValidateOpts) *ValidateOpts {
	// If either ValidateOpts is nil return the other
	if v == nil {
		return other
	}
	if other == nil {
		return v
	}

	out := &ValidateOpts{
		SkipAll:                          v.SkipAll || other.SkipAll,
		RequireABAOrigin:                 v.RequireABAOrigin || other.RequireABAOrigin,
		BypassOriginValidation:           v.BypassOriginValidation || other.BypassOriginValidation,
		BypassDestinationValidation:      v.BypassDestinationValidation || other.BypassDestinationValidation,
		CustomTraceNumbers:               v.CustomTraceNumbers || other.CustomTraceNumbers,
		AllowZeroBatches:                 v.AllowZeroBatches || other.AllowZeroBatches,
		AllowMissingFileHeader:           v.AllowMissingFileHeader || other.AllowMissingFileHeader,
		AllowMissingFileControl:          v.AllowMissingFileControl || other.AllowMissingFileControl,
		BypassCompanyIdentificationMatch: v.BypassCompanyIdentificationMatch || other.BypassCompanyIdentificationMatch,
		CustomReturnCodes:                v.CustomReturnCodes || other.CustomReturnCodes,
		UnequalServiceClassCode:          v.UnequalServiceClassCode || other.UnequalServiceClassCode,
		AllowUnorderedBatchNumbers:       v.AllowUnorderedBatchNumbers || other.AllowUnorderedBatchNumbers,
		PreserveBatchNumbers:             v.PreserveBatchNumbers || other.PreserveBatchNumbers,
		AllowInvalidCheckDigit:           v.AllowInvalidCheckDigit || other.AllowInvalidCheckDigit,
		UnequalAddendaCounts:             v.UnequalAddendaCounts || other.UnequalAddendaCounts,
		PreserveSpaces:                   v.PreserveSpaces || other.PreserveSpaces,
		AllowInvalidAmounts:              v.AllowInvalidAmounts || other.AllowInvalidAmounts,
		AllowZeroEntryAmount:             v.AllowZeroEntryAmount || other.AllowZeroEntryAmount,
		AllowSpecialCharacters:           v.AllowSpecialCharacters || other.AllowSpecialCharacters,
		AllowEmptyIndividualName:         v.AllowEmptyIndividualName || other.AllowEmptyIndividualName,
		BypassBatchValidation:            v.BypassBatchValidation || other.BypassBatchValidation,
		SkipFileCreationValidation:       v.SkipFileCreationValidation || other.SkipFileCreationValidation,
		SkipBatchHeaderCompanyValidation: v.SkipBatchHeaderCompanyValidation || other.SkipBatchHeaderCompanyValidation,
	}

	if v.CheckTransactionCode != nil {
		out.CheckTransactionCode = v.CheckTransactionCode
	}
	if other.CheckTransactionCode != nil {
		out.CheckTransactionCode = other.CheckTransactionCode
	}

	return out
}

// ValidateWith performs checks on each record according to Nacha guidelines.
// ValidateWith will never modify the File.
//
// ValidateOpts may be set to bypass certain rules. opts passed in override the ValidateOpts
// stored by SetValidation for the FileHeader and the file level checks.
// The underlying Batches and Entries on this File use the ValidateOpts stored on them,
// which SetValidation sets on every record of the File.
//
// The first error encountered is returned.
func (f *File) ValidateWith(opts *ValidateOpts) error {
	if opts == nil {
		opts = &ValidateOpts{}
	}

	if opts.SkipAll {
		return nil
	}

	if !opts.AllowMissingFileHeader {
		if err := f.Header.ValidateWith(opts); err != nil {
			return err
		}
	}

	if !f.IsADV() {
		if err := f.isBatchCount(false); err != nil {
			return err
		}

		if err := f.validateBatches(opts); err != nil {
			return err
		}

		if !opts.AllowMissingFileControl {
			if err := f.Control.Validate(); err != nil {
				return err
			}
		}
		if !opts.AllowUnorderedBatchNumbers {
			if err := f.isSequenceAscendingWith(opts); err != nil {
				return err
			}
		}
		return f.validateTotalsWith(opts)
	}

	// File contains ADV batches BatchADV

	// The value of the Batch Count Field is equal to the number of Company/Batch/Header Records in the file.
	if f.ADVControl.BatchCount != len(f.Batches) {
		return NewErrFileCalculatedControlEquality("BatchCount", len(f.Batches), f.ADVControl.BatchCount)
	}
	if err := f.validateBatches(opts); err != nil {
		return err
	}
	if !opts.AllowMissingFileControl {
		if err := f.ADVControl.Validate(); err != nil {
			return err
		}
	}
	if !opts.AllowUnorderedBatchNumbers {
		if err := f.isSequenceAscendingWith(opts); err != nil {
			return err
		}
	}
	return f.validateTotalsWith(opts)
}

func (f *File) validateBatches(opts *ValidateOpts) error {
	if opts.BypassBatchValidation {
		return nil
	}
	for _, b := range f.Batches {
		if err := b.Validate(); err != nil {
			return err
		}
	}
	for i := range f.IATBatches {
		if header := f.IATBatches[i].Header; header != nil {
			if err := header.Validate(); err != nil {
				return err
			}
		}
		for _, ed := range f.IATBatches[i].GetEntries() {
			if err := ed.Validate(); err != nil {
				return err
			}
			if err := f.IATBatches[i].validTranCodeForServiceClassCode(ed); err != nil {
				return err
			}
		}
	}
	return nil
}

// ValidateTotals performs checks on: 1.File entry addenda counts 2. File credit/debit totals 3. File entry hash 4. File batch count
// ValidateTotals will also call the ValidateTotals function on all contained batches
// ValidateTotals will never modify the File or contained Batches.
//
// The first error encountered is returned.
func (f *File) ValidateTotals() error {
	return f.validateTotalsWith(f.validateOpts)
}

func (f *File) validateTotalsWith(opts *ValidateOpts) error {
	isADV := f.IsADV()
	if err := f.isEntryAddendaCountWith(isADV, opts); err != nil {
		return err
	}
	if err := f.isFileAmount(isADV); err != nil {
		return err
	}
	if err := f.isEntryHash(isADV); err != nil {
		return err
	}
	for _, b := range f.Batches {
		if err := b.ValidateTotals(); err != nil {
			return err
		}
	}
	for _, b := range f.IATBatches {
		if err := b.ValidateTotals(); err != nil {
			return err
		}
	}
	return f.isBatchCount(isADV)
}

// isBatchCount validates that the batch count is equal to the number of batches in the file
func (f *File) isBatchCount(IsADV bool) error {
	var batchCount int
	if IsADV {
		batchCount = f.ADVControl.BatchCount
	} else {
		batchCount = f.Control.BatchCount
	}
	calculatedBatchCount := len(f.Batches) + len(f.IATBatches)
	if calculatedBatchCount != batchCount {
		return NewErrFileCalculatedControlEquality("BatchCount", calculatedBatchCount, batchCount)
	}
	return nil
}

// isEntryAddendaCount is prepared by hashing the RDFI's 8-digit Routing Number in each entry.
// The Entry Hash provides a check against inadvertent alteration of data
func (f *File) isEntryAddendaCount(IsADV bool) error {
	return f.isEntryAddendaCountWith(IsADV, f.validateOpts)
}

func (f *File) isEntryAddendaCountWith(IsADV bool, opts *ValidateOpts) error {
	// IsADV
	// true: the file contains ADV batches
	// false: the file contains other batch types

	count := 0

	// we assume that each batch block has already validated the addenda count is accurate in batch control.

	if !IsADV {
		for _, batch := range f.Batches {
			count += batch.GetControl().EntryAddendaCount
		}
		for _, iatBatch := range f.IATBatches {
			count += iatBatch.GetControl().EntryAddendaCount
		}
		if f.Control.EntryAddendaCount != count {
			if opts != nil && opts.UnequalAddendaCounts {
				return nil
			}
			return NewErrFileCalculatedControlEquality("EntryAddendaCount", count, f.Control.EntryAddendaCount)
		}
	} else {
		for _, batch := range f.Batches {
			count += batch.GetADVControl().EntryAddendaCount
		}
		if f.ADVControl.EntryAddendaCount != count {
			if opts != nil && opts.UnequalAddendaCounts {
				return nil
			}
			return NewErrFileCalculatedControlEquality("EntryAddendaCount", count, f.ADVControl.EntryAddendaCount)
		}
	}
	return nil
}

// isFileAmount The Total Debit and Credit Entry Dollar Amounts Fields contain accumulated
// Entry Detail debit and credit totals within the file
func (f *File) isFileAmount(IsADV bool) error {
	// IsADV
	// true: the file contains ADV batches
	// false: the file contains other batch types

	debit := 0
	credit := 0

	if !IsADV {
		for _, batch := range f.Batches {
			debit += batch.GetControl().TotalDebitEntryDollarAmount
			credit += batch.GetControl().TotalCreditEntryDollarAmount
		}
		// IAT
		for _, iatBatch := range f.IATBatches {
			debit += iatBatch.GetControl().TotalDebitEntryDollarAmount
			credit += iatBatch.GetControl().TotalCreditEntryDollarAmount
		}

		if f.Control.TotalDebitEntryDollarAmountInFile != debit {
			return NewErrFileCalculatedControlEquality("TotalDebitEntryDollarAmountInFile", debit, f.Control.TotalDebitEntryDollarAmountInFile)
		}
		if f.Control.TotalCreditEntryDollarAmountInFile != credit {
			return NewErrFileCalculatedControlEquality("TotalCreditEntryDollarAmountInFile", credit, f.Control.TotalCreditEntryDollarAmountInFile)
		}
	} else {
		for _, batch := range f.Batches {
			debit += batch.GetADVControl().TotalDebitEntryDollarAmount
			credit += batch.GetADVControl().TotalCreditEntryDollarAmount
		}

		if f.ADVControl.TotalDebitEntryDollarAmountInFile != debit {
			return NewErrFileCalculatedControlEquality("TotalDebitEntryDollarAmountInFile", debit, f.ADVControl.TotalDebitEntryDollarAmountInFile)
		}
		if f.ADVControl.TotalCreditEntryDollarAmountInFile != credit {
			return NewErrFileCalculatedControlEquality("TotalCreditEntryDollarAmountInFile", credit, f.ADVControl.TotalCreditEntryDollarAmountInFile)

		}
	}
	return nil
}

// isEntryHash validates the hash by recalculating the result
func (f *File) isEntryHash(IsADV bool) error {
	// IsADV
	// true: the file contains ADV batches
	// false: the file contains other batch types but not ADV

	hashField := f.calculateEntryHash(IsADV)

	if !IsADV {
		if hashField != f.Control.EntryHash {
			return NewErrFileCalculatedControlEquality("EntryHash", hashField, f.Control.EntryHash)
		}
	} else {
		if hashField != f.ADVControl.EntryHash {
			return NewErrFileCalculatedControlEquality("EntryHash", hashField, f.ADVControl.EntryHash)
		}
	}
	return nil
}

// calculateEntryHash This field is prepared by hashing the 8-digit Routing Number in each batch.
// The Entry Hash provides a check against inadvertent alteration of data
func (f *File) calculateEntryHash(IsADV bool) int {
	// IsADV
	// true: the file contains ADV batches
	// false: the file contains other batch types but not ADV

	hash := 0

	if !IsADV {
		for _, batch := range f.Batches {
			hash = hash + batch.GetControl().EntryHash
		}
		// IAT
		for _, iatBatch := range f.IATBatches {
			hash = hash + iatBatch.GetControl().EntryHash
		}
	} else {
		for _, batch := range f.Batches {
			hash = hash + batch.GetADVControl().EntryHash
		}
	}

	// Ensure the entry hash cannot exceed 10 digits
	// If greater than 10 digits, truncate
	return f.Control.leastSignificantDigits(hash, 10)
}

// IsADV determines if the File is a File containing ADV batches
func (f *File) IsADV() bool {
	for i := range f.Batches {
		if v := f.Batches[i].GetHeader(); v == nil {
			f.Batches[i].SetHeader(NewBatchHeader())
		}
		if v := f.Batches[i].GetControl(); v == nil {
			f.Batches[i].SetControl(NewBatchControl())
		}
		if f.Batches[i].GetHeader().StandardEntryClassCode == ADV {
			return true
		}
	}
	return false
}

func (f *File) createFileADV() error {
	// add 2 for FileHeader/control and reset if build was called twice do to error
	totalRecordsInFile := 2
	batchSeq := 1
	fileEntryAddendaCount := 0
	fileEntryHashSum := 0
	totalDebitAmount := 0
	totalCreditAmount := 0

	for i, batch := range f.Batches {
		// create ascending batch numbers

		if batch.GetHeader().StandardEntryClassCode != ADV {
			return ErrFileADVOnly
		}

		if !f.preserveBatchNumbers() {
			f.Batches[i].GetHeader().BatchNumber = batchSeq
			f.Batches[i].GetADVControl().BatchNumber = batchSeq
		}
		batchSeq++
		// sum file entry and addenda records. Assume batch.Create batch properly calculated control
		fileEntryAddendaCount = fileEntryAddendaCount + batch.GetADVControl().EntryAddendaCount
		// add 2 for Batch header/control + entry added count
		totalRecordsInFile = totalRecordsInFile + 2 + batch.GetADVControl().EntryAddendaCount
		// sum hash from batch control. Assume Batch.Build properly calculated field.
		fileEntryHashSum = fileEntryHashSum + batch.GetADVControl().EntryHash
		totalDebitAmount = totalDebitAmount + batch.GetADVControl().TotalDebitEntryDollarAmount
		totalCreditAmount = totalCreditAmount + batch.GetADVControl().TotalCreditEntryDollarAmount
	}

	fc := NewADVFileControl()
	fc.ID = f.ID
	fc.BatchCount = batchSeq - 1
	// blocking factor of 10 is static default value in f.Header.blockingFactor.
	if (totalRecordsInFile % 10) != 0 {
		fc.BlockCount = totalRecordsInFile/10 + 1
	} else {
		fc.BlockCount = totalRecordsInFile / 10
	}
	fc.EntryAddendaCount = fileEntryAddendaCount

	// If greater than 10 digits, truncate
	fc.EntryHash = fc.converters.leastSignificantDigits(fileEntryHashSum, 10)

	fc.TotalDebitEntryDollarAmountInFile = totalDebitAmount
	fc.TotalCreditEntryDollarAmountInFile = totalCreditAmount
	f.ADVControl = fc

	return nil
}

// SegmentFile takes a valid ACH File and returns 2 segmented ACH Files, one ACH File containing credit entries
// and one ACH File containing debit entries.  The return is 2 Files a Credit File and Debit File, or an error.
//
// Callers should always check for a nil-error before using the returned file.
//
// The File returned may not be valid and callers should confirm with Validate. Invalid files may be rejected
// by other Financial Institutions or ACH tools.
func (f *File) SegmentFile(_ *SegmentFileConfiguration) (*File, *File, error) {
	if err := f.Validate(); err != nil {
		return nil, nil, err
	}

	creditFile := NewFile()
	debitFile := NewFile()

	if f.validateOpts != nil {
		creditFile.SetValidation(f.validateOpts)
		debitFile.SetValidation(f.validateOpts)
	}

	if f.Batches != nil {
		err := f.segmentFileBatches(creditFile, debitFile)
		if err != nil {
			return nil, nil, err
		}
	}

	if f.IATBatches != nil {
		f.segmentFileIATBatches(creditFile, debitFile)
	}

	// Additional Sorting to be FI specific
	if len(creditFile.Batches) != 0 || len(creditFile.IATBatches) != 0 {
		f.addFileHeaderData(creditFile)
		if err := creditFile.Create(); err != nil {
			return nil, nil, err
		}
		if err := creditFile.Validate(); err != nil {
			return nil, nil, err
		}
	}
	if len(debitFile.Batches) != 0 || len(debitFile.IATBatches) != 0 {
		f.addFileHeaderData(debitFile)
		if err := debitFile.Create(); err != nil {
			return nil, nil, err
		}
		if err := debitFile.Validate(); err != nil {
			return nil, nil, err
		}
	}
	return creditFile, debitFile, nil
}

func (f *File) segmentFileBatches(creditFile, debitFile *File) error {
	for _, batch := range f.Batches {
		bh := batch.GetHeader()

		var creditBatch Batcher
		var debitBatch Batcher
		var err error

		switch bh.StandardEntryClassCode {
		case ADV:
			switch bh.ServiceClassCode {
			case AutomatedAccountingAdvices:
				// Each side needs its own header, since each file numbers its batches
				cbh := createSegmentFileBatchHeader(AutomatedAccountingAdvices, bh)
				creditBatch, _ = NewBatch(cbh)

				dbh := createSegmentFileBatchHeader(AutomatedAccountingAdvices, bh)
				debitBatch, _ = NewBatch(dbh)

				entries := batch.GetADVEntries()
				for _, entry := range entries {
					err := segmentFileBatchAddADVEntry(creditBatch, debitBatch, cloneSegmentADVEntryDetail(entry))
					if err != nil {
						return err
					}
				}
				// Add the Entry to its Batch
				if creditBatch != nil && len(creditBatch.GetADVEntries()) > 0 {
					_ = creditBatch.Create()
					creditFile.AddBatch(creditBatch)
				}

				if debitBatch != nil && len(debitBatch.GetADVEntries()) > 0 {
					_ = debitBatch.Create()
					debitFile.AddBatch(debitBatch)
				}
			}
		default:
			switch bh.ServiceClassCode {
			case MixedDebitsAndCredits:
				cbh := createSegmentFileBatchHeader(CreditsOnly, bh)
				creditBatch, err = NewBatch(cbh)
				if err != nil {
					// The SEC code is not supported. Return the error before the
					// SetValidation calls, which panic on a nil batch.
					return err
				}

				dbh := createSegmentFileBatchHeader(DebitsOnly, bh)
				debitBatch, err = NewBatch(dbh)
				if err != nil {
					return err
				}

				// Keep the source batch's validation options, so that Create does not
				// replace custom TraceNumbers in the copied entries.
				if core := segmentBatchCore(batch); core != nil && core.validateOpts != nil {
					creditBatch.SetValidation(core.validateOpts)
					debitBatch.SetValidation(core.validateOpts)
				}

				entries := batch.GetEntries()
				for _, entry := range entries {
					err := segmentFileBatchAddEntry(creditBatch, debitBatch, cloneSegmentEntryDetail(entry))
					if err != nil {
						return err
					}
				}

				if creditBatch != nil && len(creditBatch.GetEntries()) > 0 {
					_ = creditBatch.Create()
					creditFile.AddBatch(creditBatch)
				}
				if debitBatch != nil && len(debitBatch.GetEntries()) > 0 {
					_ = debitBatch.Create()
					debitFile.AddBatch(debitBatch)
				}
			case CreditsOnly:
				creditFile.AddBatch(cloneSegmentBatch(batch))
			case DebitsOnly:
				debitFile.AddBatch(cloneSegmentBatch(batch))
			}
		}
	}
	return nil
}

// segmentFileIATBatches segments IAT batches debits and credits into debit and credit files
func (f *File) segmentFileIATBatches(creditFile, debitFile *File) {
	for _, iatb := range f.IATBatches {
		IATBh := iatb.GetHeader()

		switch IATBh.ServiceClassCode {
		case MixedDebitsAndCredits:
			cbh := createSegmentFileIATBatchHeader(CreditsOnly, IATBh)
			creditIATBatch := NewIATBatch(cbh)

			dbh := createSegmentFileIATBatchHeader(DebitsOnly, IATBh)
			debitIATBatch := NewIATBatch(dbh)
			if opts := iatb.validateOpts; opts != nil {
				creditIATBatch.SetValidation(opts)
				debitIATBatch.SetValidation(opts)
			}

			entries := iatb.GetEntries()
			for _, IATEntry := range entries {
				switch IATEntry.TransactionCode {
				case CheckingCredit, CheckingReturnNOCCredit, CheckingPrenoteCredit, CheckingZeroDollarRemittanceCredit,
					SavingsCredit, SavingsReturnNOCCredit, SavingsPrenoteCredit, SavingsZeroDollarRemittanceCredit,
					GLCredit, GLReturnNOCCredit, GLPrenoteCredit, GLZeroDollarRemittanceCredit,
					LoanCredit, LoanReturnNOCCredit, LoanPrenoteCredit, LoanZeroDollarRemittanceCredit:
					creditIATBatch.AddEntry(cloneSegmentIATEntryDetail(IATEntry))
				case CheckingDebit, CheckingReturnNOCDebit, CheckingPrenoteDebit, CheckingZeroDollarRemittanceDebit,
					SavingsDebit, SavingsReturnNOCDebit, SavingsPrenoteDebit, SavingsZeroDollarRemittanceDebit,
					GLDebit, GLReturnNOCDebit, GLPrenoteDebit, GLZeroDollarRemittanceDebit,
					LoanDebit, LoanReturnNOCDebit:
					debitIATBatch.AddEntry(cloneSegmentIATEntryDetail(IATEntry))
				}
			}

			if len(creditIATBatch.GetEntries()) > 0 {
				_ = creditIATBatch.Create()
				creditFile.AddIATBatch(creditIATBatch)
			}
			if len(debitIATBatch.GetEntries()) > 0 {
				_ = debitIATBatch.Create()
				debitFile.AddIATBatch(debitIATBatch)
			}
		case CreditsOnly:
			creditFile.AddIATBatch(cloneSegmentIATBatch(iatb))
		case DebitsOnly:
			debitFile.AddIATBatch(cloneSegmentIATBatch(iatb))
		}
	}

}

// cloneSegmentBatch returns a copy of a credits-only or debits-only batch for a
// segmented file. The copy has the same concrete type as the source batch, and it
// has its own BatchHeader, BatchControl and entries (including their addenda), so
// that File.Create on the segmented file, which numbers batches and annotates line
// numbers, does not change the source file. This also applies to a batch type that
// wraps another Batcher.
//
// The copy shares the other values that the batch or a wrapper refers to, for
// example ValidateOpts or values of the wrapper type. File.Create does not change
// these values.
func cloneSegmentBatch(batch Batcher) Batcher {
	if isNilSegmentValue(reflect.ValueOf(batch)) {
		return batch
	}
	cloned, ok := isolateSegmentValue(reflect.ValueOf(batch), make(map[segmentCloneKey]reflect.Value)).Interface().(Batcher)
	if !ok {
		return batch
	}
	return cloned
}

// segmentCloneKey identifies a copied pointer or slice. length is the length of a
// slice, so that two slices with the same start and different lengths get
// different copies.
type segmentCloneKey struct {
	typ    reflect.Type
	ptr    uintptr
	length int
}

func isNilSegmentValue(v reflect.Value) bool {
	switch v.Kind() { //nolint:exhaustive
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return v.IsNil()
	default:
		return false
	}
}

// segmentPointerValue returns the pointer that the pointer value v holds, also
// when v is in an unexported field of a struct that is not addressable.
func segmentPointerValue(v reflect.Value) unsafe.Pointer {
	return v.UnsafePointer()
}

// segmentWritable returns a value for v that reflection can read and set, also
// when v is, or is inside, an unexported field. A value that is not addressable
// is returned unchanged.
func segmentWritable(v reflect.Value) reflect.Value {
	if !v.CanAddr() || (v.CanInterface() && v.CanSet()) {
		return v
	}
	return reflect.NewAt(v.Type(), unsafe.Pointer(v.UnsafeAddr())).Elem()
}

var segmentBatcherType = reflect.TypeOf((*Batcher)(nil)).Elem()

// segmentRecordTypes are the record types that File.Create and batch.Create can
// change in a segmented file: batch headers, batch controls, entries and addenda.
var segmentRecordTypes = map[reflect.Type]bool{
	reflect.TypeOf(BatchHeader{}):         true,
	reflect.TypeOf(BatchControl{}):        true,
	reflect.TypeOf(ADVBatchControl{}):     true,
	reflect.TypeOf(EntryDetail{}):         true,
	reflect.TypeOf(ADVEntryDetail{}):      true,
	reflect.TypeOf(Addenda02{}):           true,
	reflect.TypeOf(Addenda05{}):           true,
	reflect.TypeOf(Addenda98{}):           true,
	reflect.TypeOf(Addenda98Refused{}):    true,
	reflect.TypeOf(Addenda99{}):           true,
	reflect.TypeOf(Addenda99Dishonored{}): true,
	reflect.TypeOf(Addenda99Contested{}):  true,
}

// segmentKind says how isolateSegmentValue treats a type.
type segmentKind int

const (
	segmentKindOther segmentKind = iota
	segmentKindBatcher
	segmentKindRecord
)

func kindOfSegmentType(t reflect.Type) segmentKind {
	if t.Implements(segmentBatcherType) {
		return segmentKindBatcher
	}
	if t.Kind() == reflect.Pointer {
		if t.Elem().Implements(segmentBatcherType) {
			return segmentKindBatcher
		}
		if segmentRecordTypes[t.Elem()] {
			return segmentKindRecord
		}
	}
	return segmentKindOther
}

// isolateSegmentValue returns a copy of v in which the Batcher containers and the
// records are new objects. Other pointers, and maps, channels and functions, are
// shared with v. seen maps each copied pointer and slice to its copy, so that
// shared values stay shared in the copy and cycles do not repeat.
func isolateSegmentValue(v reflect.Value, seen map[segmentCloneKey]reflect.Value) reflect.Value {
	v = segmentWritable(v)
	switch v.Kind() { //nolint:exhaustive
	case reflect.Pointer:
		if v.IsNil() || kindOfSegmentType(v.Type()) == segmentKindOther {
			return v
		}
		key := segmentCloneKey{v.Type(), v.Pointer(), 0}
		if cp, ok := seen[key]; ok {
			return cp
		}
		cp := reflect.New(v.Type().Elem())
		seen[key] = cp
		cp.Elem().Set(isolateSegmentValue(v.Elem(), seen))
		return cp
	case reflect.Interface:
		if v.IsNil() {
			return v
		}
		elem := segmentWritable(v).Elem()
		if kindOfSegmentType(elem.Type()) == segmentKindOther {
			return v
		}
		cp := reflect.New(v.Type()).Elem()
		segmentWritable(cp).Set(isolateSegmentValue(elem, seen))
		return cp
	case reflect.Slice:
		if v.IsNil() || kindOfSegmentType(v.Type().Elem()) == segmentKindOther {
			return v
		}
		key := segmentCloneKey{v.Type(), v.Pointer(), v.Len()}
		if cp, ok := seen[key]; ok {
			return cp
		}
		cp := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
		seen[key] = cp
		for i := 0; i < v.Len(); i++ {
			cp.Index(i).Set(isolateSegmentValue(v.Index(i), seen))
		}
		return cp
	case reflect.Array:
		if kindOfSegmentType(v.Type().Elem()) == segmentKindOther {
			return v
		}
		cp := reflect.New(v.Type()).Elem()
		for i := 0; i < v.Len(); i++ {
			cp.Index(i).Set(isolateSegmentValue(v.Index(i), seen))
		}
		return cp
	case reflect.Struct:
		// Copy the whole struct into new, addressable storage. The fields of the
		// copy can then be read and set, also when v is not addressable.
		cp := reflect.New(v.Type()).Elem()
		cp.Set(v)
		for i := 0; i < cp.NumField(); i++ {
			f := segmentWritable(cp.Field(i))
			switch f.Kind() { //nolint:exhaustive
			case reflect.Pointer, reflect.Interface, reflect.Slice, reflect.Array, reflect.Struct:
				f.Set(isolateSegmentValue(f, seen))
			default:
				// Scalar values, functions and maps are shared.
			}
		}
		return cp
	default:
		return v
	}
}

func clonePtr[T any](v *T) *T {
	if v == nil {
		return nil
	}
	cp := *v
	return &cp
}

func cloneSegmentEntryDetail(entry *EntryDetail) *EntryDetail {
	cp := clonePtr(entry)
	if cp == nil {
		return nil
	}
	cp.Addenda02 = clonePtr(entry.Addenda02)
	if entry.Addenda05 != nil {
		cp.Addenda05 = make([]*Addenda05, len(entry.Addenda05))
		for i, a := range entry.Addenda05 {
			cp.Addenda05[i] = clonePtr(a)
		}
	}
	cp.Addenda98 = clonePtr(entry.Addenda98)
	cp.Addenda98Refused = clonePtr(entry.Addenda98Refused)
	cp.Addenda99 = clonePtr(entry.Addenda99)
	cp.Addenda99Dishonored = clonePtr(entry.Addenda99Dishonored)
	cp.Addenda99Contested = clonePtr(entry.Addenda99Contested)
	return cp
}

// cloneSegmentIATBatch returns a copy of a credits-only or debits-only IAT batch
// for a segmented file, with its own IATBatchHeader, BatchControl and entries
// (including their addenda).
func cloneSegmentIATBatch(iatBatch IATBatch) IATBatch {
	cp := iatBatch
	cp.Header = clonePtr(iatBatch.Header)
	cp.Control = clonePtr(iatBatch.Control)
	if iatBatch.Entries != nil {
		entries := make([]*IATEntryDetail, len(iatBatch.Entries))
		for i, entry := range iatBatch.Entries {
			entries[i] = cloneSegmentIATEntryDetail(entry)
		}
		cp.Entries = entries
	}
	return cp
}

func cloneSegmentIATEntryDetail(entry *IATEntryDetail) *IATEntryDetail {
	cp := clonePtr(entry)
	if cp == nil {
		return nil
	}
	cp.Addenda10 = clonePtr(entry.Addenda10)
	cp.Addenda11 = clonePtr(entry.Addenda11)
	cp.Addenda12 = clonePtr(entry.Addenda12)
	cp.Addenda13 = clonePtr(entry.Addenda13)
	cp.Addenda14 = clonePtr(entry.Addenda14)
	cp.Addenda15 = clonePtr(entry.Addenda15)
	cp.Addenda16 = clonePtr(entry.Addenda16)
	if entry.Addenda17 != nil {
		cp.Addenda17 = make([]*Addenda17, len(entry.Addenda17))
		for i, a := range entry.Addenda17 {
			cp.Addenda17[i] = clonePtr(a)
		}
	}
	if entry.Addenda18 != nil {
		cp.Addenda18 = make([]*Addenda18, len(entry.Addenda18))
		for i, a := range entry.Addenda18 {
			cp.Addenda18[i] = clonePtr(a)
		}
	}
	cp.Addenda98 = clonePtr(entry.Addenda98)
	cp.Addenda99 = clonePtr(entry.Addenda99)
	return cp
}

func cloneSegmentADVEntryDetail(entry *ADVEntryDetail) *ADVEntryDetail {
	cp := clonePtr(entry)
	if cp == nil {
		return nil
	}
	cp.Addenda99 = clonePtr(entry.Addenda99)
	return cp
}

// segmentBatchCore returns the Batch that a Batcher uses, or nil. It finds the
// Batch also when the Batcher is a wrapper with an embedded or unexported field.
// If the Batcher stores more than one Batch, it returns the Batch whose header
// is the header that the Batcher returns.
func segmentBatchCore(batch Batcher) *Batch {
	if isNilSegmentValue(reflect.ValueOf(batch)) {
		return nil
	}
	var cores []*Batch
	collectSegmentBatchCores(reflect.ValueOf(batch), 0, &cores)
	header := batch.GetHeader()
	for _, core := range cores {
		if core.Header == header {
			return core
		}
	}
	if len(cores) > 0 {
		return cores[0]
	}
	return nil
}

func collectSegmentBatchCores(v reflect.Value, depth int, cores *[]*Batch) {
	if depth > 16 || isNilSegmentValue(v) {
		return
	}
	v = segmentWritable(v)
	switch v.Kind() { //nolint:exhaustive
	case reflect.Pointer:
		if v.Type() == reflect.TypeOf((*Batch)(nil)) {
			if core := (*Batch)(segmentPointerValue(v)); core != nil {
				*cores = append(*cores, core)
			}
			return
		}
		collectSegmentBatchCores(v.Elem(), depth+1, cores)
	case reflect.Interface:
		collectSegmentBatchCores(v.Elem(), depth+1, cores)
	case reflect.Struct:
		if v.Type() == reflect.TypeOf(Batch{}) {
			if v.CanAddr() {
				if core, ok := segmentWritable(v).Addr().Interface().(*Batch); ok {
					*cores = append(*cores, core)
				}
			}
			return
		}
		for i := 0; i < v.NumField(); i++ {
			collectSegmentBatchCores(v.Field(i), depth+1, cores)
		}
	default:
		// Other kinds do not contain a Batch.
	}
}

// createSegmentFileBatchHeader adds BatchHeader data for a debit/credit Segment File
func createSegmentFileBatchHeader(serviceClassCode int, bh *BatchHeader) *BatchHeader {
	nbh := NewBatchHeader()
	nbh.ID = base.ID()
	nbh.ServiceClassCode = serviceClassCode
	nbh.CompanyName = bh.CompanyName
	nbh.CompanyDiscretionaryData = bh.CompanyDiscretionaryData
	nbh.CompanyIdentification = bh.CompanyIdentification
	nbh.StandardEntryClassCode = bh.StandardEntryClassCode
	nbh.CompanyEntryDescription = bh.CompanyEntryDescription
	nbh.CompanyDescriptiveDate = bh.CompanyDescriptiveDate
	nbh.EffectiveEntryDate = bh.EffectiveEntryDate
	nbh.SettlementDate = bh.SettlementDate
	if serviceClassCode == AutomatedAccountingAdvices {
		nbh.OriginatorStatusCode = 0 // ADV requires this be 0
	} else {
		nbh.OriginatorStatusCode = bh.OriginatorStatusCode
	}
	nbh.ODFIIdentification = bh.ODFIIdentification
	return nbh
}

// createSegmentFileIATBatchHeader adds IATBatchHeader data for a debit/credit Segment File
func createSegmentFileIATBatchHeader(serviceClassCode int, IATBh *IATBatchHeader) *IATBatchHeader {
	nbh := NewIATBatchHeader()
	nbh.ID = base.ID()
	nbh.ServiceClassCode = serviceClassCode
	nbh.IATIndicator = IATBh.IATIndicator
	nbh.ForeignExchangeIndicator = IATBh.ForeignExchangeIndicator
	nbh.ForeignExchangeReferenceIndicator = IATBh.ForeignExchangeReferenceIndicator
	nbh.ForeignExchangeReference = IATBh.ForeignExchangeReference
	nbh.ISODestinationCountryCode = IATBh.ISODestinationCountryCode
	nbh.OriginatorIdentification = IATBh.OriginatorIdentification
	nbh.StandardEntryClassCode = IATBh.StandardEntryClassCode
	nbh.CompanyEntryDescription = IATBh.CompanyEntryDescription
	nbh.ISOOriginatingCurrencyCode = IATBh.ISOOriginatingCurrencyCode
	nbh.ISODestinationCurrencyCode = IATBh.ISODestinationCurrencyCode
	nbh.EffectiveEntryDate = IATBh.EffectiveEntryDate
	nbh.SettlementDate = IATBh.SettlementDate
	nbh.OriginatorStatusCode = IATBh.OriginatorStatusCode
	nbh.ODFIIdentification = IATBh.ODFIIdentification
	return nbh
}

// addFileHeaderData adds FileHeader data for a debit/credit Segment File
func (f *File) addFileHeaderData(file *File) *File {
	file.ID = base.ID()
	file.Header.ID = base.ID()
	file.Header.ImmediateOrigin = f.Header.ImmediateOrigin
	file.Header.ImmediateDestination = f.Header.ImmediateDestination
	file.Header.FileCreationDate = time.Now().Format("060102")
	file.Header.FileCreationTime = time.Now().AddDate(0, 0, 1).Format("1504") // HHmm
	file.Header.FileIDModifier = f.Header.FileIDModifier
	file.Header.ImmediateDestinationName = f.Header.ImmediateDestinationName
	file.Header.ImmediateOriginName = f.Header.ImmediateOriginName
	file.Header.FormatCode = f.Header.FormatCode
	file.Header.ReferenceCode = f.Header.ReferenceCode
	return file
}

// segmentFileBatchAddEntry adds entries to batches in a segmented file
// Applies to All SEC Codes except ADV (Automated Accounting Advice)
func segmentFileBatchAddEntry(creditBatch, debitBatch Batcher, entry *EntryDetail) error {
	switch entry.TransactionCode {
	case CheckingCredit, CheckingReturnNOCCredit, CheckingPrenoteCredit, CheckingZeroDollarRemittanceCredit,
		SavingsCredit, SavingsReturnNOCCredit, SavingsPrenoteCredit, SavingsZeroDollarRemittanceCredit,
		GLCredit, GLReturnNOCCredit, GLPrenoteCredit, GLZeroDollarRemittanceCredit,
		LoanCredit, LoanReturnNOCCredit, LoanPrenoteCredit, LoanZeroDollarRemittanceCredit:
		if creditBatch == nil {
			return errors.New("missing creditBatch")
		}
		creditBatch.AddEntry(entry)

	case CheckingDebit, CheckingReturnNOCDebit, CheckingPrenoteDebit, CheckingZeroDollarRemittanceDebit,
		SavingsDebit, SavingsReturnNOCDebit, SavingsPrenoteDebit, SavingsZeroDollarRemittanceDebit,
		GLDebit, GLReturnNOCDebit, GLPrenoteDebit, GLZeroDollarRemittanceDebit,
		LoanDebit, LoanReturnNOCDebit:
		if debitBatch == nil {
			return errors.New("missing debitBatch")
		}
		debitBatch.AddEntry(entry)
	}
	return nil
}

// segmentFileBatchAddADVEntry adds entries to batches in a segment file for SEC Code ADV (Automated Accounting Advice)
func segmentFileBatchAddADVEntry(creditBatch Batcher, debitBatch Batcher, entry *ADVEntryDetail) error {
	switch entry.TransactionCode {
	case CreditForDebitsOriginated, CreditForCreditsReceived, CreditForCreditsRejected, CreditSummary:
		if creditBatch == nil {
			return errors.New("missing creditBatch")
		}
		creditBatch.AddADVEntry(entry)

	case DebitForCreditsOriginated, DebitForDebitsReceived, DebitForDebitsRejectedBatches, DebitSummary:
		if debitBatch == nil {
			return errors.New("missing debitBatch")
		}
		debitBatch.AddADVEntry(entry)
	}
	return nil
}

// Validates that the batch numbers are ascending
func (f *File) isSequenceAscending() error {
	return f.isSequenceAscendingWith(f.validateOpts)
}

func (f *File) isSequenceAscendingWith(opts *ValidateOpts) error {
	if opts != nil && opts.CustomTraceNumbers {
		return nil
	}

	lastSeq := 0
	var domesticNumbers map[int]bool
	if len(f.IATBatches) > 0 {
		domesticNumbers = make(map[int]bool, len(f.Batches))
	}
	for _, batch := range f.Batches {
		current := batch.GetHeader().BatchNumber
		if current <= lastSeq {
			return NewErrFileBatchNumberAscending(lastSeq, current)
		}
		if domesticNumbers != nil {
			domesticNumbers[current] = true
		}
		lastSeq = current
	}

	// The reader keeps IAT batches apart from the others, so their numbers only have to ascend
	// among themselves and not reuse a domestic batch's number.
	lastSeq = 0
	for _, batch := range f.IATBatches {
		current := batch.GetHeader().BatchNumber
		if domesticNumbers[current] {
			return NewErrFileBatchNumberAscending(current, current)
		}
		if current <= lastSeq {
			return NewErrFileBatchNumberAscending(lastSeq, current)
		}
		lastSeq = current
	}

	return nil
}
