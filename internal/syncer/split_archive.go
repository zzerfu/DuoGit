package syncer

import (
	"archive/zip"
	"compress/flate"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"duogit/internal/domain"
)

// SplitVolume represents one generated archive file ready for upload to Gitee Releases.
type SplitVolume struct {
	Name string
	Path string
	Size int64
}

var precompressedExtensions = map[string]struct{}{
	".zip": {}, ".dmg": {}, ".7z": {}, ".gz": {}, ".tgz": {}, ".xz": {},
	".bz2": {}, ".zst": {}, ".rar": {}, ".png": {}, ".jpg": {}, ".jpeg": {},
	".webp": {}, ".mp4": {}, ".mkv": {}, ".mov": {}, ".pkg": {}, ".deb": {},
	".rpm": {}, ".apk": {}, ".ipa": {}, ".jar": {}, ".whl": {},
}

func chooseZipMethod(fileName string) uint16 {
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(fileName)))
	if _, alreadyCompressed := precompressedExtensions[ext]; alreadyCompressed {
		return zip.Store
	}
	return zip.Deflate
}

// CreateSplitZipArchive streams srcPath into a valid standard ZIP archive split across
// sequential volumes of at most maxVolumeBytes each.
// - If the resulting ZIP fits into 1 volume, it is named "<origName>.zip".
// - If it spans N >= 2 volumes, they are named "<origName>.zip.001" .. "<origName>.zip.NNN",
//   which can be extracted directly by 7-Zip/Keka/Bandizip or merged with `cat *.zip.* > out.zip && unzip out.zip`.
func CreateSplitZipArchive(
	ctx context.Context,
	srcPath string,
	origName string,
	workDir string,
	maxVolumeBytes int64,
) ([]SplitVolume, func(), error) {
	if maxVolumeBytes <= 0 {
		maxVolumeBytes = domain.DefaultSplitVolumeBytes
	}
	src, err := os.Open(srcPath)
	if err != nil {
		return nil, nil, fmt.Errorf("open source asset for split compression: %w", err)
	}
	defer src.Close()

	fi, err := src.Stat()
	if err != nil {
		return nil, nil, fmt.Errorf("stat source asset: %w", err)
	}

	if err := os.MkdirAll(workDir, 0o700); err != nil {
		return nil, nil, fmt.Errorf("create split work dir: %w", err)
	}
	stageDir, err := os.MkdirTemp(workDir, "duogit-split-*")
	if err != nil {
		return nil, nil, fmt.Errorf("create split staging dir: %w", err)
	}
	cleanup := func() {
		_ = os.RemoveAll(stageDir)
	}

	sw := &splitVolumeWriter{
		ctx:            ctx,
		dir:            stageDir,
		maxVolumeBytes: maxVolumeBytes,
	}

	zw := zip.NewWriter(sw)
	zw.RegisterCompressor(zip.Deflate, func(out io.Writer) (io.WriteCloser, error) {
		return flate.NewWriter(out, flate.BestSpeed)
	})

	baseName := filepath.Base(strings.TrimSpace(origName))
	if baseName == "" || baseName == "." || baseName == string(filepath.Separator) {
		baseName = "asset.bin"
	}

	hdr := &zip.FileHeader{
		Name:     baseName,
		Method:   chooseZipMethod(baseName),
		Modified: fi.ModTime(),
	}
	entryWriter, err := zw.CreateHeader(hdr)
	if err != nil {
		_ = zw.Close()
		_ = sw.Close()
		cleanup()
		return nil, nil, fmt.Errorf("create zip entry header: %w", err)
	}

	buf := make([]byte, 64*1024)
	for {
		if ctx != nil && ctx.Err() != nil {
			_ = zw.Close()
			_ = sw.Close()
			cleanup()
			return nil, nil, domain.ErrCancelled
		}
		n, readErr := src.Read(buf)
		if n > 0 {
			if _, wErr := entryWriter.Write(buf[:n]); wErr != nil {
				_ = zw.Close()
				_ = sw.Close()
				cleanup()
				return nil, nil, normalizeCancel(ctx, wErr)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			_ = zw.Close()
			_ = sw.Close()
			cleanup()
			return nil, nil, fmt.Errorf("read source asset: %w", readErr)
		}
	}

	if err := zw.Close(); err != nil {
		_ = sw.Close()
		cleanup()
		return nil, nil, normalizeCancel(ctx, fmt.Errorf("finalize zip archive: %w", err))
	}
	if err := sw.Close(); err != nil {
		cleanup()
		return nil, nil, fmt.Errorf("close split volume: %w", err)
	}

	if len(sw.parts) == 0 {
		cleanup()
		return nil, nil, fmt.Errorf("split compression produced zero volumes")
	}

	volumes := make([]SplitVolume, len(sw.parts))
	for i, part := range sw.parts {
		name := baseName + ".zip"
		if len(sw.parts) > 1 {
			name = fmt.Sprintf("%s.zip.%03d", baseName, i+1)
		}
		volumes[i] = SplitVolume{
			Name: name,
			Path: part.path,
			Size: part.size,
		}
	}
	return volumes, cleanup, nil
}

type splitPartMeta struct {
	path string
	size int64
}

type splitVolumeWriter struct {
	ctx            context.Context
	dir            string
	maxVolumeBytes int64

	curFile *os.File
	curSize int64
	parts   []splitPartMeta
}

func (w *splitVolumeWriter) Write(p []byte) (int, error) {
	if w.ctx != nil && w.ctx.Err() != nil {
		return 0, domain.ErrCancelled
	}
	totalWritten := 0
	for len(p) > 0 {
		if w.ctx != nil && w.ctx.Err() != nil {
			return totalWritten, domain.ErrCancelled
		}
		if w.curFile == nil || w.curSize >= w.maxVolumeBytes {
			if err := w.rotate(); err != nil {
				return totalWritten, err
			}
		}
		remain := w.maxVolumeBytes - w.curSize
		chunk := p
		if int64(len(chunk)) > remain {
			chunk = p[:remain]
		}
		n, err := w.curFile.Write(chunk)
		totalWritten += n
		w.curSize += int64(n)
		w.parts[len(w.parts)-1].size = w.curSize
		if err != nil {
			return totalWritten, err
		}
		p = p[n:]
	}
	return totalWritten, nil
}

func (w *splitVolumeWriter) rotate() error {
	if w.curFile != nil {
		if err := w.curFile.Close(); err != nil {
			return err
		}
		w.curFile = nil
	}
	idx := len(w.parts) + 1
	partPath := filepath.Join(w.dir, fmt.Sprintf("part-%03d", idx))
	f, err := os.OpenFile(partPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("create split volume %d: %w", idx, err)
	}
	w.curFile = f
	w.curSize = 0
	w.parts = append(w.parts, splitPartMeta{path: partPath, size: 0})
	return nil
}

func (w *splitVolumeWriter) Close() error {
	if w.curFile == nil {
		return nil
	}
	err := w.curFile.Close()
	w.curFile = nil
	return err
}
