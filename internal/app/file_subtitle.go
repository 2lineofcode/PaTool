package app

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

var errSubtitleSourceChanged = errors.New("subtitle source changed or is in use")

func openSubtitleMuxInput(root *os.Root, name string) (*os.File, error) {
	parts := strings.Split(name, "/")
	for i := range parts {
		info, err := root.Lstat(strings.Join(parts[:i+1], "/"))
		if err != nil || info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("file tidak tersedia atau berupa symlink")
		}
	}
	file, err := root.OpenFile(name, unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	if info, err := file.Stat(); err != nil || !info.Mode().IsRegular() {
		file.Close()
		return nil, fmt.Errorf("bukan file reguler")
	}
	return file, nil
}

func embedSubtitle(ctx context.Context, root *os.Root, video string, subtitles []string, destination string, overwrite bool) (string, error) {
	extension := strings.ToLower(path.Ext(video))
	inputFormat, outputFormat := "matroska", "matroska"
	if extension == ".mp4" {
		inputFormat, outputFormat = "mov", "mp4"
	}
	input, err := openSubtitleMuxInput(root, video)
	if err != nil {
		return "", err
	}
	defer input.Close()
	parent, err := root.OpenRoot(path.Dir(video))
	if err != nil {
		return "", err
	}
	defer parent.Close()
	var source os.FileInfo
	if overwrite {
		destination = path.Base(video)
		if err := unix.Flock(int(input.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
			if err == unix.EWOULDBLOCK {
				return "", errSubtitleSourceChanged
			}
			return "", err
		}
		source, err = input.Stat()
		if err != nil {
			return "", err
		}
	} else if _, err := parent.Lstat(destination); err == nil {
		return "", os.ErrExist
	} else if !os.IsNotExist(err) {
		return "", err
	}

	metadata, err := probeMediaFile(ctx, input)
	if err != nil || metadata.Video == nil {
		return "", fmt.Errorf("video tidak valid")
	}
	args := []string{"-v", "error", "-nostdin", "-y"}
	if overwrite {
		args = append(args, "-xerror")
	}
	args = append(args, "-protocol_whitelist", "file", "-f", inputFormat)
	if extension == ".mp4" {
		args = append(args, "-enable_drefs", "0")
	}
	args = append(args, "-i", "/proc/self/fd/3")
	files := []*os.File{input}
	for _, subtitle := range subtitles {
		captions, err := openSubtitleMuxInput(root, subtitle)
		if err != nil {
			return "", err
		}
		defer captions.Close()
		args = append(args, "-protocol_whitelist", "file", "-format_whitelist", "srt", "-i", "/proc/self/fd/"+strconv.Itoa(3+len(files)))
		files = append(files, captions)
	}
	args = append(args, "-map", "0", "-c", "copy")
	for index := range subtitles {
		track := "s:" + strconv.Itoa(len(metadata.Subtitles)+index)
		args = append(args, "-map", strconv.Itoa(index+1)+":s:0", "-disposition:"+track, "0")
		if extension == ".mp4" {
			args = append(args, "-c:"+track, "mov_text")
		}
	}

	temporary := ".patool-subtitle-" + rand.Text()
	output, err := parent.OpenFile(temporary, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return "", err
	}
	defer parent.Remove(temporary)
	defer output.Close()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ffmpeg", append(args, "-f", outputFormat, "/proc/self/fd/"+strconv.Itoa(3+len(files)))...)
	cmd.ExtraFiles = append(files, output)
	if err := cmd.Run(); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if overwrite {
		if err := output.Chmod(source.Mode().Perm()); err != nil {
			return "", err
		}
		if err := output.Sync(); err != nil {
			return "", err
		}
		if err := output.Close(); err != nil {
			return "", err
		}
		current, err := parent.Lstat(destination)
		if err != nil || !os.SameFile(source, current) || source.Size() != current.Size() || !source.ModTime().Equal(current.ModTime()) {
			return "", errSubtitleSourceChanged
		}
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if err := parent.Rename(temporary, destination); err != nil {
			return "", err
		}
	} else if err := renameFile(parent, temporary, destination); err != nil {
		return "", err
	}
	return path.Join(path.Dir(video), destination), nil
}
