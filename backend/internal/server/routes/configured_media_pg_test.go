//go:build integration

package routes

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/handler/dto"
	"github.com/Wei-Shaw/sub2api/internal/pkg/monomedia"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func checkConfiguredMedia(t *testing.T, db *sql.DB) {
	cache := map[string][]byte{}
	for _, spec := range []monomedia.SKU{
		{Model: "quartz7", ID: "slot_A", Group: "fixture", Width: 640, Height: 512, Ratio: "5:4", Quality: "fine", Formats: []string{"png"}, Images: 1, Fen: 29, RetailFen: 47, Unit: "image"},
		{Model: "basalt8", ID: "slot_B", Group: "fixture", Width: 400, Height: 320, Ratio: "5:4", Quality: "320p", Seconds: 3, Images: 1, Fen: 37, RetailFen: 19, Unit: "second"},
	} {
		for _, mode := range []string{"unknown", "off", "price", "ok"} {
			t.Run(spec.Model+"-"+mode, func(t *testing.T) {
				protocol := monomedia.ReceiptV1
				if mode == "unknown" {
					protocol = "unsupported_v7"
				}
				v := &variantVendor{protocol: protocol, t: t, variantCase: variantCase{Spec: spec, Unit: spec.Unit}, cache: cache, mode: mode, id: "img_" + uuid.NewString()}
				token := uuid.NewString()
				before := runtimeBalance(t, db)
				deny := mode == "unknown" || mode == "off"
				checkDirectory(t, db, v, deny)
				var expected float64
				var request string
				var list string
				if spec.Unit == "image" {
					expected = .47
					r := imageRouter(t, db, v)
					body, e := json.Marshal(map[string]any{"model": spec.Model, "prompt": "cloud", "variant_id": spec.ID, "quality": spec.Quality, "aspect_ratio": spec.Ratio, "size": spec.Size(), "n": 1, "response_format": "b64_json", "assets": v.inputs()})
					require.NoError(t, e)
					call := func(method, path, price string) *httptest.ResponseRecorder {
						w := httptest.NewRecorder()
						req := httptest.NewRequest(method, "/v1/images/"+path, bytes.NewReader(body))
						req.Header.Set("Authorization", "Bearer "+museKey)
						req.Header.Set("Content-Type", "application/json")
						req.Header.Set("X-Image-Request-Id", token)
						req.Header.Set("X-Image-Expected-Cost", price)
						r.ServeHTTP(w, req)
						return w
					}
					list = call("GET", "models", "").Body.String()
					if !deny {
						require.Equal(t, 412, call("POST", "generations", "0.20").Code)
						require.Zero(t, v.posts)
					}
					w := call("POST", "generations", "0.47")
					if deny {
						require.GreaterOrEqual(t, w.Code, 400)
					} else {
						if mode == "ok" {
							require.Equal(t, 200, w.Code, w.Body.String())
						} else {
							require.Equal(t, 409, w.Code)
						}
						require.Equal(t, 409, call("POST", "generations", "0.47").Code)
						var spend float64
						require.NoError(t, db.QueryRow("SELECT request_id,purchase_cny FROM image_purchase_receipts WHERE token_hash=$1", service.HashIdempotencyKey(token)).Scan(&request, &spend))
						if mode == "ok" {
							require.Equal(t, .29, spend)
						}
					}
				} else {
					expected = .57
					r, worker, _ := newVideoFlow(t, db, &mockVideoVendor{custom: v, muse: true, mono: true})
					list = videoHTTP(r, museKey, "GET", "/models", "", "").Body.String()
					jwt := museRead(t, r, "self", "models", 200)
					body, e := json.Marshal(map[string]any{"model": spec.Model, "prompt": "cloud", "variant_id": spec.ID, "duration": "3", "resolution": spec.Quality, "ratio": spec.Ratio, "assets": v.inputs()})
					require.NoError(t, e)
					if !deny {
						require.Contains(t, jwt, spec.ID)
						require.Equal(t, 412, musePost(r, token, string(body), "0.19").Code)
						require.Zero(t, v.posts)
					} else {
						require.NotContains(t, jwt, spec.ID)
					}
					w := musePost(r, token, string(body), "0.57")
					if deny {
						require.GreaterOrEqual(t, w.Code, 400)
					} else {
						require.Equal(t, 202, w.Code, w.Body.String())
						var j service.VideoReceipt
						require.NoError(t, json.Unmarshal(w.Body.Bytes(), &j))
						request = j.ID
						monoPoll(t, db, worker)
						require.Equal(t, 202, musePost(r, token, string(body), "0.57").Code)
						require.Equal(t, 1, v.polls)
						require.Contains(t, museRead(t, r, "self", "tasks?task_id="+request, 200), `"unit":"second"`)
						require.Equal(t, 404, videoHTTP(r, "sk-mock-other", "GET", "/"+request+"/content", "", "").Code)
						if mode == "ok" {
							require.Equal(t, v.delivered, videoHTTP(r, museKey, "GET", "/"+request+"/content", "", "").Body.Bytes())
						}
					}
				}
				if deny {
					require.NotContains(t, list, spec.ID)
					require.Zero(t, v.posts)
				} else {
					require.Equal(t, 1, v.posts)
					require.Contains(t, list, spec.ID)
					require.NotContains(t, list, "purchase_fen")
					require.Contains(t, list, `"unit":"`+spec.Unit+`"`)
				}
				var count, id int64
				require.NoError(t, db.QueryRow("SELECT count(*),COALESCE(max(u.id),0) FROM usage_logs u JOIN usage_billing_dedup d USING(request_id) WHERE u.request_id=$1", request).Scan(&count, &id))
				if mode != "ok" {
					require.Zero(t, count)
					require.Equal(t, before, runtimeBalance(t, db))
					t.Logf("DENY %s %s posts=%d charge=0", spec.Model, mode, v.posts)
					return
				}
				require.EqualValues(t, 1, count)
				require.InDelta(t, before-expected, runtimeBalance(t, db), 1e-8)
				log, e := repository.NewUsageLogRepository(nil, db).GetByID(t.Context(), id)
				require.NoError(t, e)
				row := dto.UsageLogFromService(log)
				require.Equal(t, spec.Unit, row.MediaUnit)
				require.Equal(t, expected, row.ActualCost)
				checkSettledMedia(t, db, log, *row.MediaType, spec.Unit, expected)
				if spec.Seconds > 0 {
					require.Equal(t, .37, *log.AccountStatsCost)
					require.Equal(t, spec.Quality, *row.VideoResolution)
					require.Equal(t, spec.Seconds, *row.VideoDurationSeconds)
				}
				t.Logf("DELIVER %s %s unit=%s posts=%d polls=%d purchase_fen=%d charged=%.2f billing_rows=%d", spec.Model, spec.ID, spec.Unit, v.posts, v.polls, spec.Fen, expected, count)
			})
		}
	}
}
