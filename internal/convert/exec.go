package convert

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// Runner executes one converter command and returns its combined output.
type Runner interface {
	Run(ctx context.Context, dir, name string, args ...string) (string, error)
}

// Local runs a command with no network. The user namespace is required so an
// untrusted file cannot make GDAL fetch a remote URL.
type Local struct{}

func (Local) Run(ctx context.Context, dir, name string, args ...string) (string, error) {
	wrapped := append([]string{"--user", "--map-root-user", "--net", "--", name}, args...)
	cmd := exec.CommandContext(ctx, "unshare", wrapped...)
	cmd.Dir = dir
	cmd.Env = []string{
		"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
		"HOME=" + dir,
		"TMPDIR=" + dir,
		"CPL_TMPDIR=" + dir,
		"GDAL_CACHEMAX=256",
		"GDAL_DISABLE_READDIR_ON_OPEN=EMPTY_DIR",
		"GDAL_HTTP_TIMEOUT=1",
		"GDAL_HTTP_CONNECTTIMEOUT=1",
		"PROJ_NETWORK=OFF",
		"CPL_VSIL_CURL_ALLOWED_EXTENSIONS=none",
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.WaitDelay = 2 * time.Second
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}

	var buf limitedBuffer
	buf.max = 8 << 20
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	out := buf.String()
	if buf.overflow {
		return "", fmt.Errorf("%s: output exceeded 8MB", name)
	}
	if err != nil {
		detail := strings.TrimSpace(out)
		if detail == "" {
			return "", fmt.Errorf("%s: %w", name, err)
		}
		return out, fmt.Errorf("%s: %s", name, clip(detail, 400))
	}
	return out, nil
}

func clip(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) <= n {
		return s
	}
	return s[:n]
}

type limitedBuffer struct {
	bytes.Buffer
	max      int
	overflow bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if b.Len()+len(p) > b.max {
		b.overflow = true
		return len(p), nil
	}
	return b.Buffer.Write(p)
}
