package service

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func TestBridgeTrafficAdmission(t *testing.T) {
	for _, level := range []int{0, 1, 2, 3, 4, 5} {
		b := BridgeTraffic{At: 1000, Level: level}
		require.True(t, b.valid(1180))
		require.False(t, b.valid(1181))
		require.False(t, b.valid(970))
		require.Equal(t, level, b.conservative(1100).Level)
		require.Equal(t, max(1, level), b.conservative(1300).Level)
	}
	require.False(t, BridgeTraffic{At: 1000, Level: 6}.valid(1000))
	require.False(t, BridgeTraffic{At: 1000, Used: -1}.valid(1000))
	require.Equal(t, 1, BridgeTraffic{}.conservative(1000).Level)
}
