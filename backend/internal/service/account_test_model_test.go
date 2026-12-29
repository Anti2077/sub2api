package service

import (
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/stretchr/testify/require"
)

func TestDescribeAccountTestModelOpenAI(t *testing.T) {
	for _, tc := range []struct {
		name, requested, resolved, kind string
		mapping                         map[string]any
		extra                           map[string]any
	}{
		{name: "empty defaults", resolved: openai.DefaultTestModel, kind: "text"},
		{name: "manual image", requested: " gpt-image-2 ", resolved: "gpt-image-2", kind: "image"},
		{name: "image alias", requested: "paint", resolved: "gpt-image-2.5-flare", kind: "image", mapping: map[string]any{"paint": "  gpt-image-2.5-flare  "}},
		{name: "wildcard alias", requested: "paint-manual", resolved: "gpt-image-2", kind: "image", mapping: map[string]any{"paint-*": "gpt-image-2"}},
		{name: "image public mapped to text", requested: "gpt-image-2", resolved: "text-target", kind: "text", mapping: map[string]any{"gpt-image-2": "text-target"}},
		{name: "passthrough public text", requested: "paint", resolved: "paint", kind: "text", mapping: map[string]any{"paint": "gpt-image-2"}, extra: map[string]any{"openai_passthrough": true}},
		{name: "filtered passthrough public text", requested: "paint", resolved: "paint", kind: "text", mapping: map[string]any{"paint": "gpt-image-2"}, extra: map[string]any{"openai_passthrough": true, "openai_passthrough_model_filter": true}},
		{name: "passthrough public image", requested: "gpt-image-2", resolved: "gpt-image-2", kind: "image", mapping: map[string]any{"gpt-image-2": "text-target"}, extra: map[string]any{"openai_passthrough": true}},
		{name: "blank mapping retains public", requested: "text-public", resolved: "text-public", kind: "text", mapping: map[string]any{"text-public": "  "}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			account := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"model_mapping": tc.mapping}, Extra: tc.extra}
			description, err := DescribeAccountTestModel(account, tc.requested)
			require.NoError(t, err)
			require.Equal(t, tc.resolved, description.ResolvedModelID)
			require.Equal(t, tc.kind, description.TestKind)
			require.Equal(t, tc.kind == "text", description.SupportsCompact)
			require.False(t, description.FixedModel)
			require.Equal(t, resolveOpenAIAccountTestModel(account, tc.requested), description.ResolvedModelID)
		})
	}
}

func TestDescribeAccountTestModelTypeSafeRemainsFixed(t *testing.T) {
	for _, mapping := range []map[string]any{nil, {"jev-latest": "decision-model-preview"}, {"jev-*": "wildcard-native"}} {
		account := &Account{Platform: PlatformTypeSafe, Type: AccountTypeAPIKey, Credentials: map[string]any{"model_mapping": mapping}}
		description, err := DescribeAccountTestModel(account, "ignored-manual-id")
		require.NoError(t, err)
		require.Equal(t, "jev-latest", description.ModelID)
		require.Equal(t, resolveTypeSafeAccountTestModel(account), description.ResolvedModelID)
		require.Equal(t, "typesafe", description.TestKind)
		require.True(t, description.FixedModel)
		require.False(t, description.SupportsCompact)
	}
}

func TestDescribeAccountTestModelUnsupported(t *testing.T) {
	_, err := DescribeAccountTestModel(nil, "model")
	require.Error(t, err)
	_, err = DescribeAccountTestModel(&Account{Platform: PlatformAnthropic}, "model")
	require.Error(t, err)
}
