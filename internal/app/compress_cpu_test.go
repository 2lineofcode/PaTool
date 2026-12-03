package app

import (
	"strings"
	"testing"
)

func TestCPUCompressionPreset(t *testing.T) {
	o := compressionOptions{Engine: "cpu", Codec: "hevc", Mode: "quality", Quality: 26, AudioBitrate: -2}
	cmd, err := compressionCommand(o)
	if err != nil {
		t.Fatal(err)
	}
	for _, arg := range []string{"-n -i ${INPUT_FILE}", "-c:v libx265 -preset medium -crf 26", "-c:a copy", "-tag:v hvc1", "-movflags +faststart"} {
		if !strings.Contains(cmd, arg) {
			t.Fatal(arg, cmd)
		}
	}
	for _, arg := range []string{"nvenc", "-cq ", "-rc ", "-multipass ", "-spatial-aq ", "-pix_fmt ", "-vf "} {
		if strings.Contains(cmd, arg) {
			t.Fatal(arg, cmd)
		}
	}
	o.Mode = "bitrate"
	o.VideoBitrate = 1200
	o.AudioBitrate = 96
	o.TargetSizeMB = 500
	cmd, err = compressionCommand(o)
	if err != nil || !strings.Contains(cmd, "-b:v 1200k") || strings.Contains(cmd, "-crf ") {
		t.Fatal(cmd, err)
	}
	for _, invalid := range []compressionOptions{
		{Engine: "shell", Codec: "hevc", Quality: 26},
		{Engine: "cpu", Codec: "av1", Quality: 26},
		{Engine: "cpu", Codec: "hevc", Quality: 26, AudioBitrate: -3},
		{Engine: "cpu", Codec: "hevc", Mode: "bitrate", VideoBitrate: 1200, AudioBitrate: -2, TargetSizeMB: 500},
	} {
		if _, err := normalizeCompression(invalid); err == nil {
			t.Fatal(invalid)
		}
	}
	legacy, err := normalizeCompression(compressionOptions{Codec: "hevc", Quality: 30})
	if err != nil || legacy.Engine != "gpu" || legacy.Container != "mp4" {
		t.Fatal(legacy, err)
	}
}
