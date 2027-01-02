package dto

import (
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestUsageLogFromService_VideoTaskPrivacy(t *testing.T) {
	mode, endpoint, up := string(service.BillingModeVideo), "/v1/videos", "private-model"
	l := &service.UsageLog{RequestID: "vid_" + uuid.NewString(), AccountID: 49, APIKey: &service.APIKey{Key: "private-key"}, InboundEndpoint: &endpoint, BillingMode: &mode, UpstreamModel: &up}
	u := UsageLogFromService(l)
	require.Equal(t, l.RequestID, u.VideoTaskID)
	u.ApplyResponseModel(l)
	require.Nil(t, u.ResponseModel)
	require.Nil(t, u.APIKey)
	require.Zero(t, u.AccountID)
	require.Equal(t, int64(49), UsageLogFromServiceAdmin(l).AccountID)
	l.InboundEndpoint = nil
	require.Empty(t, UsageLogFromService(l).VideoTaskID)
	l.InboundEndpoint = &endpoint
	l.RequestID = "vid_invalid"
	require.Empty(t, UsageLogFromService(l).VideoTaskID)
}
