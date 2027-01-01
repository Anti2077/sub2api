package monomedia

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestConfiguredCatalog(t *testing.T) {
	s := SKU{ID: "plain", Model: "neutral", Group: "fixture", Quality: "1440p", Ratio: "5:4", Width: 1800, Height: 1440, Seconds: 3, Unit: "second", RetailFen: 19, Fen: 37}
	cfg := Catalog{Enabled: true, Type: "video", Protocol: ReceiptV1, Variants: []SKU{s}}
	c, err := ReadCatalog(cfg)
	require.NoError(t, err)
	require.Equal(t, "text_to_video", c.Variants[0].Mode())
	require.Empty(t, Kind(s.Model))
	require.Empty(t, Parse(map[string]any{"enabled": true, "variants": []SKU{s}}))
	for _, tweak := range []func(*SKU){
		func(v *SKU) { v.Seconds = 0 }, func(v *SKU) { v.Width = 100 },
		func(v *SKU) { v.Fen = 57 }, func(v *SKU) { v.Fen = -1 }, func(v *SKU) { v.RetailFen = 0 },
		func(v *SKU) { v.Images = -1 }, func(v *SKU) { v.Videos = 1 }, func(v *SKU) { v.Frames = true },
		func(v *SKU) { v.Model = "*" }, func(v *SKU) { v.Quality = "default" }, func(v *SKU) { v.Unit = "image" },
		func(v *SKU) { v.Model = "magi-2.5-pack" }, func(v *SKU) { v.Model = "sr-5.5" },
	} {
		wrong := s
		tweak(&wrong)
		cfg.Variants = []SKU{wrong}
		_, err = ReadCatalog(cfg)
		require.ErrorIs(t, err, ErrSpec, "%+v", wrong)
	}
	for _, tweak := range []func(*SKU){func(v *SKU) { v.ID = s.ID }, func(v *SKU) { v.RetailFen++ }, func(v *SKU) { v.Group = "other" }, func(v *SKU) { v.Unit = "request"; v.RetailFen = 50 }} {
		other := s
		other.ID = "alt"
		tweak(&other)
		cfg.Variants = []SKU{s, other}
		_, err = ReadCatalog(cfg)
		require.ErrorIs(t, err, ErrSpec)
	}
	cfg.Variants = []SKU{s}
	cfg.Protocol = "unrecognized"
	_, err = ReadCatalog(cfg)
	require.ErrorIs(t, err, ErrSpec)
	cfg.Protocol = ReceiptV1
	cfg.Enabled = false
	c, err = ReadCatalog(cfg)
	require.NoError(t, err)
	require.False(t, c.Enabled)
}
