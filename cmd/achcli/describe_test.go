// Copyright 2026 The Moov Authors
// Use of this source code is governed by an Apache License
// license that can be found in the LICENSE file.

package main

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDumpFilesFlattenWithNilFile(t *testing.T) {
	origFlatten := *flagFlatten
	origMerge := *flagMerge
	t.Cleanup(func() {
		*flagFlatten = origFlatten
		*flagMerge = origMerge
	})

	*flagFlatten = true
	*flagMerge = false

	missing := filepath.Join(t.TempDir(), "does-not-exist.ach")
	valid := filepath.Join("..", "..", "test", "testdata", "ppd-debit.ach")

	require.NoError(t, dumpFiles([]string{missing, valid}, nil))
}

func TestDumpFilesMergeWithNilFile(t *testing.T) {
	origFlatten := *flagFlatten
	origMerge := *flagMerge
	t.Cleanup(func() {
		*flagFlatten = origFlatten
		*flagMerge = origMerge
	})

	*flagFlatten = false
	*flagMerge = true

	missing := filepath.Join(t.TempDir(), "does-not-exist.ach")
	valid := filepath.Join("..", "..", "test", "testdata", "ppd-debit.ach")

	t.Run("first file missing", func(t *testing.T) {
		require.NoError(t, dumpFiles([]string{missing, valid}, nil))
	})
	t.Run("second file missing", func(t *testing.T) {
		require.NoError(t, dumpFiles([]string{valid, missing}, nil))
	})
	t.Run("all files missing", func(t *testing.T) {
		require.NoError(t, dumpFiles([]string{missing}, nil))
	})
}
