//go:build unit

package service

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestAccountTestModelImageDescriptionMatchesWire(t *testing.T) {
	for _, typ := range []string{AccountTypeOAuth, AccountTypeSetupToken, AccountTypeAPIKey} {
		for _, mode := range []string{"mapped", "passthrough", "filtered"} {
			t.Run(typ+"/"+mode, func(t *testing.T) {
				requested := "paint"
				extra := map[string]any{}
				if mode != "mapped" {
					requested = "gpt-image-2"
					extra["openai_passthrough"] = true
					extra["openai_passthrough_model_filter"] = mode == "filtered"
				}
				account := &Account{ID: 71, Platform: PlatformOpenAI, Type: typ, Concurrency: 1, Extra: extra,
					Credentials: map[string]any{"access_token": "local-unused-token", "api_key": "local-unused-key", "base_url": "https://image-upstream.example/v1",
						"model_mapping": map[string]any{"paint": "gpt-image-2", "gpt-image-2": "gpt-image-2.5-flare"}}}
				description, err := DescribeAccountTestModel(account, requested)
				require.NoError(t, err)
				require.Equal(t, "gpt-image-2", description.ResolvedModelID)
				upstream := &httpUpstreamRecorder{resp: newJSONResponse(http.StatusOK, `{"data":[{"b64_json":"aGVsbG8="}]}`)}
				svc := &AccountTestService{httpUpstream: upstream, cfg: &config.Config{}}
				ctx, rec := newTestContext()
				require.NoError(t, svc.testOpenAIAccountConnection(ctx, account, requested, "local fixture", AccountTestModeDefault))
				require.NotNil(t, upstream.lastReq)
				require.Equal(t, description.ResolvedModelID, gjson.GetBytes(upstream.lastBody, "model").String())
				require.Contains(t, rec.Body.String(), `"type":"test_start","model":"`+description.ResolvedModelID+`"`)
			})
		}
	}
}

func TestAccountTestModelTextDescriptionMatchesWire(t *testing.T) {
	for _, typ := range []string{AccountTypeOAuth, AccountTypeSetupToken, AccountTypeAPIKey} {
		for _, mode := range []string{AccountTestModeDefault, AccountTestModeCompact} {
			for _, requested := range []string{"gpt-5-mini", "gpt-5.4"} {
				t.Run(fmt.Sprintf("%s/%s/%s", typ, mode, requested), func(t *testing.T) {
					account := &Account{ID: 72, Platform: PlatformOpenAI, Type: typ, Concurrency: 1,
						Credentials: map[string]any{"access_token": "local-unused-token", "api_key": "local-unused-key", "base_url": "https://text-upstream.example/v1"}}
					description, err := DescribeAccountTestModel(account, requested)
					require.NoError(t, err)
					expected := requested
					if typ != AccountTypeAPIKey {
						expected = "gpt-5.4"
					}
					require.Equal(t, expected, description.ResolvedModelID)
					body := successfulResponsesProbeSSE
					if mode == AccountTestModeCompact {
						body = compactProbeSSESuccessBody
					}
					upstream := &httpUpstreamRecorder{resp: newJSONResponse(http.StatusOK, body)}
					svc := &AccountTestService{accountRepo: &openAIAccountTestRepo{}, httpUpstream: upstream, cfg: &config.Config{}}
					ctx, rec := newTestContext()
					require.NoError(t, svc.testOpenAIAccountConnection(ctx, account, requested, "", mode))
					require.Equal(t, expected, gjson.GetBytes(upstream.lastBody, "model").String())
					require.Contains(t, rec.Body.String(), `"type":"test_start","model":"`+expected+`"`)
				})
			}
		}
	}
}

func TestAccountTestModelShadowDescriptionMatchesWire(t *testing.T) {
	for _, mode := range []string{AccountTestModeDefault, AccountTestModeCompact} {
		t.Run(mode, func(t *testing.T) {
			parentID := int64(81)
			parent := &Account{ID: parentID, Platform: PlatformOpenAI, Type: AccountTypeOAuth,
				Credentials: map[string]any{"access_token": "local-parent-token"}}
			shadow := &Account{ID: 82, Platform: PlatformOpenAI, Type: AccountTypeOAuth, ParentAccountID: &parentID,
				Credentials: map[string]any{"model_mapping": map[string]any{"public-text": "gpt-5-mini"}}}
			repo := &openAIAccountTestRepo{mockAccountRepoForGemini: mockAccountRepoForGemini{accountsByID: map[int64]*Account{parentID: parent, shadow.ID: shadow}}}
			body := successfulResponsesProbeSSE
			if mode == AccountTestModeCompact {
				body = compactProbeSSESuccessBody
			}
			upstream := &httpUpstreamRecorder{resp: newJSONResponse(http.StatusOK, body)}
			svc := &AccountTestService{accountRepo: repo, httpUpstream: upstream, cfg: &config.Config{}}
			description, err := svc.DescribeAccountTestModel(context.Background(), shadow, "public-text")
			require.NoError(t, err)
			require.Equal(t, "public-text", description.ModelID)
			require.Equal(t, "gpt-5.4", description.ResolvedModelID)
			ctx, rec := newTestContext()
			require.NoError(t, svc.testOpenAIAccountConnection(ctx, shadow, "public-text", "", mode))
			require.Equal(t, description.ResolvedModelID, gjson.GetBytes(upstream.lastBody, "model").String())
			require.Equal(t, "Bearer local-parent-token", upstream.lastReq.Header.Get("Authorization"))
			require.Contains(t, rec.Body.String(), `"type":"test_start","model":"gpt-5.4"`)
		})
	}
}

func TestAccountTestModelShadowDescriptionFailsClosed(t *testing.T) {
	parentID := int64(91)
	shadow := &Account{ID: 92, Platform: PlatformOpenAI, Type: AccountTypeOAuth, ParentAccountID: &parentID}
	_, err := DescribeAccountTestModel(shadow, "gpt-5-mini")
	require.Error(t, err)
	_, err = (&AccountTestService{}).DescribeAccountTestModel(context.Background(), shadow, "gpt-5-mini")
	require.Error(t, err)
	for _, parent := range []*Account{nil, {ID: parentID, Platform: PlatformOpenAI, Type: AccountTypeAPIKey}, {ID: parentID, Platform: PlatformOpenAI, Type: AccountTypeOAuth, ParentAccountID: &parentID}} {
		repo := &openAIAccountTestRepo{mockAccountRepoForGemini: mockAccountRepoForGemini{accountsByID: map[int64]*Account{parentID: parent}}}
		_, err = (&AccountTestService{accountRepo: repo}).DescribeAccountTestModel(context.Background(), shadow, "gpt-5-mini")
		require.Error(t, err)
	}
}
