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

package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFileRead(t *testing.T) {
	testFileRead(t)
}

/*//BenchmarkTestFileCreate benchmarks creating an ACH File
func BenchmarkTestFileRead(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		testFileRead(b)
	}
}*/

// FileCreate creates an ACH File
func testFileRead(t testing.TB) {
	main()
}

func TestFileRead_DebitCreditTotals(t *testing.T) {
	// main() writes to os.Stdout and reads *fPath. Restore both after this
	// test. Do not run in parallel with other tests in this package.
	oldPath, oldStdout := *fPath, os.Stdout
	t.Cleanup(func() {
		*fPath = oldPath
		os.Stdout = oldStdout
	})
	*fPath = filepath.Join("..", "..", "test", "testdata", "ppd-debit.ach")

	r, w, err := os.Pipe()
	require.NoError(t, err)
	os.Stdout = w
	main()
	require.NoError(t, w.Close())

	out, err := io.ReadAll(r)
	require.NoError(t, err)

	got := string(out)
	for _, want := range []string{"total amount debit: 100000000 \n", "total amount credit: 0 \n"} {
		if !strings.Contains(got, want) {
			t.Errorf("output %q does not contain %q", got, want)
		}
	}
}
