package review

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// A run of the review makes temporary folders: the folder of the run in the
// cache, and a folder for each start of Chrome in the temporary folder of
// the system, with the profile of Chrome. A Chrome profile takes up to 400
// MB. The run removes its folders when it ends, and it ends Chrome and
// removes its folders at the first signal. A run that the kernel kills, such
// as with SIGKILL or when it runs out of memory, cannot remove them. So each
// folder holds an owner file, and the next run removes each folder whose
// owner stopped.

// ownerFile is the name of the owner file in a temporary folder of a run.
// It holds the host, the process id and the PID namespace of the run, each
// on a line.
const ownerFile = ".ivy-review-owner"

// staleAge is the age after which a folder without an owner file counts as
// left behind. A run of a review before the owner files wrote no owner file.
// No run takes this long.
const staleAge = 48 * time.Hour

// makeRunFolder removes the folders in parent that earlier runs left behind,
// then makes a new folder in parent whose name starts with prefix, with its
// owner file.
func makeRunFolder(parent, prefix string) (string, error) {
	sweepRunFolders(parent, prefix, time.Now())
	dir, err := os.MkdirTemp(parent, prefix)
	if err != nil {
		return "", fmt.Errorf("making a temporary folder: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, ownerFile), []byte(ownerText()), 0o644); err != nil {
		_ = os.RemoveAll(dir)
		return "", fmt.Errorf("writing the owner of a temporary folder: %w", err)
	}
	return dir, nil
}

// ownerText is the text of the owner file of this process.
func ownerText() string {
	host, _ := os.Hostname()
	return host + "\n" + strconv.Itoa(os.Getpid()) + "\n" + pidNamespace() + "\n"
}

// pidNamespace is the PID namespace of this process on Linux, or an empty
// string. Two processes that are in different namespaces cannot see whether
// the other runs.
func pidNamespace() string {
	ns, _ := os.Readlink("/proc/self/ns/pid")
	return ns
}

// sweepRunFolders removes each folder in parent whose name starts with
// prefix, and that a run left behind. That is a folder whose owner file
// names this host, the PID namespace of this process and a process that
// does not run, or a folder without an owner file whose time is older than
// staleAge at now. It returns the folders that it removed.
func sweepRunFolders(parent, prefix string, now time.Time) []string {
	entries, err := os.ReadDir(parent)
	if err != nil {
		return nil
	}
	host, _ := os.Hostname()
	ns := pidNamespace()
	var removed []string
	for _, ent := range entries {
		if !ent.IsDir() || !strings.HasPrefix(ent.Name(), prefix) {
			continue
		}
		dir := filepath.Join(parent, ent.Name())
		if !leftBehind(dir, host, ns, now) {
			continue
		}
		if err := os.RemoveAll(dir); err == nil {
			removed = append(removed, dir)
		}
	}
	return removed
}

// leftBehind reports whether a run left the folder dir behind, as
// sweepRunFolders says.
func leftBehind(dir, host, ns string, now time.Time) bool {
	b, err := os.ReadFile(filepath.Join(dir, ownerFile))
	if err != nil {
		info, err := os.Stat(dir)
		return err == nil && now.Sub(info.ModTime()) > staleAge
	}
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	if len(lines) != 3 || lines[0] != host || lines[2] != ns {
		return false
	}
	pid, err := strconv.Atoi(lines[1])
	if err != nil || pid <= 0 {
		return false
	}
	return !running(pid)
}

// stopSignals are the signals that stop a run of the review.
var stopSignals = []os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGHUP}

// SignalContext returns a context that ends at the first of the signals
// that stop a run, SIGINT, SIGTERM or SIGHUP, and the function that stops
// the watch. The run then ends Chrome, removes its folders and stops. After
// the first signal, each signal has its default action again, so that a
// second signal stops the run at once.
func SignalContext(ctx context.Context) (context.Context, context.CancelFunc) {
	ctx, stop := signal.NotifyContext(ctx, stopSignals...)
	context.AfterFunc(ctx, stop)
	return ctx, stop
}
