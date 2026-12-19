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

	run := func(t *testing.T, stdin []byte, args ...string) (stdout, stderr string, code int) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), bin, args...)
		cmd.Stdin = bytes.NewReader(stdin)
		var outBuf, errBuf bytes.Buffer
		cmd.Stdout, cmd.Stderr = &outBuf, &errBuf
		if err := cmd.Run(); err != nil {
			var exitErr *exec.ExitError
			require.True(t, errors.As(err, &exitErr), "expected an exited CLI, got %v", err)
			code = exitErr.ExitCode()
		}
		return outBuf.String(), errBuf.String(), code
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
		out, stderr, code := run(t, nil, "-reverse=261215", mixed)
		require.Equal(t, 0, code, stderr)
		require.Empty(t, stderr)
		file, err := ach.NewReader(strings.NewReader(out)).Read()
		require.NoError(t, err)
		checkReversal(t, &file)

		after, err := os.ReadFile(mixed)
		require.NoError(t, err)
		require.Equal(t, input, after, "the input file must not change")
	})

	t.Run("json from stdin", func(t *testing.T) {
		out, stderr, code := run(t, input, "-reverse=261215", "-reformat=json", "-")
		require.Equal(t, 0, code, stderr)
		require.Empty(t, stderr)
		file, err := ach.FileFromJSON([]byte(out))
		require.NoError(t, err)
		checkReversal(t, file)
	})

	t.Run("one-sided totals swap", func(t *testing.T) {
		out, stderr, code := run(t, nil, "-reverse=261215", testdataPath("ppd-debit.ach"))
		require.Equal(t, 0, code, stderr)
		require.Empty(t, stderr)
		file, err := ach.NewReader(strings.NewReader(out)).Read()
		require.NoError(t, err)
		require.Equal(t, ach.CreditsOnly, file.Batches[0].GetHeader().ServiceClassCode)
		require.Equal(t, 0, file.Control.TotalDebitEntryDollarAmountInFile)
		require.Equal(t, 100000000, file.Control.TotalCreditEntryDollarAmountInFile)
	})

	// CIE entries are credits, and a reversal turns them into debits (Nacha R35 allows this)
	t.Run("CIE", func(t *testing.T) {
		cie := filepath.Join("..", "..", "test", "ach-cie-read", "cie-credit.ach")
		out, stderr, code := run(t, nil, "-reverse=261215", cie)
		require.Equal(t, 0, code, stderr)
		require.Empty(t, stderr)
		file, err := ach.NewReader(strings.NewReader(out)).Read()
		require.NoError(t, err)
		require.NoError(t, file.Validate())
		require.Equal(t, ach.DebitsOnly, file.Batches[0].GetHeader().ServiceClassCode)
		require.Equal(t, ach.CheckingDebit, file.Batches[0].GetEntries()[0].TransactionCode)
		require.Equal(t, 100000000, file.Control.TotalDebitEntryDollarAmountInFile)
		require.Equal(t, 0, file.Control.TotalCreditEntryDollarAmountInFile)
	})

	// The file control says $2,000.01 of debits, the entries add up to $2,000.00
	unbalanced := filepath.Join(t.TempDir(), "unbalanced.ach")
	tampered := bytes.Replace(input,
		[]byte("9000001000001000000030069414030000200000000"),
		[]byte("9000001000001000000030069414030000200000001"), 1)
	require.NotEqual(t, input, tampered)
	require.NoError(t, os.WriteFile(unbalanced, tampered, 0600))

	write := func(name string, contents []byte) string {
		t.Helper()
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
		t.Helper()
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
		controlCompany = `"companyIdentification":"121042882","ODFIIdentification":"12104288","batchNumber":1,"lineNumber":6`

		batchDebit = `"totalDebit":200000000`
		fileDebit  = `"totalDebit":200000000,"totalCredit":200000000,"reserved"`
		fileOff    = `"totalDebit":200000001,"totalCredit":200000000,"reserved"`
	)

	t.Run("json with options", func(t *testing.T) {
		out, stderr, code := run(t, nil, "-reverse=261215", jsonInput(`{"bypassOriginValidation":true}`))
		require.Equal(t, 0, code, stderr)
		require.Empty(t, stderr)
		file, err := ach.NewReader(strings.NewReader(out)).Read()
		require.NoError(t, err)
		checkReversal(t, &file)
	})

	t.Run("json without controls", func(t *testing.T) {
		out, stderr, code := run(t, nil, "-reverse=261215", testdataPath("ppd-no-control-blobs-valid.json"))
		require.Equal(t, 0, code, stderr)
		require.Empty(t, stderr)
		require.Contains(t, out, "REVERSAL ")
	})

	t.Run("verbose", func(t *testing.T) {
		out, stderr, code := run(t, nil, "-v", "-reverse=261215", mixed)
		require.Equal(t, 0, code, stderr)
		require.Contains(t, stderr, "cli tool")
		require.True(t, strings.HasPrefix(out, "101 "), "stdout must hold only the file, got %s", out)
		file, err := ach.NewReader(strings.NewReader(out)).Read()
		require.NoError(t, err)
		checkReversal(t, &file)
	})

	t.Run("other commands print to stdout", func(t *testing.T) {
		out, stderr, code := run(t, nil, "-v", mixed)
		require.Equal(t, 0, code)
		require.Empty(t, stderr)
		require.Contains(t, out, "cli tool")
		require.Contains(t, out, "found 1 ACH files")

		out, stderr, code = run(t, nil, "-reformat=xml", mixed)
		require.Equal(t, 1, code)
		require.Empty(t, stderr)
		require.Contains(t, out, "ERROR: unknown format xml")
	})

	// The same two options as for a Nacha file
	t.Run("json control matches only with options", func(t *testing.T) {
		path := jsonInput(`{"unequalServiceClassCode":true,"bypassCompanyIdentificationMatch":true}`,
			`"batchControl":{"id":"","serviceClassCode":200`, `"batchControl":{"id":"","serviceClassCode":220`,
			controlCompany, `"companyIdentification":"999999999","ODFIIdentification":"12104288","batchNumber":1,"lineNumber":6`)
		out, stderr, code := run(t, nil, "-reverse=261215", path)
		require.Equal(t, 0, code, stderr)
		require.Contains(t, out, "REVERSAL ")
	})

	enr := filepath.Join("..", "..", "test", "ach-enr-read", "enr-read.ach")
	enrFile, err := ach.ReadFile(enr)
	require.NoError(t, err)
	enrFile.SetValidation(&ach.ValidateOpts{BypassBatchValidation: true})
	enrContents, err := json.Marshal(enrFile)
	require.NoError(t, err)
	enrJSON := write("enr.json", enrContents)

	lines := bytes.SplitAfter(input, []byte("\n"))
	var withoutControl []byte
	for _, line := range lines {
		if !bytes.HasPrefix(line, []byte("9")) {
			withoutControl = append(withoutControl, line...)
		}
	}
	missingControl := write("missing-control.ach", withoutControl)
	allOptions := `{"allowMissingFileControl":true,"allowInvalidAmounts":true,"bypassOriginValidation":true,"customTraceNumbers":true}`

	// The name of the last entry passes validation with this option, but can't be encoded in a Nacha file.
	// There are enough entries before it that the writer has already written some of them.
	unencodable, err := ach.NewReader(bytes.NewReader(input)).Read()
	require.NoError(t, err)
	for i := 4; i <= 100; i++ {
		entry := *unencodable.Batches[0].GetEntries()[2]
		entry.SetTraceNumber("12104288", i)
		if i == 100 {
			entry.IndividualName = "LAST"
		}
		unencodable.Batches[0].AddEntry(&entry)
	}
	require.NoError(t, unencodable.Batches[0].Create())
	require.NoError(t, unencodable.Create())
	unencodableJSON, err := json.Marshal(&unencodable)
	require.NoError(t, err)
	for _, r := range [][2]string{{`"LAST"`, `"名前"`}, {`"validateOpts":null`, `"validateOpts":{"allowSpecialCharacters":true}`}} {
		require.Contains(t, string(unencodableJSON), r[0])
		unencodableJSON = bytes.Replace(unencodableJSON, []byte(r[0]), []byte(r[1]), 1)
	}

	// withBatch adds the first batch of another file to one without control records, so that no total shows
	// when it's left out. The batch has no header, unless header is true.
	readJSON := func(name string) (contents map[string]any) {
		t.Helper()
		require.NoError(t, json.Unmarshal(testdataBytes(t, name), &contents))
		return contents
	}
	withBatch := func(key, from string, header bool, change func(batch map[string]any)) string {
		t.Helper()
		batch := readJSON(from)[key].([]any)[0].(map[string]any)
		if !header {
			batch["batchHeader"], batch["IATBatchHeader"] = nil, nil
		}
		if change != nil {
			change(batch)
		}
		contents := readJSON("ppd-no-control-blobs-valid.json")
		batches, _ := contents[key].([]any)
		contents[key] = append(batches, batch)
		bs, err := json.Marshal(contents)
		require.NoError(t, err)
		return write("batches.json", bs)
	}

	t.Run("json with two batches", func(t *testing.T) {
		out, stderr, code := run(t, nil, "-reverse=261215", withBatch("batches", "ppd-no-control-blobs-valid.json", true, nil))
		require.Equal(t, 0, code, stderr)
		file, err := ach.NewReader(strings.NewReader(out)).Read()
		require.NoError(t, err)
		require.Len(t, file.Batches, 2)
	})

	t.Run("json batch without header and entries", func(t *testing.T) {
		out, stderr, code := run(t, nil, "-reverse=261215", withBatch("batches", "ppd-no-control-blobs-valid.json", false, func(batch map[string]any) {
			batch["entryDetails"] = []any{nil}
		}))
		require.Equal(t, 0, code, stderr)
		require.Contains(t, out, "REVERSAL ")
	})

	// An IAT batch without entries, next to a batch that can be reversed
	iatEntries := func(entries any) string {
		t.Helper()
		return withBatch("IATBatches", "iat-debit.json", true, func(batch map[string]any) {
			batch["IATEntryDetails"] = entries
		})
	}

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
		{"no file", []string{"-reverse=261215"}, "exactly one ACH file, found 0"},
		{"two files", []string{"-reverse=261215", mixed, mixed}, "exactly one ACH file, found 2"},
		{"missing file", []string{"-reverse=261215", "missing.ach"}, "missing.ach"},
		{"unbalanced input", []string{"-reverse=261215", unbalanced}, "TotalDebitEntryDollarAmountInFile"},
		{"unbalanced input, skip-validation", []string{"-reverse=261215", "-skip-validation", unbalanced}, "cannot be combined with -skip-validation"},
		{"unbalanced input, skipAll", []string{"-reverse=261215", "-validate", write("o.json", []byte(`{"skipAll":true}`)), unbalanced}, "cannot be used with SkipAll"},
		{"unequalAddendaCounts", []string{"-reverse=261215", "-validate", write("o.json", []byte(`{"unequalAddendaCounts":true}`)), mixed}, "cannot be used with SkipAll, UnequalAddendaCounts or BypassBatchValidation"},
		{"unbalanced input, other options", []string{"-reverse=261215", "-validate", write("o.json", []byte(allOptions)), unbalanced}, "TotalDebitEntryDollarAmountInFile"},
		{"missing file control, allowed", []string{"-reverse=261215", "-validate", write("o.json", []byte(allOptions)), missingControl}, "BatchCount"},
		{"json skipAll", []string{"-reverse=261215", jsonInput(`{"skipAll":true}`)}, "cannot be used with SkipAll"},
		{"json skipAll, unbalanced", []string{"-reverse=261215", jsonInput(`{"skipAll":true}`, fileDebit, fileOff)}, "cannot be used with SkipAll"},
		{"json unequalAddendaCounts", []string{"-reverse=261215", jsonInput(`{"unequalAddendaCounts":true}`)}, "cannot be used with SkipAll, UnequalAddendaCounts or BypassBatchValidation"},
		{"json file total", []string{"-reverse=261215", jsonInput("null", fileDebit, fileOff)}, "TotalDebitEntryDollarAmountInFile"},
		{"json file total, options", []string{"-reverse=261215", jsonInput(allOptions, fileDebit, fileOff)}, "TotalDebitEntryDollarAmountInFile"},
		{"json batch total", []string{"-reverse=261215", jsonInput("null", batchDebit, `"totalDebit":200000001`)}, "TotalDebitEntryDollarAmount "},
		{"json batch total, options", []string{"-reverse=261215", jsonInput(allOptions, batchDebit, `"totalDebit":200000001`)}, "TotalDebitEntryDollarAmount "},
		{"json entry amount", []string{"-reverse=261215", jsonInput(allOptions, `"amount":200000000`, `"amount":200000001`)}, "TotalDebitEntryDollarAmount "},
		{"json control serviceClassCode", []string{"-reverse=261215", jsonInput("null", `"batchControl":{"id":"","serviceClassCode":200`, `"batchControl":{"id":"","serviceClassCode":220`)}, "ServiceClassCode header 200 is not equal to control 220"},
		{"json control companyIdentification", []string{"-reverse=261215", jsonInput("null", controlCompany, strings.Replace(controlCompany, "121042882", "999999999", 1))}, "CompanyIdentification header 121042882 is not equal to control 999999999"},
		{"json control ODFIIdentification", []string{"-reverse=261215", jsonInput(allOptions, controlCompany, strings.Replace(controlCompany, `"12104288"`, `"23138010"`, 1))}, "ODFIIdentification header 12104288 is not equal to control 23138010"},
		{"json control batchNumber", []string{"-reverse=261215", jsonInput(allOptions, controlCompany, strings.Replace(controlCompany, `"batchNumber":1`, `"batchNumber":2`, 1))}, "BatchNumber header 1 is not equal to control 2"},
		{"bypassBatchValidation", []string{"-reverse=261215", "-validate", write("o.json", []byte(`{"bypassBatchValidation":true}`)), enr}, "BypassBatchValidation"},
		{"json bypassBatchValidation", []string{"-reverse=261215", enrJSON}, "BypassBatchValidation"},
		{"json batch without header", []string{"-reverse=261215", withBatch("batches", "ppd-no-control-blobs-valid.json", false, nil)}, "batches[1] has entries but no batch header"},
		{"json batch without header key", []string{"-reverse=261215", withBatch("batches", "ppd-no-control-blobs-valid.json", true, func(batch map[string]any) { delete(batch, "batchHeader") })}, "ServiceClassCode"},
		{"json ADV batch without header", []string{"-reverse=261215", withBatch("batches", "adv-valid.json", false, nil)}, "batches[1] has entries but no batch header"},
		{"json IAT batch without header", []string{"-reverse=261215", withBatch("IATBatches", "iat-debit.json", false, nil)}, "iatBatches[0] has entries but no batch header"},
		{"json ADV entries in a PPD batch", []string{"-reverse=261215", withBatch("batches", "ppd-no-control-blobs-valid.json", true, func(batch map[string]any) {
			batch["advEntryDetails"] = readJSON("adv-valid.json")["batches"].([]any)[0].(map[string]any)["advEntryDetails"]
		})}, "batches[1] has ADV entries but isn't an ADV batch"},
		{"json null IAT entry", []string{"-reverse=261215", withBatch("IATBatches", "iat-debit.json", true, func(batch map[string]any) {
			batch["IATEntryDetails"] = append([]any{nil}, batch["IATEntryDetails"].([]any)...)
		})}, ach.ErrReversingIATBatches.Error()},
		{"json IAT batch with only null entries", []string{"-reverse=261215", iatEntries([]any{nil})}, "entries must have Entry Record(s) to be built"},
		{"json IAT batch with no entries", []string{"-reverse=261215", iatEntries([]any{})}, "entries must have Entry Record(s) to be built"},
		{"json name that can't be encoded", []string{"-reverse=261215", write("name.json", unencodableJSON)}, "writing reversal"},
		{"IAT", []string{"-reverse=261215", testdataPath("iat-debit.ach")}, ach.ErrReversingIATBatches.Error()},
		{"ADV", []string{"-reverse=261215", testdataPath("adv.ach")}, ach.ErrReversingADVBatches.Error()},
		{"invalid reversal", []string{"-reverse=261215", enr}, "validating reversal"},
		{"unknown format", []string{"-reverse=261215", "-reformat=xml", mixed}, "unknown format xml"},
		{"mask", []string{"-reverse=261215", "-mask", mixed}, "cannot be combined with -mask"},
		{"diff", []string{"-reverse=261215", "-diff", mixed, mixed}, "cannot be combined with -diff"},
		{"diff, one file", []string{"-reverse=261215", "-diff", mixed}, "cannot be combined with -diff"},
		{"pretty", []string{"-reverse=261215", "-pretty", mixed}, "cannot be combined with -pretty"},
		{"pretty.amounts", []string{"-reverse=261215", "-pretty.amounts", mixed}, "cannot be combined with -pretty"},
		{"missing options file", []string{"-reverse=261215", "-validate=missing.json", mixed}, "reading validate opts failed"},
		{"bad options file", []string{"-reverse=261215", "-validate", write("o.json", []byte("{")), mixed}, "unmarshal of validate opts failed"},
		{"fix", []string{"-reverse=261215", "-fix", mixed}, "cannot be combined with -diff, -fix"},
		{"merge", []string{"-reverse=261215", "-merge", mixed}, "cannot be combined"},
		{"flatten", []string{"-reverse=261215", "-flatten", mixed}, "cannot be combined"},
		{"validate-totals", []string{"-reverse=261215", "-validate-totals", mixed}, "cannot be combined"},
	}
	for _, tc := range failures {
		t.Run(tc.name, func(t *testing.T) {
			out, stderr, code := run(t, nil, tc.args...)
			require.Equal(t, 1, code)
			require.Empty(t, out, "stdout may be redirected to the new file")
			require.Contains(t, stderr, tc.want)
		})
	}
}
