package agent

import (
	"testing"

	"github.com/yologdev/yoagent/types"
)

func TestEstimateContentTokens_Image(t *testing.T) {
	tests := []struct {
		name     string
		dataLen  int
		expected int
	}{
		{
			name:     "minimum tokens (small image)",
			dataLen:  1000,
			expected: 85, // clamped to min 85
		},
		{
			name:     "typical base64 image",
			dataLen:  100000,
			expected: 100, // 100000 * 3 / 4 / 750 = 100
		},
		{
			name:     "maximum tokens (large image)",
			dataLen:  20000000,
			expected: 16000, // clamped to max 16000
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			content := types.Content{
				Type: types.ContentTypeImage,
				Data: string(make([]byte, tt.dataLen)), // base64 data of given length
			}
			result := estimateContentTokens(content)
			// tokens = clamp(len(base64Data) * 3 / 4 / 750, 85, 16000) + 2 + estimateStringTokens(string(content.Type))
			// 2 + ceil(len("image")/4) = 2 + 2 = 4
			expectedBase := tt.expected + 4
			if result != expectedBase {
				t.Errorf("expected %d, got %d", expectedBase, result)
			}
		})
	}
}

func TestClamp(t *testing.T) {
	tests := []struct {
		value    float64
		min      float64
		max      float64
		expected int
	}{
		{value: 5, min: 0, max: 10, expected: 5},
		{value: -5, min: 0, max: 10, expected: 0},
		{value: 15, min: 0, max: 10, expected: 10},
		{value: 85, min: 85, max: 16000, expected: 85},
		{value: 16000, min: 85, max: 16000, expected: 16000},
	}

	for _, tt := range tests {
		result := clamp(tt.value, tt.min, tt.max)
		if result != tt.expected {
			t.Errorf("clamp(%v, %v, %v) = %v, expected %v", tt.value, tt.min, tt.max, result, tt.expected)
		}
	}
}
