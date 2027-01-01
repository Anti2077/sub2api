//go:build unit

package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type monoImageTestTransport struct {
	HTTPUpstream
	t                      *testing.T
	data                   []byte
	posts, gets, downloads int
	accepted               bool
	redirect               bool
}

func (m *monoImageTestTransport) Do(r *http.Request, proxy string, _ int64, _ int) (*http.Response, error) {
	t := m.t
	require.True(t, HTTPUpstreamPublicHostsOnly(r.Context()))
	require.True(t, HTTPUpstreamRedirectsDisabled(r.Context()))
	require.Empty(t, proxy)
	require.Empty(t, r.Header.Get("Cookie"))
	if r.URL.Host == monoMediaHost {
		m.downloads++
		require.Empty(t, r.Header.Get("Authorization"))
		require.Equal(t, "GET", r.Method)
		code := 200
		if m.redirect {
			code = 302
		}
		return &http.Response{StatusCode: code, Header: http.Header{"Content-Type": {"image/png"}, "Location": {"https://127.0.0.1/"}}, Body: io.NopCloser(bytes.NewReader(m.data))}, nil
	}
	require.Equal(t, "ops.monoai.cc", r.URL.Host)
	require.Equal(t, "Bearer test-upstream-key", r.Header.Get("Authorization"))
	if r.Method == "POST" {
		m.posts++
		require.Equal(t, "/v1/images/generations", r.URL.Path)
		require.Nil(t, r.GetBody)
		b, e := io.ReadAll(r.Body)
		require.NoError(t, e)
		require.JSONEq(t, `{"model":"sr-5.5","prompt":"cloud","quality":"1k","size":"1024x1024","aspect_ratio":"1:1","async":false,"n":1}`, string(b))
		if m.accepted {
			return &http.Response{StatusCode: 202, Body: io.NopCloser(strings.NewReader(`{"id":"img_ok","status":"queued"}`))}, nil
		}
	} else {
		m.gets++
		require.Equal(t, "GET", r.Method)
		require.Equal(t, "/v1/images/generations/img_ok", r.URL.Path)
	}
	result := fmt.Sprintf(`{"id":"img_ok","model":"sr-5.5","expires_at":%d,"data":[{"url":"https://%s/x.png?private=redacted"}],"usage":{"balance_after_rmb":99}}`, time.Now().Add(time.Hour).Unix(), monoMediaHost)
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(result))}, nil
}
func monoTestImageAccount() *Account {
	a := testVideoAccount()
	a.Extra = nil
	a.GroupIDs = []int64{22}
	a.Credentials["model_mapping"] = map[string]any{monoImageModel: monoImageModel}
	a.Credentials["base_url"] = "https://ops.monoai.cc/v1"
	return a
}
func monoTestImageGroup() *Group {
	price := 0.20
	return &Group{ID: 22, Platform: PlatformOpenAI, Status: StatusActive, SubscriptionType: SubscriptionTypeStandard, AllowImageGeneration: true, ImageCountBilling: true, ImageRateIndependent: true, ImageRateMultiplier: 1, ImagePrice1K: &price, ModelAllowlist: GroupModelAllowlist{Enabled: true, Models: []string{monoImageModel}}}
}

type monoPurchaseStub struct {
	VideoJobs
	last ImagePurchase
}

func (s *monoPurchaseStub) ClaimImagePurchase(_ context.Context, p ImagePurchase) (bool, error) {
	s.last = p
	return true, nil
}
func (s *monoPurchaseStub) RecordImagePurchase(_ context.Context, p ImagePurchase) error {
	s.last = p
	return nil
}
func TestMonoImage(t *testing.T) {
	a := monoTestImageAccount()
	g := monoTestImageGroup()
	require.Equal(t, "image", g.DedicatedMediaType())
	require.Equal(t, 0.20, monoImagePrice(g))
	require.True(t, monoImageAccount(t.Context(), a, g.ID))
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1024, 1024))))
	tr := &monoImageTestTransport{t: t, data: buf.Bytes()}
	s := &OpenAIGatewayService{httpUpstream: tr, billingService: &BillingService{}, settingService: NewSettingService(&museTestSettings{values: map[string]string{}}, nil)}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("POST", "/v1/images/generations", nil)
	c.Request.Header.Set("Content-Type", "application/json")
	store := &monoPurchaseStub{}
	s.ConfigureVideoJobs(store, nil, nil)
	k := &APIKey{UserID: 4, ID: 32, Group: g, GroupID: &g.ID}
	c.Set("api_key", k)
	const input = `{"model":"sr-5.5","prompt":"cloud","size":"1024x1024","n":1}`
	_, missing := s.ParseOpenAIImagesRequest(c, []byte(input))
	require.Error(t, missing)
	c.Request.Header.Set(monoRequestHeader, uuid.NewString())
	for _, extra := range []string{`"async":true`, `"image_url":"https://example.com"`, `"stream":true`, `"response_format":"url"`, `"quality":"4k"`, `"n":2`, `"size":"2048x2048"`, `"prompt":"bypass"`} {
		_, err := s.ParseOpenAIImagesRequest(c, []byte(strings.TrimSuffix(input, "}")+","+extra+"}"))
		require.Error(t, err, extra)
	}
	r, e := s.ParseOpenAIImagesRequest(c, []byte(input))
	require.NoError(t, e)
	require.Equal(t, OpenAIImagesCapabilityAPIKey, r.RequiredCapability)
	for _, user := range []*User{nil, {ID: 4, Status: "inactive"}, {ID: 5, Status: StatusActive}, {ID: 4, Status: StatusActive, RestrictPublicGroups: true}} {
		k.User = user
		_, denial := s.ForwardImages(t.Context(), c, a, []byte(input), r, "")
		require.ErrorIs(t, denial, errMonoRequest)
		require.Zero(t, tr.posts)
	}
	k.User = &User{ID: 4, Status: StatusActive}
	out, e := s.ForwardImages(t.Context(), c, a, []byte(input), r, "")
	require.NoError(t, e)
	require.Equal(t, "validated", store.last.State)
	require.Equal(t, "img_ok", store.last.UpstreamID)
	require.Equal(t, store.last.RequestID, out.RequestID)
	require.Equal(t, 1, out.ImageCount)
	require.True(t, out.ImageEndpoint)
	require.Equal(t, "1K", out.ImageSize)
	require.Equal(t, 0.20, s.calculateOpenAIImageCost(t.Context(), monoImageModel, k, out, resolveImageRateMultiplier(k, 8)).ActualCost)
	require.Equal(t, 200, w.Code)
	require.Contains(t, w.Body.String(), base64.StdEncoding.EncodeToString(buf.Bytes()))
	for _, secret := range []string{"private", "balance_after", "upstream-key", monoMediaHost, "img_ok"} {
		require.NotContains(t, w.Body.String(), secret)
	}
	tr.accepted = true
	got, e := s.monoGenerate(t.Context(), a, "cloud", &ImagePurchase{}, legacyImageSKU(), nil)
	require.NoError(t, e)
	require.Equal(t, buf.Bytes(), got)
	require.Equal(t, 2, tr.posts)
	require.Equal(t, 1, tr.gets)
	require.Equal(t, 2, tr.downloads)
	tr.accepted = false
	tr.redirect = true
	_, e = s.monoGenerate(t.Context(), a, "cloud", &ImagePurchase{}, legacyImageSKU(), nil)
	require.Error(t, e)
	require.Equal(t, 3, tr.posts)
	var reply monoImageReply
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &reply))
	_, e = s.monoImageBytes(t.Context(), a, reply, &ImagePurchase{}, legacyImageSKU())
	require.NoError(t, e)
	for _, link := range []string{"http://" + monoMediaHost + "/x", "https://" + monoMediaHost + ".example.com/x", "https://127.0.0.1/x", "https://user@" + monoMediaHost + "/x", "https://" + monoMediaHost + ":443/x"} {
		reply.Data[0].URL = link
		reply.Data[0].Base64 = ""
		reply.Expires = time.Now().Unix() + 100
		_, e = s.monoImageBytes(t.Context(), a, reply, &ImagePurchase{}, legacyImageSKU())
		require.Error(t, e)
	}
	require.Equal(t, 3, tr.downloads)
}
func TestMonoPricingIsolation(t *testing.T) {
	for _, change := range []func(*Group){
		func(g *Group) { g.ImageRateIndependent = false },
		func(g *Group) { g.ImageCountBilling = false },
		func(g *Group) { g.ImagePrice1K = nil },
		func(g *Group) { *g.ImagePrice1K = 0.12 },
		func(g *Group) { *g.ImagePrice1K = 0.21 },
		func(g *Group) { g.ModelAllowlist.Models = []string{"*"} },
		func(g *Group) { g.ModelAllowlist.Models = append(g.ModelAllowlist.Models, "gpt-image-2") },
	} {
		g := monoTestImageGroup()
		change(g)
		require.Zero(t, monoImagePrice(g))
	}
	s := &OpenAIGatewayService{}
	for _, u := range []string{"https://test.r2.cloudflarestorage.com/x.mp4", "https://" + monoMediaHost + ".invalid/x.mp4", "https://" + monoMediaHost + ":443/x.mp4", "https://" + monoMediaHost + "/file.html"} {
		require.False(t, s.allowedVideoMedia(u, true))
	}
	require.False(t, s.allowedVideoMedia("https://"+monoMediaHost+"/a.mp4", false))
	require.True(t, s.allowedVideoMedia("https://"+monoMediaHost+"/a.mp4", true))
}

func TestMonoImageCatalog(t *testing.T) {
	g := monoTestImageGroup()
	g.IsExclusive = true
	u := &User{ID: 4, Status: StatusActive}
	keys := &APIKeyService{userRepo: &visibilityUserRepo{user: u}, groupRepo: &visibilityGroupRepo{groups: []Group{*g}}, userSubRepo: &visibilitySubRepo{}}
	a := monoTestImageAccount()
	repo := &museCatalogAccounts{account: *a}
	settings := &museTestSettings{values: map[string]string{}}
	s := &OpenAIGatewayService{accountRepo: repo, settingService: NewSettingService(settings, nil)}
	read := func() []UserImageModel {
		out, e := s.UserImageModels(t.Context(), keys, u.ID, "zh")
		require.NoError(t, e)
		return out
	}
	require.Empty(t, read())
	u.AllowedGroups = []int64{g.ID}
	rows := read()
	require.Len(t, rows, 1)
	require.Equal(t, 0.20, rows[0].Prices[monoImageSize])
	require.Equal(t, 0.20, rows[0].PriceCNY)
	require.Equal(t, "seedream", rows[0].IconKey)
	require.False(t, rows[0].SupportsEdit)
	settings.values[SettingBalanceRechargeMult] = "2"
	require.Empty(t, read())
	settings.values[SettingBalanceRechargeMult] = "1"
	repo.account.Schedulable = false
	require.Empty(t, read())
}

func TestMonoReceiptIdentity(t *testing.T) {
	var p ImagePurchase
	require.True(t, p.capture([]byte(`{"id":"img_original","usage":{"currency":"CNY","cost_rmb":0.16}}`), "mock-key"))
	require.False(t, p.capture([]byte(`{"id":"img_changed","usage":{"currency":"CNY","cost_rmb":123}}`), "mock-key"))
	require.True(t, p.capture([]byte(`{"id":"img_original","usage":{"currency":"CNY","cost_rmb":0}}`), "mock-key"))
	require.True(t, p.capture([]byte(`{"id":"img_original","usage":{"currency":"USD","cost_rmb":1}}`), "mock-key"))
	require.Equal(t, "img_original", p.UpstreamID)
	require.NotNil(t, p.Cost)
	require.Equal(t, 0.16, *p.Cost)
	h := http.Header{}
	for _, id := range []string{"", "abc", "00000000-0000-0000-0000-000000000000", "AAAAAAAA-AAAA-4AAA-8AAA-AAAAAAAAAAAA"} {
		h.Set(monoRequestHeader, id)
		require.Empty(t, monoToken(h))
	}
	h.Set(monoRequestHeader, uuid.NewString())
	h.Add(monoRequestHeader, uuid.NewString())
	require.Empty(t, monoToken(h))
}
