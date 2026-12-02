package app

import (
	"context"
	"fmt"
	"math"
	"os"
	"strings"
)

type compressionSample struct {
	Start          float64 `json:"start"`
	Duration       float64 `json:"duration"`
	SourceDuration float64 `json:"sourceDuration"`
}

func sampleDuration(source, start float64) (float64, error) {
	if math.IsNaN(source) || math.IsInf(source, 0) || source <= 0 || math.IsNaN(start) || math.IsInf(start, 0) || start < 0 || start >= source {
		return 0, fmt.Errorf("Waktu mulai harus berada di dalam durasi video.")
	}
	return min(60, source-start), nil
}

func probeCompressionDuration(ctx context.Context, root *os.Root, name string) (float64, error) {
	file, err := root.Open(name)
	if err != nil {
		return 0, err
	}
	defer file.Close()
	metadata, err := probeMediaFile(ctx, file)
	if err != nil {
		return 0, err
	}
	return metadata.Duration, nil
}

func compressionSampleCommand(command string, sample compressionSample) string {
	command = strings.Replace(command, "-i ${INPUT_FILE}", fmt.Sprintf("-ss %.3f -i ${INPUT_FILE}", sample.Start), 1)
	return strings.Replace(command, " -map 0:v:0", fmt.Sprintf(" -t %.3f -map 0:v:0", sample.Duration), 1)
}
