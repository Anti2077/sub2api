package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOffline(t *testing.T) {
	var b bytes.Buffer
	require.NoError(t, run(strings.NewReader(`{"Group":"Image2专线","Model":"m-img-2-fast","Quality":"default"}
{"Group":"Image2专线","Model":"m-img-2-fast","Quality":"1k"}`), &b))
	d := json.NewDecoder(&b)
	var a, z preview
	require.NoError(t, d.Decode(&a))
	require.NoError(t, d.Decode(&z))
	require.False(t, a.Enabled)
	require.False(t, z.Enabled)
	require.Equal(t, 4, a.Fen)
	require.JSONEq(t, `{"prompt":"{{prompt}}","model":"m-img-2-fast","async":false,"n":1}`, string(a.Draft))
	require.Empty(t, z.Draft)
	require.Zero(t, z.Fen)
	require.Error(t, run(strings.NewReader(`{"url":"https://example.com"}`), &b))
}
