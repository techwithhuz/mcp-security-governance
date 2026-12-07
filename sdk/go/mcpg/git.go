package mcpg

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

var shorthandRe = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)

// ResolveRemote turns a git URL or GitHub "owner/repo" shorthand into a clone URL.
func ResolveRemote(target string) (string, error) {
	t := strings.TrimSpace(target)
	for _, p := range []string{"https://", "http://", "ssh://", "git@"} {
		if strings.HasPrefix(t, p) {
			return t, nil
		}
	}
	if shorthandRe.MatchString(t) {
		return "https://github.com/" + strings.TrimSuffix(t, ".git"), nil
	}
	return "", fmt.Errorf("%q is not a local directory or a repository URL", target)
}

// Clone makes a shallow clone of remote into a temporary directory. The token,
// if any, is sent as an HTTP header for this command only — it is never written
// into the URL, the clone's git config, or error messages.
func Clone(ctx context.Context, remote, token string) (dir string, cleanup func(), err error) {
	if _, err := exec.LookPath("git"); err != nil {
		return "", nil, errors.New("git is required to scan a remote repository; install git or pass a local path")
	}
	dir, err = os.MkdirTemp("", "mcpg-scan-")
	if err != nil {
		return "", nil, err
	}
	cleanup = func() { _ = os.RemoveAll(dir) }

	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()

	var args []string
	if token != "" && strings.HasPrefix(strings.ToLower(remote), "https://") {
		basic := base64.StdEncoding.EncodeToString([]byte("x-access-token:" + token))
		args = append(args, "-c", "http.extraHeader=Authorization: Basic "+basic)
	}
	args = append(args, "clone", "--depth", "1", "--quiet", "--", remote, dir)

	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=echo", "GCM_INTERACTIVE=never")
	out, runErr := cmd.CombinedOutput()
	if runErr != nil {
		cleanup()
		msg := string(out)
		if token != "" {
			msg = strings.ReplaceAll(msg, token, "***")
		}
		return "", nil, cloneError(remote, msg, ctx.Err())
	}
	return dir, cleanup, nil
}

func cloneError(remote, msg string, ctxErr error) error {
	lower := strings.ToLower(msg)
	switch {
	case ctxErr != nil:
		return fmt.Errorf("clone of %s timed out", redactURL(remote))
	case strings.Contains(lower, "authentication failed") || strings.Contains(lower, "could not read username"):
		return fmt.Errorf("authentication failed for %s: pass a token with --token or GITHUB_TOKEN for private repositories", redactURL(remote))
	case strings.Contains(lower, "not found") || strings.Contains(lower, "does not exist"):
		return fmt.Errorf("repository %s not found (private repositories need a token)", redactURL(remote))
	}
	msg = strings.TrimSpace(msg)
	if len(msg) > 300 {
		msg = msg[:300]
	}
	return fmt.Errorf("clone of %s failed: %s", redactURL(remote), msg)
}

// redactURL removes any credentials embedded in a URL.
func redactURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.User == nil {
		return raw
	}
	u.User = nil
	return u.String()
}
