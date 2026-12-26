package syncer

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"duogit/internal/domain"
	"duogit/internal/gitee"
	"duogit/internal/github"
)

type mockGHReleaseClient struct {
	releases []domain.Release
	payloads map[int64][]byte
}

func (m *mockGHReleaseClient) ListReleases(ctx context.Context, owner, repo string) ([]domain.Release, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return m.releases, nil
}

func (m *mockGHReleaseClient) DownloadAsset(ctx context.Context, owner, repo string, assetID int64) (io.ReadCloser, int64, error) {
	if ctx.Err() != nil {
		return nil, 0, ctx.Err()
	}
	data := m.payloads[assetID]
	return io.NopCloser(bytes.NewReader(data)), int64(len(data)), nil
}

type mockGTReleaseClient struct {
	mu            sync.Mutex
	releases      []domain.Release
	attachFiles   map[int64][]domain.ReleaseAsset
	createdOrder  []string
	createTimes   []time.Time
	uploaded      []string
	uploadedBytes map[string][]byte
	nextID        int64
	createFn      func(ctx context.Context, req gitee.CreateReleaseRequest) (domain.Release, error)
	uploadFn      func(ctx context.Context, releaseID int64, name string, r io.Reader) error
}

func (m *mockGTReleaseClient) ListReleases(ctx context.Context, owner, repo string) ([]domain.Release, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]domain.Release(nil), m.releases...), nil
}

func (m *mockGTReleaseClient) ListAttachFiles(ctx context.Context, owner, repo string, releaseID int64) ([]domain.ReleaseAsset, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]domain.ReleaseAsset(nil), m.attachFiles[releaseID]...), nil
}

func (m *mockGTReleaseClient) CreateRelease(ctx context.Context, owner, repo string, req gitee.CreateReleaseRequest) (domain.Release, error) {
	m.mu.Lock()
	fn := m.createFn
	m.mu.Unlock()
	if fn != nil {
		return fn(ctx, req)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextID++
	id := m.nextID
	m.createdOrder = append(m.createdOrder, req.TagName)
	m.createTimes = append(m.createTimes, time.Now())
	return domain.Release{ID: id, TagName: req.TagName, Name: req.Name, Body: req.Body}, nil
}

func (m *mockGTReleaseClient) UploadAttachFile(ctx context.Context, owner, repo string, releaseID int64, fileName string, fileSize int64, content io.Reader) (domain.ReleaseAsset, error) {
	m.mu.Lock()
	fn := m.uploadFn
	m.mu.Unlock()
	if fn != nil {
		if err := fn(ctx, releaseID, fileName, content); err != nil {
			return domain.ReleaseAsset{}, err
		}
	} else {
		data, err := io.ReadAll(content)
		if err != nil {
			return domain.ReleaseAsset{}, err
		}
		if int64(len(data)) != fileSize {
			return domain.ReleaseAsset{}, errors.New("size mismatch")
		}
		m.mu.Lock()
		if m.uploadedBytes == nil {
			m.uploadedBytes = make(map[string][]byte)
		}
		m.uploadedBytes[fileName] = data
		m.mu.Unlock()
	}
	m.mu.Lock()
	m.uploaded = append(m.uploaded, fileName)
	m.mu.Unlock()
	return domain.ReleaseAsset{ID: 500, Name: fileName, Size: fileSize}, nil
}

func testPair() domain.RepoPair {
	return domain.RepoPair{
		Key:    "alice/demo",
		GitHub: &domain.Repo{Owner: "alice", Name: "demo", DefaultBranch: "main"},
		Gitee:  &domain.Repo{Owner: "alice-gt", Path: "demo", DefaultBranch: "main"},
	}
}

func TestReleaseSyncer_ChronologicalOrderAndThrottle(t *testing.T) {
	gh := &mockGHReleaseClient{
		releases: []domain.Release{
			{ID: 3, TagName: "v3.0.0", PublishedAt: "2026-12-03T00:00:00Z"},
			{ID: 4, TagName: "v4.0.0-draft", Draft: true, PublishedAt: "2026-12-04T00:00:00Z"},
			{ID: 1, TagName: "v1.0.0", PublishedAt: "2026-12-01T00:00:00Z"},
			{ID: 2, TagName: "v2.0.0", PublishedAt: "2026-12-02T00:00:00Z"},
		},
	}
	gt := &mockGTReleaseClient{nextID: 100}
	rs := NewReleaseSyncer(gh, gt, t.TempDir(), nil, make(chan struct{}, 2)).WithThrottle(30*time.Millisecond, 40*time.Millisecond)

	res, err := rs.SyncRepoReleases(context.Background(), ReleaseSyncParams{
		TaskID:  "t1",
		Pair:    testPair(),
		Options: domain.SyncOptions{SyncReleases: true},
	})
	if err != nil {
		t.Fatalf("SyncRepoReleases failed: %v", err)
	}
	if res.CreatedReleases != 3 || res.Diff.SkippedDrafts != 1 {
		t.Fatalf("unexpected result: %+v", res)
	}
	want := []string{"v3.0.0", "v2.0.0", "v1.0.0"}
	if len(gt.createdOrder) != len(want) {
		t.Fatalf("createdOrder = %v, want %v", gt.createdOrder, want)
	}
	for i := range want {
		if gt.createdOrder[i] != want[i] {
			t.Errorf("order[%d] = %s, want %s", i, gt.createdOrder[i], want[i])
		}
	}
	for i := 1; i < len(gt.createTimes); i++ {
		if gap := gt.createTimes[i].Sub(gt.createTimes[i-1]); gap < 25*time.Millisecond {
			t.Errorf("expected throttle gap >= 25ms, got %v", gap)
		}
	}
}

func TestReleaseSyncer_IncrementalPatchAssetsWithoutRecreatingRelease(t *testing.T) {
	cacheDir := t.TempDir()
	gh := &mockGHReleaseClient{
		releases: []domain.Release{
			{
				ID: 1, TagName: "v1.0.0", PublishedAt: "2026-12-01T00:00:00Z",
				Assets: []domain.ReleaseAsset{
					{ID: 10, Name: "existing.zip", Size: 5},
					{ID: 11, Name: "missing.bin", Size: 11},
				},
			},
		},
		payloads: map[int64][]byte{
			11: []byte("hello-asset"),
		},
	}
	gt := &mockGTReleaseClient{
		releases: []domain.Release{{ID: 777, TagName: "v1.0.0"}},
		attachFiles: map[int64][]domain.ReleaseAsset{
			777: {{ID: 1, Name: "existing.zip", Size: 5}},
		},
	}

	rs := NewReleaseSyncer(gh, gt, cacheDir, nil, nil).WithThrottle(0, 0)
	res, err := rs.SyncRepoReleases(context.Background(), ReleaseSyncParams{
		TaskID:  "t-inc",
		Pair:    testPair(),
		Options: domain.SyncOptions{SyncReleases: true},
	})
	if err != nil {
		t.Fatalf("SyncRepoReleases failed: %v", err)
	}
	if len(gt.createdOrder) != 0 || res.CreatedReleases != 0 {
		t.Fatalf("expected existing release not recreated, created=%v", gt.createdOrder)
	}
	if res.UploadedAssets != 1 || len(gt.uploaded) != 1 || gt.uploaded[0] != "missing.bin" {
		t.Fatalf("expected only missing.bin uploaded, got %v", gt.uploaded)
	}
	if string(gt.uploadedBytes["missing.bin"]) != "hello-asset" {
		t.Fatalf("unexpected uploaded content: %q", string(gt.uploadedBytes["missing.bin"]))
	}

	// Ensure temporary cache files were cleaned up.
	entries, _ := os.ReadDir(filepath.Join(cacheDir, "tmp-assets"))
	if len(entries) != 0 {
		t.Fatalf("expected temp asset files cleaned up, left: %d", len(entries))
	}
}

func TestReleaseSyncer_Preflight100MBAnd1GB_SkipOversizedMode(t *testing.T) {
	gh := &mockGHReleaseClient{
		releases: []domain.Release{
			{
				ID: 1, TagName: "v1.0.0", PublishedAt: "2026-12-01T00:00:00Z",
				Assets: []domain.ReleaseAsset{
					{ID: 1, Name: "ok.bin", Size: 10},
					{ID: 2, Name: "too-big.bin", Size: 200},
				},
			},
			{
				ID: 2, TagName: "v2.0.0", PublishedAt: "2026-12-02T00:00:00Z",
				Assets: []domain.ReleaseAsset{
					{ID: 3, Name: "pushes-total-over.bin", Size: 90},
				},
			},
		},
		payloads: map[int64][]byte{
			1: bytes.Repeat([]byte("o"), 10),
			2: bytes.Repeat([]byte("b"), 200),
			3: bytes.Repeat([]byte("p"), 90),
		},
	}
	gt := &mockGTReleaseClient{
		nextID: 10,
		releases: []domain.Release{
			{ID: 9, TagName: "v0.9.0"},
		},
		attachFiles: map[int64][]domain.ReleaseAsset{
			9: {{ID: 1, Name: "old.bin", Size: 100}},
		},
	}

	rs := NewReleaseSyncer(gh, gt, t.TempDir(), nil, nil).WithThrottle(0, 0)

	// Without skipOversizedAssets -> preflight blocks before creating any release.
	_, err := rs.SyncRepoReleases(context.Background(), ReleaseSyncParams{
		TaskID:            "t-block",
		Pair:              testPair(),
		Options:           domain.SyncOptions{SyncReleases: true, SkipOversizedAssets: false},
		MaxAssetBytes:     100,
		MaxRepoTotalBytes: 150,
	})
	if !errors.Is(err, domain.ErrFileTooLarge) {
		t.Fatalf("expected ErrFileTooLarge when skip disabled, got %v", err)
	}
	if len(gt.createdOrder) != 0 {
		t.Fatalf("expected zero writes when preflight blocks")
	}

	// With skipOversizedAssets=true -> both releases created, only ok.bin uploaded, 2 skipped.
	res, err := rs.SyncRepoReleases(context.Background(), ReleaseSyncParams{
		TaskID:            "t-skip",
		Pair:              testPair(),
		Options:           domain.SyncOptions{SyncReleases: true, SkipOversizedAssets: true},
		MaxAssetBytes:     100,
		MaxRepoTotalBytes: 150,
	})
	if err != nil {
		t.Fatalf("expected success with SkipOversizedAssets=true, got %v", err)
	}
	if res.CreatedReleases != 2 || res.UploadedAssets != 1 || len(res.SkippedAssets) != 2 {
		t.Fatalf("unexpected skip result: %+v", res)
	}
}

func TestReleaseSyncer_GiteeWriteCapAndCancel(t *testing.T) {
	var inFlight atomic.Int32
	var maxInFlight atomic.Int32
	sem := make(chan struct{}, 2)

	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			gh := &mockGHReleaseClient{
				releases: []domain.Release{{ID: int64(idx + 1), TagName: "v1.0.0", PublishedAt: "2026-12-01T00:00:00Z"}},
			}
			gt := &mockGTReleaseClient{
				createFn: func(ctx context.Context, req gitee.CreateReleaseRequest) (domain.Release, error) {
					cur := inFlight.Add(1)
					defer inFlight.Add(-1)
					for {
						prev := maxInFlight.Load()
						if cur <= prev || maxInFlight.CompareAndSwap(prev, cur) {
							break
						}
					}
					select {
					case <-time.After(30 * time.Millisecond):
						return domain.Release{ID: 1, TagName: req.TagName}, nil
					case <-ctx.Done():
						return domain.Release{}, ctx.Err()
					}
				},
			}
			rs := NewReleaseSyncer(gh, gt, t.TempDir(), nil, sem).WithThrottle(0, 0)
			if _, err := rs.SyncRepoReleases(context.Background(), ReleaseSyncParams{
				TaskID:  "cap",
				Pair:    testPair(),
				Options: domain.SyncOptions{SyncReleases: true},
			}); err != nil {
				t.Errorf("unexpected err: %v", err)
			}
		}(i)
	}
	wg.Wait()

	if maxInFlight.Load() > 2 {
		t.Fatalf("gitee write concurrency exceeded 2: got %d", maxInFlight.Load())
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	rs := NewReleaseSyncer(&mockGHReleaseClient{}, &mockGTReleaseClient{}, t.TempDir(), nil, sem).WithThrottle(0, 0)
	if _, err := rs.SyncRepoReleases(ctx, ReleaseSyncParams{
		TaskID:  "cancel",
		Pair:    testPair(),
		Options: domain.SyncOptions{SyncReleases: true},
	}); !errors.Is(err, domain.ErrCancelled) {
		t.Fatalf("expected ErrCancelled, got %v", err)
	}
}

func TestReleaseSyncer_ParallelRangeDownloadEndToEnd(t *testing.T) {
	// 1.5 MiB payload crosses the default 1 MiB multi-thread threshold.
	payload := bytes.Repeat([]byte("DuoGit-Range-Sync!"), 90*1024)
	var rangeReqCount atomic.Int32

	cdn := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "" && r.Header.Get("Range") != "bytes=0-0" {
			rangeReqCount.Add(1)
		}
		http.ServeContent(w, r, "bundle.dmg", time.Unix(1700000000, 0), bytes.NewReader(payload))
	}))
	defer cdn.Close()

	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/repos/alice/demo/releases" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `[{"id":1,"tag_name":"v1.0.0","name":"v1.0.0","published_at":"2026-12-01T00:00:00Z","assets":[{"id":901,"name":"bundle.dmg","size":`+
				itoaInt(len(payload))+`}]}]`)
			return
		}
		if r.URL.Path == "/repos/alice/demo/releases/assets/901" {
			http.Redirect(w, r, cdn.URL+"/bundle.dmg", http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer api.Close()

	ghClient := github.NewClient(api.URL, "ghp_test", api.Client())
	gt := &mockGTReleaseClient{nextID: 50}
	rs := NewReleaseSyncer(ghClient, gt, t.TempDir(), nil, nil).WithThrottle(0, 0)

	res, err := rs.SyncRepoReleases(context.Background(), ReleaseSyncParams{
		TaskID:          "t-parallel",
		Pair:            testPair(),
		Options:         domain.SyncOptions{SyncReleases: true},
		DownloadThreads: 4,
	})
	if err != nil {
		t.Fatalf("SyncRepoReleases parallel download failed: %v", err)
	}
	if res.CreatedReleases != 1 || res.UploadedAssets != 1 {
		t.Fatalf("unexpected result: %+v", res)
	}
	if rangeReqCount.Load() < 2 {
		t.Fatalf("expected multi-threaded Range requests (>=2), got %d", rangeReqCount.Load())
	}
	if !bytes.Equal(gt.uploadedBytes["bundle.dmg"], payload) {
		t.Fatalf("uploaded asset bytes mismatch (got=%d want=%d)", len(gt.uploadedBytes["bundle.dmg"]), len(payload))
	}
}

func TestReleaseSyncer_SplitOversizedAndResumePartialVolumes(t *testing.T) {
	cacheDir := t.TempDir()
	payload := deterministicRandomBytes(150 * 1024)

	const (
		maxAsset   = 100 * 1024
		splitVol   = 60 * 1024
		maxRepoTot = 1024 * 1024
	)

	gh := &mockGHReleaseClient{
		releases: []domain.Release{
			{
				ID: 1, TagName: "v1.0.0", PublishedAt: "2026-12-01T00:00:00Z",
				Assets: []domain.ReleaseAsset{
					{ID: 77, Name: "app.dmg", Size: int64(len(payload))},
				},
			},
		},
		payloads: map[int64][]byte{
			77: payload,
		},
	}

	// Run 1: Split-volume mode uploads app.dmg.zip.001..NNN (each <= 60 KiB) that reassemble to exact payload.
	gt1 := &mockGTReleaseClient{nextID: 100}
	rs1 := NewReleaseSyncer(gh, gt1, cacheDir, nil, nil).WithThrottle(0, 0)
	res1, err := rs1.SyncRepoReleases(context.Background(), ReleaseSyncParams{
		TaskID:            "t-split-1",
		Pair:              testPair(),
		Options:           domain.SyncOptions{SyncReleases: true, OversizedPolicy: domain.OversizedPolicySplit},
		MaxAssetBytes:     maxAsset,
		SplitVolumeBytes:  splitVol,
		MaxRepoTotalBytes: maxRepoTot,
	})
	if err != nil {
		t.Fatalf("split sync run 1 failed: %v", err)
	}
	if res1.CreatedReleases != 1 || res1.UploadedAssets < 3 || len(res1.SkippedAssets) != 0 {
		t.Fatalf("unexpected run 1 result: %+v", res1)
	}

	var combined1 bytes.Buffer
	for i, name := range gt1.uploaded {
		part := gt1.uploadedBytes[name]
		if int64(len(part)) > splitVol {
			t.Fatalf("uploaded volume %s exceeded splitVol: %d > %d", name, len(part), splitVol)
		}
		if i == 0 && name != "app.dmg.zip.001" {
			t.Fatalf("expected first volume app.dmg.zip.001, got %s", name)
		}
		combined1.Write(part)
	}
	extracted1 := unzipSingleEntry(t, combined1.Bytes(), "app.dmg")
	if !bytes.Equal(extracted1, payload) {
		t.Fatalf("run 1 reassembled archive mismatch")
	}

	entries, _ := os.ReadDir(filepath.Join(cacheDir, "tmp-assets"))
	if len(entries) != 0 {
		t.Fatalf("expected tmp-assets clean after split sync, left: %d", len(entries))
	}

	// Run 2: Resume when app.dmg.zip.001 is already uploaded with matching size -> only upload remaining volumes.
	part1Bytes := gt1.uploadedBytes["app.dmg.zip.001"]
	gt2 := &mockGTReleaseClient{
		releases: []domain.Release{{ID: 888, TagName: "v1.0.0"}},
		attachFiles: map[int64][]domain.ReleaseAsset{
			888: {{ID: 1, Name: "app.dmg.zip.001", Size: int64(len(part1Bytes))}},
		},
	}
	rs2 := NewReleaseSyncer(gh, gt2, cacheDir, nil, nil).WithThrottle(0, 0)
	res2, err := rs2.SyncRepoReleases(context.Background(), ReleaseSyncParams{
		TaskID:            "t-split-resume",
		Pair:              testPair(),
		Options:           domain.SyncOptions{SyncReleases: true, OversizedPolicy: domain.OversizedPolicySplit},
		MaxAssetBytes:     maxAsset,
		SplitVolumeBytes:  splitVol,
		MaxRepoTotalBytes: maxRepoTot,
	})
	if err != nil {
		t.Fatalf("split resume run 2 failed: %v", err)
	}
	if res2.CreatedReleases != 0 {
		t.Fatalf("expected existing release reused, got created=%d", res2.CreatedReleases)
	}
	if res2.UploadedAssets != len(gt1.uploaded)-1 {
		t.Fatalf("expected %d remaining volumes uploaded, got %d (%v)", len(gt1.uploaded)-1, res2.UploadedAssets, gt2.uploaded)
	}
	for _, name := range gt2.uploaded {
		if name == "app.dmg.zip.001" {
			t.Fatalf("expected app.dmg.zip.001 to be skipped on resume")
		}
	}

	var combined2 bytes.Buffer
	combined2.Write(part1Bytes)
	for _, name := range gt2.uploaded {
		combined2.Write(gt2.uploadedBytes[name])
	}
	extracted2 := unzipSingleEntry(t, combined2.Bytes(), "app.dmg")
	if !bytes.Equal(extracted2, payload) {
		t.Fatalf("resumed reassembled archive mismatch")
	}

	// Run 3: Explicit OversizedPolicySkip skips the 150 KiB asset without uploading anything.
	gt3 := &mockGTReleaseClient{nextID: 300}
	rs3 := NewReleaseSyncer(gh, gt3, cacheDir, nil, nil).WithThrottle(0, 0)
	res3, err := rs3.SyncRepoReleases(context.Background(), ReleaseSyncParams{
		TaskID:            "t-skip-policy",
		Pair:              testPair(),
		Options:           domain.SyncOptions{SyncReleases: true, OversizedPolicy: domain.OversizedPolicySkip},
		MaxAssetBytes:     maxAsset,
		SplitVolumeBytes:  splitVol,
		MaxRepoTotalBytes: maxRepoTot,
	})
	if err != nil {
		t.Fatalf("skip policy run 3 failed: %v", err)
	}
	if res3.CreatedReleases != 1 || res3.UploadedAssets != 0 || len(res3.SkippedAssets) != 1 {
		t.Fatalf("unexpected run 3 skip result: %+v", res3)
	}
}

func itoaInt(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
