package syncer

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	"duogit/internal/domain"
)

func deterministicRandomBytes(n int) []byte {
	out := make([]byte, n)
	var x uint64 = 0x9e3779b97f4a7c15
	for i := 0; i < n; i++ {
		x ^= x << 13
		x ^= x >> 7
		x ^= x << 17
		out[i] = byte(x)
	}
	return out
}

func unzipSingleEntry(t *testing.T, zipBytes []byte, wantName string) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		t.Fatalf("zip.NewReader failed: %v", err)
	}
	if len(zr.File) != 1 {
		t.Fatalf("expected 1 file inside zip, got %d", len(zr.File))
	}
	if zr.File[0].Name != wantName {
		t.Fatalf("zip entry name = %q, want %q", zr.File[0].Name, wantName)
	}
	rc, err := zr.File[0].Open()
	if err != nil {
		t.Fatalf("open zip entry: %v", err)
	}
	defer rc.Close()
	data, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("read zip entry: %v", err)
	}
	return data
}

func TestCreateSplitZipArchive_MultiVolumeAndReassemble(t *testing.T) {
	workDir := t.TempDir()
	payload := deterministicRandomBytes(300 * 1024)
	srcPath := filepath.Join(t.TempDir(), "BigApp-1.0.dmg")
	if err := os.WriteFile(srcPath, payload, 0o600); err != nil {
		t.Fatalf("write src: %v", err)
	}

	const maxVol = 100 * 1024
	vols, cleanup, err := CreateSplitZipArchive(context.Background(), srcPath, "BigApp-1.0.dmg", workDir, maxVol)
	if err != nil {
		t.Fatalf("CreateSplitZipArchive failed: %v", err)
	}
	defer cleanup()

	if len(vols) < 3 {
		t.Fatalf("expected >= 3 volumes, got %d", len(vols))
	}

	var combined bytes.Buffer
	for i, v := range vols {
		wantName := fmt.Sprintf("BigApp-1.0.dmg.zip.%03d", i+1)
		if v.Name != wantName {
			t.Errorf("vol[%d].Name = %q, want %q", i, v.Name, wantName)
		}
		if v.Size <= 0 || v.Size > maxVol {
			t.Errorf("vol[%d].Size = %d, want in (0, %d]", i, v.Size, maxVol)
		}
		partBytes, readErr := os.ReadFile(v.Path)
		if readErr != nil {
			t.Fatalf("read volume %s: %v", v.Path, readErr)
		}
		if int64(len(partBytes)) != v.Size {
			t.Errorf("vol[%d] file len %d != meta Size %d", i, len(partBytes), v.Size)
		}
		combined.Write(partBytes)
	}

	extracted := unzipSingleEntry(t, combined.Bytes(), "BigApp-1.0.dmg")
	if sha256.Sum256(extracted) != sha256.Sum256(payload) || !bytes.Equal(extracted, payload) {
		t.Fatalf("reassembled payload mismatch (got=%d bytes, want=%d bytes)", len(extracted), len(payload))
	}

	cleanup()
	entries, err := os.ReadDir(workDir)
	if err != nil {
		t.Fatalf("read workDir: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected staging dir cleaned up, left: %d", len(entries))
	}
}

func TestCreateSplitZipArchive_SingleVolumeDeflate(t *testing.T) {
	workDir := t.TempDir()
	payload := bytes.Repeat([]byte("DuoGit compressible release archive payload line!\n"), 5000)
	srcPath := filepath.Join(t.TempDir(), "dataset.tar")
	if err := os.WriteFile(srcPath, payload, 0o600); err != nil {
		t.Fatalf("write src: %v", err)
	}

	const maxVol = 100 * 1024
	vols, cleanup, err := CreateSplitZipArchive(context.Background(), srcPath, "dataset.tar", workDir, maxVol)
	if err != nil {
		t.Fatalf("CreateSplitZipArchive failed: %v", err)
	}
	defer cleanup()

	if len(vols) != 1 {
		t.Fatalf("expected compressible payload to fit in 1 volume, got %d", len(vols))
	}
	if vols[0].Name != "dataset.tar.zip" {
		t.Fatalf("single volume name = %q, want dataset.tar.zip", vols[0].Name)
	}
	if vols[0].Size <= 0 || vols[0].Size > maxVol {
		t.Fatalf("single volume size = %d, want in (0, %d]", vols[0].Size, maxVol)
	}

	raw, err := os.ReadFile(vols[0].Path)
	if err != nil {
		t.Fatalf("read single volume: %v", err)
	}
	extracted := unzipSingleEntry(t, raw, "dataset.tar")
	if !bytes.Equal(extracted, payload) {
		t.Fatalf("extracted bytes mismatch")
	}

	cleanup()
	entries, _ := os.ReadDir(workDir)
	if len(entries) != 0 {
		t.Fatalf("expected staging dir cleaned up, left: %d", len(entries))
	}
}

func TestCreateSplitZipArchive_CancelCleansTempDir(t *testing.T) {
	workDir := t.TempDir()
	payload := deterministicRandomBytes(128 * 1024)
	srcPath := filepath.Join(t.TempDir(), "cancel.dmg")
	if err := os.WriteFile(srcPath, payload, 0o600); err != nil {
		t.Fatalf("write src: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, _, err := CreateSplitZipArchive(ctx, srcPath, "cancel.dmg", workDir, 32*1024)
	if !errors.Is(err, domain.ErrCancelled) {
		t.Fatalf("expected domain.ErrCancelled, got %v", err)
	}

	entries, err := os.ReadDir(workDir)
	if err != nil {
		t.Fatalf("read workDir: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected zero staging leftovers after cancel, got %d", len(entries))
	}
}
