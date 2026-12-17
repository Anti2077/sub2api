//go:build unit

package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestImageGatewayChain(t *testing.T) {
	for _, model := range []string{"gpt-image-2", "gpt-image-2.5", "gpt-image-2.6"} {
		t.Run(model, func(t *testing.T) {
			alias := model
			if model != "gpt-image-2" {
				alias += "-flare"
			}
			for _, mode := range []string{"driver-rejected", "driver-supported", "passthrough", "native"} {
				t.Run(mode, func(t *testing.T) {
					t.Setenv("SUB2API_IMAGES_MAIN_MODEL", "")
					account := newOpenAIImagesAPIKeyAccount()
					account.Credentials["model_mapping"] = map[string]any{model: alias}
					account.Extra = map[string]any{"openai_passthrough": mode == "passthrough"}
					require.True(t, account.SupportsOpenAIEndpointCapability(OpenAIEndpointCapabilityResponses))
					require.True(t, account.IsModelSupported(model))
					status := 200
					reply := `{"id":"resp_fixture","object":"response","status":"completed","output":[{"id":"ig_fixture","type":"image_generation_call","status":"completed","result":"aW1hZ2U="}],"usage":{"input_tokens":3,"output_tokens":4}}`
					if mode == "driver-rejected" {
						status = 404
						reply = `{"error":{"type":"model_not_found","message":"Model \"gpt-5.6-luna\" is not supported by any configured account in this group"}}`
					}
					if mode == "driver-supported" {
						t.Setenv("SUB2API_IMAGES_MAIN_MODEL", "fixture-driver")
					}
					upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: status, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(reply))}}
					svc := newOpenAIImagesTestService(upstream)
					body := []byte(fmt.Sprintf(`{"model":%q,"input":"draw a cup"}`, model))
					ctx, rec := newOpenAIImagesTestContext(t, body)
					ctx.Request.URL.Path = "/v1/responses"
					SetOpenAIClientTransport(ctx, OpenAIClientTransportHTTP)
					if mode == "native" {
						upstream.resp = openAIImagesJSONResponse()
						body = []byte(fmt.Sprintf(`{"model":%q,"prompt":"draw a cup","response_format":"b64_json"}`, model))
						ctx.Request.URL.Path = openAIImagesGenerationsEndpoint
						parsed, err := svc.ParseOpenAIImagesRequest(ctx, body)
						require.NoError(t, err)
						result, err := svc.ForwardImages(context.Background(), ctx, account, body, parsed, "")
						require.NoError(t, err)
						require.True(t, result.ImageEndpoint)
						require.Equal(t, 1, result.ImageCount)
						require.Equal(t, alias, gjson.GetBytes(upstream.lastBody, "model").String())
						require.Equal(t, openAIImagesGenerationsEndpoint, upstream.lastReq.URL.Path)
						require.Len(t, upstream.requests, 1)
						return
					}
					result, err := svc.Forward(context.Background(), ctx, account, body)
					require.Len(t, upstream.requests, 1)
					sent := gjson.ParseBytes(upstream.lastBody)
					t.Logf("path=%s model=%s tool_model=%s upstream=%d client=%d code=%s", upstream.lastReq.URL.Path, sent.Get("model"), sent.Get("tools.0.model"), status, rec.Code, gjson.GetBytes(rec.Body.Bytes(), "error.code"))
					require.Equal(t, "/v1/responses", upstream.lastReq.URL.Path)
					if mode == "passthrough" {
						require.Equal(t, model, sent.Get("model").String())
						require.False(t, sent.Get("tools").Exists())
					} else {
						require.Equal(t, openAIImagesResponsesMainModelValue(), sent.Get("model").String())
						require.Equal(t, "image_generation", sent.Get("tools.0.type").String())
						require.Equal(t, alias, sent.Get("tools.0.model").String())
					}
					if status == 404 {
						require.Error(t, err)
						require.Nil(t, result)
						require.Equal(t, "image_generation_driver_unavailable", gjson.GetBytes(rec.Body.Bytes(), "error.code").String())
						return
					}
					require.NoError(t, err)
					require.Equal(t, 1, result.ImageCount)
					require.Equal(t, "image_generation_call", gjson.GetBytes(rec.Body.Bytes(), "output.0.type").String())
					require.Equal(t, "aW1hZ2U=", gjson.GetBytes(rec.Body.Bytes(), "output.0.result").String())
				})
			}
		})
	}
}

func TestImageGatewayDriverCooldown(t *testing.T) {
	t.Setenv("SUB2API_IMAGES_MAIN_MODEL", "")
	for _, model := range []string{"gpt-image-2.6", "gpt-5.6-luna"} {
		t.Run(model, func(t *testing.T) {
			body := []byte(fmt.Sprintf(`{"model":%q,"input":"a cup"}`, model))
			ctx, rec := newOpenAIImagesTestContext(t, body)
			ctx.Request.URL.Path = "/v1/responses"
			SetOpenAIClientTransport(ctx, OpenAIClientTransportHTTP)
			reply := `{"error":{"type":"model_not_found","message":"Model \"gpt-5.6-luna\" is not supported by any configured account in this group"}}`
			upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: 404, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(reply))}}
			repo := &modelNotFoundAccountRepoStub{}
			svc := newOpenAIImagesTestService(upstream)
			svc.rateLimitService = &RateLimitService{accountRepo: repo}
			account := newOpenAIImagesAPIKeyAccount()
			result, err := svc.Forward(context.Background(), ctx, account, body)
			var failure *UpstreamFailoverError
			require.ErrorAs(t, err, &failure)
			require.Nil(t, result)
			require.False(t, failure.RetryableOnSameAccount)
			require.Len(t, upstream.requests, 1)
			require.Empty(t, rec.Body.String())
			require.Len(t, repo.modelRateLimitCalls, 1)
			require.Equal(t, "gpt-5.6-luna", repo.modelRateLimitCalls[0].scope)
			require.Zero(t, repo.tempCalls)
			require.Equal(t, model == "gpt-image-2.6", failure.Reason == ImageDriverUnavailableReason)
		})
	}
}

func TestImageGatewayEditValueTypes(t *testing.T) {
	for _, value := range []string{`{"image_url":42}`, `{"image_url":true}`, `{"url":["a"]}`, `{"image_url":{"url":"a"}}`} {
		body := []byte(`{"model":"gpt-image-2","prompt":"edit","image":` + value + `}`)
		ctx, _ := newOpenAIImagesTestContext(t, body)
		ctx.Request.URL.Path = openAIImagesEditsEndpoint
		_, err := newOpenAIImagesTestService(nil).ParseOpenAIImagesRequest(ctx, body)
		require.Error(t, err, value)
	}
}

func TestImageGatewayNativeEdit(t *testing.T) {
	for _, value := range []string{`"https://source.example/ref.png"`, `"aW1hZ2U="`, `"data:image/png;base64,aW1hZ2U="`, `{"image_url":"https://source.example/ref.png"}`} {
		body := []byte(`{"model":"gpt-image-2.6","prompt":"edit","image":` + value + `}`)
		ctx, _ := newOpenAIImagesTestContext(t, body)
		ctx.Request.URL.Path = openAIImagesEditsEndpoint
		account := newOpenAIImagesAPIKeyAccount()
		account.Credentials["model_mapping"] = map[string]any{"gpt-image-2.6": "gpt-image-2.6-flare"}
		upstream := &httpUpstreamRecorder{resp: openAIImagesJSONResponse()}
		svc := newOpenAIImagesTestService(upstream)
		parsed, err := svc.ParseOpenAIImagesRequest(ctx, body)
		require.NoError(t, err)
		result, err := svc.ForwardImages(context.Background(), ctx, account, body, parsed, "")
		require.NoError(t, err)
		require.Equal(t, 1, result.ImageCount)
		require.Equal(t, openAIImagesEditsEndpoint, upstream.lastReq.URL.Path)
		require.JSONEq(t, value, gjson.GetBytes(upstream.lastBody, "image").Raw)
		require.Equal(t, "gpt-image-2.6-flare", gjson.GetBytes(upstream.lastBody, "model").Str)
	}
}

func TestImageGatewayMultipartEditErrors(t *testing.T) {
	body, contentType, image := buildImagesEditMultipartBody(t, 512)
	for _, status := range []int{400, 502} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			ctx, rec := newOpenAIImagesTestContext(t, body)
			ctx.Request.Header.Set("Content-Type", contentType)
			ctx.Request.URL.Path = openAIImagesEditsEndpoint
			account := newOpenAIImagesAPIKeyAccount()
			account.Credentials["model_mapping"] = map[string]any{"gpt-image-2": "gpt-image-2.6-flare"}
			reply := `{"error":{"message":"Upstream request failed"}}`
			if status == 400 {
				reply = `{"error":{"type":"invalid_request_error","message":"image must be a URL or base64 string"}}`
			}
			upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(reply))}}
			svc := newOpenAIImagesTestService(upstream)
			parsed, err := svc.ParseOpenAIImagesRequest(ctx, body)
			require.NoError(t, err)
			result, err := svc.ForwardImages(context.Background(), ctx, account, body, parsed, "")
			require.Error(t, err)
			require.Nil(t, result)
			require.Len(t, upstream.requests, 1)
			forwarded, parseErr := parseImagesEditMultipart(t, upstream.lastBody, upstream.lastReq.Header.Get("Content-Type"))
			require.NoError(t, parseErr)
			require.Equal(t, "gpt-image-2.6-flare", forwarded.Model)
			require.Len(t, forwarded.Uploads, 1)
			require.Equal(t, image, forwarded.Uploads[0].Data)
			if status == 400 {
				require.Equal(t, 400, rec.Code)
				require.Contains(t, rec.Body.String(), "image must be a URL or base64 string")
				return
			}
			var failure *UpstreamFailoverError
			require.ErrorAs(t, err, &failure)
			require.Equal(t, 502, failure.StatusCode)
			require.False(t, failure.RetryableOnSameAccount)
			require.JSONEq(t, reply, string(failure.ResponseBody))
			require.Empty(t, rec.Body.String())
		})
	}
}

func TestImageGatewayDuplicateCharge(t *testing.T) {
	logs := &openAIRecordUsageLogRepoStub{inserted: true}
	bills := &openAIRecordUsageBillingRepoStub{result: &UsageBillingApplyResult{Applied: true}}
	users := &openAIRecordUsageUserRepoStub{}
	svc := newOpenAIRecordUsageServiceWithBillingRepoForTest(logs, bills, users, &openAIRecordUsageSubRepoStub{}, nil)
	input := &OpenAIRecordUsageInput{Result: &OpenAIForwardResult{RequestID: "req_image_same", Model: "gpt-image-2.6", ImageCount: 1, ImageSize: "1K", ImageEndpoint: true, Usage: OpenAIUsage{InputTokens: 30, OutputTokens: 90}},
		APIKey: &APIKey{ID: 12, GroupID: i64p(9), Group: &Group{ID: 9, RateMultiplier: 1, AllowImageGeneration: true, ImageCountBilling: true, ImagePrice1K: f64p(.20)}}, User: &User{ID: 3}, Account: &Account{ID: 4}}
	require.NoError(t, svc.RecordUsage(context.Background(), input))
	require.NotNil(t, bills.lastCmd)
	require.InDelta(t, .20, bills.lastCmd.BalanceCost, 1e-9)
	require.Equal(t, "req_image_same", bills.lastCmd.RequestID)
	original := bills.lastCmd.RequestFingerprint
	bills.result = &UsageBillingApplyResult{Applied: false}
	logs.inserted = false
	require.NoError(t, svc.RecordUsage(context.Background(), input))
	require.Equal(t, 2, bills.calls)
	require.Equal(t, "req_image_same", bills.lastCmd.RequestID)
	require.Equal(t, original, bills.lastCmd.RequestFingerprint)
	require.Zero(t, users.deductCalls)
}

func TestImageGatewaySelectionSummary(t *testing.T) {
	for _, mode := range openAIImageSizeSchedulerModes {
		t.Run(mode.name, func(t *testing.T) {
			account := newOpenAIImageSizeTestAccount(5100, 1, "1K")
			account.Credentials = map[string]any{"model_mapping": map[string]any{"gpt-image-2": "gpt-image-2"}}
			svc := newOpenAIImageSizeSchedulerTestService(mode, []Account{account}, nil, schedulerTestConcurrencyCache{})
			selection, _, err := svc.SelectAccountWithSchedulerForImages(context.Background(), i64p(9), "", "gpt-image-unlisted", nil, OpenAIImagesCapabilityNative)
			require.Error(t, err)
			require.Nil(t, selection)
			summary := OpenAISelectionSummary(err)
			t.Logf("summary=%q", summary)
			require.NotContains(t, summary, "gpt-image-unlisted")
			if mode.loadBatch {
				require.Equal(t, "pool=1, filtered: model_not_supported=1", summary)
			} else {
				require.Equal(t, "pool=1, filtered: ineligible=1", summary)
			}
		})
	}
}
