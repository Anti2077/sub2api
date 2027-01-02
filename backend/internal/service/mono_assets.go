package service

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/asyncvideo"
	"github.com/Wei-Shaw/sub2api/internal/pkg/monomedia"
)

// The supplier receives public URLs, never local file names or our credentials.
func monoAssetURL(raw string) bool {
	u, e := url.Parse(raw)
	return e == nil && asyncvideo.PublicURL(raw) && u.Scheme == "https" && u.Host == monoMediaHost && u.Path != "" && u.Fragment == ""
}

// Reject animated PNG/WebP even when the decoder would accept the first frame.
func staticImage(b []byte, format string) bool {
	switch format {
	case "jpeg":
		return bytes.HasSuffix(b, []byte{0xff, 0xd9})
	case "png":
		for i := 8; i+12 <= len(b); {
			n := int(binary.BigEndian.Uint32(b[i:]))
			if n < 0 || n > len(b)-i-12 {
				return false
			}
			switch string(b[i+4 : i+8]) {
			case "acTL", "fcTL", "fdAT":
				return false
			case "IEND":
				return i+12 == len(b)
			}
			i += n + 12
		}
	case "webp":
		if len(b) < 20 || int(binary.LittleEndian.Uint32(b[4:8])) != len(b)-8 {
			return false
		}
		frames := 0
		i := 12
		for i+8 <= len(b) {
			n := int(binary.LittleEndian.Uint32(b[i+4:]))
			if n < 0 || n > len(b)-i-8 {
				return false
			}
			switch string(b[i : i+4]) {
			case "ANIM", "ANMF":
				return false
			case "VP8 ", "VP8L":
				frames++
			}
			i += 8 + n + n%2
		}
		return i == len(b) && frames == 1
	}
	return false
}

func (s *OpenAIGatewayService) fetchMono(ctx context.Context, account int64, raw string, limit int, mimes []string) ([]byte, string, error) {
	if !monoAssetURL(raw) || s.httpUpstream == nil || limit < 1 {
		return nil, "", errMonoResult
	}
	if _, err := s.validateOutboundURL(raw); err != nil {
		return nil, "", errMonoResult
	}
	ctx = WithHTTPUpstreamPublicHostsOnly(WithHTTPUpstreamRedirectsDisabled(ctx))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, "", errMonoResult
	}
	resp, err := s.httpUpstream.Do(req, "", account, 1)
	if err != nil || resp == nil || resp.Body == nil {
		return nil, "", errMonoResult
	}
	defer func() { _ = resp.Body.Close() }()
	mime, _, _ := strings.Cut(resp.Header.Get("Content-Type"), ";")
	if resp.StatusCode != 200 || resp.ContentLength > int64(limit) || !slices.Contains(mimes, mime) {
		return nil, "", errMonoResult
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, int64(limit)+1))
	if err != nil || len(b) == 0 || len(b) > limit || resp.ContentLength > 0 && resp.ContentLength != int64(len(b)) {
		return nil, "", errMonoResult
	}
	return b, mime, nil
}

func (s *OpenAIGatewayService) checkMonoAssets(parent context.Context, a *Account, spec monomedia.SKU, assets []monomedia.Asset) bool {
	if !spec.MatchAssets(assets) {
		return false
	}
	ctx, cancel := context.WithTimeout(parent, 40*time.Second)
	defer cancel()
	budget := 128 << 20
	seconds := 0
	for _, r := range spec.Rules() {
		for range r.Min {
			item := assets[0]
			assets = assets[1:]
			if strings.Contains(item.URL, a.GetOpenAIApiKey()) {
				return false
			}
			b, mime, e := s.fetchMono(ctx, a.ID, item.URL, min(budget, r.MaxBytes), r.MIME)
			if e != nil {
				return false
			}
			budget -= len(b)
			if r.Type == "image" {
				cfg, format, e := image.DecodeConfig(bytes.NewReader(b))
				if e != nil || "image/"+format != mime || !staticImage(b, format) || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 8192 || cfg.Height > 8192 || cfg.Width*cfg.Height > 20<<20 {
					return false
				}
				if _, _, e = image.Decode(bytes.NewReader(b)); e != nil {
					return false
				}
				continue
			}
			length, ok := probeMono(ctx, b, mime, 0, 0, r.MaxSeconds)
			if !ok {
				return false
			}
			if r.Type == "video" {
				seconds += int(math.Ceil(length))
			}
		}
	}
	return seconds == spec.ReferenceSeconds
}

var mediaSlots = make(chan struct{}, 2)

// Only a fixed demuxer may read the private temporary file. No URL, user
// argument, playlist, external data reference or network protocol is passed.
func probeMono(parent context.Context, b []byte, mime string, width, height, seconds int) (float64, bool) {
	ctx, cancel := context.WithTimeout(parent, 25*time.Second)
	defer cancel()
	select {
	case mediaSlots <- struct{}{}:
		defer func() { <-mediaSlots }()
	case <-ctx.Done():
		return 0, false
	}
	f, e := os.CreateTemp("", "mono-*")
	if e != nil {
		return 0, false
	}
	defer func() { _ = os.Remove(f.Name()) }()
	_, e = f.Write(b)
	if f.Close() != nil || e != nil {
		return 0, false
	}
	args := []string{"-v", "error", "-max_alloc", "134217728", "-protocol_whitelist", "file", "-threads", "1"}
	stream := "v:0"
	switch mime {
	case "audio/mpeg":
		args = append(args, "-f", "mp3")
		stream = "a:0"
	case "audio/wav":
		args = append(args, "-f", "wav")
		stream = "a:0"
	case "video/mp4", "application/octet-stream":
		if len(b) < 12 || string(b[4:8]) != "ftyp" {
			return 0, false
		}
		args = append(args, "-f", "mov", "-enable_drefs", "0", "-use_absolute_path", "0")
	default:
		return 0, false
	}
	args = append(args, "-i", f.Name())
	probe := exec.CommandContext(ctx, "/usr/bin/ffprobe", append(args, "-select_streams", stream, "-show_entries", "stream=duration,width,height,codec_name", "-of", "json")...)
	probe.Env = []string{"LC_ALL=C"}
	raw, e := probe.Output()
	var info struct {
		Streams []struct {
			Duration      string
			Width, Height int
			Codec         string `json:"codec_name"`
		}
	}
	if e != nil || json.Unmarshal(raw, &info) != nil || len(info.Streams) != 1 {
		return 0, false
	}
	st := info.Streams[0]
	length, e := strconv.ParseFloat(st.Duration, 64)
	if e != nil || !(length > 0 && length <= float64(seconds)+.25) {
		return 0, false
	}
	if stream == "v:0" {
		if st.Width <= 0 || st.Height <= 0 || st.Width > 8192 || st.Height > 8192 || st.Width*st.Height > 16<<20 || !slices.Contains([]string{"h264", "hevc", "av1", "vp9"}, st.Codec) {
			return 0, false
		}
		if width > 0 && (width != st.Width || height != st.Height || math.Abs(length-float64(seconds)) > .25) {
			return 0, false
		}
	}
	decode := exec.CommandContext(ctx, "/usr/bin/ffmpeg", append([]string{"-nostdin", "-xerror", "-progress", "pipe:1"}, append(args, "-map", "0:"+stream, "-t", fmt.Sprint(seconds+1), "-f", "null", "-")...)...)
	decode.Env = []string{"LC_ALL=C"}
	progress, e := decode.Output()
	if e != nil {
		return 0, false
	}
	var us int64
	for _, line := range strings.Split(string(progress), "\n") {
		if v, ok := strings.CutPrefix(line, "out_time_us="); ok {
			us, _ = strconv.ParseInt(v, 10, 64)
		}
	}
	return length, us > 0 && math.Abs(float64(us)/1e6-length) <= .25
}
