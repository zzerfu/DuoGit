package gitexec

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"

	"duogit/internal/domain"
)

const (
	maxScanTokenSize = 1024 * 1024 // 1MB line buffer
	maxTailLines     = 128
)

// LogFunc receives redacted streaming lines from git stdout/stderr.
type LogFunc func(stream string, line string)

// RunOptions configures a single git CLI invocation.
type RunOptions struct {
	Dir     string
	Env     []string
	Secrets []string
	OnLog   LogFunc
}

// RunResult holds bounded trailing stdout and stderr output (already redacted).
type RunResult struct {
	Stdout string
	Stderr string
}

// Runner wraps the system git CLI via os/exec.CommandContext (no go-git / libgit2).
type Runner struct {
	GitBin string
}

// NewRunner returns a Runner using the system git binary in PATH.
func NewRunner() *Runner {
	return &Runner{GitBin: "git"}
}

func (r *Runner) gitBinary() string {
	if r != nil && strings.TrimSpace(r.GitBin) != "" {
		return r.GitBin
	}
	return "git"
}

// Run executes git with the provided arguments, streaming stdout and stderr line-by-line
// (also splitting on '\r' for git progress updates) with secret redaction.
func (r *Runner) Run(ctx context.Context, opts RunOptions, args ...string) (RunResult, error) {
	cmd := exec.CommandContext(ctx, r.gitBinary(), args...)
	configureProcessGroup(cmd)
	if opts.Dir != "" {
		cmd.Dir = opts.Dir
	}
	if len(opts.Env) > 0 {
		cmd.Env = opts.Env
	}

	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return RunResult{}, fmt.Errorf("create stdout pipe: %w", err)
	}
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		return RunResult{}, fmt.Errorf("create stderr pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		if ctx.Err() != nil {
			return RunResult{}, domain.ErrCancelled
		}
		return RunResult{}, fmt.Errorf("start git: %w", err)
	}

	var stdoutTail, stderrTail tailBuffer
	var logMu sync.Mutex
	var wg sync.WaitGroup
	wg.Add(2)

	consume := func(stream string, rc io.ReadCloser, buf *tailBuffer) {
		defer wg.Done()
		scanner := bufio.NewScanner(rc)
		scanner.Buffer(make([]byte, 0, 64*1024), maxScanTokenSize)
		scanner.Split(scanLinesOrCR)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" {
				continue
			}
			redacted := RedactSecrets(line, opts.Secrets)
			buf.append(redacted)
			if opts.OnLog != nil {
				logMu.Lock()
				opts.OnLog(stream, redacted)
				logMu.Unlock()
			}
		}
	}

	go consume("stdout", stdoutPipe, &stdoutTail)
	go consume("stderr", stderrPipe, &stderrTail)

	wg.Wait()
	waitErr := cmd.Wait()

	res := RunResult{
		Stdout: stdoutTail.String(),
		Stderr: stderrTail.String(),
	}
	if waitErr != nil {
		if ctx.Err() != nil {
			return res, domain.ErrCancelled
		}
		return res, fmt.Errorf("git %s failed: %w", strings.Join(args, " "), waitErr)
	}
	return res, nil
}

type tailBuffer struct {
	lines []string
}

func (b *tailBuffer) append(line string) {
	if len(b.lines) >= maxTailLines {
		copy(b.lines, b.lines[1:])
		b.lines[len(b.lines)-1] = line
		return
	}
	b.lines = append(b.lines, line)
}

func (b *tailBuffer) String() string {
	return strings.Join(b.lines, "\n")
}

// scanLinesOrCR splits on '\n', '\r\n', or '\r' so git --progress lines stream smoothly.
func scanLinesOrCR(data []byte, atEOF bool) (advance int, token []byte, err error) {
	if atEOF && len(data) == 0 {
		return 0, nil, nil
	}
	for i, ch := range data {
		if ch == '\n' {
			return i + 1, bytes.TrimSuffix(data[:i], []byte{'\r'}), nil
		}
		if ch == '\r' {
			// If '\r' is followed by '\n' and we have both, consume both.
			if i+1 < len(data) && data[i+1] == '\n' {
				return i + 2, data[:i], nil
			}
			// If '\r' is the last byte and not EOF, wait for next byte in case '\n' follows.
			if i+1 == len(data) && !atEOF {
				return 0, nil, nil
			}
			return i + 1, data[:i], nil
		}
	}
	if atEOF {
		return len(data), data, nil
	}
	return 0, nil, nil
}
