package app

import (
	"math"
	"strings"
	"testing"
)

func TestTargetCompressionBitrate(t *testing.T) {
	base := compressionOptions{Codec: "hevc", Mode: "bitrate", VideoBitrate: 2500, AudioBitrate: 96, TargetSizeMB: 500}
	for _, tc := range []struct {
		duration float64
		audio    int
		want     int
	}{{3600, 96, 959}, {3600, -1, 1055}, {60, 96, 50000}} {
		o := base
		o.AudioBitrate = tc.audio
		got, err := targetCompressionBitrate(o, tc.duration)
		if err != nil || got.VideoBitrate != tc.want || got.TargetSizeMB != 500 {
			t.Fatal(got, err, tc)
		}
		cmd, err := compressionCommand(got)
		if err != nil || !strings.Contains(cmd, "-b:v ") || strings.Contains(cmd, "-fs ") {
			t.Fatal(cmd, err)
		}
	}
	for _, duration := range []float64{0, -1, math.NaN(), math.Inf(1), 100000} {
		if _, err := targetCompressionBitrate(base, duration); err == nil {
			t.Fatal(duration)
		}
	}
	for _, target := range []int{-1, 100001} {
		o := base
		o.TargetSizeMB = target
		if _, err := normalizeCompression(o); err == nil {
			t.Fatal(target)
		}
	}
	base.Mode = "quality"
	base.Quality = 30
	if _, err := normalizeCompression(base); err == nil {
		t.Fatal("target accepted in CQ mode")
	}
}
