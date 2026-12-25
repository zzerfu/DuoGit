package github

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"duogit/internal/domain"
	"golang.org/x/sync/errgroup"
)

const (
	defaultMinParallelDownloadBytes int64 = 1 << 20 // 1 MiB minimum before splitting HTTP Ranges
	defaultDownloadChunkBytes       int64 = 2 << 20 // 2 MiB work-stealing chunk size
	minDynamicChunkBytes            int64 = 64 << 10
	downloadCopyBufferSize                = 32 * 1024
	maxChunkAttempts                      = 3
	maxRedirectHops                       = 10
)

var errRangeUnsupported = errors.New("server does not support HTTP byte ranges")

// AssetDownloadOptions configures Release asset downloading, including concurrent HTTP Range workers.
type AssetDownloadOptions struct {
	ExpectedSize     int64
	Threads          int
	MinParallelBytes int64 // <= 0 uses 1 MiB
	ChunkSize        int64 // <= 0 uses 2 MiB
	OnProgress       func(downloaded, total, speedBps int64)
}

// AssetDownloadResult summarizes the completed asset download.
type AssetDownloadResult struct {
	BytesWritten int64
	ThreadsUsed  int
	RangeUsed    bool
}

type byteRange struct {
	start int64
	end   int64 // inclusive
}

// DownloadAssetToFile downloads a GitHub Release asset directly into dst.
// When threads > 1 and the target asset meets the minimum size threshold, it resolves
// the GitHub API redirect once (stripping Authorization on cross-host redirects while
// preserving the isolated GitHub proxy transport), probes Range support with bytes=0-0,
// and streams byte-range chunks concurrently via File.WriteAt. If the server does not
// support Range requests, it seamlessly falls back to a single-stream download without
// repeating the request.
func (c *Client) DownloadAssetToFile(
	ctx context.Context,
	owner, repo string,
	assetID int64,
	dst *os.File,
	opts AssetDownloadOptions,
) (AssetDownloadResult, error) {
	if dst == nil {
		return AssetDownloadResult{}, fmt.Errorf("destination file is nil")
	}

	threads := domain.NormalizeDownloadThreads(opts.Threads)
	minParallel := opts.MinParallelBytes
	if minParallel <= 0 {
		minParallel = defaultMinParallelDownloadBytes
	}
	chunkSize := opts.ChunkSize
	if chunkSize <= 0 {
		chunkSize = defaultDownloadChunkBytes
	}

	// Single-thread mode or small file below threshold -> single streaming request.
	if threads <= 1 || (opts.ExpectedSize > 0 && opts.ExpectedSize < minParallel) {
		return c.downloadSingleStreamToFile(ctx, owner, repo, assetID, dst, opts.ExpectedSize, opts.OnProgress)
	}

	apiEndpoint := c.baseURL + "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) +
		"/releases/assets/" + strconv.FormatInt(assetID, 10)

	apiParsed, err := url.Parse(apiEndpoint)
	if err != nil {
		return AssetDownloadResult{}, err
	}

	// Share the isolated GitHub proxy Transport with Timeout: 0, but stop on redirects
	// so we hit api.github.com only once and resolve the final signed CDN URL cleanly.
	noRedirectClient := &http.Client{
		Transport: c.downloadClient.Transport,
		Timeout:   0,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	currentURL := apiEndpoint
	sendAuth := true
	var (
		probeResp *http.Response
		probed    bool
	)

	for hop := 0; hop < maxRedirectHops; hop++ {
		var req *http.Request
		if hop == 0 {
			req, err = c.newRequest(ctx, http.MethodGet, currentURL, "application/octet-stream")
			if err != nil {
				return AssetDownloadResult{}, err
			}
		} else {
			req, err = http.NewRequestWithContext(ctx, http.MethodGet, currentURL, nil)
			if err != nil {
				return AssetDownloadResult{}, err
			}
			req.Header.Set("User-Agent", "DuoGit/1.0")
			req.Header.Set("Range", "bytes=0-0")
			if sendAuth && c.token != "" {
				req.Header.Set("Authorization", "Bearer "+c.token)
			}
		}

		resp, doErr := noRedirectClient.Do(req)
		if doErr != nil {
			return AssetDownloadResult{}, fmt.Errorf("download github asset %d: %w", assetID, doErr)
		}

		if isRedirectStatus(resp.StatusCode) {
			loc := strings.TrimSpace(resp.Header.Get("Location"))
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			_ = resp.Body.Close()
			if loc == "" {
				return AssetDownloadResult{}, fmt.Errorf("download github asset %d: empty redirect location", assetID)
			}
			baseParsed, parseErr := url.Parse(currentURL)
			if parseErr != nil {
				return AssetDownloadResult{}, parseErr
			}
			nextParsed, parseErr := baseParsed.Parse(loc)
			if parseErr != nil {
				return AssetDownloadResult{}, parseErr
			}
			if !strings.EqualFold(nextParsed.Host, apiParsed.Host) {
				sendAuth = false
			}
			currentURL = nextParsed.String()
			continue
		}

		probeResp = resp
		probed = hop > 0
		break
	}

	if probeResp == nil {
		return AssetDownloadResult{}, fmt.Errorf("download github asset %d: stopped after %d redirects", assetID, maxRedirectHops)
	}

	// Empty 0-byte asset probed with Range: bytes=0-0 returns 416 with Content-Range: bytes */0.
	if probeResp.StatusCode == http.StatusRequestedRangeNotSatisfiable {
		total, ok := parseContentRangeTotal(probeResp.Header.Get("Content-Range"))
		_, _ = io.Copy(io.Discard, io.LimitReader(probeResp.Body, 4096))
		_ = probeResp.Body.Close()
		if ok && total == 0 {
			if err := dst.Truncate(0); err != nil {
				return AssetDownloadResult{}, fmt.Errorf("truncate asset file: %w", err)
			}
			if opts.OnProgress != nil {
				opts.OnProgress(0, 0, 0)
			}
			return AssetDownloadResult{BytesWritten: 0, ThreadsUsed: 1, RangeUsed: false}, nil
		}
		// Unexpected 416: fall back cleanly to single-stream download.
		return c.downloadSingleStreamToFile(ctx, owner, repo, assetID, dst, opts.ExpectedSize, opts.OnProgress)
	}

	// Direct 200 OK (either no redirect happened, or CDN ignored Range): stream open response directly.
	if probeResp.StatusCode == http.StatusOK {
		defer probeResp.Body.Close()
		total := opts.ExpectedSize
		if probeResp.ContentLength > 0 {
			total = probeResp.ContentLength
		}
		written, copyErr := streamBodyToFile(ctx, probeResp.Body, dst, total, opts.OnProgress)
		if copyErr != nil {
			return AssetDownloadResult{}, copyErr
		}
		return AssetDownloadResult{BytesWritten: written, ThreadsUsed: 1, RangeUsed: false}, nil
	}

	if !probed || probeResp.StatusCode != http.StatusPartialContent {
		defer probeResp.Body.Close()
		return AssetDownloadResult{}, mapHTTPError(probeResp)
	}

	// 206 Partial Content from bytes=0-0 probe.
	totalSize, hasTotal := parseContentRangeTotal(probeResp.Header.Get("Content-Range"))
	probeBytes, readErr := io.ReadAll(io.LimitReader(probeResp.Body, 16))
	_ = probeResp.Body.Close()
	if readErr != nil {
		return AssetDownloadResult{}, fmt.Errorf("read asset range probe: %w", readErr)
	}
	if !hasTotal || totalSize <= 0 || len(probeBytes) == 0 {
		// Malformed 206 metadata -> safe single-stream fallback.
		return c.downloadSingleStreamToFile(ctx, owner, repo, assetID, dst, opts.ExpectedSize, opts.OnProgress)
	}

	if err := dst.Truncate(totalSize); err != nil {
		return AssetDownloadResult{}, fmt.Errorf("pre-allocate temp asset file: %w", err)
	}
	if _, err := dst.WriteAt(probeBytes, 0); err != nil {
		return AssetDownloadResult{}, fmt.Errorf("write probe byte: %w", err)
	}

	firstOffset := int64(len(probeBytes))
	if firstOffset >= totalSize {
		if opts.OnProgress != nil {
			opts.OnProgress(totalSize, totalSize, 0)
		}
		return AssetDownloadResult{BytesWritten: totalSize, ThreadsUsed: 1, RangeUsed: true}, nil
	}

	// Below minimum parallel size (discovered only after probe when ExpectedSize was 0).
	effectiveThreads := threads
	if totalSize < minParallel {
		effectiveThreads = 1
	}

	ranges := buildByteRanges(firstOffset, totalSize-1, effectiveThreads, chunkSize)
	workerCount := effectiveThreads
	if len(ranges) < workerCount {
		workerCount = len(ranges)
	}
	if workerCount < 1 {
		workerCount = 1
	}

	tracker := newAggregateProgressTracker(totalSize, firstOffset, opts.OnProgress)
	jobs := make(chan byteRange, len(ranges))
	for _, r := range ranges {
		jobs <- r
	}
	close(jobs)

	eg, egCtx := errgroup.WithContext(ctx)
	for w := 0; w < workerCount; w++ {
		eg.Go(func() error {
			buf := make([]byte, downloadCopyBufferSize)
			for br := range jobs {
				if err := egCtx.Err(); err != nil {
					return err
				}
				if err := c.downloadRangeWithRetry(egCtx, currentURL, sendAuth, br, dst, buf, tracker); err != nil {
					return err
				}
			}
			return nil
		})
	}

	if err := eg.Wait(); err != nil {
		if errors.Is(err, errRangeUnsupported) {
			if _, seekErr := dst.Seek(0, io.SeekStart); seekErr != nil {
				return AssetDownloadResult{}, seekErr
			}
			_ = dst.Truncate(0)
			return c.downloadSingleStreamToFile(ctx, owner, repo, assetID, dst, totalSize, opts.OnProgress)
		}
		return AssetDownloadResult{}, err
	}

	tracker.Finish()
	return AssetDownloadResult{
		BytesWritten: totalSize,
		ThreadsUsed:  workerCount,
		RangeUsed:    true,
	}, nil
}

func (c *Client) downloadRangeWithRetry(
	ctx context.Context,
	targetURL string,
	sendAuth bool,
	br byteRange,
	dst *os.File,
	buf []byte,
	tracker *aggregateProgressTracker,
) error {
	expectedLen := br.end - br.start + 1
	var lastErr error

	for attempt := 0; attempt < maxChunkAttempts; attempt++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		written, err := c.downloadSingleRange(ctx, targetURL, sendAuth, br, dst, buf, tracker)
		if err == nil && written == expectedLen {
			return nil
		}
		// Roll back partial progress from a failed attempt before retrying the full chunk.
		if written > 0 {
			tracker.Add(-written)
		}
		if errors.Is(err, errRangeUnsupported) || ctx.Err() != nil {
			return err
		}
		if err == nil {
			err = fmt.Errorf("short range read: got %d of %d bytes", written, expectedLen)
		}
		var appErr *domain.AppError
		if errors.As(err, &appErr) && appErr.StatusCode >= 400 && appErr.StatusCode < 500 && appErr.StatusCode != http.StatusTooManyRequests {
			return err
		}
		lastErr = err
		if attempt < maxChunkAttempts-1 {
			backoff := time.Duration(300*(attempt+1)) * time.Millisecond
			timer := time.NewTimer(backoff)
			select {
			case <-timer.C:
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			}
		}
	}
	return lastErr
}

func (c *Client) downloadSingleRange(
	ctx context.Context,
	targetURL string,
	sendAuth bool,
	br byteRange,
	dst *os.File,
	buf []byte,
	tracker *aggregateProgressTracker,
) (int64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", "DuoGit/1.0")
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", br.start, br.end))
	if sendAuth && c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}

	resp, err := c.downloadClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		return 0, errRangeUnsupported
	}
	if resp.StatusCode != http.StatusPartialContent {
		return 0, mapHTTPError(resp)
	}

	expectedLen := br.end - br.start + 1
	var written int64
	for written < expectedLen {
		if ctx.Err() != nil {
			return written, ctx.Err()
		}
		toRead := len(buf)
		if rem := expectedLen - written; int64(toRead) > rem {
			toRead = int(rem)
		}
		n, readErr := resp.Body.Read(buf[:toRead])
		if n > 0 {
			if _, wErr := dst.WriteAt(buf[:n], br.start+written); wErr != nil {
				return written, fmt.Errorf("write chunk at offset %d: %w", br.start+written, wErr)
			}
			written += int64(n)
			tracker.Add(int64(n))
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return written, readErr
		}
	}
	return written, nil
}

func (c *Client) downloadSingleStreamToFile(
	ctx context.Context,
	owner, repo string,
	assetID int64,
	dst *os.File,
	expectedSize int64,
	cb func(downloaded, total, speedBps int64),
) (AssetDownloadResult, error) {
	rc, contentLen, err := c.DownloadAsset(ctx, owner, repo, assetID)
	if err != nil {
		return AssetDownloadResult{}, err
	}
	defer rc.Close()

	total := expectedSize
	if contentLen > 0 {
		total = contentLen
	}
	written, err := streamBodyToFile(ctx, rc, dst, total, cb)
	if err != nil {
		return AssetDownloadResult{}, err
	}
	return AssetDownloadResult{
		BytesWritten: written,
		ThreadsUsed:  1,
		RangeUsed:    false,
	}, nil
}

func streamBodyToFile(
	ctx context.Context,
	r io.Reader,
	dst *os.File,
	total int64,
	cb func(downloaded, total, speedBps int64),
) (int64, error) {
	tracker := newAggregateProgressTracker(total, 0, cb)
	buf := make([]byte, downloadCopyBufferSize)
	var written int64

	for {
		if ctx.Err() != nil {
			return written, ctx.Err()
		}
		n, readErr := r.Read(buf)
		if n > 0 {
			if _, wErr := dst.WriteAt(buf[:n], written); wErr != nil {
				return written, fmt.Errorf("write asset file: %w", wErr)
			}
			written += int64(n)
			tracker.Add(int64(n))
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return written, readErr
		}
	}
	tracker.Finish()
	return written, nil
}

func buildByteRanges(start, end int64, threads int, preferredChunk int64) []byteRange {
	if end < start {
		return nil
	}
	total := end - start + 1
	if threads <= 1 {
		return []byteRange{{start: start, end: end}}
	}

	chunk := preferredChunk
	useDefaultFloor := chunk <= 0
	if useDefaultFloor {
		chunk = defaultDownloadChunkBytes
	}
	// Shrink chunk size when file is modest so all requested workers participate.
	if maxEvenChunk := (total + int64(threads) - 1) / int64(threads); maxEvenChunk < chunk {
		chunk = maxEvenChunk
	}
	if useDefaultFloor && chunk < minDynamicChunkBytes && total >= minDynamicChunkBytes {
		chunk = minDynamicChunkBytes
	}
	if chunk <= 0 {
		chunk = total
	}

	ranges := make([]byteRange, 0, int((total+chunk-1)/chunk))
	for cur := start; cur <= end; {
		hi := cur + chunk - 1
		if hi > end {
			hi = end
		}
		ranges = append(ranges, byteRange{start: cur, end: hi})
		cur = hi + 1
	}
	return ranges
}

func parseContentRangeTotal(hdr string) (int64, bool) {
	trimmed := strings.TrimSpace(hdr)
	if !strings.HasPrefix(strings.ToLower(trimmed), "bytes ") {
		return 0, false
	}
	_, totalStr, ok := strings.Cut(trimmed, "/")
	if !ok {
		return 0, false
	}
	totalStr = strings.TrimSpace(totalStr)
	if totalStr == "" || totalStr == "*" {
		return 0, false
	}
	total, err := strconv.ParseInt(totalStr, 10, 64)
	if err != nil || total < 0 {
		return 0, false
	}
	return total, true
}

func isRedirectStatus(code int) bool {
	switch code {
	case http.StatusMovedPermanently,
		http.StatusFound,
		http.StatusSeeOther,
		http.StatusTemporaryRedirect,
		http.StatusPermanentRedirect:
		return true
	default:
		return false
	}
}

type aggregateProgressTracker struct {
	total       int64
	transferred atomic.Int64
	startedAt   time.Time
	minInterval time.Duration
	cb          func(downloaded, total, speedBps int64)

	mu       sync.Mutex
	lastEmit time.Time
}

func newAggregateProgressTracker(total, initial int64, cb func(downloaded, total, speedBps int64)) *aggregateProgressTracker {
	now := time.Now()
	t := &aggregateProgressTracker{
		total:       total,
		startedAt:   now,
		lastEmit:    now,
		minInterval: 150 * time.Millisecond,
		cb:          cb,
	}
	t.transferred.Store(initial)
	return t
}

func (t *aggregateProgressTracker) Add(delta int64) {
	cur := t.transferred.Add(delta)
	if t.cb == nil || delta <= 0 {
		return
	}
	now := time.Now()
	t.mu.Lock()
	if now.Sub(t.lastEmit) < t.minInterval {
		t.mu.Unlock()
		return
	}
	t.lastEmit = now
	t.mu.Unlock()

	t.emit(cur, now)
}

func (t *aggregateProgressTracker) Finish() {
	if t.cb == nil {
		return
	}
	cur := t.transferred.Load()
	t.emit(cur, time.Now())
}

func (t *aggregateProgressTracker) emit(cur int64, now time.Time) {
	if cur < 0 {
		cur = 0
	}
	elapsed := now.Sub(t.startedAt).Seconds()
	var speed int64
	if elapsed > 0.001 {
		speed = int64(float64(cur) / elapsed)
	}
	t.cb(cur, t.total, speed)
}
