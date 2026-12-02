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
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/moov-io/ach"
	"github.com/stretchr/testify/require"
)

func TestFileWrite(t *testing.T) {
	dir := t.TempDir()

	path := filepath.Join(dir, time.Now().UTC().Format("200601021504")+".ach")
	write(path)

	s, err := os.Stat(path)
	if err != nil {
		t.Fatal(err.Error())
	}
	if s.Size() <= 0 {
		t.Fatal("expected non-empty file")
	}
}

func TestFileWrite_EntryAddendaCount(t *testing.T) {
	path := filepath.Join(t.TempDir(), "writeACH.ach")
	write(path)

	fd, err := os.Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { fd.Close() })

	file, err := ach.NewReader(fd).Read()
	require.NoError(t, err)
	require.Len(t, file.Batches, 4)
	for i, batch := range file.Batches {
		require.Len(t, batch.GetEntries(), 1250, "batch %d", i)
		require.Equal(t, 2500, batch.GetControl().EntryAddendaCount, "batch %d", i)
	}
}
