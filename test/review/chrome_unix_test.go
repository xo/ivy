//go:build unix

package review

import (
	"context"
	"errors"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// TestChromeRestart makes sure that the review starts Chrome again when it
// stops answering or stops, so that the next pages do not wait until their
// time ends.
func TestChromeRestart(t *testing.T) {
	repo, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	in := filepath.Join(repo, "internal", "hayro", "interpret", "testdata", "color_space_separation_1.pdf")
	env, _, err := toolEnv(t.Context(), RenderOptions{Repo: repo, Cache: t.TempDir(), DPI: 72}, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	env.chrome.probeAfter, env.chrome.probeTime = 2*time.Second, 3*time.Second
	defer env.closeChrome()
	j := &refJob{refEnv: env, kind: "pdf", tmp: t.TempDir()}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	draw := func() error {
		return chromeDraw(ctx, j, in, 1, filepath.Join(t.TempDir(), "p.png"))
	}
	pid := func() int {
		t.Helper()
		bctx, err := env.browser()
		if err != nil {
			t.Fatal(err)
		}
		return chromedp.FromContext(bctx).Browser.Process().Pid
	}
	if err := draw(); err != nil {
		t.Fatal(err)
	}
	// a browser that does not answer
	stopped := pid()
	if err := syscall.Kill(stopped, syscall.SIGSTOP); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	err = draw()
	if !errors.Is(err, errChromeLost) {
		t.Errorf("expected the error of a browser that does not answer, got: %v", err)
	}
	if d := time.Since(start); d > 30*time.Second {
		t.Errorf("expected the page to fail after the probe, got: %v", d)
	}
	if err := draw(); err != nil {
		t.Fatalf("expected a new Chrome to draw the page, got: %v", err)
	}
	if p := pid(); p == stopped {
		t.Fatalf("expected a new Chrome, got the process %d", p)
	}
	// a browser that stops
	bctx, err := env.browser()
	if err != nil {
		t.Fatal(err)
	}
	if err := chromedp.FromContext(bctx).Browser.Process().Kill(); err != nil {
		t.Fatal(err)
	}
	<-bctx.Done()
	if err := draw(); err != nil {
		t.Fatalf("expected a new Chrome after the end of the last one, got: %v", err)
	}
	if env.chrome.starts != 3 {
		t.Errorf("expected 3 starts of Chrome, got: %d", env.chrome.starts)
	}
	// the run does not start Chrome without end
	env.chrome.mu.Lock()
	env.chrome.starts = chromeStarts
	env.chrome.lost = errChromeLost
	env.chrome.mu.Unlock()
	start = time.Now()
	if err := draw(); err == nil || time.Since(start) > 5*time.Second {
		t.Errorf("expected an error at once after too many starts, got: %v after %v", err, time.Since(start))
	}
}
