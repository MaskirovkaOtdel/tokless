package headroom

import (
	"os"

	"github.com/HoangP8/tokless/internal/util"
)

// openDaemonLog opens a daemon log file with owner-only permissions.
// Daemon logs can contain credential-proxy traffic details, so they
// must not be world-readable (os.Create defaults to 0644); an existing
// log from an older release is tightened to 0600 as well. Copilot's
// daemon already opened its log 0600 - this is the shared pattern.
func openDaemonLog(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, err
	}
	if !util.IsWin {
		_ = f.Chmod(0o600)
	}
	return f, nil
}
