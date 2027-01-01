//go:build unit

package service

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/asyncvideo"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestMonoVariants(t *testing.T) {
	g := monoTestImageGroup()
	u := &User{ID: 4, Status: StatusActive}
	a := monoTestImageAccount()
	s := &OpenAIGatewayService{accountRepo: &museCatalogAccounts{account: *a}, settingService: NewSettingService(&museTestSettings{values: map[string]string{}}, nil)}
	k := &APIKey{ID: 32, UserID: u.ID, User: u, Group: g, GroupID: &g.ID}
	keys := &APIKeyService{userRepo: &visibilityUserRepo{user: u}, groupRepo: &visibilityGroupRepo{groups: []Group{*g}}, userSubRepo: &visibilitySubRepo{}}
	jwt, e := s.UserImageModels(t.Context(), keys, u.ID, "zh")
	require.NoError(t, e)
	rows, e := s.KeyImageModels(t.Context(), k, "zh")
	require.NoError(t, e)
	require.Len(t, rows, 1)
	require.Equal(t, jwt, rows)
	require.Len(t, rows[0].Variants, 1)
	b, e := json.Marshal(rows[0].Variants[0])
	require.NoError(t, e)
	require.JSONEq(t, `{"id":"sr-square-1k","mode":"text_to_image","size":"1024x1024","ratio":"1:1","quality":"1k","n":1,"assets":[],"unit":"image","price":0.20,"price_cny":0.20,"total_cny":0.20,"total_cost":0.20,"cost":0.20,"available":true,"disabled_reason":""}`, string(b))
	k.GroupIDs = []int64{22, 23}
	_, e = s.KeyImageModels(t.Context(), k, "zh")
	require.Error(t, e)
	k.GroupIDs = nil
	const body = `{"model":"sr-5.5","variant_id":"sr-square-1k","size":"1024x1024","aspect_ratio":"1:1","quality":"1k","n":1,"response_format":"b64_json","prompt":"cloud"}`
	parse := func(input string, prices ...string) error {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Set("api_key", k)
		c.Request = httptest.NewRequest("POST", "/v1/images/generations", nil)
		c.Request.Header.Set("Content-Type", "application/json")
		c.Request.Header.Set(monoRequestHeader, uuid.NewString())
		for _, price := range prices {
			c.Request.Header.Add("X-Image-Expected-Cost", price)
		}
		_, err := s.ParseOpenAIImagesRequest(c, []byte(input))
		return err
	}
	require.NoError(t, parse(body, "0.20"))
	require.NoError(t, parse(strings.Replace(body, `"aspect_ratio":"1:1",`, "", 1), "0.2"))
	require.Error(t, parse(body))
	require.Error(t, parse(body, "0.2", "0.2"))
	require.ErrorIs(t, parse(body, "0.16"), ErrImagePriceChanged)
	for _, change := range [][2]string{{"sr-square-1k", "other"}, {"sr-square-1k", ""}, {"1:1", "16:9"}, {"1024x1024", "2048x2048"}, {"sr-5.5", "m-img-2-fast"}, {"sr-5.5", "gpt-image-2"}, {`"n":1`, `"n":2`}, {`"n":1`, `"assets":[]`}} {
		require.Error(t, parse(strings.Replace(body, change[0], change[1], 1), "0.2"), change)
	}
	*g.ImagePrice1K = 0.21
	require.ErrorIs(t, parse(body, "0.20"), ErrImagePriceChanged)
	rows, e = s.KeyImageModels(t.Context(), k, "zh")
	require.NoError(t, e)
	require.Empty(t, rows)
}

func TestMonoVideoVariantTotals(t *testing.T) {
	m := videoModelInfo(asyncvideo.Model{Model: museVideoModel, Unit: "request", Format: "prompt", Prices: map[string]float64{"720p": 6}})
	require.Len(t, m.Variants, 1)
	require.Equal(t, 6.0, m.Variants[0].TotalCost)
	require.Equal(t, 3.0, m.Variants[0].TotalCNY)
	require.False(t, ManagedVideo("h3"))
	require.False(t, ManagedVideo("magi-2.5-pack"))
}

func TestMonoMixedPlazaPreservesUnrelatedOffers(t *testing.T) {
	g := &Group{Platform: PlatformOpenAI, ModelAllowlist: GroupModelAllowlist{Enabled: true, Models: []string{"neutral", "text"}}}
	old := []PlazaModel{{Name: "neutral"}, {Name: "text"}, {Name: "unlisted"}}
	m := &MediaGroup{reserved: map[string]bool{"neutral": true}}
	require.Equal(t, old[1:2], m.mergePlaza(g, old))
	m.Products = []MediaProduct{{Model: "neutral", MediaType: "video", Available: true}}
	rows := m.mergePlaza(g, old)
	require.Len(t, rows, 2)
	require.Equal(t, &m.Products[0], rows[0].Media)
	require.Equal(t, old[1], rows[1])
}

func TestMonoConfiguredImageCatalogGroupsByExactModel(t *testing.T) {
	g := monoTestImageGroup()
	g.ModelAllowlist.Models = []string{"alpha", "beta", "plain-text", "*"}
	a := monoTestImageAccount()
	a.Credentials["base_url"] = "https://edge.example.org/v1"
	a.Credentials["model_mapping"] = map[string]any{"alpha": "alpha", "beta": "beta", "gamma": "gamma"}
	spec := func(model, id string) map[string]any {
		return map[string]any{"model": model, "id": id, "group": "fixture", "quality": "fine", "width": 640, "height": 512, "ratio": "5:4", "formats": []string{"png"}, "unit": "image", "purchase_fen": 13, "retail_fen": 20}
	}
	a.Extra = map[string]any{MediaCatalogExtraKey: map[string]any{"enabled": true, "protocol": "mono_v1", "media_type": "image", "variants": []any{spec("alpha", "a1"), spec("beta", "b"), spec("alpha", "a2"), spec("gamma", "g"), spec("plain-text", "t")}}}
	repo := &museCatalogAccounts{account: *a}
	s := &OpenAIGatewayService{accountRepo: repo, settingService: NewSettingService(&museTestSettings{values: map[string]string{}}, nil)}
	u := &User{ID: 4, Status: StatusActive}
	k := &APIKey{ID: 32, UserID: u.ID, User: u, Group: g, GroupID: &g.ID}
	rows, e := s.KeyImageModels(t.Context(), k, "")
	require.NoError(t, e)
	require.Len(t, rows, 2)
	require.Equal(t, "alpha", rows[0].Model)
	require.Len(t, rows[0].Variants, 2)
	require.Equal(t, "a2", rows[0].Variants[1].ID)
	require.Equal(t, "beta", rows[1].Model)
	require.Len(t, rows[1].Variants, 1)
	require.Equal(t, "b", rows[1].Variants[0].ID)
	*g.ImagePrice1K = .21
	rows, e = s.KeyImageModels(t.Context(), k, "")
	require.NoError(t, e)
	require.Empty(t, rows)
}
