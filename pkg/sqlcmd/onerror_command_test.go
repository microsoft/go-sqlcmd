// Copyright (c) Microsoft Corporation.
// Licensed under the MIT license.

package sqlcmd

import (
	"bytes"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOnErrorExitReplacesIgnore(t *testing.T) {
	s := New(nil, "", InitializeVariables(false))
	require.NoError(t, onerrorCommand(s, []string{"ignore"}, 1))
	require.NoError(t, onerrorCommand(s, []string{"exit"}, 2))
	assert.True(t, s.Connect.ExitOnError, "ExitOnError")
	assert.False(t, s.Connect.IgnoreError, "IgnoreError")
}

func TestOnErrorExitStopsScriptAfterIgnore(t *testing.T) {
	s := New(nil, "", InitializeVariables(false))
	buf := &memoryBuffer{buf: new(bytes.Buffer)}
	s.SetOutput(buf)
	lines := []string{":on error ignore", ":on error exit", ":xml", ":setvar reached yes"}
	next := 0
	s.batch.read = func() (string, error) {
		if next == len(lines) {
			return "", io.EOF
		}
		next++
		return lines[next-1], nil
	}
	err := s.Run(false, false)
	assert.Error(t, err, "the invalid :xml command should end the script")
	_, ok := s.vars.Get("reached")
	assert.False(t, ok, "lines after the failing command should not run")
}
