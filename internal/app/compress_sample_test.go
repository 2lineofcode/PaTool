package app

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
)

func TestCompressionSample(t *testing.T) {
	for _, tc := range []struct{ source, start, duration float64 }{{3600, 120, 60}, {30, 0, 30}, {75, 65, 10}} {
		duration, err := sampleDuration(tc.source, tc.start)
		if err != nil || duration != tc.duration {
			t.Fatal(tc, duration, err)
		}
		command, _ := compressionCommand(compressionOptions{Codec: "hevc", Quality: 30})
		command = compressionSampleCommand(command, compressionSample{Start: tc.start, Duration: duration})
		if !strings.Contains(command, "-ss ") || !strings.Contains(command, " -t ") || !strings.HasSuffix(command, "${OUTPUT_FILE}") {
			t.Fatal(command)
		}
	}
	for _, tc := range [][2]float64{{0, 0}, {60, -1}, {60, 60}, {60, 61}, {math.NaN(), 0}, {60, math.Inf(1)}} {
		if _, err := sampleDuration(tc[0], tc[1]); err == nil {
			t.Fatal(tc)
		}
	}
}

func TestCompressionSampleMetadata(t *testing.T) {
	var task ffmateTask
	data := `{"uuid":"a15aad55-38b9-43d7-90f5-e87e96980d02","status":"DONE_SUCCESSFUL","labels":["patool-compress"],"inputFile":{"raw":"/downloads/source.mp4"},"outputFile":{"raw":"/downloads/sample-hevc-test.mp4"},"metadata":{"patoolSample":{"start":120,"duration":60,"sourceDuration":3600},"patoolCompression":{"codec":"hevc"}}}`
	if err := json.Unmarshal([]byte(data), &task); err != nil {
		t.Fatal(err)
	}
	job, ok := task.job()
	if !ok || job.Sample == nil || job.Sample.Start != 120 || job.Sample.Duration != 60 || job.Sample.SourceDuration != 3600 || job.Options.Codec != "hevc" {
		t.Fatal(job, ok)
	}
}
