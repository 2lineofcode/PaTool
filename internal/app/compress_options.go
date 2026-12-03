package app

import (
	"fmt"
	"math"
)

type compressionOptions struct {
	Engine       string `json:"engine,omitempty"`
	Container    string `json:"container,omitempty"`
	TargetSizeMB int    `json:"targetSizeMB,omitempty"`
	Codec        string `json:"codec"`
	Mode         string `json:"mode"`
	Quality      int    `json:"quality"`
	VideoBitrate int    `json:"videoBitrate"`
	Resolution   string `json:"resolution"`
	FPS          int    `json:"fps"`
	AudioBitrate int    `json:"audioBitrate"`
}

func normalizeCompression(o compressionOptions) (compressionOptions, error) {
	if o.Container == "" {
		o.Container = "mp4"
	}
	if o.Container != "mp4" && o.Container != "mkv" {
		return o, fmt.Errorf("Container harus MP4 atau MKV.")
	}
	if o.Engine == "" {
		o.Engine = "gpu"
	}
	if o.Engine != "gpu" && o.Engine != "cpu" {
		return o, fmt.Errorf("Engine tidak valid.")
	}
	if o.Engine == "cpu" && o.Codec != "hevc" {
		return o, fmt.Errorf("CPU mendukung H.265 (libx265).")
	}
	if o.Mode == "" {
		o.Mode = "quality"
	}
	if o.Resolution == "" {
		o.Resolution = "original"
	}
	if o.AudioBitrate == 0 {
		o.AudioBitrate = 128
	}
	if o.TargetSizeMB > 0 && o.AudioBitrate == -2 {
		return o, fmt.Errorf("Target ukuran memerlukan audio AAC atau tanpa audio; audio copy belum didukung.")
	}
	if o.TargetSizeMB < 0 || o.TargetSizeMB > 100000 || (o.TargetSizeMB > 0 && o.Mode != "bitrate") {
		return o, fmt.Errorf("Target ukuran harus 1–100000 MB dalam mode bitrate.")
	}
	if o.Codec != "h264" && o.Codec != "hevc" && o.Codec != "av1" {
		return o, fmt.Errorf("Codec tidak valid.")
	}
	if (o.Mode != "quality" && o.Mode != "bitrate") || (o.Mode == "quality" && (o.Quality < 18 || o.Quality > 40)) || (o.Mode == "bitrate" && (o.VideoBitrate < 200 || o.VideoBitrate > 50000)) {
		return o, fmt.Errorf("Mode, CQ (18–40), atau bitrate (200–50000 kbps) tidak valid.")
	}
	if o.Resolution != "original" && o.Resolution != "1080" && o.Resolution != "720" && o.Resolution != "480" {
		return o, fmt.Errorf("Resolusi tidak valid.")
	}
	if o.FPS != 0 && o.FPS != 24 && o.FPS != 30 && o.FPS != 60 {
		return o, fmt.Errorf("Batas FPS tidak valid.")
	}
	if o.AudioBitrate != -2 && o.AudioBitrate != -1 && o.AudioBitrate != 64 && o.AudioBitrate != 96 && o.AudioBitrate != 128 && o.AudioBitrate != 160 && o.AudioBitrate != 192 {
		return o, fmt.Errorf("Bitrate audio tidak valid.")
	}
	return o, nil
}

// Only numeric settings and whitelisted encoders enter the command, never free-form arguments.
func compressionCommand(options compressionOptions) (string, error) {
	o, err := normalizeCompression(options)
	if err != nil {
		return "", err
	}
	encoder := map[string]string{"h264": "h264_nvenc", "hevc": "hevc_nvenc", "av1": "av1_nvenc"}[o.Codec]
	rate := fmt.Sprintf("-cq %d -b:v 0", o.Quality)
	if o.Mode == "bitrate" {
		rate = fmt.Sprintf("-b:v %dk -maxrate %dk -bufsize %dk", o.VideoBitrate, o.VideoBitrate*2, o.VideoBitrate*4)
	}
	encoderArgs := "-preset p6 -rc vbr -multipass fullres -spatial-aq 1"
	pixelFormat := " -pix_fmt yuv420p"
	if o.Engine == "cpu" {
		encoder = "libx265"
		encoderArgs = "-preset medium"
		pixelFormat = ""
		if o.Mode == "quality" {
			rate = fmt.Sprintf("-crf %d", o.Quality)
		}
	}
	filters := ""
	if o.Resolution != "original" {
		width := map[string]int{"1080": 1920, "720": 1280, "480": 854}[o.Resolution]
		filters = fmt.Sprintf("scale=w='min(iw,%d)':h='min(ih,%s)':force_original_aspect_ratio=decrease:force_divisible_by=2", width, o.Resolution)
	}
	if o.FPS != 0 {
		if filters != "" {
			filters += ","
		}
		filters += fmt.Sprintf("fps=fps='min(source_fps,%d)'", o.FPS)
	}
	filterArgs := ""
	if filters != "" {
		filterArgs = " -vf \"" + filters + "\""
	}
	audio := "-an"
	if o.AudioBitrate != -1 {
		audio = fmt.Sprintf("-map 0:a:0? -c:a aac -ac 2 -b:a %dk", o.AudioBitrate)
	}
	if o.AudioBitrate == -2 {
		audio = "-map 0:a:0? -c:a copy"
	}
	containerArgs := ""
	if o.Container == "mp4" {
		containerArgs = " -movflags +faststart"
		if o.Codec == "hevc" {
			containerArgs += " -tag:v hvc1"
		}
	}
	return fmt.Sprintf("-nostdin -n -i ${INPUT_FILE} -map 0:v:0 %s -c:v %s %s %s%s%s%s ${OUTPUT_FILE}", audio, encoder, encoderArgs, rate, filterArgs, pixelFormat, containerArgs), nil
}

// Reserve 5% for muxing and rate-control variation; VBR is not a strict byte cap.
func targetCompressionBitrate(o compressionOptions, duration float64) (compressionOptions, error) {
	if duration <= 0 || math.IsNaN(duration) || math.IsInf(duration, 0) {
		return o, fmt.Errorf("Durasi video tidak valid.")
	}
	budget := float64(o.TargetSizeMB)*1e6*8*.95/duration/1000 - float64(max(0, o.AudioBitrate))
	if budget < 200 {
		return o, fmt.Errorf("Target terlalu kecil untuk durasi/audio ini. Naikkan target atau kurangi bitrate audio.")
	}
	o.VideoBitrate = int(min(50000, math.Floor(budget)))
	return o, nil
}
