package gitrepo

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"strings"
	"time"
)

// cmdTimeout bounds every single git invocation; the plumbing merge path
// issues several commands, each with its own budget.
const cmdTimeout = 15 * time.Second

// maxOutput caps captured stdout per command; maxErrOutput caps stderr
// (kept smaller — it exists for diagnostics, not data).
const (
	maxOutput    = 8 << 20 // 8 MiB
	maxErrOutput = 256 << 10
)

// cappedBuffer is an io.Writer that stores at most limit bytes, recording
// truncation instead of erroring so a huge diff can't exhaust memory.
type cappedBuffer struct {
	buf       bytes.Buffer
	limit     int
	truncated bool
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	if b.limit > 0 && b.buf.Len()+len(p) > b.limit {
		if room := b.limit - b.buf.Len(); room > 0 {
			b.buf.Write(p[:room])
		}
		b.truncated = true
		return len(p), nil
	}
	return b.buf.Write(p)
}

// scrubbedEnv returns the process environment minus every GIT_* variable
// (their values would override -C's repository discovery), plus the
// caller's extra assignments.
func scrubbedEnv(extra []string) []string {
	src := os.Environ()
	env := make([]string, 0, len(src)+len(extra))
	for _, kv := range src {
		if strings.HasPrefix(kv, "GIT_") {
			continue
		}
		env = append(env, kv)
	}
	return append(env, extra...)
}

// gitResult captures one invocation: exit status and whether stdout was
// truncated at maxOutput (stderr truncates silently — it is diagnostic).
type gitResult struct {
	//declscope:shared
	stdout   string
	stderr   string
	exitCode int
	//declscope:shared
	truncated bool
}

// runGit executes `git -C dir <args...>` with a scrubbed environment and
// the per-command timeout. A nonzero exit is returned as *Error — callers
// that expect failures (merge-tree conflicts) inspect ExitCode.
//
//declscope:shared
func runGit(ctx context.Context, dir string, extraEnv []string, args ...string) (gitResult, error) {
	ctx, cancel := context.WithTimeout(ctx, cmdTimeout)
	defer cancel()

	argv := append([]string{"-C", dir}, args...)
	cmd := exec.CommandContext(ctx, "git", argv...)
	// CommandContext kills git itself; a child that inherited stdout/stderr
	// (a hook) would otherwise keep cmd.Wait blocked on the pipes forever.
	cmd.WaitDelay = 5 * time.Second
	cmd.Env = scrubbedEnv(extraEnv)
	var out, errb cappedBuffer
	out.limit, errb.limit = maxOutput, maxErrOutput
	cmd.Stdout, cmd.Stderr = &out, &errb

	res := gitResult{exitCode: -1}
	err := cmd.Run()
	res.stdout, res.stderr = out.buf.String(), errb.buf.String()
	res.truncated = out.truncated
	if err == nil {
		res.exitCode = 0
		return res, nil
	}
	if ee, ok := err.(*exec.ExitError); ok {
		res.exitCode = ee.ExitCode()
	}
	return res, &Error{Args: argv, Stderr: res.stderr, ExitCode: res.exitCode, Err: err}
}

// run is the per-repo convenience form of runGit.
//
//declscope:shared
func (r *Repo) run(ctx context.Context, extraEnv []string, args ...string) (gitResult, error) {
	return runGit(ctx, r.Dir, extraEnv, args...)
}

// identityEnv resolves the committer/author identity for commits this app
// creates: repo config (user.name/user.email) first, then any caller-set
// GIT_*_NAME/EMAIL already in the environment, then the "zatudan"
// fallback — an unconfigured repo would otherwise fail every commit-tree
// with "unable to auto-detect email address".
//
//declscope:shared
func (r *Repo) identityEnv(ctx context.Context) []string {
	name := strings.TrimSpace(r.configGet(ctx, "user.name"))
	email := strings.TrimSpace(r.configGet(ctx, "user.email"))
	if name == "" {
		name = os.Getenv("GIT_COMMITTER_NAME")
	}
	if email == "" {
		email = os.Getenv("GIT_COMMITTER_EMAIL")
	}
	if name == "" {
		name = "zatudan"
	}
	if email == "" {
		email = "zatudan@localhost"
	}
	return []string{
		"GIT_AUTHOR_NAME=" + name,
		"GIT_AUTHOR_EMAIL=" + email,
		"GIT_COMMITTER_NAME=" + name,
		"GIT_COMMITTER_EMAIL=" + email,
	}
}

// configGet reads one key from the repository's config; a miss is "".
func (r *Repo) configGet(ctx context.Context, key string) string {
	res, err := r.run(ctx, nil, "config", "--get", key)
	if err != nil {
		return ""
	}
	return res.stdout
}
