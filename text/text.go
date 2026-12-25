// Package text opens text files and TXTZ files.
//
// A TXTZ file is a zip archive that calibre writes: index.txt, its images,
// metadata.opf and a cover image. The cover image is the preview, and
// metadata.opf gives the metadata. A text file has no preview and no
// metadata. A TXTZ file whose entries ZipCrypto or the AES of WinZip
// encrypts opens with the password of ivy.Config, or with its function
// PasswordFunc (D12).
//
// The package converts the text into a document of HTML. A blank line ends a
// paragraph. A text file joins the lines of a paragraph, which the layout
// wraps to the page, as calibre does with a book that a program wrapped,
// such as a book of Project Gutenberg (D34). A line that starts with white
// space, such as a space, a tab or an ideographic space, starts a new line,
// so that a table, code, a poem with an indent and a paragraph with an
// indent keep their lines. A TXTZ file keeps each break of a line. A text
// file in Chinese or Japanese keeps each line as a paragraph of its own, as
// calibre does (D68). As in calibre, more than one blank line leaves the
// space of an empty paragraph, such as before a chapter, and a scene break,
// such as a row of stars, has that space before it and after it. A line
// keeps the white space at its start. In a text file, each other run of
// spaces shows as one space, as in calibre.
//
// The text is UTF-8 or UTF-16 with a byte order mark, or UTF-8 without one.
// Text that is not valid UTF-8 is read as windows-1252. Markdown is the
// package markdown.
//
// The document takes the language that a TXTZ file names in metadata.opf. A
// text file names no language, so it takes the field Language of ivy.Config
// (D121). Without it, the package guesses the language of the text: the
// language of the header of a Project Gutenberg file, or else the East Asian
// language that the letters show. The layout takes the fonts of that
// language for the CJK characters.
//
// The layout of phase 4 puts the document on pages (D10, D15): a page of US
// Letter in a monospace font for a text file, and the page of an ebook for a
// TXTZ file. Page lays out the document only as far as the page that a
// program asks for.
package text

import (
	"archive/zip"
	"context"
	"fmt"
	"html"
	"io"
	"io/fs"
	"iter"
	"log/slog"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/xo/ivy"
	"github.com/xo/ivy/internal/ebook"
	"github.com/xo/ivy/internal/layout"
	"github.com/xo/ivy/internal/memfs"
	"github.com/xo/ivy/internal/zipdoc"
)

// Format describes the package for the registry of a program.
var Format = ivy.Format{
	Name:  "text",
	Mimes: []string{"text/plain", "application/txtz+zip"},
	Exts:  []string{"txt", "text", "txtz"},
	Open: func(ctx context.Context, src ivy.Source, cfg ivy.Config) (ivy.Document, error) {
		return Open(ctx, src, WithConfig(cfg))
	},
}

// The names of the parts of a TXTZ file, and of the document of a text file.
const (
	indexName    = "index.txt"
	metadataName = "metadata.opf"
	documentName = "text.html"
)

// textStyle returns the style sheet of a text file: a page of US Letter, or
// of the paper p if it is not zero (D32), and a monospace font, so that a text with fixed columns, such as a table, keeps
// them. ebook.BodyStyle follows it. The size of the font and the space
// between the paragraphs match the pages that calibre makes of a text file
// with a font of 13px. They come from measurements of the PDF files of
// ebook-convert, not from the code of calibre, which is under the GPL (D7):
//
//   - The font is 13px, 9.75pt. calibre takes a size in pixels, so a font of
//     10pt is not possible. A line is 15px high.
//   - A paragraph has a margin of 1em above and below it. The first line of
//     the first page is 1em below the margin of the page.
func textStyle(p ivy.Paper) string {
	return `@page {
  size: ` + ebook.PageSize(p, "letter") + `;
  margin: 0.75in;
}
html {
  font-family: monospace;
  font-size: 13px;
}
p {
  white-space: pre-wrap;
  margin: 1em 0;
}
`
}

// bookStyle is the style sheet of a TXTZ file, after the style sheet of an
// ebook. The page and the font are those of an ebook.
const bookStyle = `p {
  white-space: pre-wrap;
}
`

// Option is an option of Open.
type Option func(*options)

type options struct {
	cfg ivy.Config
}

// WithConfig sets the configuration that every format shares.
func WithConfig(cfg ivy.Config) Option {
	return func(o *options) {
		o.cfg = cfg
	}
}

// Document is an open text or TXTZ file.
type Document struct {
	lim ivy.Limits
	log *slog.Logger
	// fonts are the fonts of the configuration, for the layout.
	fonts ebook.Fonts
	// paper is the paper of the configuration, or zero (D32).
	paper ivy.Paper
	// lang is the language of the configuration, or empty (D121).
	lang string
	// fsys holds the document of HTML that the package makes from the text,
	// and the files of a TXTZ file.
	fsys fs.FS
	// doc is the path of the document of HTML in fsys.
	doc string
	// archive is the archive of a TXTZ file, or nil.
	archive *zipdoc.Archive
	// pkg is the metadata.opf of a TXTZ file, or nil.
	pkg *ebook.Package
	// pages holds the book of the layout.
	pages ebook.Pages
}

// The capabilities of a document.
var (
	_ ivy.Pager     = (*Document)(nil)
	_ ivy.Previewer = (*Document)(nil)
	_ ivy.Describer = (*Document)(nil)
)

// Open opens a text file or a TXTZ file, and converts the text into a
// document of HTML. A source that starts as a zip archive is a TXTZ file,
// and any other source is a text file. It returns an error that wraps
// ivy.ErrFormat if a TXTZ file holds no text, one that wraps
// ivy.ErrPassword if no password opens an encrypted TXTZ file, and one that
// wraps ivy.ErrLimit if the text or its document of HTML is larger than
// Limits.MaxMemory.
func Open(ctx context.Context, src ivy.Source, opts ...Option) (d *Document, err error) {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("opening text: %w", err)
	}
	defer ebook.Recover("opening text", &err)
	d = &Document{lim: o.cfg.Limits.WithDefaults(), log: o.cfg.Log(), fonts: ebook.FontsOf(o.cfg), paper: o.cfg.Paper, lang: ebook.ConfigLanguage(o.cfg)}
	var magic [4]byte
	if n, _ := src.ReadAt(magic[:], 0); n == len(magic) && string(magic[:]) == "PK\x03\x04" {
		err = d.openTXTZ(ctx, src, o.cfg)
	} else {
		err = d.openText(src)
	}
	if err != nil {
		return nil, err
	}
	return d, nil
}

// openText reads a text file into memory.
func (d *Document) openText(src ivy.Source) error {
	if size := src.Size(); size > d.lim.MaxMemory {
		return fmt.Errorf("text of %d bytes: %w", size, ivy.ErrLimit)
	}
	data, err := io.ReadAll(io.NewSectionReader(src, 0, src.Size()))
	if err != nil {
		return fmt.Errorf("reading text: %w", err)
	}
	doc, err := d.convert(data, "", d.lang, true)
	if err != nil {
		return err
	}
	var fsys memfs.FS
	fsys.Add(documentName, doc)
	d.fsys, d.doc = &fsys, documentName
	return nil
}

// openTXTZ opens a TXTZ file. It reads metadata.opf, and converts the text
// into a document of HTML next to the text, so that a link to an image is
// relative to the same folder. It asks for the password of an archive that
// encrypts its entries (D12).
func (d *Document) openTXTZ(ctx context.Context, src ivy.Source, cfg ivy.Config) error {
	archive, err := zipdoc.Open(src, d.lim)
	if err != nil {
		return err
	}
	if err := archive.UnlockSmallest(ctx, cfg); err != nil {
		return fmt.Errorf("opening txtz: %w", err)
	}
	d.archive = archive
	if f := archive.Find(metadataName); f != nil {
		buf, err := archive.Read(f)
		if err == nil {
			d.pkg, err = ebook.ParseOPF(buf, ".", d.lim)
		}
		if err != nil {
			d.log.Debug("txtz: metadata left out", "err", err)
		}
	}
	name, f, ok := firstText(archive)
	if !ok {
		return fmt.Errorf("txtz without a text file: %w", ivy.ErrFormat)
	}
	data, err := archive.Read(f)
	if err != nil {
		return fmt.Errorf("reading %s: %w", name, err)
	}
	// the language of metadata.opf wins over the one of the configuration
	// (D121)
	var title string
	lang := d.lang
	if d.pkg != nil {
		title = d.pkg.Metadata.Title
		if d.pkg.Metadata.Language != "" {
			lang = d.pkg.Metadata.Language
		}
	}
	// a TXTZ file keeps the lines of its text (D34)
	doc, err := d.convert(data, title, lang, false)
	if err != nil {
		return err
	}
	fsys := archive.FS()
	d.doc = name + ".html"
	if !fsys.Add(d.doc, doc) {
		return fmt.Errorf("txtz with a folder named %s: %w", d.doc, ivy.ErrFormat)
	}
	d.fsys = fsys
	return nil
}

// firstText returns index.txt, or else the text file of the archive that is
// nearest to the root, and first in the order of the names among those.
func firstText(archive *zipdoc.Archive) (string, *zip.File, bool) {
	if f := archive.Find(indexName); f != nil {
		return indexName, f, true
	}
	var best string
	var bestFile *zip.File
	for _, f := range archive.Files() {
		name, ok := zipdoc.CleanName(f.Name)
		if !ok || strings.HasSuffix(f.Name, "/") {
			continue
		}
		switch strings.ToLower(path.Ext(name)) {
		case ".txt", ".text":
		default:
			continue
		}
		if best == "" || depth(name) < depth(best) || depth(name) == depth(best) && name < best {
			best, bestFile = name, f
		}
	}
	return best, bestFile, best != ""
}

// depth returns the number of folders above name.
func depth(name string) int {
	return strings.Count(name, "/")
}

// convert converts the text data into a document of HTML, within the limit
// of memory. An empty lang takes the language that the text shows, which
// ebook.TextLanguage guesses. If join
// is set, the lines of a paragraph join, as toHTML says, unless the text is
// in Chinese or Japanese, which keeps its lines, as calibre does (D68).
func (d *Document) convert(data []byte, title, lang string, join bool) ([]byte, error) {
	text := ebook.Text(data)
	if lang == "" {
		lang = ebook.TextLanguage(text)
	}
	mode := keepLines
	switch {
	case join && wideText(text):
		mode = wideLines
	case join:
		mode = joinLines
	}
	doc := toHTML(text, title, lang, mode)
	if int64(len(doc)) > d.lim.MaxMemory {
		return nil, fmt.Errorf("document of html of %d bytes: %w", len(doc), ivy.ErrLimit)
	}
	return doc, nil
}

// lineMode is what toHTML does with the breaks of the lines of a text.
type lineMode int

// The modes of the lines.
const (
	// keepLines keeps each break of a line in its paragraph, as for the
	// text of a TXTZ file.
	keepLines lineMode = iota
	// joinLines joins the lines of a paragraph, as for a text file (D34).
	joinLines
	// wideLines makes each line of Chinese or Japanese a paragraph, as for
	// a text file in Chinese or Japanese (D68).
	wideLines
)

// emptyParagraph is a paragraph that holds a space that does not break, so
// that it has the height of a line.
const emptyParagraph = "<p>\u00a0</p>\n"

// toHTML converts text into a document of HTML. Each run of lines between
// blank lines is a paragraph. A line that holds only white space is blank,
// but with joinLines a line of spaces and tabs is not: the lines before and
// after it join, as in calibre, and it leaves no text.
// A zero byte becomes U+FFFD. An empty title or lang is left out.
//
// With keepLines, each paragraph keeps its breaks of lines. With joinLines,
// a line joins the line before it, with one space, and without the space
// next to a letter of Chinese or Japanese, which does not separate its
// words with spaces. A line that starts with white space keeps the break
// before it (D34). A rule line, such as a line of dashes, is a paragraph of
// its own, as it is in the file (D67).
//
// With wideLines, each line that is mostly Chinese or Japanese is a
// paragraph of its own, as calibre makes it. The other lines, such as the
// English header and license of a book of Project Gutenberg, join as with
// joinLines, and a line that starts with white space starts a paragraph.
//
// calibre leaves the space of an empty paragraph where the text leaves more
// than one blank line, such as before a chapter, and where a text in
// Chinese or Japanese leaves a blank line. toHTML does the same with
// joinLines and wideLines.
//
// With joinLines, toHTML also follows two more rules of calibre 9.19:
//
//   - A scene break, such as a row of stars, has the space of an empty
//     paragraph before it and after it, even after one blank line. A scene
//     break is a paragraph with a blank line before it and after it, whose
//     lines hold only the characters of sceneLine. Two scene breaks with
//     one blank line between them have no empty paragraph between them.
//   - A line keeps the white space at its start, and shows each other run
//     of spaces and tabs as one space, as HTML does. The columns of a table
//     of contents do not stay.
func toHTML(text, title, lang string, mode lineMode) []byte {
	text = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\x00", "\ufffd").Replace(text)
	var b strings.Builder
	b.Grow(len(text) + len(text)/8 + 256)
	b.WriteString("<!DOCTYPE html>\n<html")
	if lang != "" {
		b.WriteString(` lang="` + html.EscapeString(lang) + `"`)
	}
	b.WriteString(">\n<head>\n<meta charset=\"utf-8\">\n")
	if title != "" {
		b.WriteString("<title>" + html.EscapeString(title) + "</title>\n")
	}
	b.WriteString("</head>\n<body>\n")
	// paras holds the paragraphs of the body, and cur the paragraph that is
	// open
	var paras []paragraph
	var cur paragraph
	open := false
	closeParagraph := func() {
		if open {
			cur.html = append(cur.html, "</p>\n"...)
			paras = append(paras, cur)
			cur, open = paragraph{}, false
		}
	}
	// blanks counts the blank lines before the line
	blanks := 0
	// last is the line before, without the white space at its end, if the
	// lines join, and spaced is set after a line of spaces and tabs
	var last string
	spaced := false
	for line := range strings.Lines(text) {
		line = strings.TrimSuffix(line, "\n")
		if strings.TrimSpace(line) == "" {
			if mode == joinLines && line != "" && strings.Trim(line, " \t") == "" {
				// a line of spaces and tabs is not empty, so the lines
				// around it join with a space, as in calibre. calibre
				// keeps them apart in a text of wide characters
				spaced = true
				continue
			}
			closeParagraph()
			if len(paras) != 0 {
				paras[len(paras)-1].blankAfter = true
			}
			blanks++
			spaced = false
			continue
		}
		joinSpace := spaced
		spaced = false
		if len(paras) != 0 || open {
			if (mode == joinLines && blanks > 1) || (mode == wideLines && blanks > 0) {
				closeParagraph()
				paras = append(paras, paragraph{html: []byte(emptyParagraph), empty: true})
			}
		}
		afterBlank := blanks > 0 || (len(paras) == 0 && !open)
		blanks = 0
		if mode != keepLines {
			line = strings.TrimRightFunc(line, unicode.IsSpace)
		}
		if mode == joinLines {
			line = collapseSpaces(line)
		}
		if (mode != keepLines && ruleLine(line)) || (mode == wideLines && wideLine(line)) {
			closeParagraph()
			paras = append(paras, paragraph{html: []byte("<p>" + html.EscapeString(line) + "</p>\n"), blankBefore: afterBlank, sceneChars: sceneLine(line)})
			continue
		}
		switch {
		case open && mode == wideLines && startsWithSpace(line):
			closeParagraph()
			fallthrough
		case !open:
			cur = paragraph{html: []byte("<p>"), blankBefore: afterBlank, sceneChars: true}
			open = true
		case mode == keepLines || startsWithSpace(line):
			cur.html = append(cur.html, '\n')
		default:
			if joinSpace || !noSpace(last, line) {
				cur.html = append(cur.html, ' ')
			}
		}
		cur.html = append(cur.html, html.EscapeString(line)...)
		cur.sceneChars = cur.sceneChars && sceneLine(line)
		last = line
	}
	closeParagraph()
	if len(paras) != 0 {
		paras[len(paras)-1].blankAfter = true
	}
	for i, p := range paras {
		scene := mode == joinLines && p.scene()
		if scene && i > 0 && !paras[i-1].empty && !paras[i-1].scene() {
			b.WriteString(emptyParagraph)
		}
		b.Write(p.html)
		if scene && i+1 < len(paras) && !paras[i+1].empty && !paras[i+1].scene() {
			b.WriteString(emptyParagraph)
		}
	}
	b.WriteString("</body>\n</html>\n")
	return []byte(b.String())
}

// paragraph is a paragraph of the document of toHTML.
type paragraph struct {
	// html is the paragraph in HTML, with its p element.
	html []byte
	// empty is set for an empty paragraph, emptyParagraph.
	empty bool
	// blankBefore and blankAfter are set when a blank line, the start or
	// the end of the text is before or after the paragraph.
	blankBefore, blankAfter bool
	// sceneChars is set when each line of the paragraph is a sceneLine.
	sceneChars bool
}

// scene reports whether p is a scene break of calibre: a paragraph between
// blank lines whose lines hold only the characters of sceneLine.
func (p paragraph) scene() bool {
	return !p.empty && p.sceneChars && p.blankBefore && p.blankAfter
}

// sceneLine reports whether line can be a line of a scene break of calibre,
// such as "*   *   *": whether it holds a character that is not white
// space, and only spaces, tabs, the characters from ! to = in ASCII, which
// hold the digits, and the characters _ and ~. The PDF files of calibre
// 9.19 show this set. Such a line holds no letter.
func sceneLine(line string) bool {
	seen := false
	for _, r := range line {
		switch {
		case r == ' ' || r == '\t':
		case r >= '!' && r <= '=', r == '_', r == '~':
			seen = true
		default:
			return false
		}
	}
	return seen
}

// collapseSpaces returns line with each run of spaces and tabs after its
// first character that is not white space as one space. The white space at
// the start of line stays.
func collapseSpaces(line string) string {
	rest := strings.TrimLeft(line, " \t")
	if !strings.Contains(rest, "  ") && !strings.Contains(rest, "\t") {
		return line
	}
	return line[:len(line)-len(rest)] + strings.Join(strings.FieldsFunc(rest, func(r rune) bool { return r == ' ' || r == '\t' }), " ")
}

// ruleLine reports whether line is a rule line: one character of
// punctuation or of a symbol, repeated four times or more, such as ----,
// ==== or ────, with white space around it (D67).
func ruleLine(line string) bool {
	line = strings.TrimSpace(line)
	first, _ := utf8.DecodeRuneInString(line)
	if !unicode.IsPunct(first) && !unicode.IsSymbol(first) {
		return false
	}
	n := 0
	for _, r := range line {
		if r != first {
			return false
		}
		n++
	}
	return n >= 4
}

// wideText reports whether text is in Chinese or Japanese: whether more
// than half of its lines that are not blank are wide lines (D68).
func wideText(text string) bool {
	lines, wides := 0, 0
	for line := range strings.Lines(text) {
		if strings.TrimSpace(line) == "" {
			continue
		}
		lines++
		if wideLine(line) {
			wides++
		}
	}
	return 2*wides > lines
}

// wideLine reports whether line is a wide line: whether more than half of
// its characters that are not white space are wide (D68).
func wideLine(line string) bool {
	chars, wideChars := 0, 0
	for _, r := range line {
		switch {
		case unicode.IsSpace(r):
		case wide(r):
			chars++
			wideChars++
		default:
			chars++
		}
	}
	return 2*wideChars > chars
}

// startsWithSpace reports whether line starts with white space, such as a
// space, a tab or an ideographic space.
func startsWithSpace(line string) bool {
	r, _ := utf8.DecodeRuneInString(line)
	return unicode.IsSpace(r)
}

// noSpace reports whether the line next joins the line before it without
// a space: when the last letter before or the first letter after is a
// letter or a mark of Chinese or Japanese.
func noSpace(before, next string) bool {
	r1, _ := utf8.DecodeLastRuneInString(before)
	r2, _ := utf8.DecodeRuneInString(next)
	return wide(r1) || wide(r2)
}

// wide reports whether r is a letter or a punctuation mark of Chinese or
// Japanese: Han, Hiragana, Katakana, Bopomofo, the punctuation of CJK and
// the forms of full width. Korean separates its words with spaces, so
// Hangul is not wide here.
func wide(r rune) bool {
	switch {
	case unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Bopomofo):
		return true
	case r >= 0x3000 && r <= 0x303f, r >= 0xff00 && r <= 0xff60, r >= 0xffe0 && r <= 0xffe6:
		// the CJK Symbols and Punctuation, and the forms of full width
		return true
	}
	return false
}

// Close satisfies the ivy.Document interface.
func (d *Document) Close() error {
	return nil
}

// PageCount satisfies the ivy.Pager interface. It lays out the whole
// document on its first call.
func (d *Document) PageCount(ctx context.Context) (int, error) {
	return d.pages.PageCount(ctx, d.layoutSource, d.config())
}

// Page satisfies the ivy.Pager interface. It lays out the document only as
// far as page n.
func (d *Document) Page(ctx context.Context, n int) (ivy.Page, error) {
	return d.pages.Page(ctx, d.layoutSource, d.config(), n)
}

// layoutSource returns the source of the layout.
func (d *Document) layoutSource(context.Context) (layout.Source, error) {
	return d.source(), nil
}

// config returns the configuration of the layout.
func (d *Document) config() ivy.Config {
	return d.fonts.Config(d.lim, d.log)
}

// Previews satisfies the ivy.Previewer interface. It lists the cover image
// of a TXTZ file: the cover that metadata.opf names, or a file named
// cover.jpg or cover.png in the root. A text file has no preview.
func (d *Document) Previews(ctx context.Context) iter.Seq2[ivy.Preview, error] {
	if d.archive == nil {
		return func(func(ivy.Preview, error) bool) {}
	}
	return ebook.CoverPreviews(ctx, d.archive, d.pkg)
}

// Describe satisfies the ivy.Describer interface. For a TXTZ file, it reads
// metadata.opf. A text file says nothing about itself.
func (d *Document) Describe(ctx context.Context) (ivy.Info, error) {
	if err := ctx.Err(); err != nil {
		return ivy.Info{}, fmt.Errorf("describing text: %w", err)
	}
	if d.pkg == nil {
		return ivy.Info{}, nil
	}
	return d.pkg.Info(), nil
}

// source returns the file as a source for the layout: the document of HTML,
// the files of a TXTZ file, and the style sheets. A TXTZ file is an ebook,
// and takes the page of an ebook. A text file takes textStyle. Only a TXTZ
// file shrinks a document wider than its page (D92): a plain text file
// wraps its long lines, and the shrink would lay out the whole file before
// its first page (D95).
func (d *Document) source() layout.Source {
	src := layout.Source{
		FS:          d.fsys,
		Documents:   []string{d.doc},
		StyleSheets: []string{textStyle(d.paper), ebook.CalibreMarginStyle(d.paper), ebook.BrowserStyle, ebook.BodyStyle},
	}
	if d.archive != nil {
		src.StyleSheets = []string{ebook.BookStyleFor(d.paper), bookStyle}
		src.FontSize = ebook.BookFontSize
		src.MaxShrink = layout.ShrinkFactor
	}
	if d.pkg != nil {
		src.Title = d.pkg.Metadata.Title
	}
	return src
}
