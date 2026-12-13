//go:build unit

package routes

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	servermiddleware "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type aggregateDispatchGroups struct {
	service.GroupRepository
	groups map[int64]*service.Group
}

func (r *aggregateDispatchGroups) GetByID(_ context.Context, id int64) (*service.Group, error) {
	return r.groups[id], nil
}
func (r *aggregateDispatchGroups) GetByIDLite(ctx context.Context, id int64) (*service.Group, error) {
	return r.GetByID(ctx, id)
}

type aggregateDispatchKeys struct {
	service.APIKeyRepository
	key *service.APIKey
}

func (r *aggregateDispatchKeys) GetByKeyForAuth(_ context.Context, key string) (*service.APIKey, error) {
	if key != r.key.Key {
		return nil, service.ErrAPIKeyNotFound
	}
	copy := *r.key
	return &copy, nil
}
func (*aggregateDispatchKeys) UpdateLastUsed(context.Context, int64, time.Time) error { return nil }

// Return the upstream wire format requested by each real bridge. Native
// non-streaming Messages expects JSON; compatibility bridges request SSE.
type aggregateDispatchUpstream struct{ compositeDispatchUpstream }

func (u *aggregateDispatchUpstream) Do(req *http.Request, _ string, id int64, _ int) (*http.Response, error) {
	return u.forward(req, id), nil
}
func (u *aggregateDispatchUpstream) DoWithTLS(req *http.Request, _ string, id int64, _ int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	return u.forward(req, id), nil
}
func (u *aggregateDispatchUpstream) forward(req *http.Request, id int64) *http.Response {
	body, _ := io.ReadAll(req.Body)
	req.Body = io.NopCloser(strings.NewReader(string(body)))
	u.record(req, id)
	stream := gjson.GetBytes(body, "stream").Bool()
	if strings.HasSuffix(req.URL.Path, "/chat/completions") {
		if !stream {
			return u.respond(req)
		}
		return compositeDispatchResponse("text/event-stream", "data: "+`{"id":"cc-test","object":"chat.completion.chunk","model":"deepseek-chat","choices":[{"index":0,"delta":{"role":"assistant","content":"ok"},"finish_reason":null}]}`+"\n\n"+"data: "+`{"id":"cc-test","object":"chat.completion.chunk","model":"deepseek-chat","choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`+"\n\ndata: [DONE]\n\n")
	}
	if !stream {
		return compositeDispatchResponse("application/json", `{"id":"msg-test","type":"message","role":"assistant","model":"claude-upstream","content":[{"type":"text","text":"ok"}],"stop_reason":"end_turn","usage":{"input_tokens":1,"output_tokens":1}}`)
	}
	events := [][2]string{
		{"message_start", `{"type":"message_start","message":{"id":"msg-test","type":"message","role":"assistant","model":"claude-upstream","content":[],"stop_reason":null,"usage":{"input_tokens":1,"output_tokens":0}}}`},
		{"content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`},
		{"content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"ok"}}`},
		{"content_block_stop", `{"type":"content_block_stop","index":0}`},
		{"message_delta", `{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":1}}`},
		{"message_stop", `{"type":"message_stop"}`},
	}
	var out strings.Builder
	for _, event := range events {
		fmt.Fprintf(&out, "event: %s\ndata: %s\n\n", event[0], event[1])
	}
	return compositeDispatchResponse("text/event-stream", out.String())
}

// Exercise production route registration, key authentication, fresh group and
// catalog resolution, handler dispatch, account selection and protocol bridges.
// Only persistence and the upstream transport are faked; no paid requests run.
func TestAggregateKeyRoutesOneCredentialAcrossProtocols(t *testing.T) {
	gin.SetMode(gin.TestMode)
	deepseekID, claudeID := int64(4201), int64(4202)
	groupRepo := &aggregateDispatchGroups{groups: map[int64]*service.Group{
		deepseekID: {ID: deepseekID, Platform: service.PlatformDeepseek, Status: service.StatusActive, RateMultiplier: 1},
		claudeID:   {ID: claudeID, Platform: service.PlatformAnthropic, Status: service.StatusActive, RateMultiplier: 2},
	}}
	key := &service.APIKey{ID: 4203, UserID: 4204, Key: "sk-aggregate-test-only", Status: service.StatusActive, GroupID: &deepseekID, GroupIDs: []int64{deepseekID, claudeID}, Group: groupRepo.groups[deepseekID], User: &service.User{ID: 4204, Status: service.StatusActive, Concurrency: 2}}
	repo := &compositeDispatchAccountRepo{accounts: []service.Account{
		{ID: 4211, Name: "deepseek", Platform: service.PlatformDeepseek, Type: service.AccountTypeAPIKey, Status: service.StatusActive, Schedulable: true, Concurrency: 4, Credentials: map[string]any{"api_key": "test-only", "base_url": "https://deepseek-aggregate.test/v1", "model_mapping": map[string]any{"deepseek-flash": "deepseek-chat"}}, GroupIDs: []int64{deepseekID}, AccountGroups: []service.AccountGroup{{AccountID: 4211, GroupID: deepseekID, Priority: 1}}},
		{ID: 4212, Name: "claude", Platform: service.PlatformAnthropic, Type: service.AccountTypeAPIKey, Status: service.StatusActive, Schedulable: true, Concurrency: 4, Credentials: map[string]any{"api_key": "test-only", "base_url": "https://claude-aggregate.test", "model_mapping": map[string]any{"claude-test": "claude-upstream"}}, GroupIDs: []int64{claudeID}, AccountGroups: []service.AccountGroup{{AccountID: 4212, GroupID: claudeID, Priority: 1}}},
	}}
	upstream := &aggregateDispatchUpstream{}
	cfg := &config.Config{RunMode: config.RunModeSimple}
	cfg.Gateway.MaxBodySize = 1024 * 1024
	cfg.Gateway.TextMaxBodySize = 1024 * 1024
	cfg.Gateway.MaxAccountSwitches = 3
	cfg.Security.URLAllowlist.AllowInsecureHTTP = true

	keyService := service.NewAPIKeyService(&aggregateDispatchKeys{key: key}, nil, groupRepo, nil, nil, nil, cfg)
	billingService := service.NewBillingService(cfg, nil)
	billingCache := service.NewBillingCacheService(nil, nil, nil, nil, nil, nil, cfg, nil)
	concurrencyService := service.NewConcurrencyService(&compositeDispatchConcurrencyCache{})
	deferred := &service.DeferredService{}

	genericGateway := service.NewGatewayService(
		repo, groupRepo, nil, nil, nil, nil, nil, nil, cfg, nil,
		concurrencyService, billingService, nil, billingCache, nil,
		upstream, deferred, nil, nil, nil, nil, nil, nil, nil, nil,
		nil, nil, nil,
	)
	openAIGateway := service.NewOpenAIGatewayService(
		repo, nil, nil, nil, nil, nil, nil, cfg, nil, nil,
		billingService, nil, billingCache, upstream, deferred,
		nil, nil, nil, nil, nil, nil, nil,
	)

	handlers := &handler.Handlers{
		Gateway: handler.NewGatewayHandler(
			genericGateway, nil, nil, nil, nil,
			concurrencyService, billingCache, nil, nil, nil, nil, nil, nil,
			cfg, nil,
		),
		OpenAIGateway: handler.NewOpenAIGatewayHandler(
			openAIGateway, concurrencyService, billingCache, keyService,
			nil, nil, nil, nil, cfg,
		),
		AsyncImage: handler.NewAsyncImageHandler(nil, nil),
	}

	router := gin.New()
	RegisterGatewayRoutes(router, handlers, servermiddleware.NewAPIKeyAuthMiddleware(keyService, nil, cfg), keyService, nil, nil, nil, nil, cfg)
	for _, model := range []string{"deepseek-flash", "claude-test"} {
		for _, endpoint := range []string{"chat/completions", "responses", "messages"} {
			for _, stream := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%s/stream=%t", model, endpoint, stream), func(t *testing.T) {
					body := `{"model":"` + model + `","messages":[{"role":"user","content":"hi"}],"max_tokens":32,"stream":false}`
					if endpoint == "responses" {
						body = `{"model":"` + model + `","input":"hi","max_output_tokens":32,"stream":false}`
					}
					body = strings.Replace(body, `"stream":false`, fmt.Sprintf(`"stream":%t`, stream), 1)
					before := len(upstream.snapshot())
					req := httptest.NewRequest(http.MethodPost, "/v1/"+endpoint, strings.NewReader(body))
					req.Header.Set("Content-Type", "application/json")
					req.Header.Set("Authorization", "Bearer "+key.Key)
					w := httptest.NewRecorder()
					router.ServeHTTP(w, req)
					require.Equal(t, http.StatusOK, w.Code, w.Body.String())
					captured := upstream.snapshot()[before:]
					require.Len(t, captured, 1, "one source request per successful call")
					if model == "deepseek-flash" {
						require.Equal(t, int64(4211), captured[0].accountID)
						require.Equal(t, "/v1/chat/completions", captured[0].path)
						require.Equal(t, "deepseek-chat", captured[0].model)
					} else {
						require.Equal(t, int64(4212), captured[0].accountID)
						require.Equal(t, "/v1/messages", captured[0].path)
						require.Equal(t, "claude-upstream", captured[0].model)
					}
					require.Contains(t, w.Body.String(), "ok")
					if stream {
						require.Contains(t, w.Header().Get("Content-Type"), "text/event-stream")
						return
					}
					switch endpoint {
					case "chat/completions":
						require.Equal(t, "chat.completion", gjson.Get(w.Body.String(), "object").String())
					case "responses":
						require.Equal(t, "response", gjson.Get(w.Body.String(), "object").String())
					case "messages":
						require.Equal(t, "message", gjson.Get(w.Body.String(), "type").String())
					}
				})
			}
		}
	}
	req := httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	req.Header.Set("Authorization", "Bearer "+key.Key)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), "deepseek-flash")
	require.Contains(t, w.Body.String(), "claude-test")
	require.Equal(t, deepseekID, *key.GroupID, "request routing must not mutate cached key")
	require.Equal(t, deepseekID, key.Group.ID)
}
