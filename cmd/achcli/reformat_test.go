// Copyright 2026 The Moov Authors
// Use of this source code is governed by an Apache License
// license that can be found in the LICENSE file.

package main

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestReformatMaskCLI(t *testing.T) {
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

	input := filepath.Join("..", "..", "test", "testdata", "ppd-debit.ach")
	for _, flag := range []string{"-mask", "-mask.accounts", "-mask.names", "-mask.corrections"} {
		for _, format := range []string{"ach", "json"} {
			t.Run(flag+" "+format, func(t *testing.T) {
				output, err := exec.CommandContext(t.Context(), bin, flag, "-reformat="+format, input).Output()
				require.Error(t, err)
				require.Equal(t, "ERROR: -reformat cannot be combined with -mask flags\n", string(output))
			})
		}
	}
}

func TestReformatArgsAndFlagsCLI(t *testing.T) {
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

	input := filepath.Join("..", "..", "test", "testdata", "ppd-debit.ach")

	for _, format := range []string{"ach", "json"} {
		t.Run("multiple files "+format, func(t *testing.T) {
			output, err := exec.CommandContext(t.Context(), bin, "-reformat="+format, input, input).Output()
			require.Error(t, err)
			require.Equal(t, "ERROR: -reformat requires exactly one file, found 2\n", string(output))
		})
	}

	for _, flag := range []string{"-merge", "-flatten"} {
		for _, format := range []string{"ach", "json"} {
			t.Run(flag+" "+format, func(t *testing.T) {
				output, err := exec.CommandContext(t.Context(), bin, flag, "-reformat="+format, input).Output()
				require.Error(t, err)
				require.Equal(t, "ERROR: -reformat cannot be combined with -merge or -flatten\n", string(output))
			})
		}
	}
}
