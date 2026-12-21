// Copyright 2026 The Moov Authors
// Use of this source code is governed by an Apache License
// license that can be found in the LICENSE file.

package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSummaryRequested(t *testing.T) {
	cases := []struct {
		args []string
		want bool
	}{
		{args: []string{"-summary"}, want: true},
		{args: []string{"--summary"}, want: true},
		{args: []string{"-h", "-summary"}, want: true},
		{args: []string{"-summary=false"}, want: false},
		{args: []string{"-h", "-summary=false"}, want: false},
		{args: []string{"-summary=bad"}, want: true},
		{args: []string{"-summary=bad", "-summary=false"}, want: true},
		{args: []string{"-reverse", "-summary=bad", "-h"}, want: false},
		{args: []string{"-validate", "-summary", "-h"}, want: false},
		{args: []string{"--", "-summary"}, want: false},
	}
	for _, tc := range cases {
		require.Equal(t, tc.want, summaryRequested(tc.args), "%v", tc.args)
	}
}
