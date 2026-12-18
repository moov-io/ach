// Copyright 2020 The Moov Authors
// Use of this source code is governed by an Apache License
// license that can be found in the LICENSE file.

package describe

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/moov-io/ach"
	"github.com/moov-io/ach/cmd/achcli/describe/mask"
	"github.com/stretchr/testify/require"
)

func TestDescribeFile(t *testing.T) {
	file, err := ach.ReadFile(filepath.Join("..", "..", "..", "test", "testdata", "ppd-debit.ach"))
	require.NoError(t, err)

	var buf bytes.Buffer
	File(&buf, file, &Opts{
		Options: mask.Options{
			MaskNames:          true,
			MaskAccountNumbers: true,
		},
	})
	if testing.Verbose() {
		os.Stdout.Write(buf.Bytes())
	}
	require.Equal(t, 1218, buf.Len())
	require.Contains(t, buf.String(), "Re****** Ac***** Na**")
}

func TestDescribeIAT(t *testing.T) {
	file, err := ach.ReadFile(filepath.Join("..", "..", "..", "test", "testdata", "iat-debit.ach"))
	require.NoError(t, err)

	var buf bytes.Buffer
	File(&buf, file, &Opts{
		Options: mask.Options{
			MaskAccountNumbers: true,
		},
	})
	if testing.Verbose() {
		os.Stdout.Write(buf.Bytes())
	}
	require.Equal(t, 5262, buf.Len())
	require.Contains(t, buf.String(), "*****6789")
}

func TestDescribeReturn(t *testing.T) {
	file, err := ach.ReadFile(filepath.Join("..", "..", "..", "test", "testdata", "return-WEB.ach"))
	require.NoError(t, err)

	var buf bytes.Buffer
	File(&buf, file, &Opts{
		Options: mask.Options{
			MaskIdentification: true,
		},
	})
	if testing.Verbose() {
		os.Stdout.Write(buf.Bytes())
	}
	require.Equal(t, 2692, buf.Len())
	require.Contains(t, buf.String(), "***********tMGN")
}

func TestDescribeCorrection(t *testing.T) {
	file, err := ach.ReadFile(filepath.Join("..", "..", "..", "test", "testdata", "cor-example.ach"))
	require.NoError(t, err)

	var buf bytes.Buffer
	File(&buf, file, &Opts{
		Options: mask.Options{
			MaskCorrectedData: true,
		},
	})
	if testing.Verbose() {
		os.Stdout.Write(buf.Bytes())
	}
	require.Equal(t, 1401, buf.Len())
	require.Contains(t, buf.String(), "******1614")
}

func TestFormatAmount(t *testing.T) {
	require.Equal(t, "12345", formatAmount(false, 12345))
	require.Equal(t, "123.45", formatAmount(true, 12345))
	require.Equal(t, "1,234,567.89", formatAmount(true, 123456789))
}

func TestDescribeFileControlTotals(t *testing.T) {
	for _, pretty := range []bool{false, true} {
		file := ach.NewFile()
		file.Control.BatchCount = 1
		file.Control.BlockCount = 1
		file.Control.EntryAddendaCount = 2
		file.Control.TotalDebitEntryDollarAmountInFile = 12345
		file.Control.TotalCreditEntryDollarAmountInFile = 67890

		var buf bytes.Buffer
		File(&buf, file, &Opts{PrettyAmounts: pretty})

		lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
		require.GreaterOrEqual(t, len(lines), 2)
		require.Equal(t, []string{"BatchCount", "BlockCount", "EntryAddendaCount", "TotalDebitAmount", "TotalCreditAmount"},
			strings.Fields(lines[len(lines)-2]))

		fields := strings.Fields(lines[len(lines)-1])
		require.Len(t, fields, 5)
		require.Equal(t, formatAmount(pretty, 12345), fields[3], "TotalDebitAmount (pretty=%v)", pretty)
		require.Equal(t, formatAmount(pretty, 67890), fields[4], "TotalCreditAmount (pretty=%v)", pretty)
	}
}

func describeFixture(t *testing.T, name string, opts *Opts) string {
	t.Helper()

	file, err := ach.ReadFile(filepath.Join("..", "..", "..", "test", "testdata", name))
	require.NoError(t, err)

	var buf bytes.Buffer
	File(&buf, file, opts)
	return buf.String()
}

func rowAfter(t *testing.T, output, header string) []string {
	t.Helper()

	lines := strings.Split(output, "\n")
	for i := range lines {
		if strings.Join(strings.Fields(lines[i]), " ") == header {
			require.Less(t, i+1, len(lines))
			return strings.Fields(lines[i+1])
		}
	}
	require.Failf(t, "header not found", "%q in:\n%s", header, output)
	return nil
}

func TestDescribeCodeFormatter(t *testing.T) {
	tests := []struct {
		name    string
		fixture string
		want    []string
	}{
		{"return codes", "return-WEB.ach", []string{"<b>R01</b>", "<b>R03</b>"}},
		{"change code", "cor-example.ach", []string{"<b>C01</b>"}},
		{"IAT change code", "iat-addenda98.ach", []string{"<b>C01</b>"}},
		{"IAT return code", "iat-addenda99.ach", []string{"<b>R01</b>"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			out := describeFixture(t, tc.fixture, &Opts{
				CodeFormatter: func(code string) string { return "<b>" + code + "</b>" },
			})

			for _, want := range tc.want {
				require.Contains(t, out, want)
			}
			require.Equal(t, len(tc.want), strings.Count(out, "<b>"))
		})
	}
}

func TestDescribeCodeFormatter_Unset(t *testing.T) {
	for _, fixture := range []string{"return-WEB.ach", "cor-example.ach", "iat-addenda98.ach", "iat-addenda99.ach"} {
		t.Run(fixture, func(t *testing.T) {
			identity := &Opts{CodeFormatter: func(code string) string { return code }}

			require.Equal(t, describeFixture(t, fixture, identity), describeFixture(t, fixture, nil))
			require.Equal(t, describeFixture(t, fixture, &Opts{}), describeFixture(t, fixture, nil))
		})
	}
}

func refusedNOC() *ach.Addenda98Refused {
	refused := ach.NewAddenda98Refused()
	refused.RefusedChangeCode = "C62"
	refused.OriginalTrace = "059999990000003"
	refused.OriginalDFI = "05999999"
	refused.CorrectedData = "68-6547"
	refused.ChangeCode = "C01"
	refused.TraceSequenceNumber = "0000002"
	refused.TraceNumber = "059999990000001"
	return refused
}

func describeRefused(t *testing.T, opts *Opts) string {
	t.Helper()

	file, err := ach.ReadFile(filepath.Join("..", "..", "..", "test", "testdata", "cor-example.ach"))
	require.NoError(t, err)

	entry := file.Batches[0].GetEntries()[0]
	entry.Addenda98 = nil
	entry.Addenda98Refused = refusedNOC()

	var buf bytes.Buffer
	File(&buf, file, opts)
	return buf.String()
}

const refusedHeader = "RefusedChangeCode OriginalTrace OriginalDFI CorrectedData ChangeCode TraceSequenceNumber TraceNumber"

func TestDescribeRefusedNOC(t *testing.T) {
	out := describeRefused(t, nil)

	require.Contains(t, out, "Addenda98Refused")
	require.Equal(t, []string{"C62", "059999990000003", "05999999", "68-6547", "C01", "0000002", "059999990000001"},
		rowAfter(t, out, refusedHeader))
	require.NotContains(t, out, "Addenda98\n")
}

func TestDescribeRefusedNOC_Options(t *testing.T) {
	out := describeRefused(t, &Opts{
		Options:       mask.Options{MaskCorrectedData: true},
		CodeFormatter: func(code string) string { return "<" + code + ">" },
	})

	row := rowAfter(t, out, refusedHeader)
	require.Equal(t, []string{"<C62>", "059999990000003", "05999999", "***6547", "<C01>", "0000002", "059999990000001"}, row)
}

func TestDescribeRefusedNOC_Absent(t *testing.T) {
	require.NotContains(t, describeFixture(t, "cor-example.ach", nil), "Addenda98Refused")
}

func TestDescribeADV(t *testing.T) {
	file, err := ach.ReadFile(filepath.Join("..", "..", "..", "test", "testdata", "adv.ach"))
	require.NoError(t, err)

	var buf bytes.Buffer
	File(&buf, file, &Opts{
		Options: mask.Options{
			MaskNames:          true,
			MaskAccountNumbers: true,
		},
	})
	if testing.Verbose() {
		os.Stdout.Write(buf.Bytes())
	}
	out := buf.String()

	// ADVEntryDetail records, with account numbers and names masked
	require.Contains(t, out, "*******8-99")
	require.NotContains(t, out, "744-5678-99")
	require.Contains(t, out, "Na**")
	require.NotRegexp(t, `250000\s+Name\s`, out)

	// ADVBatchControl and ADVFileControl totals
	require.Regexp(t, `280 \(Accounting Advice\)\s+000002\s+0046276020\s+250000\s+50000\s+Company Name, Inc\s+12104288\s+0000001`, out)
	require.Regexp(t, `000001\s+000001\s+00000002\s+250000\s+50000`, out)
}

func TestDescribeBatchControlServiceClassCode(t *testing.T) {
	t.Run("regular batch", func(t *testing.T) {
		file, err := ach.ReadFile(filepath.Join("..", "..", "..", "test", "testdata", "ppd-debit.ach"))
		require.NoError(t, err)

		file.Batches[0].GetHeader().ServiceClassCode = ach.MixedDebitsAndCredits
		file.Batches[0].GetControl().ServiceClassCode = ach.DebitsOnly

		var buf bytes.Buffer
		File(&buf, file, nil)
		out := buf.String()

		require.Contains(t, out, "200 (Mixed Debits/Credits)")
		require.Contains(t, out, "225 (Debits  Only)")
		require.NotContains(t, out, "225 (Mixed Debits/Credits)")
	})

	t.Run("IAT batch", func(t *testing.T) {
		file, err := ach.ReadFile(filepath.Join("..", "..", "..", "test", "testdata", "iat-debit.ach"))
		require.NoError(t, err)

		file.IATBatches[0].Header.ServiceClassCode = ach.MixedDebitsAndCredits
		file.IATBatches[0].Control.ServiceClassCode = ach.DebitsOnly

		var buf bytes.Buffer
		File(&buf, file, nil)
		out := buf.String()

		require.Contains(t, out, "200 (Mixed Debits/Credits)")
		require.Contains(t, out, "225 (Debits  Only)")
		require.NotContains(t, out, "225 (Mixed Debits/Credits)")
	})
}
