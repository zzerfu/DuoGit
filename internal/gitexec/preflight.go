package gitexec

import (
	"bufio"
	"context"
	"fmt"
	"os/exec"
	"sort"
	"strconv"
	"strings"

	"duogit/internal/domain"
)

// ScanOversizedBlobs streams git rev-list --objects --all into git cat-file --batch-check
// to detect blobs strictly larger than maxBytes (defaults to domain.MaxGitBlobBytes = 50MB).
func ScanOversizedBlobs(ctx context.Context, runner *Runner, bareDir string, maxBytes int64) ([]domain.OversizedBlob, error) {
	if maxBytes <= 0 {
		maxBytes = domain.MaxGitBlobBytes
	}
	if runner == nil {
		runner = NewRunner()
	}

	// Skip empty bare repositories with no heads/tags.
	refsRes, err := runner.Run(ctx, RunOptions{}, "--git-dir", bareDir, "for-each-ref", "--format=%(refname)", "refs/heads", "refs/tags")
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(refsRes.Stdout) == "" {
		return nil, nil
	}

	gitBin := runner.gitBinary()
	revCmd := exec.CommandContext(ctx, gitBin, "--git-dir", bareDir, "rev-list", "--objects", "--all")
	configureProcessGroup(revCmd)
	catCmd := exec.CommandContext(ctx, gitBin, "--git-dir", bareDir, "cat-file", "--batch-check=%(objecttype) %(objectname) %(objectsize) %(rest)")
	configureProcessGroup(catCmd)

	revStdout, err := revCmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("create rev-list stdout pipe: %w", err)
	}
	catCmd.Stdin = revStdout
	catStdout, err := catCmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("create cat-file stdout pipe: %w", err)
	}

	if err := revCmd.Start(); err != nil {
		if ctx.Err() != nil {
			return nil, domain.ErrCancelled
		}
		return nil, fmt.Errorf("start rev-list: %w", err)
	}
	if err := catCmd.Start(); err != nil {
		_ = revCmd.Cancel()
		_ = revCmd.Wait()
		if ctx.Err() != nil {
			return nil, domain.ErrCancelled
		}
		return nil, fmt.Errorf("start cat-file: %w", err)
	}

	seen := make(map[string]struct{})
	var blobs []domain.OversizedBlob

	scanner := bufio.NewScanner(catStdout)
	scanner.Buffer(make([]byte, 0, 64*1024), maxScanTokenSize)
	for scanner.Scan() {
		line := scanner.Text()
		fields := strings.SplitN(line, " ", 4)
		if len(fields) < 3 || fields[0] != "blob" {
			continue
		}
		size, parseErr := strconv.ParseInt(fields[2], 10, 64)
		if parseErr != nil || size <= maxBytes {
			continue
		}
		sha := fields[1]
		if _, exists := seen[sha]; exists {
			continue
		}
		seen[sha] = struct{}{}
		path := ""
		if len(fields) == 4 {
			path = fields[3]
		}
		blobs = append(blobs, domain.OversizedBlob{
			SHA:  sha,
			Path: path,
			Size: size,
		})
	}
	scanErr := scanner.Err()
	catWaitErr := catCmd.Wait()
	revWaitErr := revCmd.Wait()

	if ctx.Err() != nil {
		return nil, domain.ErrCancelled
	}
	if scanErr != nil {
		return nil, fmt.Errorf("scan cat-file output: %w", scanErr)
	}
	if catWaitErr != nil {
		return nil, fmt.Errorf("cat-file failed: %w", catWaitErr)
	}
	if revWaitErr != nil {
		return nil, fmt.Errorf("rev-list failed: %w", revWaitErr)
	}

	sort.Slice(blobs, func(i, j int) bool {
		if blobs[i].Size != blobs[j].Size {
			return blobs[i].Size > blobs[j].Size
		}
		return blobs[i].Path < blobs[j].Path
	})
	return blobs, nil
}
