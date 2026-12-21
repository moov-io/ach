// Copyright 2026 The Moov Authors
// Use of this source code is governed by an Apache License
// license that can be found in the LICENSE file.

package main

import (
	"bytes"
	"flag"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHelpWritesAllOutputToWriter(t *testing.T) {
	output := flag.CommandLine.Output()
	var buf bytes.Buffer
	help(&buf)
	require.Contains(t, buf.String(), "USAGE")
	require.Contains(t, buf.String(), "Compare two files against each other")
	require.Equal(t, output, flag.CommandLine.Output())
}
