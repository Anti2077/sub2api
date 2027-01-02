package monomedia

import (
	"encoding/json"
	"errors"
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
)

func TestSnapshot(t *testing.T) {
	require.Len(t, profiles, 98)
	counts := map[string]int{}
	tiers := 0
	for name, p := range profiles {
		counts[p.Kind+"/"+p.Group]++
		tiers += len(p.Tiers)
		t.Run(name, func(t *testing.T) {
			require.NotEmpty(t, p.Tiers)
			for _, tier := range p.Tiers {
				s := Selection{Group: p.Group, Model: name, Quality: tier.Quality}
				if len(p.Ratios) > 0 {
					s.Ratio = p.Ratios[0]
				}
				if p.Kind == "video" {
					s.Seconds = p.Max
					if name == "h3" && s.Quality == "2k" {
						s.Seconds = 15
					}
					if name == "wan3.0-r2v-1080p" {
						s.Images = 1
					}
					if tier.Input != nil && *tier.Input {
						s.Videos = 1
						s.ReferenceSeconds = 3
					}
				}
				wrong := s
				wrong.Group = "other"
				_, err := EstimateFen(wrong)
				require.ErrorIs(t, err, ErrSpec)
				wrong = s
				wrong.Images = p.MaxImages + 1
				_, err = EstimateFen(wrong)
				require.ErrorIs(t, err, ErrSpec)
				wrong = s
				wrong.Ratio = "7:99"
				_, err = EstimateFen(wrong)
				require.ErrorIs(t, err, ErrSpec)
				fen, err := EstimateFen(s)
				blocked := (name == "sd-2.5-sr" && s.Videos > 0) || name == "magi-2.5-pack" || p.Kind == "video" && tier.Quality == "default" || name == "hh-1-edit" && s.Videos == 0 || name == "qw-img-2-pro" && s.Quality == "0.5k" || (name == "m-img-2" || name == "m-img-2.5") && s.Quality == "4k"
				if blocked {
					require.Error(t, err, "%+v", s)
				} else {
					require.NoError(t, err, "%+v", s)
					units := 1
					if tier.Unit == "output_second" {
						units = s.Seconds
						if tier.AddReference {
							units += s.ReferenceSeconds
						}
					}
					require.Equal(t, units*tier.Fen, fen)
				}
				data, e := TextDraft(s, "cup")
				result := "rejected"
				if blocked || s.Images+s.Videos > 0 {
					require.Error(t, e)
				} else if p.Kind == "image" && fen >= 20 {
					require.ErrorIs(t, e, ErrMargin)
					result = "margin"
				} else {
					require.NoError(t, e)
					var body map[string]any
					require.NoError(t, json.Unmarshal(data, &body))
					require.Equal(t, name, body["model"])
					require.NotContains(t, body, "variant_id")
					if s.Quality == "default" {
						require.NotContains(t, body, "quality")
					}
					if s.Ratio == "" {
						require.NotContains(t, body, "aspect_ratio")
					}
					result = "draft"
				}
				t.Logf("tier=%s video=%t seconds=%d estimate_fen=%d template=%s", s.Quality, s.Videos > 0, s.Seconds, fen, result)
			}
		})
	}
	require.Equal(t, 272, tiers)
	require.Equal(t, map[string]int{"image/特价生图专线": 24, "image/Image2专线": 14, "image/NanoBanana专线": 5, "image/火山官转专线": 1, "image/企业官转专线": 1, "video/即梦反代": 7, "video/企业官转专线": 10, "video/火山官转专线": 5, "video/特价视频专线": 31}, counts)
	for _, id := range strings.Fields("hh-1.1 gpt-image-2 gpt-image-2.5 gpt-image-2.5-flare gpt-image-2.5-sunburst gpt-image-2.6 gpt-image-2.6-flare gpt-image-2.6-sunburst") {
		require.NotContains(t, profiles, id)
	}
}

func TestQuoteExceptions(t *testing.T) {
	check := func(model, quality string, seconds, videoSeconds, images, want int) {
		t.Helper()
		s := Selection{Group: profiles[model].Group, Model: model, Quality: quality, Seconds: seconds, Images: images, ReferenceSeconds: videoSeconds}
		if seconds > 0 {
			s.Ratio = "16:9"
		}
		if videoSeconds > 0 {
			s.Videos = 1
		}
		price, err := EstimateFen(s)
		if want == 0 {
			require.True(t, errors.Is(err, ErrPrice) || errors.Is(err, ErrSpec), "%+v", s)
		} else {
			require.NoError(t, err, "%+v", s)
			require.Equal(t, want, price, "%+v", s)
		}
	}
	check("h3", "480p", 4, 0, 0, 16)
	check("h3", "2k", 16, 0, 0, 0)
	check("h3", "2k", 15, 0, 0, 180)
	check("sd-2.5-lz", "480p", 12, 0, 0, 0)
	check("sd-2.5-lz", "480p", 13, 0, 0, 336)
	check("sd-2.6-flash", "480p", 4, 0, 0, 32)
	check("sd-2.6-flash", "480p", 4, 3, 0, 48)
	check("sd-2.0-pro", "480p", 4, 3, 0, 420)
	check("sd-2.6-flash-hj", "720p", 4, 3, 0, 436)
	check("sd-2.5-flash-hj", "480p", 4, 3, 0, 360)
	check("sd-2.5-flash-hj", "720p", 4, 3, 0, 648)
	check("sd-2.6-flash-480c", "480p", 4, 3, 0, 0)
	check("sd-2.6-flash-480c", "480p", 4, 3, 1, 336)
	check("magi-2.5-pack", "1080p", 7, 0, 0, 0)
	check("magi-2-pack", "1080p", 7, 0, 0, 468)
	check("muse-video-2.0", "720p", 5, 0, 0, 40)
	check("hw", "480p", 2, 0, 0, 0)
	check("wan3.0-r2v-1080p", "1080p", 5, 0, 0, 0)
	check("gpt-img-2.6s", "default", 0, 0, 0, 4)
	check("gpt-img-2.6s", "1k", 0, 0, 0, 8)
	check("m-img-2-fast", "1k", 0, 0, 0, 0)
	check("m-img-2-fast", "default", 0, 0, 0, 4)
	check("gpt-img-2", "2k", 0, 0, 0, 16)
	check("gpt-img-2", "4k", 0, 0, 0, 24)
	check("sr-5.5-cn", "1.5k", 0, 0, 0, 0)
	s := Selection{Group: "特价视频专线", Model: "muse-video-2.0", Quality: "720p", Ratio: "16:9", Seconds: 31, Mode: "videoEdit2video", Videos: 1, ReferenceSeconds: 3}
	_, e := EstimateFen(s)
	require.ErrorIs(t, e, ErrSpec)
	s.Seconds = 30
	_, e = EstimateFen(s)
	require.NoError(t, e)
	s.Videos = 0
	s.ReferenceSeconds = 0
	s.Frames = true
	s.Images = 2
	s.Mode = "frames2video"
	_, e = EstimateFen(s)
	require.NoError(t, e)
	s.Images = 1
	_, e = EstimateFen(s)
	require.ErrorIs(t, e, ErrSpec)
	s.Images = 2
	s.Model = "sd-2.6-flash-480"
	s.Mode = ""
	s.Quality = "480p"
	_, e = EstimateFen(s)
	require.ErrorIs(t, e, ErrSpec)
}
