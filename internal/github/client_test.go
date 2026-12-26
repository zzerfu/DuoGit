package github

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"duogit/internal/domain"
)

func mustReadFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return b
}

func TestGetUser_ClassicAndFineGrainedAndUnauthorized(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get("Authorization") {
		case "Bearer ghp_classic":
			w.Header().Set("X-OAuth-Scopes", "repo, read:user")
			_, _ = w.Write([]byte(`{"login":"alice","name":"Alice"}`))
		case "Bearer github_pat_fg":
			_, _ = w.Write([]byte(`{"login":"alice","name":"Alice"}`))
		default:
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"message":"Bad credentials"}`))
		}
	}))
	defer srv.Close()

	classic, err := NewClient(srv.URL, "ghp_classic", srv.Client()).GetUser(context.Background())
	if err != nil || !classic.Connected || len(classic.Scopes) != 2 || classic.Scopes[0] != "repo" {
		t.Fatalf("classic GetUser failed: %+v err=%v", classic, err)
	}

	fg, err := NewClient(srv.URL, "github_pat_fg", srv.Client()).GetUser(context.Background())
	if err != nil || !fg.Connected || fg.ScopeNote == "" {
		t.Fatalf("fine-grained GetUser expected ScopeNote, got %+v err=%v", fg, err)
	}

	_, err = NewClient(srv.URL, "bad", srv.Client()).GetUser(context.Background())
	if !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized, got %v", err)
	}
}

func TestListRepos_LinkPagination(t *testing.T) {
	page1 := mustReadFixture(t, "repos_page1.json")
	page2 := mustReadFixture(t, "repos_page2.json")

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") == "2" {
			_, _ = w.Write(page2)
			return
		}
		w.Header().Set("Link", fmt.Sprintf(`<%s/user/repos?page=2>; rel="next", <%s/user/repos?page=2>; rel="last"`, srv.URL, srv.URL))
		_, _ = w.Write(page1)
	}))
	defer srv.Close()

	repos, err := NewClient(srv.URL, "tok", srv.Client()).ListRepos(context.Background())
	if err != nil {
		t.Fatalf("ListRepos error: %v", err)
	}
	if len(repos) != 2 || repos[0].FullName != "alice/duogit-cli" || repos[1].FullName != "alice/notes" {
		t.Fatalf("unexpected repos: %+v", repos)
	}
}

func TestListReleasesAndRateLimit(t *testing.T) {
	relFixture := mustReadFixture(t, "releases.json")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "limited") {
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"message":"API rate limit exceeded"}`))
			return
		}
		_, _ = w.Write(relFixture)
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "tok", srv.Client())
	rels, err := c.ListReleases(context.Background(), "alice", "duogit-cli")
	if err != nil || len(rels) != 1 || len(rels[0].Assets) != 1 {
		t.Fatalf("ListReleases unexpected: %+v err=%v", rels, err)
	}

	_, err = c.ListReleases(context.Background(), "alice", "limited")
	if !errors.Is(err, domain.ErrRateLimited) {
		t.Fatalf("expected ErrRateLimited, got %v", err)
	}
}

func TestDownloadAsset_CrossHostRedirectStripsAuth(t *testing.T) {
	var cdnAuth string
	cdn := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cdnAuth = r.Header.Get("Authorization")
		_, _ = w.Write([]byte("binary-payload"))
	}))
	defer cdn.Close()

	var apiAccept string
	var apiAuth string
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		apiAccept = r.Header.Get("Accept")
		apiAuth = r.Header.Get("Authorization")
		http.Redirect(w, r, cdn.URL+"/file.zip", http.StatusFound)
	}))
	defer api.Close()

	rc, _, err := NewClient(api.URL, "ghp_secret", api.Client()).DownloadAsset(context.Background(), "alice", "duogit-cli", 501)
	if err != nil {
		t.Fatalf("DownloadAsset error: %v", err)
	}
	defer rc.Close()
	data, _ := io.ReadAll(rc)

	if string(data) != "binary-payload" {
		t.Fatalf("unexpected payload: %q", string(data))
	}
	if apiAccept != "application/octet-stream" || apiAuth != "Bearer ghp_secret" {
		t.Fatalf("unexpected API headers: accept=%q auth=%q", apiAccept, apiAuth)
	}
	if cdnAuth != "" {
		t.Fatalf("expected Authorization stripped on redirect to CDN, got %q", cdnAuth)
	}
}

func makeDeterministicPayload(size int) []byte {
	out := make([]byte, size)
	for i := range out {
		out[i] = byte((i*31 + (i >> 8) + 17) & 0xff)
	}
	return out
}

func TestDownloadAssetToFile_MultiThreadRangeAndAuthStripping(t *testing.T) {
	payload := makeDeterministicPayload(512 * 1024) // 512 KiB
	wantHash := sha256.Sum256(payload)

	var (
		apiHits     atomic.Int32
		cdnAuthLeak atomic.Int32
		rangeHits   atomic.Int32
		inFlight    atomic.Int32
		maxInFlight atomic.Int32
	)

	cdn := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			cdnAuthLeak.Add(1)
		}
		if r.Header.Get("Range") != "" && r.Header.Get("Range") != "bytes=0-0" {
			rangeHits.Add(1)
			cur := inFlight.Add(1)
			for {
				prev := maxInFlight.Load()
				if cur <= prev || maxInFlight.CompareAndSwap(prev, cur) {
					break
				}
			}
			time.Sleep(25 * time.Millisecond)
			defer inFlight.Add(-1)
		}
		http.ServeContent(w, r, "app.dmg", time.Unix(1700000000, 0), bytes.NewReader(payload))
	}))
	defer cdn.Close()

	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		apiHits.Add(1)
		if r.Header.Get("Authorization") != "Bearer ghp_secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Header.Get("Accept") != "application/octet-stream" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		http.Redirect(w, r, cdn.URL+"/release-asset/app.dmg?sig=ok", http.StatusFound)
	}))
	defer api.Close()

	dst, err := os.CreateTemp(t.TempDir(), "asset-*")
	if err != nil {
		t.Fatalf("create temp file: %v", err)
	}
	defer dst.Close()

	var finalDownloaded atomic.Int64
	res, err := NewClient(api.URL, "ghp_secret", api.Client()).DownloadAssetToFile(
		context.Background(), "alice", "duogit-cli", 701, dst,
		AssetDownloadOptions{
			ExpectedSize:     int64(len(payload)),
			Threads:          4,
			MinParallelBytes: 64 * 1024,
			ChunkSize:        64 * 1024,
			OnProgress: func(downloaded, total, speedBps int64) {
				finalDownloaded.Store(downloaded)
			},
		},
	)
	if err != nil {
		t.Fatalf("DownloadAssetToFile failed: %v", err)
	}
	if apiHits.Load() != 1 {
		t.Fatalf("expected API redirect endpoint called exactly once, got %d", apiHits.Load())
	}
	if cdnAuthLeak.Load() != 0 {
		t.Fatalf("Authorization header leaked to CDN %d times", cdnAuthLeak.Load())
	}
	if !res.RangeUsed || res.ThreadsUsed != 4 || res.BytesWritten != int64(len(payload)) {
		t.Fatalf("unexpected download result: %+v", res)
	}
	if maxInFlight.Load() < 2 {
		t.Fatalf("expected concurrent Range requests (maxInFlight >= 2), got %d (rangeHits=%d)", maxInFlight.Load(), rangeHits.Load())
	}
	if finalDownloaded.Load() != int64(len(payload)) {
		t.Fatalf("expected final progress %d, got %d", len(payload), finalDownloaded.Load())
	}

	gotBytes, err := os.ReadFile(dst.Name())
	if err != nil {
		t.Fatalf("read output file: %v", err)
	}
	if sha256.Sum256(gotBytes) != wantHash {
		t.Fatalf("downloaded file checksum mismatch (len=%d want=%d)", len(gotBytes), len(payload))
	}
}

func TestDownloadAssetToFile_FallbackWhenServerIgnoresRange(t *testing.T) {
	payload := makeDeterministicPayload(192 * 1024)
	var cdnHits atomic.Int32

	cdn := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cdnHits.Add(1)
		// Deliberately ignore Range header and serve 200 OK full payload.
		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(payload)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload)
	}))
	defer cdn.Close()

	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, cdn.URL+"/no-range.bin", http.StatusFound)
	}))
	defer api.Close()

	dst, err := os.CreateTemp(t.TempDir(), "asset-fallback-*")
	if err != nil {
		t.Fatalf("create temp file: %v", err)
	}
	defer dst.Close()

	res, err := NewClient(api.URL, "tok", api.Client()).DownloadAssetToFile(
		context.Background(), "alice", "demo", 702, dst,
		AssetDownloadOptions{
			ExpectedSize:     int64(len(payload)),
			Threads:          4,
			MinParallelBytes: 64 * 1024,
		},
	)
	if err != nil {
		t.Fatalf("DownloadAssetToFile fallback failed: %v", err)
	}
	if res.RangeUsed || res.ThreadsUsed != 1 || res.BytesWritten != int64(len(payload)) {
		t.Fatalf("expected single-stream fallback result, got %+v", res)
	}
	if cdnHits.Load() != 1 {
		t.Fatalf("expected single CDN request without double download, got %d", cdnHits.Load())
	}
	got, _ := os.ReadFile(dst.Name())
	if !bytes.Equal(got, payload) {
		t.Fatalf("fallback payload mismatch")
	}
}

func TestDownloadAssetToFile_ChunkRetryZeroByteAndCancel(t *testing.T) {
	// 1. Transient 503 on one Range chunk retries and succeeds byte-for-byte.
	payload := makeDeterministicPayload(256 * 1024)
	var failedOnce atomic.Bool
	cdn := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "" && r.Header.Get("Range") != "bytes=0-0" && failedOnce.CompareAndSwap(false, true) {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"message":"temporary unavailable"}`))
			return
		}
		http.ServeContent(w, r, "retry.bin", time.Unix(1700000000, 0), bytes.NewReader(payload))
	}))
	defer cdn.Close()

	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/704") {
			http.Redirect(w, r, cdn.URL+"/empty", http.StatusFound)
			return
		}
		http.Redirect(w, r, cdn.URL+"/retry.bin", http.StatusFound)
	}))
	defer api.Close()

	dst, err := os.CreateTemp(t.TempDir(), "asset-retry-*")
	if err != nil {
		t.Fatalf("create temp file: %v", err)
	}
	defer dst.Close()

	client := NewClient(api.URL, "tok", api.Client())
	res, err := client.DownloadAssetToFile(context.Background(), "alice", "demo", 703, dst, AssetDownloadOptions{
		ExpectedSize:     int64(len(payload)),
		Threads:          4,
		MinParallelBytes: 64 * 1024,
		ChunkSize:        64 * 1024,
	})
	if err != nil {
		t.Fatalf("expected chunk retry to succeed, got %v", err)
	}
	if !res.RangeUsed || res.BytesWritten != int64(len(payload)) {
		t.Fatalf("unexpected retry result: %+v", res)
	}
	got, _ := os.ReadFile(dst.Name())
	if !bytes.Equal(got, payload) {
		t.Fatalf("retried download content mismatch")
	}

	// 2. Empty 0-byte asset (416 Content-Range: bytes */0) finishes cleanly.
	emptyCDN := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Range", "bytes */0")
		w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
	}))
	defer emptyCDN.Close()
	emptyAPI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, emptyCDN.URL+"/zero", http.StatusFound)
	}))
	defer emptyAPI.Close()

	emptyDst, _ := os.CreateTemp(t.TempDir(), "asset-empty-*")
	defer emptyDst.Close()
	emptyRes, err := NewClient(emptyAPI.URL, "tok", emptyAPI.Client()).DownloadAssetToFile(
		context.Background(), "alice", "demo", 704, emptyDst, AssetDownloadOptions{Threads: 4, MinParallelBytes: 1},
	)
	if err != nil || emptyRes.BytesWritten != 0 {
		t.Fatalf("expected 0-byte asset to succeed cleanly, got res=%+v err=%v", emptyRes, err)
	}

	// 3. Context cancellation aborts cleanly.
	cancelCtx, cancel := context.WithCancel(context.Background())
	cancel()
	cancelDst, _ := os.CreateTemp(t.TempDir(), "asset-cancel-*")
	defer cancelDst.Close()
	if _, err := client.DownloadAssetToFile(cancelCtx, "alice", "demo", 703, cancelDst, AssetDownloadOptions{
		ExpectedSize: int64(len(payload)),
		Threads:      4,
	}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestManageRepoReadmeAndReleaseCRUD(t *testing.T) {
	var (
		gotPatchName string
		gotReadmePut map[string]any
		deletedRepo  bool
		deletedRel   bool
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPatch && r.URL.Path == "/repos/alice/demo":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			gotPatchName, _ = body["name"].(string)
			_, _ = w.Write([]byte(`{"id":1,"name":"demo-new","full_name":"alice/demo-new","description":"New About","homepage":"https://duogit.dev","private":false,"owner":{"login":"alice"}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/repos/alice/demo/readme":
			encoded := base64.StdEncoding.EncodeToString([]byte("# Hello DuoGit\n"))
			_, _ = fmt.Fprintf(w, `{"path":"README.md","sha":"sha-v1","encoding":"base64","content":%q}`, encoded)
		case r.Method == http.MethodPut && r.URL.Path == "/repos/alice/demo/contents/README.md":
			_ = json.NewDecoder(r.Body).Decode(&gotReadmePut)
			_, _ = w.Write([]byte(`{"content":{"path":"README.md","sha":"sha-v2"}}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/repos/alice/demo/releases/42":
			_, _ = w.Write([]byte(`{"id":42,"tag_name":"v1.0.0","name":"Release 1.0","body":"Updated notes","prerelease":true}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/repos/alice/demo/releases/42":
			deletedRel = true
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodDelete && r.URL.Path == "/repos/alice/demo":
			deletedRepo = true
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "ghp_tok", srv.Client())
	updatedRepo, err := c.UpdateRepo(context.Background(), "alice", "demo", domain.UpdateRepoInfoRequest{
		Name:        "demo-new",
		Description: "New About",
		Homepage:    "https://duogit.dev",
		Private:     false,
	})
	if err != nil || gotPatchName != "demo-new" || updatedRepo.FullName != "alice/demo-new" {
		t.Fatalf("UpdateRepo failed: repo=%+v err=%v", updatedRepo, err)
	}

	rm, err := c.GetReadme(context.Background(), "alice", "demo")
	if err != nil || !rm.Exists || rm.Content != "# Hello DuoGit\n" || rm.SHA != "sha-v1" {
		t.Fatalf("GetReadme failed: %+v err=%v", rm, err)
	}

	savedRM, err := c.UpdateReadme(context.Background(), "alice", "demo", domain.UpdateReadmeRequest{
		Path:    "README.md",
		SHA:     "sha-v1",
		Content: "# Updated\n",
		Message: "docs: update",
	})
	if err != nil || savedRM.SHA != "sha-v2" || gotReadmePut["sha"] != "sha-v1" {
		t.Fatalf("UpdateReadme failed: %+v put=%+v err=%v", savedRM, gotReadmePut, err)
	}

	rel, err := c.UpdateRelease(context.Background(), "alice", "demo", 42, domain.UpdateReleaseRequest{
		TagName:    "v1.0.0",
		Name:       "Release 1.0",
		Body:       "Updated notes",
		Prerelease: true,
	})
	if err != nil || rel.Body != "Updated notes" || !rel.Prerelease {
		t.Fatalf("UpdateRelease failed: %+v err=%v", rel, err)
	}

	if err := c.DeleteRelease(context.Background(), "alice", "demo", 42); err != nil || !deletedRel {
		t.Fatalf("DeleteRelease failed: deleted=%v err=%v", deletedRel, err)
	}
	if err := c.DeleteRepo(context.Background(), "alice", "demo"); err != nil || !deletedRepo {
		t.Fatalf("DeleteRepo failed: deleted=%v err=%v", deletedRepo, err)
	}
}
