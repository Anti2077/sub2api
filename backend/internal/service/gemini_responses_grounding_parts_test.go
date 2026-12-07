package service

import (
	"encoding/json"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/stretchr/testify/require"
)

func TestGeminiResponsesGroundingPartOwnership(t *testing.T) {
	for _, tc := range []struct {
		name, first, second            string
		start, end, wantStart, wantEnd int
	}{
		{"second_part", "A", "BC", 0, 2, 0, 2},
		{"unicode_local_offsets", "前", "中🙂文", 3, 7, 1, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := []byte(`{"candidates":[{"content":{"parts":[]},"groundingMetadata":{"webSearchQueries":["q"],"groundingChunks":[{"web":{"uri":"https://example.com","title":"source"}}],"groundingSupports":[]}}]}`)
			var input map[string]any
			require.NoError(t, json.Unmarshal(raw, &input))
			candidates, ok := input["candidates"].([]any)
			require.True(t, ok)
			require.Len(t, candidates, 1)
			candidate, ok := candidates[0].(map[string]any)
			require.True(t, ok)
			content, ok := candidate["content"].(map[string]any)
			require.True(t, ok)
			grounding, ok := candidate["groundingMetadata"].(map[string]any)
			require.True(t, ok)
			content["parts"] = []any{
				map[string]any{"text": "private thought", "thought": true},
				map[string]any{"text": tc.first},
				map[string]any{"functionCall": map[string]any{"name": "lookup", "args": map[string]any{}}},
				map[string]any{"inlineData": map[string]any{"mimeType": "image/png", "data": "aGVsbG8="}},
				map[string]any{"text": tc.second},
			}
			grounding["groundingSupports"] = []any{
				map[string]any{"segment": map[string]any{"partIndex": 4, "startIndex": tc.start, "endIndex": tc.end}, "groundingChunkIndices": []any{0}},
			}
			raw, err := json.Marshal(input)
			require.NoError(t, err)
			response, _, err := geminiResponseToResponses(input, "gemini-test", raw, nil)
			require.NoError(t, err)
			var first, second *apicompat.ResponsesContentPart
			for i := range response.Output {
				for j := range response.Output[i].Content {
					part := &response.Output[i].Content[j]
					if part.Text == tc.first {
						first = part
					}
					if part.Text == tc.second {
						second = part
					}
				}
			}
			require.NotNil(t, first)
			require.NotNil(t, second)
			require.Empty(t, first.Annotations)
			require.Len(t, second.Annotations, 1)
			require.Equal(t, tc.wantStart, second.Annotations[0].StartIndex)
			require.Equal(t, tc.wantEnd, second.Annotations[0].EndIndex)
		})
	}
}

func TestGeminiResponsesGroundingDistinctPartsAndInvalidIndex(t *testing.T) {
	raw := []byte(`{"candidates":[{"content":{"parts":[{"text":"same"},{"text":"same"}]},"groundingMetadata":{"groundingChunks":[{"web":{"uri":"https://example.com"}}],"groundingSupports":[{"segment":{"partIndex":0,"startIndex":0,"endIndex":4},"groundingChunkIndices":[0]},{"segment":{"partIndex":1,"startIndex":0,"endIndex":4},"groundingChunkIndices":[0]},{"segment":{"partIndex":99,"startIndex":0,"endIndex":4},"groundingChunkIndices":[0]}]}}]}`)
	var input map[string]any
	require.NoError(t, json.Unmarshal(raw, &input))
	response, _, err := geminiResponseToResponses(input, "gemini-test", raw, nil)
	require.NoError(t, err)
	var counts []int
	for _, item := range response.Output {
		for _, part := range item.Content {
			if part.Type == "output_text" {
				counts = append(counts, len(part.Annotations))
			}
		}
	}
	require.Equal(t, []int{1, 1}, counts)
}
