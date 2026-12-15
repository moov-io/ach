// Copyright 2026 The Moov Authors
// Use of this source code is governed by an Apache License
// license that can be found in the LICENSE file.

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/moov-io/ach"

	"github.com/stretchr/testify/require"
)

func TestReverseCLI(t *testing.T) {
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

	run := func(t *testing.T, stdin []byte, args ...string) (string, int) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), bin, args...)
		cmd.Stdin = bytes.NewReader(stdin)
		output, err := cmd.CombinedOutput()
		if err == nil {
			return string(output), 0
		}
		var exitErr *exec.ExitError
		require.True(t, errors.As(err, &exitErr), "expected an exited CLI, got %v: %s", err, output)
		return string(output), exitErr.ExitCode()
	}

	// One debit of $2,000.00 and two credits of $1,000.00
	mixed := testdataPath("ppd-mixedDebitCredit.ach")
	input := testdataBytes(t, "ppd-mixedDebitCredit.ach")

	checkReversal := func(t *testing.T, file *ach.File) {
		t.Helper()
		require.NoError(t, file.Validate())
		require.Len(t, file.Batches, 1)

		bh := file.Batches[0].GetHeader()
		require.Equal(t, "REVERSAL", bh.CompanyEntryDescription)
		require.Equal(t, "261215", bh.EffectiveEntryDate)

		entries := file.Batches[0].GetEntries()
		require.Len(t, entries, 3)
		for i, want := range []struct {
			code, amount int
			trace        string
		}{
			{ach.CheckingCredit, 200000000, "121042880000001"},
			{ach.CheckingDebit, 100000000, "121042880000002"},
			{ach.CheckingDebit, 100000000, "121042880000003"},
		} {
			require.Equal(t, want.code, entries[i].TransactionCode)
			require.Equal(t, want.amount, entries[i].Amount)
			require.Equal(t, want.trace, entries[i].TraceNumber)
		}
	}

	t.Run("nacha", func(t *testing.T) {
		out, code := run(t, nil, "-reverse=261215", mixed)
		require.Equal(t, 0, code, out)
		file, err := ach.NewReader(strings.NewReader(out)).Read()
		require.NoError(t, err)
		checkReversal(t, &file)

		after, err := os.ReadFile(mixed)
		require.NoError(t, err)
		require.Equal(t, input, after, "the input file must not change")
	})

	t.Run("json from stdin", func(t *testing.T) {
		out, code := run(t, input, "-reverse=261215", "-reformat=json", "-")
		require.Equal(t, 0, code, out)
		file, err := ach.FileFromJSON([]byte(out))
		require.NoError(t, err)
		checkReversal(t, file)
	})

	t.Run("one-sided totals swap", func(t *testing.T) {
		out, code := run(t, nil, "-reverse=261215", testdataPath("ppd-debit.ach"))
		require.Equal(t, 0, code, out)
		file, err := ach.NewReader(strings.NewReader(out)).Read()
		require.NoError(t, err)
		require.Equal(t, ach.CreditsOnly, file.Batches[0].GetHeader().ServiceClassCode)
		require.Equal(t, 0, file.Control.TotalDebitEntryDollarAmountInFile)
		require.Equal(t, 100000000, file.Control.TotalCreditEntryDollarAmountInFile)
	})

	// The file control says $2,000.01 of debits, the entries add up to $2,000.00
	unbalanced := filepath.Join(t.TempDir(), "unbalanced.ach")
	tampered := bytes.Replace(input,
		[]byte("9000001000001000000030069414030000200000000"),
		[]byte("9000001000001000000030069414030000200000001"), 1)
	require.NotEqual(t, input, tampered)
	require.NoError(t, os.WriteFile(unbalanced, tampered, 0600))

	write := func(name string, contents []byte) string {
		path := filepath.Join(t.TempDir(), name)
		require.NoError(t, os.WriteFile(path, contents, 0600))
		return path
	}

	// The same file as JSON, which may carry its own validation options. Reading JSON recalculates the totals.
	file, err := ach.NewReader(bytes.NewReader(input)).Read()
	require.NoError(t, err)
	asJSON, err := json.Marshal(&file)
	require.NoError(t, err)
	jsonInput := func(opts string, replace ...string) string {
		contents := string(asJSON)
		for i := 0; i < len(replace); i += 2 {
			require.Contains(t, contents, replace[i])
			contents = strings.Replace(contents, replace[i], replace[i+1], 1)
		}
		require.Contains(t, contents, `"validateOpts":null`)
		contents = strings.Replace(contents, `"validateOpts":null`, `"validateOpts":`+opts, 1)
		return write("input.json", []byte(contents))
	}
	// Batch controls come before the file control, and entries before their batch control.
	const (
		batchDebit = `"totalDebit":200000000`
		fileDebit  = `"totalDebit":200000000,"totalCredit":200000000,"reserved"`
		fileOff    = `"totalDebit":200000001,"totalCredit":200000000,"reserved"`
	)

	t.Run("json with options", func(t *testing.T) {
		out, code := run(t, nil, "-reverse=261215", jsonInput(`{"bypassOriginValidation":true}`))
		require.Equal(t, 0, code, out)
		file, err := ach.NewReader(strings.NewReader(out)).Read()
		require.NoError(t, err)
		checkReversal(t, &file)
	})

	t.Run("json without controls", func(t *testing.T) {
		out, code := run(t, nil, "-reverse=261215", testdataPath("ppd-no-control-blobs-valid.json"))
		require.Equal(t, 0, code, out)
		require.Contains(t, out, "REVERSAL ")
	})

	t.Run("verbose", func(t *testing.T) {
		cmd := exec.CommandContext(t.Context(), bin, "-v", "-reverse=261215", mixed)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		require.NoError(t, cmd.Run())

		require.True(t, strings.HasPrefix(stdout.String(), "101 "), "stdout must hold only the file, got %s", stdout.String())
		file, err := ach.NewReader(&stdout).Read()
		require.NoError(t, err)
		checkReversal(t, &file)
		require.Contains(t, stderr.String(), "cli tool")
		require.Contains(t, stderr.String(), "found 1 ACH files")
	})

	t.Run("verbose describe stays on stdout", func(t *testing.T) {
		cmd := exec.CommandContext(t.Context(), bin, "-v", mixed)
		stdout, err := cmd.Output()
		require.NoError(t, err)
		require.Contains(t, string(stdout), "cli tool")
		require.Contains(t, string(stdout), "found 1 ACH files")
	})

	lines := bytes.SplitAfter(input, []byte("\n"))
	var withoutControl []byte
	for _, line := range lines {
		if !bytes.HasPrefix(line, []byte("9")) {
			withoutControl = append(withoutControl, line...)
		}
	}
	missingControl := write("missing-control.ach", withoutControl)
	allOptions := `{"bypassBatchValidation":true,"allowMissingFileControl":true,"allowInvalidAmounts":true,"bypassOriginValidation":true,"customTraceNumbers":true}`

	failures := []struct {
		name string
		args []string
		want string
	}{
		{"bad date", []string{"-reverse=2026-12-15", mixed}, "effective entry date as YYMMDD"},
		{"impossible date", []string{"-reverse=261332", mixed}, "effective entry date as YYMMDD"},
		{"empty date", []string{"-reverse=", mixed}, "effective entry date as YYMMDD"},
		{"empty date, validate-totals", []string{"-reverse=", "-validate-totals", mixed}, "cannot be combined"},
		{"empty date, validate-file", []string{"-reverse=", "-validate-file", mixed}, "cannot be combined"},
		{"no file", []string{"-reverse=261215"}, "USAGE"},
		{"two files", []string{"-reverse=261215", mixed, mixed}, "exactly one ACH file, found 2"},
		{"missing file", []string{"-reverse=261215", "missing.ach"}, "missing.ach"},
		{"unbalanced input", []string{"-reverse=261215", unbalanced}, "TotalDebitEntryDollarAmountInFile"},
		{"unbalanced input, skip-validation", []string{"-reverse=261215", "-skip-validation", unbalanced}, "cannot be combined with -skip-validation"},
		{"unbalanced input, skipAll", []string{"-reverse=261215", "-validate", write("o.json", []byte(`{"skipAll":true}`)), unbalanced}, "cannot be used with SkipAll"},
		{"unequalAddendaCounts", []string{"-reverse=261215", "-validate", write("o.json", []byte(`{"unequalAddendaCounts":true}`)), mixed}, "cannot be used with SkipAll or UnequalAddendaCounts"},
		{"unbalanced input, other options", []string{"-reverse=261215", "-validate", write("o.json", []byte(allOptions)), unbalanced}, "TotalDebitEntryDollarAmountInFile"},
		{"missing file control, allowed", []string{"-reverse=261215", "-validate", write("o.json", []byte(allOptions)), missingControl}, "BatchCount"},
		{"json skipAll", []string{"-reverse=261215", jsonInput(`{"skipAll":true}`)}, "cannot be used with SkipAll"},
		{"json skipAll, unbalanced", []string{"-reverse=261215", jsonInput(`{"skipAll":true}`, fileDebit, fileOff)}, "cannot be used with SkipAll"},
		{"json unequalAddendaCounts", []string{"-reverse=261215", jsonInput(`{"unequalAddendaCounts":true}`)}, "cannot be used with SkipAll or UnequalAddendaCounts"},
		{"json file total", []string{"-reverse=261215", jsonInput("null", fileDebit, fileOff)}, "TotalDebitEntryDollarAmountInFile"},
		{"json file total, options", []string{"-reverse=261215", jsonInput(allOptions, fileDebit, fileOff)}, "TotalDebitEntryDollarAmountInFile"},
		{"json batch total", []string{"-reverse=261215", jsonInput("null", batchDebit, `"totalDebit":200000001`)}, "TotalDebitEntryDollarAmount "},
		{"json batch total, options", []string{"-reverse=261215", jsonInput(allOptions, batchDebit, `"totalDebit":200000001`)}, "TotalDebitEntryDollarAmount "},
		{"json entry amount", []string{"-reverse=261215", jsonInput(allOptions, `"amount":200000000`, `"amount":200000001`)}, "TotalDebitEntryDollarAmount "},
		{"IAT", []string{"-reverse=261215", testdataPath("iat-debit.ach")}, ach.ErrReversingIATBatches.Error()},
		{"ADV", []string{"-reverse=261215", testdataPath("adv.ach")}, ach.ErrReversingADVBatches.Error()},
		{"invalid reversal", []string{"-reverse=261215", filepath.Join("..", "..", "test", "ach-enr-read", "enr-read.ach")}, "validating reversal"},
		{"unknown format", []string{"-reverse=261215", "-reformat=xml", mixed}, "unknown format xml"},
		{"mask", []string{"-reverse=261215", "-mask", mixed}, "cannot be combined with -mask"},
		{"diff", []string{"-reverse=261215", "-diff", mixed, mixed}, "cannot be combined with -diff"},
		{"fix", []string{"-reverse=261215", "-fix", mixed}, "cannot be combined with -diff, -fix"},
		{"merge", []string{"-reverse=261215", "-merge", mixed}, "cannot be combined"},
		{"flatten", []string{"-reverse=261215", "-flatten", mixed}, "cannot be combined"},
		{"validate-totals", []string{"-reverse=261215", "-validate-totals", mixed}, "cannot be combined"},
	}
	for _, tc := range failures {
		t.Run(tc.name, func(t *testing.T) {
			out, code := run(t, nil, tc.args...)
			require.Equal(t, 1, code, out)
			require.Contains(t, out, tc.want)
			require.NotContains(t, out, "REVERSAL ", "no reversal may be written on failure")
		})
	}
}
