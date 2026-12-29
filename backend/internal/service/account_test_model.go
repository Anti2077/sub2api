package service

import (
	"fmt"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/Wei-Shaw/sub2api/internal/pkg/typesafe"
)

// AccountTestModel describes a probe without making an upstream request. The
// public model remains distinct from the resolved outbound model.
type AccountTestModel struct {
	ModelID         string `json:"model_id"`
	ResolvedModelID string `json:"resolved_model_id"`
	TestKind        string `json:"test_kind"`
	FixedModel      bool   `json:"fixed_model"`
	SupportsCompact bool   `json:"supports_compact"`
}

func resolveOpenAIAccountTestModel(account *Account, modelID string) string {
	resolved := strings.TrimSpace(modelID)
	if resolved == "" {
		resolved = openai.DefaultTestModel
	}
	// Both filtered and unfiltered passthrough send the public model unchanged.
	if account != nil && !account.IsOpenAIPassthroughEnabled() {
		if mapped := strings.TrimSpace(account.GetMappedModel(resolved)); mapped != "" {
			resolved = mapped
		}
	}
	return resolved
}

func resolveTypeSafeAccountTestModel(account *Account) string {
	return firstNonEmpty(account.GetMappedModel(typesafe.JevLatestModel), typesafe.JevLatestModel)
}

// DescribeAccountTestModel uses the same resolution as the actual connection
// test, including wildcard mappings and TypeSafe's existing fixed probe.
func DescribeAccountTestModel(account *Account, modelID string) (AccountTestModel, error) {
	if account == nil {
		return AccountTestModel{}, fmt.Errorf("account is required")
	}
	if account.IsTypeSafe() {
		return AccountTestModel{
			ModelID: typesafe.JevLatestModel, ResolvedModelID: resolveTypeSafeAccountTestModel(account),
			TestKind: "typesafe", FixedModel: true,
		}, nil
	}
	if !account.IsOpenAI() {
		return AccountTestModel{}, fmt.Errorf("test model description is unavailable for this platform")
	}
	publicID := strings.TrimSpace(modelID)
	if publicID == "" {
		publicID = openai.DefaultTestModel
	}
	resolved := resolveOpenAIAccountTestModel(account, publicID)
	kind := "text"
	if isOpenAIImageModel(resolved) {
		kind = "image"
	}
	return AccountTestModel{
		ModelID: publicID, ResolvedModelID: resolved, TestKind: kind, SupportsCompact: kind == "text",
	}, nil
}
