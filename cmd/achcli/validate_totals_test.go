// Copyright 2026 The Moov Authors
// Use of this source code is governed by an Apache License
// license that can be found in the LICENSE file.

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/moov-io/ach"
	"github.com/stretchr/testify/require"
)

func TestValidateTotalsCLI(t *testing.T) {
	if runtime.GOOS == "js" || runtime.GOOS == "wasip1" {
		t.Skip("executable CLI tests require native subprocesses")
	}
	bin := filepath.Join(t.TempDir(), "achcli")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	build := exec.CommandContext(t.Context(), "go", "build", "-o", bin, ".")
	buildOutput, err := build.CombinedOutput()
	require.NoError(t, err, "%s", buildOutput)

	dir := t.TempDir()
	write := func(name string, data []byte) string {
		path := filepath.Join(dir, name)
		require.NoError(t, os.WriteFile(path, data, 0600))
		return path
	}
	fixture := func(parts ...string) []byte {
		parts = append([]string{"..", ".."}, parts...)
		data, err := os.ReadFile(filepath.Join(parts...))
		require.NoError(t, err)
		return data
	}
	ppd := fixture("test", "testdata", "ppd-debit.ach")
	valid := write("valid.ach", ppd)
	partial := write("partial.ach", fixture("test", "testdata", "ppd-debit-invalid-entryDetail-checkDigit.ach"))
	allowCheckDigit := write("allow-check-digit.json", []byte(`{"allowInvalidCheckDigit":true}`))
	bypassBatch := write("bypass-batch.json", []byte(`{"bypassBatchValidation":true}`))
	skipAll := write("skip-all.json", []byte(`{"skipAll":true}`))
	unequalCounts := write("unequal-counts.json", []byte(`{"unequalAddendaCounts":true}`))
	missingControl := write("missing-control.json", []byte(`{"allowMissingFileControl":true}`))
	missingRecords := write("missing-records.json", []byte(`{"allowMissingFileHeader":true,"allowMissingFileControl":true}`))
	missingHeader := write("missing-header.json", []byte(`{"allowMissingFileHeader":true}`))
	badOptions := write("bad-options.json", []byte("{"))
	empty := write("empty.ach", nil)
	missing := filepath.Join(dir, "missing.ach")
	header := append(append([]byte(nil), bytes.SplitN(ppd, []byte("\n"), 2)[0]...), '\n')
	headerOnly := write("header-only.ach", header)
	zeroControl := ach.FileControl{BlockCount: 1}
	zeroTotals := write("zero-totals.ach", append(append([]byte(nil), header...), []byte(zeroControl.String()+"\n")...))
	shortControl := []byte(zeroControl.String()[:55] + "X")
	shortEOF := write("short-control-eof.ach", shortControl)
	shortLF := write("short-control-lf.ach", append(append([]byte(nil), shortControl...), '\n'))

	type testCase struct {
		name    string
		args    []string
		code    int
		want    []string
		notWant []string
	}
	cases := []testCase{
		{name: "valid", args: []string{"-validate-totals", valid}},
		{name: "verbose", args: []string{"-validate-totals", "-v", valid}, want: []string{"Validated"}},
		{name: "missing", args: []string{"-validate-totals", missing}, code: 1, want: []string{missing}},
		{name: "empty", args: []string{"-validate-totals", empty}, code: 1, want: []string{empty}},
		{name: "empty with missing record options", args: []string{"-validate-totals", "-validate", missingRecords, empty}, code: 1, want: []string{empty, "FileControl"}},
		{name: "header only with missing control option", args: []string{"-validate-totals", "-validate", missingControl, headerOnly}, code: 1, want: []string{headerOnly, "FileControl"}},
		{name: "complete file with missing record options", args: []string{"-validate-totals", "-validate", missingRecords, valid}},
		{name: "stored zero totals", args: []string{"-validate-totals", zeroTotals}},
		{name: "short control at EOF", args: []string{"-validate-totals", "-validate", missingHeader, shortEOF}},
		{name: "short control with LF", args: []string{"-validate-totals", "-validate", missingHeader, shortLF}},
		{name: "partial parse", args: []string{"-validate-totals", partial}, code: 1, want: []string{partial, "calculated check digit"}},
		{name: "permitted options", args: []string{"-validate-totals", "-validate", allowCheckDigit, partial}},
		{name: "no input", args: []string{"-validate-totals"}, code: 1},
		{name: "skip all options", args: []string{"-validate-totals", "-validate", skipAll, valid}, code: 1, want: []string{"SkipAll"}},
		{name: "unequal count options", args: []string{"-validate-totals", "-validate", unequalCounts, valid}, code: 1, want: []string{"UnequalAddendaCounts"}},
		{name: "invalid options", args: []string{"-validate-totals", "-validate", badOptions, valid}, code: 1},
		{name: "missing options", args: []string{"-validate-totals", "-validate", missing, valid}, code: 1},
		{name: "inactive flags", args: []string{"-validate-totals", "-diff=false", "-fix=false", "-merge=false", "-flatten=false", "-mask=false", "-pretty=false", "-skip-validation=false", "-version=false", "-reformat=", "-update-eed=", valid}},
		{name: "totals help short", args: []string{"-validate-totals", "-h", valid}, code: 1, want: []string{"cannot be combined"}},
		{name: "totals help long", args: []string{"-validate-totals", "-help", valid}, code: 1, want: []string{"cannot be combined"}},
		{name: "default help short", args: []string{"-h"}, want: []string{"USAGE"}},
		{name: "default help long", args: []string{"-help"}, want: []string{"USAGE"}},
		{name: "unknown totals flag", args: []string{"-validate-totals", "-unknown", valid}, code: 2, want: []string{"flag provided but not defined"}},
		{name: "unknown default flag", args: []string{"-unknown"}, code: 2, want: []string{"flag provided but not defined"}},
		{name: "invalid totals flag", args: []string{"-validate-totals=bad", valid}, code: 2, want: []string{"invalid boolean value"}},
		{name: "missing flag argument", args: []string{"-validate-totals", "-validate"}, code: 2, want: []string{"flag needs an argument"}},
	}

	fileChanges := []struct {
		field  string
		change func(*ach.FileControl)
	}{
		{"BatchCount", func(c *ach.FileControl) { c.BatchCount++ }},
		{"EntryAddendaCount", func(c *ach.FileControl) { c.EntryAddendaCount++ }},
		{"EntryHash", func(c *ach.FileControl) { c.EntryHash++ }},
		{"TotalDebitEntryDollarAmountInFile", func(c *ach.FileControl) { c.TotalDebitEntryDollarAmountInFile++ }},
		{"TotalCreditEntryDollarAmountInFile", func(c *ach.FileControl) { c.TotalCreditEntryDollarAmountInFile++ }},
	}
	var invalid string
	for _, change := range fileChanges {
		data := rewriteACHRecord(t, ppd, '9', func(record string) string {
			var control ach.FileControl
			control.Parse(record)
			change.change(&control)
			return control.String()
		})
		path := write(change.field+".ach", data)
		if invalid == "" {
			invalid = path
		}
		cases = append(cases,
			testCase{name: change.field, args: []string{"-validate-totals", path}, code: 1, want: []string{path, change.field}},
			testCase{name: change.field + " default", args: []string{path}, want: []string{"Describing"}},
		)
	}
	for _, flag := range []string{"-version", "-diff", "-fix", "-merge", "-flatten", "-update-eed=20260102", "-mask", "-mask.accounts", "-mask.corrections", "-mask.names", "-pretty", "-pretty.amounts", "-skip-validation"} {
		cases = append(cases, testCase{name: "conflict " + flag, args: []string{"-validate-totals", flag, valid}, code: 1, want: []string{"cannot be combined"}})
	}
	cases = append(cases,
		testCase{name: "reformat json", args: []string{"-validate-totals", "-reformat=json", valid}, want: []string{`"fileHeader"`}},
		testCase{name: "reformat ach", args: []string{"-validate-totals", "-reformat=ach", valid}, want: []string{"101 ", "9000001"}},
		testCase{name: "reformat verbose", args: []string{"-validate-totals", "-reformat=json", "-v", valid}, want: []string{`"fileHeader"`}, notWant: []string{"Validated"}},
		testCase{name: "reformat invalid", args: []string{"-validate-totals", "-reformat=json", invalid}, code: 1, want: []string{invalid, "BatchCount"}, notWant: []string{`"fileHeader"`}},
		testCase{name: "reformat multiple", args: []string{"-validate-totals", "-reformat=json", valid, valid}, code: 1, want: []string{"exactly one"}},
		testCase{name: "reformat skip all options", args: []string{"-validate-totals", "-reformat=json", "-validate", skipAll, valid}, code: 1, want: []string{"SkipAll"}},
		testCase{name: "multiple valid", args: []string{"-validate-totals", valid, valid}},
		testCase{name: "valid then invalid", args: []string{"-validate-totals", valid, invalid}, code: 1, want: []string{invalid}},
		testCase{name: "invalid then valid", args: []string{"-validate-totals", invalid, valid}, code: 1, want: []string{invalid}},
		testCase{name: "multiple errors", args: []string{"-validate-totals", invalid, missing}, code: 1, want: []string{invalid, missing}},
	)

	batchChanges := []struct {
		field  string
		change func(*ach.BatchControl)
	}{
		{"EntryAddendaCount", func(c *ach.BatchControl) { c.EntryAddendaCount++ }},
		{"EntryHash", func(c *ach.BatchControl) { c.EntryHash++ }},
		{"TotalDebitEntryDollarAmount", func(c *ach.BatchControl) { c.TotalDebitEntryDollarAmount++ }},
		{"TotalCreditEntryDollarAmount", func(c *ach.BatchControl) { c.TotalCreditEntryDollarAmount++ }},
	}
	for _, change := range batchChanges {
		data := rewriteACHRecord(t, ppd, '8', func(record string) string {
			var control ach.BatchControl
			control.Parse(record)
			change.change(&control)
			return control.String()
		})
		path := write("batch-"+change.field+".ach", data)
		cases = append(cases, testCase{name: "batch " + change.field, args: []string{"-validate-totals", path}, code: 1, want: []string{path, change.field}})
	}
	// Keep file totals consistent with the corrupted batch, so only checking
	// file aggregates cannot pass the nested batch-to-entry regression.
	nested := rewriteACHRecord(t, ppd, '8', func(record string) string {
		var control ach.BatchControl
		control.Parse(record)
		control.TotalDebitEntryDollarAmount++
		return control.String()
	})
	nested = rewriteACHRecord(t, nested, '9', func(record string) string {
		var control ach.FileControl
		control.Parse(record)
		control.TotalDebitEntryDollarAmountInFile++
		return control.String()
	})
	nestedPath := write("nested.ach", nested)
	opts := &ach.ValidateOpts{BypassBatchValidation: true}
	parsed, err := readACHFile(nested, opts)
	require.NoError(t, err)
	require.ErrorContains(t, parsed.ValidateTotals(), "TotalDebitEntryDollarAmount")
	cases = append(cases, testCase{name: "nested totals with reader bypass", args: []string{"-validate-totals", "-validate", bypassBatch, nestedPath}, code: 1, want: []string{nestedPath, "TotalDebitEntryDollarAmount"}})
	cases = append(cases, testCase{name: "reformat nested totals with reader bypass", args: []string{"-validate-totals", "-reformat=json", "-validate", bypassBatch, nestedPath}, code: 1, want: []string{"TotalDebitEntryDollarAmount"}, notWant: []string{`"fileHeader"`}})

	jsonData := fixture("test", "testdata", "ppd-valid.json")
	var document map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(jsonData, &document))
	document["fileControl"] = json.RawMessage(`{"batchCount":999}`)
	badJSON, err := json.Marshal(document)
	require.NoError(t, err)
	for _, input := range []struct {
		name string
		data []byte
	}{{"valid-json.json", jsonData}, {"invalid-totals.json", badJSON}, {"json-named-ach.ach", jsonData}, {"malformed-json.ach", []byte("{bad")}} {
		path := write(input.name, input.data)
		cases = append(cases, testCase{name: input.name, args: []string{"-validate-totals", path}, code: 1, want: []string{path}})
	}
	cases = append(cases, testCase{name: "reformat json input", args: []string{"-validate-totals", "-reformat=json", write("reformat-json-input.json", jsonData)}, code: 1, want: []string{"raw ACH only"}, notWant: []string{`"fileHeader"`}})
	for _, input := range []struct {
		name string
		data []byte
	}{{"LF.ach", bytes.ReplaceAll(ppd, []byte("\r\n"), []byte("\n"))}, {"CRLF.ach", bytes.ReplaceAll(bytes.ReplaceAll(ppd, []byte("\r\n"), []byte("\n")), []byte("\n"), []byte("\r\n"))}} {
		cases = append(cases, testCase{name: input.name, args: []string{"-validate-totals", write(input.name, input.data)}})
	}

	adv := fixture("test", "ach-adv-read", "adv-read.ach")
	badADV := rewriteACHRecord(t, adv, '9', func(record string) string {
		var control ach.ADVFileControl
		control.Parse(record)
		control.BatchCount++
		return control.String()
	})
	cases = append(cases,
		testCase{name: "ADV", args: []string{"-validate-totals", write("adv.ach", adv)}},
		testCase{name: "ADV BatchCount", args: []string{"-validate-totals", write("bad-adv.ach", badADV)}, code: 1, want: []string{"BatchCount"}},
	)
	mixed, err := readACHFile(ppd, nil)
	require.NoError(t, err)
	iat, err := readACHFile(fixture("test", "ach-iat-read", "iat-credit.ach"), nil)
	require.NoError(t, err)
	for _, batch := range iat.IATBatches {
		mixed.AddIATBatch(batch)
	}
	require.NoError(t, mixed.Create())
	var mixedBytes bytes.Buffer
	require.NoError(t, ach.NewWriter(&mixedBytes).Write(mixed))
	badMixed := rewriteACHRecord(t, mixedBytes.Bytes(), '9', func(record string) string {
		var control ach.FileControl
		control.Parse(record)
		control.BatchCount++
		return control.String()
	})
	cases = append(cases,
		testCase{name: "mixed PPD IAT", args: []string{"-validate-totals", write("mixed.ach", mixedBytes.Bytes())}},
		testCase{name: "mixed PPD IAT BatchCount", args: []string{"-validate-totals", write("bad-mixed.ach", badMixed)}, code: 1, want: []string{"BatchCount"}},
	)

	// -validate-file runs File.ValidateWith, as the HTTP server's validate endpoint does,
	// so it also rejects batch numbers that aren't ascending, which -validate-totals allows.
	multi := fixture("test", "testdata", "flattenBatchesMultipleBatchHeaders.ach")
	renumber := func(record string) string { return record[:87] + "0000002" }
	unordered := write("unordered.ach", rewriteACHRecord(t, rewriteACHRecord(t, multi, '5', renumber), '8', renumber))
	allowUnordered := write("allow-unordered.json", []byte(`{"allowUnorderedBatchNumbers":true}`))
	cases = append(cases,
		testCase{name: "file valid", args: []string{"-validate-file", valid}},
		testCase{name: "file verbose", args: []string{"-validate-file", "-v", valid}, want: []string{"Validated"}},
		testCase{name: "file multiple batches", args: []string{"-validate-file", write("multi.ach", multi)}},
		testCase{name: "totals unordered batch numbers", args: []string{"-validate-totals", unordered}},
		testCase{name: "file unordered batch numbers", args: []string{"-validate-file", unordered}, code: 1, want: []string{unordered, "validating file", "ascending order"}},
		testCase{name: "file unordered batch numbers allowed", args: []string{"-validate-file", "-validate", allowUnordered, unordered}},
		testCase{name: "file totals", args: []string{"-validate-file", invalid}, code: 1, want: []string{invalid, "BatchCount"}},
		testCase{name: "file reformat json", args: []string{"-validate-file", "-reformat=json", valid}, want: []string{`"fileHeader"`}},
		testCase{name: "file reformat unordered", args: []string{"-validate-file", "-reformat=json", unordered}, code: 1, want: []string{"ascending order"}, notWant: []string{`"fileHeader"`}},
		testCase{name: "file json input", args: []string{"-validate-file", write("file-json-input.json", jsonData)}, code: 1, want: []string{"-validate-file accepts raw ACH only"}},
		testCase{name: "file and totals", args: []string{"-validate-file", "-validate-totals", valid}, code: 1, want: []string{"cannot be combined with -validate-file"}},
		testCase{name: "file help", args: []string{"-validate-file", "-h", valid}, code: 1, want: []string{"-validate-file cannot be combined with help"}},
		testCase{name: "file conflict", args: []string{"-validate-file", "-diff", valid}, code: 1, want: []string{"-validate-file cannot be combined"}},
		testCase{name: "file skip validation", args: []string{"-validate-file", "-skip-validation", valid}, code: 1, want: []string{"-validate-file cannot be combined with -skip-validation"}},
		testCase{name: "file skip all options", args: []string{"-validate-file", "-validate", skipAll, valid}, code: 1, want: []string{"SkipAll"}},
		testCase{name: "file header only with missing control option", args: []string{"-validate-file", "-validate", missingControl, headerOnly}, code: 1, want: []string{headerOnly, "FileControl"}},
		testCase{name: "file reformat ach", args: []string{"-validate-file", "-reformat=ach", valid}, want: []string{"101 ", "9000001"}},
	)

	ppdSummary := `{"batchCount":1,"entryAddendaCount":1,"totalDebitCents":100000000,"totalCreditCents":0}`
	// The fixture has no credits, so an unreadable credit total parses as 0 and matches the computed total.
	unreadableCredit := write("unreadable-credit.ach", rewriteACHRecord(t, ppd, '9', func(record string) string {
		return record[:43] + "00000000000X" + record[55:]
	}))
	// A padding record holding a copy of the original control fields must not vouch for the parsed record.
	var originalControl string
	rewriteACHRecord(t, ppd, '9', func(record string) string {
		originalControl = record
		return record
	})
	padding := []byte(strings.Repeat("9", 94))
	copiedControl := []byte("99" + originalControl[:55] + strings.Repeat("9", 37))
	unreadableCreditCopy := write("unreadable-credit-copy.ach", bytes.Replace(fixtureBytes(t, unreadableCredit), padding, copiedControl, 1))
	// strconv.Atoi accepts a sign, so "+" parses to the same block count but is not a digit.
	unreadableADVBlocks := write("unreadable-adv-blocks.ach", rewriteACHRecord(t, adv, '9', func(record string) string {
		return record[:7] + "+" + record[8:]
	}))
	// The reader parses a short final record without a line break but does not count it,
	// so FileControl.LineNumber points to the record before it, here a padding record.
	unreadableCreditLast := write("unreadable-credit-last.ach", controlLast(t, fixtureBytes(t, unreadableCredit), "\n", true, false))
	unreadableCreditLastCRLF := write("unreadable-credit-last-crlf.ach", controlLast(t, fixtureBytes(t, unreadableCredit), "\r\n", true, false))
	unreadableADVBlocksLast := write("unreadable-adv-blocks-last.ach", controlLast(t, fixtureBytes(t, unreadableADVBlocks), "\n", true, false))
	// A 94-character final record without a line break is counted like any other record.
	unreadableCreditLastFull := write("unreadable-credit-last-full.ach", controlLast(t, fixtureBytes(t, unreadableCredit), "\n", true, true))
	summaryCases := []struct {
		name      string
		args      []string
		input     []byte
		want      string
		wantError string
		wantCode  int
	}{
		{name: "PPD", args: []string{"-validate-totals", "-summary", "-v", valid}, want: ppdSummary},
		{name: "stdin", args: []string{"-validate-file", "-summary", "-"}, input: ppd, want: ppdSummary},
		{name: "ADV", args: []string{"-validate-totals", "-summary", write("summary-adv.ach", adv)},
			want: `{"batchCount":1,"entryAddendaCount":2,"totalDebitCents":250000,"totalCreditCents":50000}`},
		{name: "corrupt totals", args: []string{"-validate-totals", "-summary", invalid}, wantError: "BatchCount"},
		{name: "whole file validation", args: []string{"-validate-file", "-summary", unordered}, wantError: "ascending order"},
		{name: "multiple files", args: []string{"-validate-totals", "-summary", valid, valid}, wantError: "exactly one"},
		{name: "conflicting output", args: []string{"-validate-totals", "-summary", "-reformat=json", valid}, wantError: "cannot be combined with -reformat"},
		{name: "requires validation", args: []string{"-summary", valid}, wantError: "requires -validate-totals or -validate-file"},
		{name: "totals help", args: []string{"-validate-totals", "-summary", "-h"}, wantError: "cannot be combined with help"},
		{name: "file help", args: []string{"-validate-file", "-summary", "-help"}, wantError: "cannot be combined with help"},
		{name: "invalid flag", args: []string{"-summary", "-unknown"}, wantError: "flag provided but not defined", wantCode: 2},
		{name: "unreadable credit total", args: []string{"-validate-totals", "-summary", unreadableCredit}, wantError: "must be digits"},
		{name: "unreadable credit total whole file", args: []string{"-validate-file", "-summary", "-"}, input: fixtureBytes(t, unreadableCredit), wantError: "must be digits"},
		{name: "unreadable credit total with copied control", args: []string{"-validate-totals", "-summary", unreadableCreditCopy}, wantError: "must be digits"},
		{name: "unreadable ADV block count", args: []string{"-validate-totals", "-summary", unreadableADVBlocks}, wantError: "must be digits"},
		{name: "unreadable credit total in unterminated last record", args: []string{"-validate-totals", "-summary", unreadableCreditLast}, wantError: "must be digits"},
		{name: "unreadable credit total in unterminated last record whole file", args: []string{"-validate-file", "-summary", "-"}, input: fixtureBytes(t, unreadableCreditLast), wantError: "must be digits"},
		{name: "unreadable credit total in unterminated last record CRLF", args: []string{"-validate-totals", "-summary", unreadableCreditLastCRLF}, wantError: "must be digits"},
		{name: "unreadable ADV block count in unterminated last record", args: []string{"-validate-totals", "-summary", unreadableADVBlocksLast}, wantError: "must be digits"},
		{name: "unreadable credit total in full-width unterminated last record", args: []string{"-validate-totals", "-summary", unreadableCreditLastFull}, wantError: "must be digits"},
		{name: "PPD unterminated last record without padding", args: []string{"-validate-totals", "-summary", write("ppd-last-no-padding.ach", controlLast(t, ppd, "\n", false, false))}, want: ppdSummary},
		{name: "PPD unterminated last record", args: []string{"-validate-totals", "-summary", write("ppd-last.ach", controlLast(t, ppd, "\n", true, false))}, want: ppdSummary},
		{name: "PPD unterminated last record CRLF", args: []string{"-validate-file", "-summary", write("ppd-last-crlf.ach", controlLast(t, ppd, "\r\n", true, false))}, want: ppdSummary},
		{name: "ADV unterminated last record", args: []string{"-validate-totals", "-summary", write("adv-last.ach", controlLast(t, adv, "\n", true, false))},
			want: `{"batchCount":1,"entryAddendaCount":2,"totalDebitCents":250000,"totalCreditCents":50000}`},
	}
	for _, tc := range summaryCases {
		t.Run("summary/"+tc.name, func(t *testing.T) {
			var stderr bytes.Buffer
			cmd := exec.CommandContext(t.Context(), bin, tc.args...)
			cmd.Stdin = bytes.NewReader(tc.input)
			cmd.Stderr = &stderr
			stdout, err := cmd.Output()
			if tc.wantError != "" {
				var exitErr *exec.ExitError
				require.ErrorAs(t, err, &exitErr)
				wantCode := tc.wantCode
				if wantCode == 0 {
					wantCode = 1
				}
				require.Equal(t, wantCode, exitErr.ExitCode())
				require.Contains(t, stderr.String(), tc.wantError)
				require.Empty(t, stdout)
				return
			}
			require.NoError(t, err, "%s", stderr.String())
			require.Empty(t, stderr.String())
			require.JSONEq(t, tc.want, string(stdout))
		})
	}

	// Help stops flag parsing, so -summary after -h must still keep usage off stdout.
	helpCases := []struct {
		name       string
		args       []string
		wantStdout bool
	}{
		{name: "help before summary", args: []string{"-h", "-summary"}},
		{name: "help before summary and validation", args: []string{"-h", "-validate-totals", "-summary", valid}},
		{name: "long help before long summary", args: []string{"--help", "--summary=true"}},
		{name: "help with summary disabled", args: []string{"-h", "-summary=false"}, wantStdout: true},
		{name: "help", args: []string{"-h"}, wantStdout: true},
	}
	for _, tc := range helpCases {
		t.Run("summary/"+tc.name, func(t *testing.T) {
			var stderr bytes.Buffer
			cmd := exec.CommandContext(t.Context(), bin, tc.args...)
			cmd.Stderr = &stderr
			stdout, err := cmd.Output()
			require.NoError(t, err, "%s", stderr.String())
			if tc.wantStdout {
				require.Contains(t, string(stdout), "USAGE")
				return
			}
			require.Empty(t, stdout)
			require.Contains(t, stderr.String(), "USAGE")
		})
	}

	t.Run("summary/write failure", func(t *testing.T) {
		readOnly, err := os.Open(valid)
		require.NoError(t, err)
		defer readOnly.Close()
		var stderr bytes.Buffer
		cmd := exec.CommandContext(t.Context(), bin, "-validate-totals", "-summary", valid)
		cmd.Stdout = readOnly
		cmd.Stderr = &stderr
		var exitErr *exec.ExitError
		require.ErrorAs(t, cmd.Run(), &exitErr)
		require.Equal(t, 1, exitErr.ExitCode())
		require.Contains(t, stderr.String(), "ERROR")
		after, err := os.ReadFile(valid)
		require.NoError(t, err)
		require.Equal(t, ppd, after)
	})

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			before, err := os.ReadDir(dir)
			require.NoError(t, err)
			inputs := make(map[string][]byte)
			for _, arg := range tc.args {
				if data, err := os.ReadFile(arg); err == nil {
					inputs[arg] = data
				}
			}
			cmd := exec.CommandContext(t.Context(), bin, tc.args...)
			output, err := cmd.CombinedOutput()
			if tc.code == 0 {
				require.NoError(t, err, "%s", output)
			} else {
				var exitErr *exec.ExitError
				require.True(t, errors.As(err, &exitErr), "expected an exited CLI, got %v: %s", err, output)
				require.Equal(t, tc.code, exitErr.ExitCode(), "%s", output)
			}
			for _, want := range tc.want {
				require.Contains(t, string(output), want)
			}
			for _, notWant := range tc.notWant {
				require.NotContains(t, string(output), notWant)
			}
			if len(tc.want) == 0 && tc.code == 0 {
				require.Empty(t, string(output))
			}
			if strings.Contains(strings.Join(tc.args, " "), "-validate-") {
				require.NotContains(t, string(output), "Describing")
			}
			for path, data := range inputs {
				after, err := os.ReadFile(path)
				require.NoError(t, err)
				require.Equal(t, data, after, "input changed: %s", path)
			}
			after, err := os.ReadDir(dir)
			require.NoError(t, err)
			require.Equal(t, before, after, "validation created or removed a file")
		})
	}
}

func rewriteACHRecord(t *testing.T, data []byte, recordType byte, rewrite func(string) string) []byte {
	t.Helper()
	for start := 0; start < len(data); {
		length := bytes.IndexByte(data[start:], '\n')
		if length < 0 {
			length = len(data) - start
		}
		end := start + length
		if end > start && data[end-1] == '\r' {
			end--
		}
		record := data[start:end]
		if len(record) > 1 && record[0] == recordType && !bytes.HasPrefix(record, []byte("99")) {
			// The reader pads omitted trailing spaces before parsing records.
			// Keep the fixture's original width after changing its fields.
			padded := string(record)
			if len(record) < 94 {
				padded += strings.Repeat(" ", 94-len(record))
			}
			changed := rewrite(padded)
			require.Len(t, changed, 94)
			out := append([]byte(nil), data[:start]...)
			out = append(out, changed[:len(record)]...)
			return append(out, data[end:]...)
		}
		start += length + 1
	}
	t.Fatalf("missing record type %c in fixture", recordType)
	return nil
}

func fixtureBytes(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return data
}

// controlLast moves the file control record after the padding records (or drops the padding
// when padding is false), pads the control to 94 characters when full is true or trims its
// trailing spaces otherwise, and joins the records with newline without a final line break.
func controlLast(t *testing.T, data []byte, newline string, padding, full bool) []byte {
	t.Helper()
	var records []string
	control := ""
	for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		switch {
		case line == "":
		case strings.HasPrefix(line, "99"):
			if padding {
				records = append(records, line)
			}
		case line[0] == '9':
			control = strings.TrimRight(line, " ")
			require.Less(t, len(control), 94)
			if full {
				control += strings.Repeat(" ", 94-len(control))
			}
		default:
			records = append(records, line)
		}
	}
	require.NotEmpty(t, control, "missing file control record in fixture")
	require.Equal(t, padding, strings.HasPrefix(records[len(records)-1], "99"))
	return []byte(strings.Join(append(records, control), newline))
}

func TestCheckControlDigitsRange(t *testing.T) {
	maxInt := strconv.Itoa(math.MaxInt)
	overMaxInt := strconv.FormatUint(uint64(math.MaxInt)+1, 10)
	for _, tc := range []struct {
		name, debit, credit string
		wantErr             bool
	}{
		{name: "largest int", debit: maxInt, credit: maxInt},
		{name: "debit over int", debit: overMaxInt, credit: "0", wantErr: true},
		{name: "credit over int", debit: "0", credit: overMaxInt, wantErr: true},
		{name: "all nines", debit: "0", credit: strings.Repeat("9", 20), wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			record := fmt.Sprintf("9%030d%020s%020s%23s", 1, tc.debit, tc.credit, "")
			record = record[:31] + strings.ReplaceAll(record[31:71], " ", "0") + record[71:]
			var file ach.File
			file.ADVControl.Parse(record)
			file.ADVControl.LineNumber = 1
			err := checkControlDigits([]byte(record+"\n"), &file)
			if tc.wantErr {
				require.ErrorContains(t, err, "too large")
				return
			}
			require.NoError(t, err)
		})
	}
}
