package review

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/chromedp/chromedp"
)

// pdf.js draws a page of a PDF file as Firefox does (D78). It runs in a
// tab of the headless Chrome of the run (D96), so that its canvas applies
// the transfer functions with the SVG filters of a browser. The page
// pdfjs.html loads pdfjs-dist from a server on the loopback interface,
// which serves the folder node_modules/pdfjs-dist of the folder of -pdfjs.

// pdfjsPage is the page that draws a page of a PDF file with pdf.js.
//
//go:embed pdfjs.html
var pdfjsPage []byte

// pdfjsID is the id of the renderer of pdf.js.
const pdfjsID = "pdfjs"

// pdfjsTool is pdf.js as the review found it, and the server that gives
// its files and the PDF files to Chrome.
type pdfjsTool struct {
	// dir is the folder pdfjs-dist, and version its version.
	dir, version string
	// used reports that pdf.js drew a page in the run.
	used atomic.Bool

	once sync.Once
	err  error
	// url is the URL of the server, such as http://127.0.0.1:1234.
	url  string
	srv  *http.Server
	root *os.Root

	mu sync.Mutex
	// files maps the id of each PDF file that the server serves to its
	// path.
	files map[string]string
}

// packageVersion returns the version of the package of node in the folder
// dir, from its package.json.
func packageVersion(dir string) (string, error) {
	data, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return "", fmt.Errorf("reading the package %s: %w", filepath.Base(dir), err)
	}
	var p struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &p); err != nil {
		return "", fmt.Errorf("reading the package %s: %w", filepath.Base(dir), err)
	}
	if p.Version == "" {
		return "", fmt.Errorf("the package %s has no version", filepath.Base(dir))
	}
	return p.Version, nil
}

// findPDFJS finds pdfjs-dist in the folder node_modules of dir, with the
// build of pdf.js for a browser and its worker. It returns an error that
// says what is missing. Chrome is a program of the renderer, so a run
// without Chrome fails each page, as for the renderer of Chrome.
func findPDFJS(dir string) (*pdfjsTool, error) {
	pkg, err := filepath.Abs(filepath.Join(dir, "node_modules", "pdfjs-dist"))
	if err != nil {
		return nil, fmt.Errorf("finding the folder of pdf.js: %w", err)
	}
	t := &pdfjsTool{dir: pkg}
	if t.version, err = packageVersion(pkg); err != nil {
		return nil, err
	}
	for _, name := range []string{"pdf.mjs", "pdf.worker.mjs"} {
		if _, err := os.Stat(filepath.Join(pkg, "build", name)); err != nil {
			return nil, fmt.Errorf("finding the build of pdfjs-dist for a browser: %w", err)
		}
	}
	return t, nil
}

// renderer returns the page renderer of pdf.js. Its tag holds the version
// of pdfjs-dist and a hash of the page, so that the cache draws the pages
// again when one of them changes. The key of Chrome comes from its
// program, as for the renderer of Chrome.
func (t *pdfjsTool) renderer() pageRenderer {
	sum := sha256.Sum256(fmt.Appendf(slices.Clone(pdfjsPage), "\x00%s", t.version))
	return pageRenderer{
		id: pdfjsID, name: "pdf.js", tag: "c" + hex.EncodeToString(sum[:4]), tools: []string{chromeProgram},
		render: t.draw,
	}
}

// pdfjsFolder returns the folder of -pdfjs, or the folder pdfjs of the
// cache when dir is empty.
func pdfjsFolder(dir, cache string) string {
	if dir != "" {
		return dir
	}
	return filepath.Join(cache, "pdfjs")
}

// start starts the server of pdf.js, the first time.
func (t *pdfjsTool) start() error {
	t.once.Do(func() {
		if t.root, t.err = os.OpenRoot(t.dir); t.err != nil {
			t.err = fmt.Errorf("opening the folder of pdf.js: %w", t.err)
			return
		}
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.err = fmt.Errorf("starting the server of pdf.js: %w", err)
			return
		}
		t.url = "http://" + ln.Addr().String()
		t.files = map[string]string{}
		t.srv = &http.Server{Handler: t, ReadHeaderTimeout: 10 * time.Second}
		go func() { _ = t.srv.Serve(ln) }()
	})
	return t.err
}

// close stops the server of pdf.js, if it started. t can be nil.
func (t *pdfjsTool) close() {
	if t == nil {
		return
	}
	if t.srv != nil {
		_ = t.srv.Close()
	}
	if t.root != nil {
		_ = t.root.Close()
	}
}

// add serves the PDF file in at a new URL. It returns the URL and the
// function that stops serving it.
func (t *pdfjsTool) add(in string) (string, func()) {
	id := hex.EncodeToString(randomBytes(8))
	t.mu.Lock()
	t.files[id] = in
	t.mu.Unlock()
	remove := func() {
		t.mu.Lock()
		delete(t.files, id)
		t.mu.Unlock()
	}
	return t.url + "/doc/" + id + ".pdf", remove
}

// pdfjsTypes are the types of the files of pdfjs-dist, by their extension.
var pdfjsTypes = map[string]string{
	".mjs": "text/javascript; charset=utf-8", ".js": "text/javascript; charset=utf-8",
	".bcmap": "application/octet-stream", ".pfb": "application/octet-stream", ".ttf": "font/ttf",
}

// ServeHTTP serves the page, a file of pdfjs-dist, or a PDF file.
func (t *pdfjsTool) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	name := path.Clean(r.URL.Path)
	switch {
	case name == "/":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(pdfjsPage)
	case strings.HasPrefix(name, "/pdfjs/"):
		t.serveFile(w, r, strings.TrimPrefix(name, "/pdfjs/"))
	case strings.HasPrefix(name, "/doc/"):
		t.mu.Lock()
		in, ok := t.files[strings.TrimSuffix(strings.TrimPrefix(name, "/doc/"), ".pdf")]
		t.mu.Unlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/pdf")
		http.ServeFile(w, r, in)
	default:
		http.NotFound(w, r)
	}
}

// serveFile serves the file name of the folder pdfjs-dist.
func (t *pdfjsTool) serveFile(w http.ResponseWriter, r *http.Request, name string) {
	f, err := t.root.Open(filepath.FromSlash(name))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		http.NotFound(w, r)
		return
	}
	if typ, ok := pdfjsTypes[path.Ext(name)]; ok {
		w.Header().Set("Content-Type", typ)
	}
	http.ServeContent(w, r, name, st.ModTime(), f)
}

// pdfjsOptions are the arguments of ivyRender of the page.
type pdfjsOptions struct {
	URL      string `json:"url"`
	Page     int    `json:"page"`
	DPI      int    `json:"dpi"`
	Password string `json:"password,omitempty"`
}

// draw draws page n, from 1, of the PDF file in with pdf.js in a tab of
// Chrome, into the PNG file out.
func (t *pdfjsTool) draw(ctx context.Context, j *refJob, in string, n int, out string) error {
	if err := t.start(); err != nil {
		return err
	}
	t.used.Store(true)
	u, remove := t.add(in)
	defer remove()
	bctx, err := j.browser()
	if err != nil {
		return err
	}
	tab, cancel := chromedp.NewContext(bctx)
	defer cancel()
	if d, ok := ctx.Deadline(); ok {
		var cancelTime context.CancelFunc
		tab, cancelTime = context.WithDeadline(tab, d)
		defer cancelTime()
	}
	stop := context.AfterFunc(ctx, cancel)
	defer stop()
	data, err := pdfjsShot(tab, t.url+"/", pdfjsOptions{URL: u, Page: n, DPI: j.dpi, Password: j.password})
	if err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("the time ended before pdf.js drew page %d: %w", n, ctx.Err())
		}
		return err
	}
	if err := os.WriteFile(out, data, 0o644); err != nil {
		return fmt.Errorf("writing the page of pdf.js: %w", err)
	}
	return nil
}

// pdfjsShot opens the page of pdf.js at page in the tab of ctx, waits
// until it loads pdf.js, and returns the PNG image that ivyRender draws
// with the options o.
func pdfjsShot(ctx context.Context, page string, o pdfjsOptions) ([]byte, error) {
	if err := chromedp.Do(ctx, chromedp.Navigate(page)); err != nil {
		return nil, fmt.Errorf("opening the page of pdf.js in Chrome: %w", err)
	}
	for {
		state, err := chromedp.Run(ctx, chromedp.Evaluate[string](`window.ivyState || ""`))
		if err != nil {
			return nil, fmt.Errorf("reading the state of the page of pdf.js: %w", err)
		}
		if msg, ok := strings.CutPrefix(state, "error: "); ok {
			return nil, fmt.Errorf("loading pdf.js in Chrome: %s", msg)
		}
		if state == "ready" {
			break
		}
		if err := sleep(ctx, 50*time.Millisecond); err != nil {
			return nil, err
		}
	}
	args, err := json.Marshal(o)
	if err != nil {
		return nil, fmt.Errorf("encoding the options of pdf.js: %w", err)
	}
	// an exception of ivyRender is an error of pdf.js with the file, such as
	// a broken file or a wrong password
	res, err := chromedp.Run(ctx, chromedp.Evaluate[string]("ivyRender("+string(args)+")", chromedp.EvalAwaitPromise))
	if err != nil {
		var exc *chromedp.ExceptionError
		if errors.As(err, &exc) {
			return nil, &toolError{fmt.Errorf("pdf.js: %w", err)}
		}
		return nil, fmt.Errorf("drawing the page with pdf.js: %w", err)
	}
	b64, ok := strings.CutPrefix(res, "data:image/png;base64,")
	if !ok {
		return nil, &toolError{errors.New("pdf.js gave no PNG image")}
	}
	data, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil, fmt.Errorf("decoding the image of pdf.js: %w", err)
	}
	return data, nil
}
