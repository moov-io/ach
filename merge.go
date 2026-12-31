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
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/igrmk/treemap/v2"
	"golang.org/x/sync/errgroup"
)

const (
	NACHAFileLineLimit = 10000
)

// MergeFiles is a helper function for consolidating an array of ACH Files into as few files as possible.
// This is useful for optimizing cost and network utilization.
//
// This operation will override batch numbers in each file to ensure they do not collide.
// The ascending batch numbers will start at 1.
//
// Entries with duplicate TraceNumbers are allowed in the same file, but must be in separate batches
// and are automatically separated.
//
// ADV Batches and Entries are currently not merged together.
//
// Old rules limit files to 10,000 lines (when rendered in their ASCII encoding), which
// is the default for this function. Use MergeFilesWith for a higher limit.
//
// File Batches can only be merged if they are unique and routed to and from the same ABA routing numbers.
func MergeFiles(files []*File) ([]*File, error) {
	return MergeFilesWith(files, Conditions{
		MaxLines: NACHAFileLineLimit,
	})
}

// NewMerger returns a Merge which can have custom ValidateOpts
func NewMerger(opts *ValidateOpts) Merger {
	return &merger{opts: opts}
}

// Merge can merge ACH files with custom ValidateOpts
type Merger interface {
	MergeWith(files []*File, conditions Conditions) ([]*File, error)
}

type merger struct {
	opts *ValidateOpts
}

func (m *merger) MergeWith(files []*File, conditions Conditions) ([]*File, error) {
	if m.opts != nil {
		for i := range files {
			files[i].SetValidation(m.opts)
		}
	}
	return MergeFilesWith(files, conditions)
}

type Conditions struct {
	// MaxLines will limit each merged files line count.
	MaxLines int `json:"maxLines"`

	// MaxDollarAmount will limit each merged file's total dollar amount per side
	MaxDollarAmount int64 `json:"maxDollarAmount"`
}

// MergeFilesWith is a function for consolidating an array of ACH Files into a few files as possible.
// This is useful for optimizing cost and network utilization.
//
// This operation will override batch numbers in each file to ensure they do not collide.
// The ascending batch numbers will start at 1.
//
// Entries with duplicate TraceNumbers are allowed in the same file, but must be in separate batches
// and are automatically separated.
//
// ADV Batches and Entries are currently not merged together.
//
// Conditions allows for capping the maximum line length or dollar amount of merged files.
//
// File Batches can only be merged if they are unique and routed to and from the same ABA routing numbers.
func MergeFilesWith(incoming []*File, conditions Conditions) ([]*File, error) {
	if len(incoming) == 0 {
		return nil, nil
	}

	sorted := &outFile{
		header:       incoming[0].Header,
		validateOpts: incoming[0].GetValidation(),
	}

	for i := range incoming {
		err := sorted.add(incoming[i])
		if err != nil {
			return nil, err
		}
	}

	return convertToFiles(sorted, conditions)
}

type FileAcceptance string

const (
	AcceptFile   FileAcceptance = "accept"
	AcceptAsJSON FileAcceptance = "json"
	SkipFile     FileAcceptance = "skip"
)

type MergeDirOptions struct {
	// AcceptFile is a function which determines what to do with the file.
	AcceptFile func(path string) FileAcceptance

	// FS is the fs.FS (filesystem) to read and scan files from.
	// If nil the system's filesystem will be used.
	//
	// This fs.FS should be at a higher directory level than the dir passed into MergeDir.
	FS fs.FS

	// ValidateOptsExtension is a setting to check the filesystem for files containing
	// JSON representations of ValidateOpts for each ACH file encountered.
	// The value should be the file extension for ValidateOpts files.
	//
	// ACH files without a ValidateOpts file are read with the default validation. MergeDir returns
	// an error if a ValidateOpts file exists but can't be read or isn't valid JSON.
	ValidateOptsExtension string

	// ParseWorkers is the concurrent number of ACH file reader/parser goroutines.
	// Default: 4 * GOMAXPROCS (clamped between 8 and 50)
	ParseWorkers int

	// SubDirectories is a setting to traverse subdirectories for mergable ACH files.
	SubDirectories bool
}

// DefaultFileAcceptor is the default logic for which file extensions to merge and how to read them.
//
//	Nacha Format: "" (blank), .ach, and .txt
//	 JSON Format: ".json"
//
// Files with extensions that do not match are skipped.
func DefaultFileAcceptor(path string) FileAcceptance {
	_, filename := filepath.Split(path)
	switch strings.ToLower(filepath.Ext(filename)) {
	case "", ".ach", ".txt":
		return AcceptFile
	case ".json":
		return AcceptAsJSON
	}
	return SkipFile
}

// MergeDir will consolidate a directory of ACH files into as few files as possible.
// This is useful for optimizing cost and network utilization.
//
// This operation will override batch numbers in each file to ensure they do not collide.
// The ascending batch numbers will start at 1.
//
// Entries with duplicate TraceNumbers are allowed in the same file, but must be in separate batches
// and are automatically separated.
//
// ADV Batches and Entries are currently not merged together.
//
// MergeDir is typically more performant than MergeFiles as it reads files concurrently while merging occurs.
// This has a more stable cpu and memory usage trend over reading all files into memory and then calling MergeFiles.
//
// File Batches can only be merged if they are unique and routed to and from the same ABA routing numbers.
func MergeDir(dir string, conditions Conditions, opts *MergeDirOptions) ([]*File, error) {
	if opts == nil {
		opts = &MergeDirOptions{}
	}
	if opts.AcceptFile == nil {
		opts.AcceptFile = DefaultFileAcceptor
	}
	if opts.FS != nil {
		// Go running on windows does not support os.DirFS properly
		// See: https://github.com/golang/go/issues/44279
		subdir := filepath.Clean(dir)
		if runtime.GOOS == "windows" {
			subdir = filepath.ToSlash(subdir)
		}
		fsys, err := fs.Sub(opts.FS, subdir)
		if err != nil {
			return nil, fmt.Errorf("fs.Sub of %v and %s failed: %w", opts.FS, dir, err)
		}
		opts.FS = fsys
		dir = "."
	}

	sorted := &outFile{}

	// We've observed the slowest part of MergeDir is reading files from disk and
	// parsing them into File structs. We want to have a decent buffer of *File
	// structs that are ready to merge.
	//
	// For example we have observed (on an Intel Mac w/ SSD)
	//    filepath.Walk        50-250µs
	//    readFileForMerging  20-250ms
	//    sorted.add             1-25ms
	//
	// Completion is signaled by closing channels (not only context cancel) so
	// in-flight paths/files are drained instead of dropped on shutdown races.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var g errgroup.Group

	parseWorkers := defaultParseWorkers()
	if opts.ParseWorkers > 0 {
		parseWorkers = opts.ParseWorkers
	}

	// Buffer paths/files so slow merges don't immediately stall every parser,
	// and so cancel/error paths can make progress while peers drain.
	discoveredPaths := make(chan string, parseWorkers)
	mergableFiles := make(chan *File, parseWorkers)

	// Scan the directory for files to parse and merge.
	g.Go(func() error {
		defer close(discoveredPaths)
		return walkDir(ctx, opts.FS, dir, opts, discoveredPaths)
	})

	// Concurrent ACH file parsers — typically the longest part of merging.
	var parsingGroup sync.WaitGroup
	var parseErr error
	var parseErrOnce sync.Once
	for i := 0; i < parseWorkers; i++ {
		parsingGroup.Add(1)
		g.Go(func() error {
			defer parsingGroup.Done()
			err := readFileForMerging(ctx, discoveredPaths, mergableFiles, opts)
			if err != nil {
				// Record once and cancel peers; surface via parseErr after Wait so
				// in-flight workers can drain without errgroup short-circuit races.
				parseErrOnce.Do(func() {
					parseErr = err
					cancel()
				})
			}
			return nil
		})
	}
	g.Go(func() error {
		parsingGroup.Wait()
		close(mergableFiles)
		return nil
	})

	// Merge ACH files into the final output on a single goroutine (outFile is not concurrent-safe).
	// Header/validateOpts come from the first successfully read file here to avoid data races
	// with parser workers.
	g.Go(func() error {
		first := true
		for file := range mergableFiles {
			if file == nil {
				continue
			}
			if first {
				sorted.header = file.Header
				sorted.validateOpts = file.GetValidation()
				first = false
			}
			if err := sorted.add(file); err != nil {
				cancel()
				// Drain remaining files so parser workers are not stuck on send.
				for range mergableFiles {
				}
				return fmt.Errorf("adding file into merged set failed: %w", err)
			}
		}
		return nil
	})

	err := g.Wait()
	if err != nil {
		return nil, fmt.Errorf("merging %s failed: %w", dir, err)
	}
	if parseErr != nil {
		return nil, fmt.Errorf("merging %s failed: %w", dir, parseErr)
	}

	return convertToFiles(sorted, conditions)
}

func defaultParseWorkers() int {
	// Match historical default of 50 for large directory merges while remaining
	// adaptive on smaller machines.
	n := runtime.GOMAXPROCS(0) * 4
	if n < 8 {
		n = 8
	}
	if n > 50 {
		n = 50
	}
	return n
}

func walkDir(ctx context.Context, fsys fs.FS, dir string, opts *MergeDirOptions, discoveredPaths chan string) error {
	var items []fs.DirEntry
	var err error

	if fsys != nil {
		// Read through the provided fs.FS. An empty directory must not fall back
		// to os.ReadDir, since dir is a path inside fsys and not an OS path.
		items, err = fs.ReadDir(fsys, dir)
		if err != nil {
			return fmt.Errorf("fs.readdir %s failed: %w", dir, err)
		}
	} else {
		items, err = os.ReadDir(dir)
		if err != nil {
			return fmt.Errorf("os.readdir %s failed: %w", dir, err)
		}
	}

	for i := range items {
		if items[i].IsDir() {
			if opts.SubDirectories {
				err := walkDir(ctx, fsys, filepath.Join(dir, items[i].Name()), opts, discoveredPaths)
				if err != nil {
					return err
				}
			}
			// Never enqueue directories as merge inputs (only their files).
			continue
		}

		fullPath := filepath.Join(dir, items[i].Name())
		if fullPath != "" {
			select {
			case discoveredPaths <- fullPath:
			case <-ctx.Done():
				return nil
			}
		}
	}

	return nil
}

func readFileForMerging(ctx context.Context, discoveredPaths <-chan string, mergableFiles chan<- *File, opts *MergeDirOptions) error {
	for {
		select {
		case <-ctx.Done():
			// Drain remaining paths so the walker is not blocked on send after cancel.
			for range discoveredPaths {
			}
			return nil

		case path, ok := <-discoveredPaths:
			if !ok {
				return nil
			}
			if path == "" {
				continue
			}

			// Without an accept function assume the file is Nacha formatted
			as := AcceptFile
			if opts.AcceptFile != nil {
				as = opts.AcceptFile(path)
			}
			if as == SkipFile {
				continue
			}

			// Load any ValidateOpts that exist and read the file
			validateOpts, err := readValidateOptsFromFile(path, opts)
			if err != nil {
				return fmt.Errorf("reading ValidateOpts for %s failed: %w", path, err)
			}
			file, err := readFile(opts.FS, path, as, validateOpts)
			if err != nil {
				return fmt.Errorf("reading %s failed: %w", path, err)
			}
			if file == nil {
				continue
			}

			select {
			case mergableFiles <- file:
			case <-ctx.Done():
				// Drain so peers can exit cleanly
				for range discoveredPaths {
				}
				return nil
			}
		}
	}
}

// readValidateOptsFromFile returns the ValidateOpts stored next to path, or nil when there is no such file.
// A file that can't be read is an error, because its options would otherwise be dropped without notice.
func readValidateOptsFromFile(path string, opts *MergeDirOptions) (*ValidateOpts, error) {
	if opts.ValidateOptsExtension == "" {
		return nil, nil
	}
	where := strings.TrimSuffix(path, filepath.Ext(path)) + opts.ValidateOptsExtension

	var bs []byte
	var err error
	if opts.FS != nil {
		bs, err = fs.ReadFile(opts.FS, where)
	} else {
		bs, err = os.ReadFile(where)
	}
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("reading %s: %w", where, err)
	}

	var v ValidateOpts
	if len(bytes.TrimSpace(bs)) == 0 {
		return &v, nil // an empty file sets no options
	}
	if err := json.Unmarshal(bs, &v); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", where, err)
	}
	return &v, nil
}

func readFile(fsys fs.FS, path string, as FileAcceptance, validateOpts *ValidateOpts) (*File, error) {
	if as == SkipFile {
		return nil, nil
	}

	var fd fs.File
	var err error
	if fsys != nil {
		fd, err = fsys.Open(path)
	} else {
		fd, err = os.Open(path)
	}
	if err != nil {
		return nil, fmt.Errorf("opening %s failed: %w", path, err)
	}
	defer fd.Close()

	stat, err := fd.Stat()
	if stat != nil && stat.IsDir() {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("stat %s failed: %w", path, err)
	}

	if as == AcceptFile {
		r := NewReader(fd)
		r.SetValidation(validateOpts)
		file, err := r.Read()
		if err != nil {
			return nil, fmt.Errorf("reading %s as nacha failed: %w", path, err)
		}
		return &file, nil
	}
	if as == AcceptAsJSON {
		bs, err := io.ReadAll(fd)
		if err != nil {
			return nil, fmt.Errorf("reading %s as bytes failed: %w", path, err)
		}
		return FileFromJSONWith(bs, validateOpts)
	}
	return nil, fmt.Errorf("unknown %v for %s", as, path)
}

// outFile is a partial ACH file with batches and forms a linked list to additional files
type outFile struct {
	header  FileHeader
	batches []*batch

	iatBatches []*iatBatch

	// batchGroups and iatBatchGroups hold the same batches by header, see mergeGroup.
	batchGroups    map[string][]*mergeGroup[*batch]
	iatBatchGroups map[string][]*mergeGroup[*iatBatch]

	validateOpts *ValidateOpts

	next *outFile
}

func (outf *outFile) newFile() *File {
	file := NewFile()
	file.Header = outf.header
	if outf.validateOpts != nil {
		file.SetValidation(outf.validateOpts)
	}
	return file
}

func (outf *outFile) add(incoming *File) error {
	outFile := pickOutFile(incoming.Header, outf)
	if outFile == nil {
		return fmt.Errorf("found no outfile: %w", ErrPleaseReportBug)
	}
	outFile.validateOpts = outFile.validateOpts.merge(incoming.GetValidation())

	incomingValidateOpts := incoming.GetValidation()

	for j := range incoming.Batches {
		if len(incoming.Batches[j].GetADVEntries()) > 0 {
			return errors.New("merging ADV batches is not supported")
		}

		bh := incoming.Batches[j].GetHeader()
		if bh == nil {
			return fmt.Errorf("batch[%d] has nil BatchHeader", j)
		}

		entries := incoming.Batches[j].GetEntries()
		// Cache the current destination batch across entries that share a header.
		// Most incoming batches have unique trace numbers, so this avoids a
		// lookup for every entry.
		var current *batch
		var group *mergeGroup[*batch]
		for m := range entries {
			entry := entries[m]
			if entry == nil {
				continue
			}
			if current == nil || current.entries.Contains(entry.TraceNumberField()) {
				if group == nil {
					group = outFile.batchGroup(bh)
				}
				traceNumber := entry.TraceNumberField()
				current = findOutBatch(bh, group.batches[group.next[traceNumber]:], entry)
				if current == nil {
					current = &batch{
						header:       *bh,
						entries:      treemap.New[string, *EntryDetail](),
						validateOpts: incomingValidateOpts,
						groupIndex:   len(group.batches),
					}
					outFile.batches = append(outFile.batches, current)
					group.batches = append(group.batches, current)
				} else {
					current.validateOpts = keepTraceNumbers(current.validateOpts, incomingValidateOpts)
				}
				group.next[traceNumber] = current.groupIndex + 1
			}
			current.entries.Set(entry.TraceNumberField(), entry)
		}
	}

	for j := range incoming.IATBatches {
		ibh := incoming.IATBatches[j].GetHeader()
		if ibh == nil {
			return fmt.Errorf("IATBatch[%d] has nil IATBatchHeader", j)
		}

		entries := incoming.IATBatches[j].GetEntries()
		var current *iatBatch
		var group *mergeGroup[*iatBatch]
		for m := range entries {
			entry := entries[m]
			if entry == nil {
				continue
			}
			if current == nil || current.entries.Contains(entry.TraceNumberField()) {
				if group == nil {
					group = outFile.iatBatchGroup(ibh)
				}
				traceNumber := entry.TraceNumberField()
				current = findOutIATBatch(ibh, group.batches[group.next[traceNumber]:], entry)
				if current == nil {
					current = &iatBatch{
						header:       *ibh,
						entries:      treemap.New[string, *IATEntryDetail](),
						validateOpts: incomingValidateOpts,
						groupIndex:   len(group.batches),
					}
					outFile.iatBatches = append(outFile.iatBatches, current)
					group.batches = append(group.batches, current)
				} else {
					current.validateOpts = keepTraceNumbers(current.validateOpts, incomingValidateOpts)
				}
				group.next[traceNumber] = current.groupIndex + 1
			}
			current.entries.Set(entry.TraceNumberField(), entry)
		}
	}

	return nil
}

// mergeGroup holds the batches of an outFile that entries with the same header can be added to.
// next has, for each trace number, the position after the batches which are known to contain it.
// Batches only gain entries here, so repeated trace numbers don't need another scan from the start.
type mergeGroup[B any] struct {
	batches []B
	next    map[string]int
}

// batchGroup returns the group of batches with the same header as bh. It creates one if needed.
func (outf *outFile) batchGroup(bh *BatchHeader) *mergeGroup[*batch] {
	key := mergeKey(
		strconv.Itoa(bh.ServiceClassCode), foldCase(bh.CompanyName), bh.CompanyIdentification,
		bh.StandardEntryClassCode, bh.CompanyEntryDescription, bh.EffectiveEntryDate, bh.ODFIIdentification,
		bh.CompanyDiscretionaryDataField(), bh.CompanyDescriptiveDateField(), bh.SettlementDateField(),
	)
	for _, group := range outf.batchGroups[key] {
		if header := &group.batches[0].header; header.Equal(bh) && sameMergeHeaderFields(header, bh) {
			return group
		}
	}
	if outf.batchGroups == nil {
		outf.batchGroups = make(map[string][]*mergeGroup[*batch])
	}
	group := &mergeGroup[*batch]{next: make(map[string]int)}
	outf.batchGroups[key] = append(outf.batchGroups[key], group)
	return group
}

// iatBatchGroup does the same as batchGroup
func (outf *outFile) iatBatchGroup(bh *IATBatchHeader) *mergeGroup[*iatBatch] {
	key := mergeKey(
		strconv.Itoa(bh.ServiceClassCode), bh.ForeignExchangeIndicator, bh.ForeignExchangeReference,
		bh.ISODestinationCountryCode, bh.OriginatorIdentification, bh.StandardEntryClassCode,
		bh.CompanyEntryDescription, bh.ISOOriginatingCurrencyCode, bh.ISODestinationCurrencyCode,
		bh.EffectiveEntryDate, bh.ODFIIdentification, bh.IATIndicatorField(), bh.SettlementDateField(),
	)
	for _, group := range outf.iatBatchGroups[key] {
		if header := &group.batches[0].header; header.Equal(bh) && sameMergeIATHeaderFields(header, bh) {
			return group
		}
	}
	if outf.iatBatchGroups == nil {
		outf.iatBatchGroups = make(map[string][]*mergeGroup[*iatBatch])
	}
	group := &mergeGroup[*iatBatch]{next: make(map[string]int)}
	outf.iatBatchGroups[key] = append(outf.iatBatchGroups[key], group)
	return group
}

// mergeKey builds a lookup key from header fields. Headers that can be merged must have the same key.
// Different headers may share one, because Equal is still checked.
func mergeKey(fields ...string) string {
	return strings.Join(fields, "\x00")
}

// foldCase returns the same string for all strings that strings.EqualFold treats as equal.
func foldCase(s string) string {
	return strings.Map(func(r rune) rune {
		lowest := r
		for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
			lowest = min(lowest, f)
		}
		return lowest
	}, s)
}

// keepTraceNumbers returns the ValidateOpts of a batch that entries from another file are added to.
// Batch.Create assigns new trace numbers unless it's told to accept ones from another ODFI, so that is
// carried over. CustomTraceNumbers becomes BypassOriginValidation, because it also skips other checks.
// None of the incoming file's other options apply, so the batch is still checked for them.
func keepTraceNumbers(current, incoming *ValidateOpts) *ValidateOpts {
	if incoming == nil || (!incoming.BypassOriginValidation && !incoming.CustomTraceNumbers) {
		return current
	}
	return current.merge(&ValidateOpts{BypassOriginValidation: true})
}

// padTraceNumber adds the leading zeros that a trace number is written with. Batches are sorted by the
// written value, but Batch.Create compares the original ones. An empty trace number is kept, so that
// it's still reported as missing.
func padTraceNumber(traceNumber string) string {
	if traceNumber == "" {
		return ""
	}
	return strings.Repeat("0", max(0, 15-utf8.RuneCountInString(traceNumber))) + traceNumber
}

type tracedEntry interface {
	TraceNumberField() string
	traceNumber() string
}

// replacesTraceNumber returns true when Batch.Create assigns a new trace number to the entry.
func replacesTraceNumber(entry tracedEntry, odfi string, opts *ValidateOpts) bool {
	if opts != nil && (opts.BypassOriginValidation || opts.CustomTraceNumbers) {
		return false
	}
	entryODFI, err := strconv.Atoi(entry.TraceNumberField()[:8])
	if err != nil {
		return false // Create returns the error
	}
	batchODFI, err := strconv.Atoi(odfi)
	return err == nil && entryODFI != batchODFI
}

// numberEntries gives the entries of a merged batch the trace numbers that they are written with, and sorts
// them by it. Entries from another ODFI get the lowest numbers that no other entry has. Batch.Create would
// use their position, which can be the number of an entry that keeps its own.
func numberEntries[E tracedEntry](entries []E, odfi string, opts *ValidateOpts, withTraceNumber func(E, string) E) {
	var replaced []int
	taken := make(map[string]bool, len(entries))
	for i, entry := range entries {
		if replacesTraceNumber(entry, odfi, opts) {
			replaced = append(replaced, i)
		} else {
			taken[entry.TraceNumberField()] = true
		}
	}

	seq := 1
	for _, i := range replaced {
		traceNumber := fmt.Sprintf("%s%07d", odfi, seq)
		for taken[traceNumber] {
			seq++
			traceNumber = fmt.Sprintf("%s%07d", odfi, seq)
		}
		seq++
		entries[i] = withTraceNumber(entries[i], traceNumber)
	}
	if len(replaced) > 0 {
		slices.SortStableFunc(entries, func(a, b E) int {
			return strings.Compare(a.TraceNumberField(), b.TraceNumberField())
		})
	}

	for i, entry := range entries {
		if traceNumber := padTraceNumber(entry.traceNumber()); traceNumber != entry.traceNumber() {
			entries[i] = withTraceNumber(entry, traceNumber)
		}
	}
}

func convertToFiles(sorted *outFile, conditions Conditions) ([]*File, error) {
	// Force the MaxDollarAmount to within what the Nacha format allows
	if conditions.MaxDollarAmount == 0 || conditions.MaxDollarAmount > NachaFileDebitCreditLimit {
		conditions.MaxDollarAmount = NachaFileDebitCreditLimit
	}

	var batchNumber int

	var out []*File
	for {
		// Run through the linked list (sorted.next) until we terminate
		if sorted == nil {
			break
		}

		file := sorted.newFile()

		currentFileLineCount := 2 // FileHeader, FileControl
		// NACHA enforces separate debit and credit file totals (each up to MaxDollarAmount),
		// so track them independently rather than summing absolute amounts together.
		var currentFileDebitAmount, currentFileCreditAmount int64

		for i := range sorted.batches {
			nextBatch := sorted.batches[i]

			batchNumber += 1
			batch, err := NewBatch(&BatchHeader{ // don't let BatchHeader escape and mutate
				ServiceClassCode:         nextBatch.header.ServiceClassCode,
				CompanyName:              nextBatch.header.CompanyName,
				CompanyDiscretionaryData: nextBatch.header.CompanyDiscretionaryData,
				CompanyIdentification:    nextBatch.header.CompanyIdentification,
				StandardEntryClassCode:   nextBatch.header.StandardEntryClassCode,
				CompanyEntryDescription:  nextBatch.header.CompanyEntryDescription,
				CompanyDescriptiveDate:   nextBatch.header.CompanyDescriptiveDate,
				EffectiveEntryDate:       nextBatch.header.EffectiveEntryDate,
				SettlementDate:           nextBatch.header.SettlementDate,
				OriginatorStatusCode:     nextBatch.header.OriginatorStatusCode,
				ODFIIdentification:       nextBatch.header.ODFIIdentification,
				BatchNumber:              batchNumber,
			})
			if err != nil {
				return nil, fmt.Errorf("creating batch from sorted.batches[%d] failed: %w", i, err)
			}
			batch.SetValidation(nextBatch.validateOpts)

			currentFileLineCount += 2 // BatchHeader, BatchControl

			// add each entry detail
			for it := nextBatch.entries.Iterator(); it.Valid(); it.Next() {
				nextEntry := it.Value()

				// Check if we're going to exceed the merge conditions before adding the entry
				entryLineCount := 1 + nextEntry.addendaCount()
				if conditions.MaxLines > 0 {
					// File will be too large, so make a new file and batch
					if currentFileLineCount+entryLineCount > conditions.MaxLines {
						goto overflow
					}
				}

				// File would exceed the per-side dollar amount we're limited to
				if conditions.MaxDollarAmount > 0 && wouldExceedDollarAmount(conditions.MaxDollarAmount, currentFileDebitAmount, currentFileCreditAmount, nextEntry.Amount, creditOrDebit(nextEntry.TransactionCode)) {
					goto overflow
				}

				// Without a condition being exceeded jump into adding the entry in the current batch
				goto merge

			overflow:
				// Close out the current batch and file since we exceeded some limit
				if len(batch.GetEntries()) > 0 {
					nextBatch.numberEntries(batch.GetEntries())
					err = batch.Create()
					if err != nil {
						return nil, fmt.Errorf("problem creating batch for new file/batch: %w", err)
					}
					file.AddBatch(batch)
				}
				if len(file.Batches) > 0 || len(file.IATBatches) > 0 {
					err = file.Create()
					if err != nil {
						return nil, fmt.Errorf("problem creating file for new file/batch: %w", err)
					}
					out = append(out, file)
				}

				// Reset counters
				currentFileLineCount = 4 // FileHeader, FileControl, BatchHeader, BatchControl
				currentFileDebitAmount = 0
				currentFileCreditAmount = 0

				// Create the new file and batch
				file = sorted.newFile()

				batchNumber += 1
				batch, err = NewBatch(&BatchHeader{ // don't let BatchHeader escape and mutate
					ServiceClassCode:         nextBatch.header.ServiceClassCode,
					CompanyName:              nextBatch.header.CompanyName,
					CompanyDiscretionaryData: nextBatch.header.CompanyDiscretionaryData,
					CompanyIdentification:    nextBatch.header.CompanyIdentification,
					StandardEntryClassCode:   nextBatch.header.StandardEntryClassCode,
					CompanyEntryDescription:  nextBatch.header.CompanyEntryDescription,
					CompanyDescriptiveDate:   nextBatch.header.CompanyDescriptiveDate,
					EffectiveEntryDate:       nextBatch.header.EffectiveEntryDate,
					SettlementDate:           nextBatch.header.SettlementDate,
					OriginatorStatusCode:     nextBatch.header.OriginatorStatusCode,
					ODFIIdentification:       nextBatch.header.ODFIIdentification,
					BatchNumber:              batchNumber,
				})
				if err != nil {
					return nil, fmt.Errorf("problem creating overflow batch: %w", err)
				}
				batch.SetValidation(nextBatch.validateOpts)

			merge:
				// Add the entry to the current batch
				batch.AddEntry(nextEntry)

				currentFileLineCount += 1 + nextEntry.addendaCount()
				currentFileDebitAmount, currentFileCreditAmount = addEntryAmount(currentFileDebitAmount, currentFileCreditAmount, nextEntry.Amount, creditOrDebit(nextEntry.TransactionCode))
			}

			if len(batch.GetEntries()) > 0 {
				nextBatch.numberEntries(batch.GetEntries())
				err = batch.Create()
				if err != nil {
					return nil, fmt.Errorf("problem creating batch for outfile: %w", err)
				}
				file.AddBatch(batch)
			}
		}

		for i := range sorted.iatBatches {
			nextBatch := sorted.iatBatches[i]

			batchNumber += 1
			iatBh := &IATBatchHeader{
				ServiceClassCode:                  nextBatch.header.ServiceClassCode,
				IATIndicator:                      nextBatch.header.IATIndicator,
				ForeignExchangeIndicator:          nextBatch.header.ForeignExchangeIndicator,
				ForeignExchangeReferenceIndicator: nextBatch.header.ForeignExchangeReferenceIndicator,
				ForeignExchangeReference:          nextBatch.header.ForeignExchangeReference,
				ISODestinationCountryCode:         nextBatch.header.ISODestinationCountryCode,
				OriginatorIdentification:          nextBatch.header.OriginatorIdentification,
				StandardEntryClassCode:            nextBatch.header.StandardEntryClassCode,
				CompanyEntryDescription:           nextBatch.header.CompanyEntryDescription,
				ISOOriginatingCurrencyCode:        nextBatch.header.ISOOriginatingCurrencyCode,
				ISODestinationCurrencyCode:        nextBatch.header.ISODestinationCurrencyCode,
				EffectiveEntryDate:                nextBatch.header.EffectiveEntryDate,
				SettlementDate:                    nextBatch.header.SettlementDate,
				OriginatorStatusCode:              nextBatch.header.OriginatorStatusCode,
				ODFIIdentification:                nextBatch.header.ODFIIdentification,
				BatchNumber:                       batchNumber,
			}
			iatBatch := NewIATBatch(iatBh)
			iatBatch.SetValidation(nextBatch.validateOpts)

			currentFileLineCount += 2 // IATBatchHeader, BatchControl

			// add each IAT entry detail
			for it := nextBatch.entries.Iterator(); it.Valid(); it.Next() {
				nextEntry := it.Value()

				// Check if we're going to exceed the merge conditions before adding the entry
				entryLineCount := 1 + nextEntry.addendaCount()
				if conditions.MaxLines > 0 {
					// File will be too large, so make a new file and batch
					if currentFileLineCount+entryLineCount > conditions.MaxLines {
						goto iatOverflow
					}
				}

				// File would exceed the per-side dollar amount we're limited to
				if conditions.MaxDollarAmount > 0 && wouldExceedDollarAmount(conditions.MaxDollarAmount, currentFileDebitAmount, currentFileCreditAmount, nextEntry.Amount, creditOrDebit(nextEntry.TransactionCode)) {
					goto iatOverflow
				}

				// Without a condition being exceeded jump into adding the entry in the current batch
				goto iatMerge

			iatOverflow:
				// Close out the current batch and file since we exceeded some limit
				if len(iatBatch.Entries) > 0 {
					nextBatch.numberEntries(iatBatch.Entries)
					err := iatBatch.Create()
					if err != nil {
						return nil, fmt.Errorf("problem creating IAT batch for new file/batch: %w", err)
					}
					file.AddIATBatch(iatBatch)
				}
				if len(file.Batches) > 0 || len(file.IATBatches) > 0 {
					err := file.Create()
					if err != nil {
						return nil, fmt.Errorf("problem creating file for new file/batch: %w", err)
					}
					out = append(out, file)
				}

				// Reset counters
				currentFileLineCount = 4 // FileHeader, FileControl, IATBatchHeader, BatchControl
				currentFileDebitAmount = 0
				currentFileCreditAmount = 0

				// Create the new file and batch
				file = sorted.newFile()

				batchNumber += 1
				iatBh = &IATBatchHeader{
					ServiceClassCode:                  nextBatch.header.ServiceClassCode,
					IATIndicator:                      nextBatch.header.IATIndicator,
					ForeignExchangeIndicator:          nextBatch.header.ForeignExchangeIndicator,
					ForeignExchangeReferenceIndicator: nextBatch.header.ForeignExchangeReferenceIndicator,
					ForeignExchangeReference:          nextBatch.header.ForeignExchangeReference,
					ISODestinationCountryCode:         nextBatch.header.ISODestinationCountryCode,
					OriginatorIdentification:          nextBatch.header.OriginatorIdentification,
					StandardEntryClassCode:            nextBatch.header.StandardEntryClassCode,
					CompanyEntryDescription:           nextBatch.header.CompanyEntryDescription,
					ISOOriginatingCurrencyCode:        nextBatch.header.ISOOriginatingCurrencyCode,
					ISODestinationCurrencyCode:        nextBatch.header.ISODestinationCurrencyCode,
					EffectiveEntryDate:                nextBatch.header.EffectiveEntryDate,
					SettlementDate:                    nextBatch.header.SettlementDate,
					OriginatorStatusCode:              nextBatch.header.OriginatorStatusCode,
					ODFIIdentification:                nextBatch.header.ODFIIdentification,
					BatchNumber:                       batchNumber,
				}
				iatBatch = NewIATBatch(iatBh)
				iatBatch.SetValidation(nextBatch.validateOpts)

			iatMerge:
				// Add the entry to the current batch
				iatBatch.AddEntry(nextEntry)

				currentFileLineCount += 1 + nextEntry.addendaCount()
				currentFileDebitAmount, currentFileCreditAmount = addEntryAmount(currentFileDebitAmount, currentFileCreditAmount, nextEntry.Amount, creditOrDebit(nextEntry.TransactionCode))
			}

			if len(iatBatch.Entries) > 0 {
				nextBatch.numberEntries(iatBatch.Entries)
				err := iatBatch.Create()
				if err != nil {
					return nil, fmt.Errorf("problem creating IAT batch for outfile: %w", err)
				}
				file.AddIATBatch(iatBatch)
			}
		}

		if len(file.Batches) > 0 || len(file.IATBatches) > 0 {
			err := file.Create()
			if err != nil {
				return nil, fmt.Errorf("problem creating outfile: %w", err)
			}
			out = append(out, file)
		}

		sorted = sorted.next
	}
	return out, nil
}

// batch contains a BatchHeader and tree of entries sorted by TraceNumber, which allows for
// faster lookup and insertion into an ACH file
type batch struct {
	header       BatchHeader
	entries      *treemap.TreeMap[string, *EntryDetail]
	validateOpts *ValidateOpts

	// groupIndex is the position in the mergeGroup
	groupIndex int
}

// numberEntries sets the trace numbers in copies of the entries, because the incoming file may still be in use
func (b *batch) numberEntries(entries []*EntryDetail) {
	numberEntries(entries, b.header.ODFIIdentificationField(), b.validateOpts, (*EntryDetail).withTraceNumber)
}

// iatBatch contains an IATBatchHeader and tree of IAT entries sorted by TraceNumber,
// which allows for faster lookup and insertion into an ACH file
type iatBatch struct {
	header       IATBatchHeader
	entries      *treemap.TreeMap[string, *IATEntryDetail]
	validateOpts *ValidateOpts

	// groupIndex is the position in the mergeGroup
	groupIndex int
}

// numberEntries does the same as batch.numberEntries
func (b *iatBatch) numberEntries(entries []*IATEntryDetail) {
	numberEntries(entries, b.header.ODFIIdentificationField(), b.validateOpts, (*IATEntryDetail).withTraceNumber)
}

func (ed *EntryDetail) traceNumber() string       { return ed.TraceNumber }
func (iatEd *IATEntryDetail) traceNumber() string { return iatEd.TraceNumber }

// withTraceNumber returns a copy of the entry with another trace number. The addenda records are copied too,
// because the ones that repeat the trace number change here, and Batch.Create sets the sequence of others.
func (ed *EntryDetail) withTraceNumber(traceNumber string) *EntryDetail {
	out := cloneSegmentEntryDetail(ed)
	out.TraceNumber = traceNumber
	if out.Addenda02 != nil {
		out.Addenda02.TraceNumber = traceNumber
	}
	if out.Addenda98 != nil {
		out.Addenda98.TraceNumber = traceNumber
	}
	if out.Addenda98Refused != nil {
		out.Addenda98Refused.TraceNumber = traceNumber
	}
	if out.Addenda99 != nil {
		out.Addenda99.TraceNumber = traceNumber
	}
	if out.Addenda99Contested != nil {
		out.Addenda99Contested.TraceNumber = traceNumber
	}
	if out.Addenda99Dishonored != nil {
		out.Addenda99Dishonored.TraceNumber = traceNumber
	}
	return out
}

func (iatEd *IATEntryDetail) withTraceNumber(traceNumber string) *IATEntryDetail {
	out := cloneSegmentIATEntryDetail(iatEd)
	out.TraceNumber = traceNumber
	if out.Addenda98 != nil {
		out.Addenda98.TraceNumber = traceNumber
	}
	if out.Addenda99 != nil {
		out.Addenda99.TraceNumber = traceNumber
	}
	return out
}

// pickOutFile will search for an existing outFile matching the FileHeader Origin and Destination.
// If no such file can be found it will create one. A nil file will never be returned.
func pickOutFile(fh FileHeader, file *outFile) *outFile {
	if file == nil {
		return &outFile{
			header: fh,
		}
	}
	if fh.ImmediateOrigin == file.header.ImmediateOrigin &&
		fh.ImmediateDestination == file.header.ImmediateDestination {
		return file
	}
	if file.next == nil {
		file.next = &outFile{
			header: fh,
		}
		return file.next
	}
	return pickOutFile(fh, file.next)
}

// findOutBatch searches an array of batches for one whose BatchHeader matches bh
// and doesn't contain the TraceNumber from entry.
func findOutBatch(bh *BatchHeader, batches []*batch, entry *EntryDetail) *batch {
	for i := range batches {
		if batches[i].header.Equal(bh) && sameMergeHeaderFields(&batches[i].header, bh) {
			// Make sure this batch doesn't contain the TraceNumber already
			var found bool
			if entry != nil {
				found = batches[i].entries.Contains(entry.TraceNumberField())
			}
			if !found {
				return batches[i]
			}
		}
	}
	return nil
}

// sameMergeHeaderFields compares the BatchHeader fields which Equal ignores, but which
// would be lost if the entries of two batches were merged under one header.
func sameMergeHeaderFields(a, b *BatchHeader) bool {
	return a.CompanyDiscretionaryDataField() == b.CompanyDiscretionaryDataField() &&
		a.CompanyDescriptiveDateField() == b.CompanyDescriptiveDateField() &&
		a.SettlementDateField() == b.SettlementDateField() &&
		a.OriginatorStatusCode == b.OriginatorStatusCode
}

// findOutIATBatch searches an array of IAT batches for one whose IATBatchHeader matches bh
// and doesn't contain the TraceNumber from entry.
func findOutIATBatch(bh *IATBatchHeader, batches []*iatBatch, entry *IATEntryDetail) *iatBatch {
	for i := range batches {
		if batches[i].header.Equal(bh) && sameMergeIATHeaderFields(&batches[i].header, bh) {
			// Make sure this batch doesn't contain the TraceNumber already
			var found bool
			if entry != nil {
				found = batches[i].entries.Contains(entry.TraceNumberField())
			}
			if !found {
				return batches[i]
			}
		}
	}
	return nil
}

// sameMergeIATHeaderFields compares the IATBatchHeader fields which Equal ignores, but which
// would be lost if the entries of two batches were merged under one header.
func sameMergeIATHeaderFields(a, b *IATBatchHeader) bool {
	return a.IATIndicatorField() == b.IATIndicatorField() &&
		a.SettlementDateField() == b.SettlementDateField() &&
		a.OriginatorStatusCode == b.OriginatorStatusCode
}

// wouldExceedDollarAmount reports whether adding amount on the debit or credit side
// would push that side over max. NACHA file control totals are tracked per side.
// side is "C", "D", or "" from creditOrDebit.
func wouldExceedDollarAmount(max, currentDebit, currentCredit int64, amount int, side string) bool {
	if max <= 0 {
		return false
	}
	next := int64(amount)
	switch side {
	case "C":
		return currentCredit+next > max
	case "D":
		return currentDebit+next > max
	default:
		// Unknown side: treat conservatively against either running total.
		return currentDebit+next > max || currentCredit+next > max
	}
}

func addEntryAmount(currentDebit, currentCredit int64, amount int, side string) (int64, int64) {
	next := int64(amount)
	switch side {
	case "C":
		return currentDebit, currentCredit + next
	case "D":
		return currentDebit + next, currentCredit
	default:
		// If side is unknown keep both counters growing so limits still apply.
		return currentDebit + next, currentCredit + next
	}
}
