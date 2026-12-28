package git

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

var onGitHub = regexp.MustCompile(`^(?:https://(?:[^/@]*@)?|ssh://git@|git@)github\.com[/:]([\w.-]+/[\w.-]+?)(?:\.git)?/?$`)

// Name gives what to call the repo that dir is in: owner/name if origin is on GitHub, and else the name of its folder. The address
// of origin is never shown, as it can have a password in it.
func Name(ctx context.Context, dir string) (string, error) {
	root, err := rootOf(ctx, dir)
	if err != nil {
		return "", err
	}
	origin, err := run(ctx, root, "config", "--get", "remote.origin.url")
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 { // no such key
		return filepath.Base(root), nil
	}
	if err != nil {
		return "", err
	}
	if m := onGitHub.FindStringSubmatch(strings.TrimSpace(string(origin))); m != nil {
		return m[1], nil
	}
	return filepath.Base(root), nil
}
