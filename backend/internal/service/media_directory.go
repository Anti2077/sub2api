package service

import (
	"context"
	"slices"
	"sort"
	"strings"
)

// A public projection contains only retail terms. Do not embed the supplier
// SKU, account data, private group, transport name or procurement amounts.
type MediaProduct struct {
	Model     string         `json:"model"`
	MediaType string         `json:"media_type"`
	Unit      string         `json:"unit"`
	Available bool           `json:"available"`
	Variants  []MediaVariant `json:"variants"`
}

type MediaDirectory map[int64]*MediaGroup
type MediaGroup struct {
	Products []MediaProduct
	reserved map[string]bool
}

func (m *MediaGroup) mergePlaza(g *Group, old []PlazaModel) []PlazaModel {
	var out []PlazaModel
	for i := range m.Products {
		row := &m.Products[i]
		m.reserved[strings.ToLower(row.Model)] = true
		out = append(out, PlazaModel{Name: row.Model, Platform: g.Platform, Media: row})
	}
	for _, row := range old {
		if len(m.reserved) > 0 && !m.reserved[strings.ToLower(row.Name)] && g.ModelAllowlistEnabled() && slices.Contains(g.ModelAllowlist.Models, row.Name) {
			out = append(out, row)
		}
	}
	return out
}

// An entry with no offers means the group opted in but cannot currently sell.
// The caller retains responsibility for group visibility.
func (s *OpenAIGatewayService) MediaDirectory(ctx context.Context, groups []Group) (MediaDirectory, error) {
	out := MediaDirectory{}
	if s == nil || s.video == nil || s.accountRepo == nil {
		return out, nil
	}
	source, ok := s.video.jobs.(interface {
		MediaGroupModels(context.Context) (map[int64]map[string]bool, error)
	})
	if !ok {
		return out, nil
	}
	selected, err := source.MediaGroupModels(ctx)
	if err != nil {
		return nil, err
	}
	for i := range groups {
		g := &groups[i]
		if selected[g.ID] == nil {
			continue
		}
		entry := &MediaGroup{Products: []MediaProduct{}, reserved: selected[g.ID]}
		out[g.ID] = entry
		if !g.IsActive() || !GroupAllowsImageGeneration(g) || !g.ModelAllowlistEnabled() || g.Platform != PlatformOpenAI || g.SubscriptionType != SubscriptionTypeStandard {
			continue
		}
		images, err := s.imageOffers(ctx, groups[i:i+1], "")
		if err != nil {
			return nil, err
		}
		for _, row := range images {
			entry.Products = append(entry.Products, MediaProduct{row.Model, row.MediaType, row.Unit, true, row.Variants})
		}
		if g.VideoRateIndependent && g.VideoRateMultiplier == 1 {
			videos, err := s.groupVideoOffers(ctx, nil, g)
			if err != nil {
				return nil, err
			}
			for name, offer := range videos {
				row := videoModelInfo(offer.public)
				if row.VideoCapabilities == nil || len(row.Variants) == 0 {
					continue
				}
				entry.Products = append(entry.Products, MediaProduct{name, "video", row.Unit, true, row.Variants})
			}
		}
		rows := entry.Products
		sort.Slice(rows, func(i, j int) bool { return rows[i].Model < rows[j].Model })
	}
	return out, nil
}
