//go:build unix

package review

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// TestSweepRunFolders makes sure that a run removes the folders that an
// earlier run left behind, and keeps the folders of the runs that run.
func TestSweepRunFolders(t *testing.T) {
	cmd := exec.Command("true")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	dead := cmd.Process.Pid
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	ns := pidNamespace()
	parent := t.TempDir()
	now := time.Now()
	for _, f := range []struct {
		name, owner string
		age         time.Duration
	}{
		{"run-dead", fmt.Sprintf("%s\n%d\n%s\n", host, dead, ns), 0},
		{"run-live", ownerText(), 0},
		{"run-host", fmt.Sprintf("elsewhere\n%d\n%s\n", dead, ns), 0},
		{"run-ns", fmt.Sprintf("%s\n%d\nanother\n", host, dead), 0},
		{"run-old", "", 3 * staleAge},
		{"run-new", "", 0},
		{"keep-dead", fmt.Sprintf("%s\n%d\n%s\n", host, dead, ns), 0},
	} {
		dir := filepath.Join(parent, f.name)
		if err := os.MkdirAll(filepath.Join(dir, "profile"), 0o755); err != nil {
			t.Fatal(err)
		}
		if f.owner != "" {
			if err := os.WriteFile(filepath.Join(dir, ownerFile), []byte(f.owner), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Chtimes(dir, now.Add(-f.age), now.Add(-f.age)); err != nil {
			t.Fatal(err)
		}
	}
	removed := sweepRunFolders(parent, "run-", now)
	for i, dir := range removed {
		removed[i] = filepath.Base(dir)
	}
	slices.Sort(removed)
	if exp := []string{"run-dead", "run-old"}; !slices.Equal(removed, exp) {
		t.Errorf("expected the run to remove %q, got: %q", exp, removed)
	}
	for _, name := range []string{"run-live", "run-host", "run-ns", "run-new", "keep-dead"} {
		if _, err := os.Stat(filepath.Join(parent, name)); err != nil {
			t.Errorf("expected the run to keep %s, got: %v", name, err)
		}
	}
	dir, err := makeRunFolder(parent, "run-")
	if err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, ownerFile)); err != nil || string(b) != ownerText() {
		t.Errorf("expected the owner %q, got: %q, %v", ownerText(), b, err)
	}
}

// signalHelper is the variable of the environment that makes
// TestChromeSignal run as the process of a run.
const signalHelper = "IVY_REVIEW_SIGNAL_HELPER"

// TestChromeSignal makes sure that a run whose documents do not stop ends
// Chrome and removes its folder at the first signal, and stops at the
// second. When the kernel kills a run, the next run removes its folder.
func TestChromeSignal(t *testing.T) {
	if os.Getenv(signalHelper) != "" {
		signalRun(t)
		return
	}
	for _, name := range []string{chromeProgram, "pdfinfo", "fc-list"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Fatalf("oracle %s is not installed: %v", name, err)
		}
	}
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP, syscall.SIGKILL} {
		t.Run(sig.String(), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
			defer cancel()
			// the run makes the folder of Chrome in the temporary folder of
			// the system, because Chrome makes a socket in it, whose path
			// must be short. Its other folders are in work.
			work := t.TempDir()
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestChromeSignal$")
			cmd.Env = append(os.Environ(), signalHelper+"="+work)
			cmd.Stderr = os.Stderr
			stdout, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() {
				_ = cmd.Process.Kill()
				_ = cmd.Wait()
			}()
			sc := bufio.NewScanner(stdout)
			var chrome int
			var lines []string
			for sc.Scan() {
				lines = append(lines, sc.Text())
				if v, ok := strings.CutPrefix(sc.Text(), "chrome "); ok {
					if chrome, err = strconv.Atoi(v); err != nil {
						t.Fatal(err)
					}
					break
				}
			}
			if chrome == 0 {
				t.Fatalf("expected the run to start Chrome, got: %v %q", sc.Err(), lines)
			}
			// profiles returns the folders of Chrome of the run
			pid := "\n" + strconv.Itoa(cmd.Process.Pid) + "\n"
			profiles := func() []string {
				dirs, _ := filepath.Glob(filepath.Join(os.TempDir(), "ivy-chrome-*"))
				return slices.DeleteFunc(dirs, func(dir string) bool {
					b, err := os.ReadFile(filepath.Join(dir, ownerFile))
					return err != nil || !strings.Contains(string(b), pid)
				})
			}
			dirs := profiles()
			if len(dirs) != 1 {
				t.Fatalf("expected one folder of Chrome, got: %q", dirs)
			}
			defer func() {
				if err := os.RemoveAll(dirs[0]); err != nil {
					t.Error(err)
				}
			}()
			if err := cmd.Process.Signal(sig); err != nil {
				t.Fatal(err)
			}
			if sig != syscall.SIGKILL {
				// the run ends Chrome and removes its folder, while its
				// documents still run
				if !waitFor(func() bool { return len(profiles()) == 0 && !running(chrome) }) {
					t.Fatalf("expected the run to end Chrome %d and remove its folder, got: %q", chrome, profiles())
				}
				if err := cmd.Process.Signal(sig); err != nil {
					t.Fatal(err)
				}
			}
			var exit *exec.ExitError
			if err := cmd.Wait(); !errors.As(err, &exit) || !exit.Sys().(syscall.WaitStatus).Signaled() {
				t.Fatalf("expected the run to stop at the signal, got: %v", err)
			}
			if sig != syscall.SIGKILL {
				return
			}
			// the kernel ends Chrome with the run, and the next run removes
			// the folder
			if !waitFor(func() bool { return !running(chrome) }) {
				t.Fatalf("expected Chrome %d to end with the run", chrome)
			}
			if len(profiles()) != 1 {
				t.Fatalf("expected the folder of Chrome to stay, got: %q", profiles())
			}
			if !waitFor(func() bool {
				sweepRunFolders(os.TempDir(), "ivy-chrome-", time.Now())
				return len(profiles()) == 0
			}) {
				t.Fatalf("expected the next run to remove the folder of Chrome, got: %q", profiles())
			}
		})
	}
}

// signalRun is the process of a run for TestChromeSignal. It starts Chrome
// as Render does, writes the process id of Chrome, and then waits as a
// document that does not stop.
func signalRun(t *testing.T) {
	ctx, stop := SignalContext(context.Background())
	defer stop()
	repo, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	work := os.Getenv(signalHelper)
	env, _, err := toolEnv(ctx, RenderOptions{Repo: repo, Cache: filepath.Join(work, "cache"), DPI: 72}, filepath.Join(work, "home"))
	if err != nil {
		t.Fatal(err)
	}
	defer env.closeChrome()
	defer context.AfterFunc(ctx, env.closeChrome)()
	bctx, err := env.browser()
	if err != nil {
		t.Fatal(err)
	}
	fmt.Printf("chrome %d\n", chromedp.FromContext(bctx).Browser.Process().Pid)
	time.Sleep(10 * time.Minute)
}

// waitFor reports whether cond becomes true within 30 seconds.
func waitFor(cond func() bool) bool {
	for range 300 {
		if cond() {
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}
