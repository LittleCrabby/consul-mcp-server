// Copyright IBM Corp. 2025, 2026
// SPDX-License-Identifier: BUSL-1.1

package client

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestWriteEnabled(t *testing.T) {
	t.Run("disabled when unset", func(t *testing.T) {
		t.Setenv(ConsulMCPEnableWrite, "")
		os.Unsetenv(ConsulMCPEnableWrite)
		assert.False(t, WriteEnabled())
	})
	for value, want := range map[string]bool{
		"true": true, "TRUE": true, "1": true, " true ": true,
		"false": false, "0": false, "": false, "yes": false, "garbage": false,
	} {
		t.Run("value "+value, func(t *testing.T) {
			t.Setenv(ConsulMCPEnableWrite, value)
			assert.Equal(t, want, WriteEnabled())
		})
	}
}
