// Copyright (c) Microsoft Corporation.
// Licensed under the MIT license.

package sqlcmd

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConnectCommandWithoutServerName(t *testing.T) {
	for _, line := range []string{":connect", ":CONNECT   ", ":connect -- no server"} {
		t.Run(line, func(t *testing.T) {
			s := New(nil, "", InitializeVariables(false))
			cmd, args := s.Cmd.matchCommand(line)
			require.NotNil(t, cmd, "line should match a command")
			var err error
			assert.NotPanics(t, func() { err = cmd.action(s, args, 1) })
			assert.EqualError(t, err, InvalidCommandError("CONNECT", 1).Error())
		})
	}
}
