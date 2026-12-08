package review

import (
	"image"
	"math"
	"slices"
	"sort"
	"strings"
)

// The comparison of D80. The references of a page agree first: a reference
// far from the others is an outlier and does not count, and the
// references that count give a band of grey levels for each pixel. Then
// the page of ivy gets a vector of scores, from the edges of the images,
// their colors and their words, and a class.

// The classes of a page (D80).
const (
	// ClassPass is a page without a fault.
	ClassPass = "pass"
	// ClassMissing is a page that lacks content of the references.
	ClassMissing = "missing"
	// ClassExtra is a page with content that no reference has.
	ClassExtra = "extra"
	// ClassReflow is a page whose words are on other lines or on other
	// pages, without a fault apart from the text and the elements that
	// moved (D86), or a page whose only faults are elements that moved
	// (D93).
	ClassReflow = "reflow"
	// ClassStyle is a page whose colors differ in the filled areas, such
	// as a fill of another color, or a page without its color.
	ClassStyle = "style"
	// ClassMoved is the fault of the elements that moved: each missing
	// element has an extra element of the same shape (D81), or extra
	// elements that cover it with a small shift (D86). No page has it as
	// its class since D93. A page whose only fault is elements that moved
	// is in the class reflow, and MovedParts counts the elements.
	ClassMoved = "moved"
	// ClassMixed is a page with more than one fault.
	ClassMixed = "mixed"
)

// classes are the classes, in the order of the report.
var classes = []string{ClassPass, ClassReflow, ClassStyle, ClassMissing, ClassExtra, ClassMixed}

// The confidences of a page (D80, D86).
const (
	// ConfidenceHigh is a page with references of two conversions or more
	// that count and that agree.
	ConfidenceHigh = "high"
	// ConfidenceMedium is a page whose references that count and agree are
	// two renderers or more of one conversion, such as MuPDF and Chrome on
	// the export of Microsoft Office.
	ConfidenceMedium = "medium"
	// ConfidenceLow is a page with one reference that counts, or with
	// references that disagree.
	ConfidenceLow = "low"
)

// Thresholds are the numbers of the comparison of D80. A length is in
// pixels at 96 dots per inch, and an area in pixels at 96 dots per inch
// or in percent of the page. The review scales the lengths and the areas
// in pixels to the resolution of the images.
type Thresholds struct {
	// OutlierRatio and OutlierMin make a reference an outlier: its median
	// difference to the others is more than OutlierRatio times the
	// smallest median, and more than OutlierMin. A difference is the
	// blurred difference of Metric.
	OutlierRatio float64 `json:"outlier_ratio"`
	OutlierMin   float64 `json:"outlier_min"`
	// Disagree is the blurred difference above which two references that
	// count disagree, and the page has a low confidence.
	Disagree float64 `json:"disagree"`
	// Tolerance widens the band of the grey levels, from 0 to 255.
	Tolerance int `json:"tolerance"`
	// Edge is the smallest gradient of an edge: the sum of the absolute
	// values of the two Sobel gradients of the grey levels.
	Edge int `json:"edge"`
	// Cap is the largest distance that an edge counts.
	Cap float64 `json:"cap"`
	// Far is the distance from the edges of the other image from which an
	// edge is a fault.
	Far float64 `json:"far"`
	// Join is the distance up to which two pixels of a fault are one
	// element.
	Join int `json:"join"`
	// MinPixels is the number of pixels of an element of a fault below
	// which it does not count. MinArea is the area that an element that
	// counts counts at least.
	MinPixels int `json:"min_pixels"`
	MinArea   int `json:"min_area"`

	// Area is the area of the elements of a fault, in percent of the page,
	// from which the page has the fault. Distance is the mean distance of
	// the edges from which the page has the fault.
	Area     float64 `json:"area"`
	Distance float64 `json:"distance"`
	// Style is the mean difference of the colors, from 0 to 255, from
	// which a page has a fault of style, when the colors differ on at
	// least StyleArea percent of the page.
	Style     float64 `json:"style"`
	StyleArea float64 `json:"style_area"`
	// Shift is the share of the matched words on another line or on
	// another page from which the text of a page moved. Matched is the
	// share of the words of the reference that ivy must have for that,
	// and MinWords the number of words that the reference must have.
	Shift    float64 `json:"shift"`
	Matched  float64 `json:"matched"`
	MinWords int     `json:"min_words"`

	// MoveLimit is the largest shift, along each axis, that the search of
	// the elements that moved tries (D86). MoveEdge is the distance up to
	// which a shifted edge covers an edge of the other image, and MoveCover
	// the share of the pixels of an element that the shifted elements of the
	// other image must cover.
	MoveLimit float64 `json:"move_limit"`
	MoveEdge  float64 `json:"move_edge"`
	MoveCover float64 `json:"move_cover"`
}

// DefaultThresholds are the thresholds of the review. They come from the
// pages of the corpus of 2026-11-29 (D80).
var DefaultThresholds = Thresholds{
	OutlierRatio: 2.5,
	OutlierMin:   2,
	Disagree:     disagreeBlurred,
	Tolerance:    24,
	Edge:         96,
	Cap:          10,
	Far:          6,
	Join:         4,
	MinPixels:    12,
	MinArea:      1024,
	Area:         0.15,
	Distance:     0.8,
	Style:        12,
	StyleArea:    1,
	Shift:        0.15,
	Matched:      0.6,
	MinWords:     8,
	MoveLimit:    12,
	MoveEdge:     1.5,
	MoveCover:    0.9,
}

// PageScore is the vector of scores of a page of ivy, and its class (D80).
type PageScore struct {
	Class      string `json:"class"`
	Confidence string `json:"confidence"`
	// Severity is the largest score of the faults of the class, each
	// divided by its threshold. A page with a fault has a severity of 1
	// or more.
	Severity float64 `json:"severity"`
	// Votes are the images of the page drawn by Poppler Splash, one for
	// each conversion whose two renderers disagree: a third renderer of
	// its PDF file, so that the rule of the outliers can tell which
	// renderer is wrong (D81).
	Votes []string `json:"votes,omitempty"`
	// RefPage is the page of the references, from 1, that the page of ivy
	// is compared with, when the alignment of the pages gives another page
	// than its own.
	RefPage int `json:"reference_page,omitempty"`
	// Counted are the columns of the references that count, such as
	// "msoffice/mupdf", and Outliers the columns that do not count.
	Counted  []string `json:"counted,omitempty"`
	Outliers []string `json:"outliers,omitempty"`
	// Size is the size of the images that the scores compare: the size of
	// the first reference that counts. The boxes are in its pixels.
	Size image.Point `json:"size"`
	// RefsDiff is the largest blurred difference of two references that
	// count, or -1 with one reference.
	RefsDiff float64 `json:"references_diff"`
	// Band is the mean difference of the grey levels of ivy from the band
	// of the references, from 0 to 255.
	Band float64 `json:"band"`
	// MissingDistance is the mean distance of the edges of the references
	// from the edges of ivy, capped, and ExtraDistance the mean distance
	// of the edges of ivy from the edges of the references.
	MissingDistance float64 `json:"missing_distance"`
	ExtraDistance   float64 `json:"extra_distance"`
	// MissingArea is the area of the elements of the references that ivy
	// lacks, each at least the minimum area, in percent of the page.
	// MissingParts counts them. MissingOutsideText is the area of those
	// that no word of the reference that ivy has covers, or -1 without
	// text.
	MissingArea        float64 `json:"missing_area"`
	MissingParts       int     `json:"missing_parts"`
	MissingOutsideText float64 `json:"missing_outside_text"`
	// ExtraArea, ExtraParts and ExtraOutsideText are the same numbers for
	// the elements of ivy that no reference has.
	ExtraArea        float64 `json:"extra_area"`
	ExtraParts       int     `json:"extra_parts"`
	ExtraOutsideText float64 `json:"extra_outside_text"`
	// MovedArea is the area of the pairs of a missing element and an
	// extra element of the same shape, the elements that moved, in percent
	// of the page (D81). Each pair counts the larger area of its two
	// elements. MovedParts counts the pairs, and MovedOutsideText is the
	// area of the pairs whose two elements are not both covered by the
	// words, or -1 without text. The elements that moved are not in the
	// missing and the extra elements.
	MovedArea        float64 `json:"moved_area"`
	MovedParts       int     `json:"moved_parts"`
	MovedOutsideText float64 `json:"moved_outside_text"`
	// Style is the mean difference of the colors, from 0 to 255, in the
	// areas that ivy or the references fill, without the edges and the
	// faults. StyleArea is the area where the colors differ, in
	// percent of the page.
	Style     float64 `json:"style"`
	StyleArea float64 `json:"style_area"`
	// Text is the shift of the words, or nil when ivy or the reference has
	// no text.
	Text *TextShift `json:"text,omitempty"`
	// MissingBoxes and ExtraBoxes are the largest elements of the faults,
	// in the pixels of Size.
	MissingBoxes []image.Rectangle `json:"missing_boxes,omitempty"`
	ExtraBoxes   []image.Rectangle `json:"extra_boxes,omitempty"`
	// MovedBoxes are the largest pairs of the elements that moved.
	MovedBoxes []MovedBox `json:"moved_boxes,omitempty"`
}

// TextShift is the shift of the words of a page of ivy from the words of
// the page of the reference, aligned with Needleman-Wunsch (D80).
type TextShift struct {
	// IvyWords and RefWords count the words of the two pages.
	IvyWords int `json:"ivy_words"`
	RefWords int `json:"reference_words"`
	// Matched counts the words of the reference that the alignment
	// matches with a word of ivy, on any page that the review rendered.
	Matched int `json:"matched"`
	// OtherLine counts the matched words that are on another line, and
	// OtherPage the words that are on another page.
	OtherLine int `json:"other_line"`
	OtherPage int `json:"other_page"`
	// IvyMatched counts the words of ivy that the alignment matches with a
	// word of the reference, and IvyOtherPage those whose match is on
	// another page, such as the words of a page of ivy whose page of the
	// reference is blank and whose next page holds them.
	IvyMatched   int `json:"ivy_matched"`
	IvyOtherPage int `json:"ivy_other_page"`
}

// Moved reports whether the words of the page moved: the page of ivy has
// most of the words of the reference, and enough of them are on another
// line or on another page. Or the other way: the reference has most of
// the words of the page of ivy, and enough of them on another page.
func (t *TextShift) Moved(th Thresholds) bool {
	if t == nil {
		return false
	}
	moved := func(words, matched, other int) bool {
		return words >= th.MinWords && matched > 0 && float64(matched) >= th.Matched*float64(words) &&
			float64(other) >= th.Shift*float64(matched)
	}
	return moved(t.RefWords, t.Matched, t.OtherLine+t.OtherPage) || moved(t.IvyWords, t.IvyMatched, t.IvyOtherPage)
}

// Classify sets the class and the severity of s from its scores. The
// faults of the elements that words cover do not count for a page whose
// words moved, because they are the words that moved. Elements that moved
// are a fault of their own (D81), but a page whose only fault is elements
// that moved is in the class reflow (D93), as is a page whose words moved
// and whose only other fault is elements that moved (D86).
func (s *PageScore) Classify(th Thresholds) {
	rm := max(s.MissingArea/th.Area, s.MissingDistance/th.Distance)
	re := max(s.ExtraArea/th.Area, s.ExtraDistance/th.Distance)
	rv := s.MovedArea / th.Area
	reflow := s.Text.Moved(th)
	if reflow {
		if s.MissingOutsideText >= 0 {
			rm = s.MissingOutsideText / th.Area
		}
		if s.ExtraOutsideText >= 0 {
			re = s.ExtraOutsideText / th.Area
		}
		if s.MovedOutsideText >= 0 {
			rv = s.MovedOutsideText / th.Area
		}
	}
	rs := 0.0
	if s.StyleArea >= th.StyleArea {
		rs = s.Style / th.Style
	}
	s.Severity = max(rm, re, rv, rs)
	var faults []string
	if rm >= 1 {
		faults = append(faults, ClassMissing)
	}
	if re >= 1 {
		faults = append(faults, ClassExtra)
	}
	if rv >= 1 {
		faults = append(faults, ClassMoved)
	}
	if rs >= 1 {
		faults = append(faults, ClassStyle)
	}
	onlyMoved := len(faults) == 1 && faults[0] == ClassMoved
	switch {
	case onlyMoved || reflow && len(faults) == 0:
		s.Class = ClassReflow
	case reflow || len(faults) > 1:
		s.Class = ClassMixed
	case len(faults) == 1:
		s.Class = faults[0]
	default:
		s.Class = ClassPass
	}
}

// pageImages are the images of a page that scorePage compares.
type pageImages struct {
	// ivy is the page of ivy, or nil when ivy has no such page.
	ivy image.Image
	// refs are the pages of the references, with nil for a failure, names
	// their columns, and faults the cells with a known fault, which do not
	// count.
	refs   []image.Image
	names  []string
	faults []bool
	// scale is the resolution of the images divided by 96 dots per inch.
	scale float64
	// ivyWords and refWords are the words of the two pages that the
	// alignment of the text matches, or nil without text.
	ivyWords, refWords []Word
	// ivyText and refText are all the words of the two pages, which tell
	// whether the text of an element that moved agrees, or nil without
	// text (D86).
	ivyText, refText []Word
}

// scorePage returns the vector of scores of the page of ivy of in, without
// its class and its text, or nil when no reference counts.
func scorePage(in pageImages, th Thresholds) *PageScore {
	var refs []*image.RGBA
	var names []string
	var size image.Point
	for i, img := range in.refs {
		if img == nil || (i < len(in.faults) && in.faults[i]) {
			continue
		}
		f := flatten(img)
		if len(refs) == 0 {
			size = f.Rect.Size()
		} else if f.Rect.Size() != size {
			f = scaleTo(f, size)
		}
		refs = append(refs, f)
		names = append(names, in.names[i])
	}
	if len(refs) == 0 || size.X == 0 || size.Y == 0 {
		return nil
	}
	s := &PageScore{MissingOutsideText: -1, ExtraOutsideText: -1, MovedOutsideText: -1, RefsDiff: -1, Size: size}
	diff := pairDiffs(refs)
	counted := agree(refs, names, diff, th)
	for i, name := range names {
		if slices.Contains(counted, i) {
			s.Counted = append(s.Counted, name)
		} else {
			s.Outliers = append(s.Outliers, name)
		}
	}
	for a := range counted {
		for b := a + 1; b < len(counted); b++ {
			s.RefsDiff = max(s.RefsDiff, diff[counted[a]][counted[b]])
		}
	}
	s.Confidence = confidence(names, counted, s.RefsDiff, th)
	if in.ivy == nil {
		s.MissingArea, s.MissingParts = 100, 1
		s.MissingBoxes = []image.Rectangle{{Max: size}}
		return s
	}
	ivy := flatten(in.ivy)
	if ivy.Rect.Size() != size {
		ivy = scaleTo(ivy, size)
	}
	use := make([]*image.RGBA, len(counted))
	for i, k := range counted {
		use[i] = refs[k]
	}
	compareImages(s, ivy, use, in, th)
	return s
}

// confidence returns the confidence of a page whose references of the
// columns names count at the indexes counted, and whose largest difference
// of two that count is diff (D86). Two conversions that agree give a high
// confidence. Two renderers of one conversion that agree give a medium
// confidence, because they draw the same PDF file.
func confidence(names []string, counted []int, diff float64, th Thresholds) string {
	if len(counted) < 2 || diff > th.Disagree {
		return ConfidenceLow
	}
	first := conversionOf(names[counted[0]])
	for _, k := range counted[1:] {
		if conversionOf(names[k]) != first {
			return ConfidenceHigh
		}
	}
	return ConfidenceMedium
}

// pairDiffs returns the blurred difference of each pair of refs.
func pairDiffs(refs []*image.RGBA) [][]float64 {
	n := len(refs)
	diff := make([][]float64, n)
	for i := range diff {
		diff[i] = make([]float64, n)
	}
	blurred := make([][]uint8, n)
	for i, r := range refs {
		blurred[i] = blurGrey(r, blurRadius)
	}
	for a := range n {
		for b := a + 1; b < n; b++ {
			var sum int64
			for i, v := range blurred[a] {
				sum += absDiff(v, blurred[b][i])
			}
			d := float64(sum) / float64(len(blurred[a]))
			diff[a][b], diff[b][a] = d, d
		}
	}
	return diff
}

// conversionOf returns the conversion of the column name: the id of its
// reference, such as "msoffice" for "msoffice/mupdf". The renderers of a
// conversion draw the same PDF file.
func conversionOf(name string) string {
	conv, _, _ := strings.Cut(name, "/")
	return conv
}

// agree returns the indexes of the references refs that count, from their
// columns names and the differences diff of each pair (D81). The
// renderers of each conversion agree first: with three renderers or more,
// such as MuPDF, Chrome and the vote of Poppler, a renderer far from the
// others of its conversion is an outlier. Then each conversion gives one
// vote, the median of the pages of its renderers that count. With three
// conversions or more, a conversion far from the others is an outlier,
// with each of its renderers.
func agree(refs []*image.RGBA, names []string, diff [][]float64, th Thresholds) []int {
	var convs []string
	groups := map[string][]int{}
	for i, n := range names {
		c := conversionOf(n)
		if _, ok := groups[c]; !ok {
			convs = append(convs, c)
		}
		groups[c] = append(groups[c], i)
	}
	kept := make([][]int, len(convs))
	for k, c := range convs {
		g := groups[c]
		kept[k] = g
		if len(g) < 3 {
			continue
		}
		sub := make([][]float64, len(g))
		for a, i := range g {
			sub[a] = make([]float64, len(g))
			for b, j := range g {
				sub[a][b] = diff[i][j]
			}
		}
		kept[k] = nil
		for _, a := range outliersOut(sub, th) {
			kept[k] = append(kept[k], g[a])
		}
	}
	keep := make([]int, len(convs))
	for k := range keep {
		keep[k] = k
	}
	if len(convs) >= 3 {
		votes := make([]*image.RGBA, len(convs))
		for k := range convs {
			votes[k] = median(refs, kept[k])
		}
		keep = outliersOut(pairDiffs(votes), th)
	}
	var out []int
	for _, k := range keep {
		out = append(out, kept[k]...)
	}
	slices.Sort(out)
	return out
}

// median returns the median of the images of refs at the indexes idx, all
// of the same size, for each channel of each pixel. The median of an even
// number of values is the mean of the two in the middle.
func median(refs []*image.RGBA, idx []int) *image.RGBA {
	if len(idx) == 1 {
		return refs[idx[0]]
	}
	first := refs[idx[0]]
	out := image.NewRGBA(first.Rect)
	v := make([]int, len(idx))
	h := len(idx) / 2
	for y := range first.Rect.Dy() {
		for x := range 4 * first.Rect.Dx() {
			for k, i := range idx {
				v[k] = int(refs[i].Pix[y*refs[i].Stride+x])
			}
			slices.Sort(v)
			m := v[h]
			if len(v)%2 == 0 {
				m = (v[h-1] + v[h] + 1) / 2
			}
			out.Pix[y*out.Stride+x] = uint8(m)
		}
	}
	return out
}

// outliersOut returns the indexes of the references that count from the
// differences diff of each pair. The median of a reference is its lower
// median difference to the others, so that with three references a
// reference far from two that agree has a median of more than the ratio
// times theirs.
func outliersOut(diff [][]float64, th Thresholds) []int {
	n := len(diff)
	med := make([]float64, n)
	for i := range n {
		var d []float64
		for j := range n {
			if j != i {
				d = append(d, diff[i][j])
			}
		}
		sort.Float64s(d)
		med[i] = d[(len(d)-1)/2]
	}
	least := slices.Min(med)
	var out []int
	for i, m := range med {
		if m > th.OutlierRatio*least && m > th.OutlierMin {
			continue
		}
		out = append(out, i)
	}
	return out
}

// grey is an image of grey levels.
type grey struct {
	w, h int
	pix  []uint8
}

// greyOf returns the grey levels of img, with the weights of Rec. 601.
func greyOf(img *image.RGBA) grey {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	g := grey{w: w, h: h, pix: make([]uint8, w*h)}
	for y := range h {
		row := img.Pix[y*img.Stride:]
		for x := range w {
			p := row[4*x:]
			g.pix[y*w+x] = uint8((299*int(p[0]) + 587*int(p[1]) + 114*int(p[2]) + 500) / 1000)
		}
	}
	return g
}

// filter3 returns the minimum (less is true) or the maximum of each 3 by 3
// box of pix, an image of w by h: an erosion or a dilation of one pixel.
func filter3(pix []uint8, w, h int, less bool) []uint8 {
	pick := func(a, b uint8) uint8 {
		if (a < b) == less {
			return a
		}
		return b
	}
	rows := make([]uint8, len(pix))
	for y := range h {
		line := pix[y*w : (y+1)*w]
		for x := range w {
			v := line[x]
			if x > 0 {
				v = pick(v, line[x-1])
			}
			if x+1 < w {
				v = pick(v, line[x+1])
			}
			rows[y*w+x] = v
		}
	}
	out := make([]uint8, len(pix))
	for y := range h {
		for x := range w {
			v := rows[y*w+x]
			if y > 0 {
				v = pick(v, rows[(y-1)*w+x])
			}
			if y+1 < h {
				v = pick(v, rows[(y+1)*w+x])
			}
			out[y*w+x] = v
		}
	}
	return out
}

// edges returns the edges of g: the pixels whose Sobel gradient, the sum
// of the absolute values of its two parts, is at least least.
func edges(g grey, least int) []bool {
	w, h := g.w, g.h
	out := make([]bool, w*h)
	for y := range h {
		up, down := max(y-1, 0)*w, min(y+1, h-1)*w
		row := y * w
		for x := range w {
			l, r := max(x-1, 0), min(x+1, w-1)
			p := g.pix
			gx := int(p[up+r]) + 2*int(p[row+r]) + int(p[down+r]) - int(p[up+l]) - 2*int(p[row+l]) - int(p[down+l])
			gy := int(p[down+l]) + 2*int(p[down+x]) + int(p[down+r]) - int(p[up+l]) - 2*int(p[up+x]) - int(p[up+r])
			if abs(gx)+abs(gy) >= least {
				out[row+x] = true
			}
		}
	}
	return out
}

// grow returns mask with each pixel within one pixel of a set pixel set.
func grow(mask []bool, w, h int) []bool {
	out := make([]bool, len(mask))
	for y := range h {
		for x := range w {
			if !mask[y*w+x] {
				continue
			}
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					if xx, yy := x+dx, y+dy; xx >= 0 && xx < w && yy >= 0 && yy < h {
						out[yy*w+xx] = true
					}
				}
			}
		}
	}
	return out
}

// distances returns the Euclidean distance of each pixel of an image of w
// by h to the nearest set pixel of mask, with the transform of Felzenszwalb
// and Huttenlocher. A mask without a set pixel gives +Inf.
func distances(mask []bool, w, h int) []float32 {
	const inf = 1e20
	f := make([]float64, w*h)
	for i, m := range mask {
		if !m {
			f[i] = inf
		}
	}
	n := max(w, h)
	line := make([]float64, n)
	out := make([]float64, n)
	v := make([]int, n)
	z := make([]float64, n+1)
	// the columns, then the rows
	for x := range w {
		for y := range h {
			line[y] = f[y*w+x]
		}
		dt1(line[:h], out[:h], v, z)
		for y := range h {
			f[y*w+x] = out[y]
		}
	}
	for y := range h {
		copy(line[:w], f[y*w:(y+1)*w])
		dt1(line[:w], out[:w], v, z)
		copy(f[y*w:(y+1)*w], out[:w])
	}
	d := make([]float32, w*h)
	for i, sq := range f {
		if sq >= inf/2 {
			d[i] = float32(math.Inf(1))
			continue
		}
		d[i] = float32(math.Sqrt(sq))
	}
	return d
}

// dt1 is the squared distance transform of one line f into out, with the
// scratch v and z of the lower envelope of the parabolas.
func dt1(f, out []float64, v []int, z []float64) {
	n := len(f)
	if n == 0 {
		return
	}
	k := 0
	v[0] = 0
	z[0], z[1] = math.Inf(-1), math.Inf(1)
	parabola := func(q, p int) float64 {
		return ((f[q] + float64(q*q)) - (f[p] + float64(p*p))) / float64(2*q-2*p)
	}
	for q := 1; q < n; q++ {
		s := parabola(q, v[k])
		// z[0] is -Inf, so k stays at 0 or more
		for s <= z[k] {
			k--
			s = parabola(q, v[k])
		}
		k++
		v[k] = q
		z[k], z[k+1] = s, math.Inf(1)
	}
	k = 0
	for q := range n {
		for z[k+1] < float64(q) {
			k++
		}
		p := v[k]
		out[q] = float64((q-p)*(q-p)) + f[p]
	}
}

// element is a connected element of the pixels of a fault.
type element struct {
	box    image.Rectangle
	pixels int
}

// elements returns the connected elements of mask, an image of w by h: two
// set pixels within join pixels of each other, along each axis, are in one
// element. labels holds, for each pixel, the index of its element plus
// one, or 0.
func elements(mask []bool, w, h, join int) (els []element, labels []int32) {
	labels = make([]int32, len(mask))
	var queue []int
	for start, m := range mask {
		if !m || labels[start] != 0 {
			continue
		}
		label := int32(len(els) + 1)
		labels[start] = label
		queue = append(queue[:0], start)
		e := element{box: image.Rect(start%w, start/w, start%w+1, start/w+1)}
		for len(queue) > 0 {
			i := queue[len(queue)-1]
			queue = queue[:len(queue)-1]
			x, y := i%w, i/w
			e.pixels++
			e.box = e.box.Union(image.Rect(x, y, x+1, y+1))
			for dy := -join; dy <= join; dy++ {
				yy := y + dy
				if yy < 0 || yy >= h {
					continue
				}
				for dx := -join; dx <= join; dx++ {
					xx := x + dx
					if xx < 0 || xx >= w {
						continue
					}
					j := yy*w + xx
					if mask[j] && labels[j] == 0 {
						labels[j] = label
						queue = append(queue, j)
					}
				}
			}
		}
		els = append(els, e)
	}
	return els, labels
}

// maxBoxes is the number of the boxes of each fault that a score keeps.
const maxBoxes = 8

// fault is an element of a fault that counts.
type fault struct {
	element
	// label is the label of the element in the labels of elements.
	label int32
	// area is the area of the element in percent of the page.
	area float64
	// covered reports whether a box of words covers the element.
	covered bool
	// moved reports whether the element is in a pair of an element that
	// moved.
	moved bool
}

// faultElements returns the elements of the fault mask, an image of w by
// h, that have at least minPixels pixels, the largest box first, and the
// labels of the pixels of mask. The area of an element is the number of
// the pixels of its box that differ, from differ, and at least minArea. A
// missing fill counts its whole box, and a missing outline of a box counts
// its line. words are the boxes of the words in pixels, or nil.
func faultElements(mask []bool, differ *integral, w, h int, words []image.Rectangle, minPixels, minArea, join int) ([]fault, []int32) {
	page := float64(w) * float64(h)
	els, labels := elements(mask, w, h, join)
	var out []fault
	for i, e := range els {
		if e.pixels < minPixels {
			continue
		}
		f := fault{element: e, label: int32(i + 1), area: float64(max(int(differ.sum(e.box)), minArea)) / page * 100}
		for _, b := range words {
			if b.Overlaps(e.box) {
				f.covered = true
				break
			}
		}
		out = append(out, f)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].box.Dx()*out[i].box.Dy() > out[j].box.Dx()*out[j].box.Dy()
	})
	return out, labels
}

// faultArea returns the sums of the elements faults that did not move:
// their area in percent of the page, their number, the area of those that
// no box of words covers, or -1 when words is false, a page without text,
// and the boxes of the largest.
func faultArea(faults []fault, words bool) (area float64, parts int, outside float64, boxes []image.Rectangle) {
	outside = -1
	if words {
		outside = 0
	}
	for _, f := range faults {
		if f.moved {
			continue
		}
		area += f.area
		parts++
		if len(boxes) < maxBoxes {
			boxes = append(boxes, f.box)
		}
		if words && !f.covered {
			outside += f.area
		}
	}
	return min(area, 100), parts, min(outside, 100), boxes
}

// MovedBox is an element that moved: its box in the reference and its box
// in ivy (D81).
type MovedBox struct {
	From image.Rectangle `json:"from"`
	To   image.Rectangle `json:"to"`
}

// The numbers of the pairs of the elements that moved (D81).
const (
	// maxPairing is the number of the largest missing elements and extra
	// elements that pairMoved compares.
	maxPairing = 300
	// sameCorrelation is the least correlation of the grey levels of two
	// elements of the same shape.
	sameCorrelation = 0.8
	// flatDeviation is the standard deviation of the grey levels of the
	// cells of an element below which the element is flat, such as a line.
	flatDeviation = 4
	// gridCells is the largest number of the cells of an element along
	// each axis, and gridPixels the smallest size of a cell.
	gridCells  = 24
	gridPixels = 2
	// pairPixels is the least number of the pixels of an element that
	// pairMoved pairs, in times the minimum number of pixels of an
	// element. A small element, such as the dot of an i, looks like many
	// others.
	pairPixels = 3
)

// pairMoved pairs each missing element of miss with an extra element of
// extra of the same size and shape, and marks the two elements moved
// (D81). It returns the pairs, as indexes of miss and of extra.
//
// Two elements have the same size when their widths and their heights
// differ by at most slack pixels plus 10 percent, and when their numbers
// of pixels differ by at most a factor of 2. A line that moved can differ
// a little in length, where other content covers its ends. They have the
// same shape when sameShape gives a correlation of sameCorrelation or more
// for the grey levels of the reference ref in the missing element and of
// ivy in the extra element. Their centers must be at least far pixels
// apart, else the element changed its size and did not move. Each missing
// element, the largest first, takes the nearest extra element of the same
// size and shape, because an element moves less often far than near. An
// element with fewer than least pixels has no pair, and an element that
// already moved has no other pair. The text of the two elements must agree
// at the shift of their centers, as moveSearch.agrees says (D86).
func pairMoved(ms *moveSearch, ref, ivy *integral, slack int, far float64, tol int) []move {
	miss, extra, least := ms.miss, ms.extra, ms.least
	near := func(a, b int) bool {
		return abs(a-b) <= slack+max(a, b)/10
	}
	var moves []move
	for i := range miss[:min(len(miss), maxPairing)] {
		m := &miss[i]
		if m.moved || m.pixels < least {
			continue
		}
		best, bestD := -1, math.Inf(1)
		for j := range extra[:min(len(extra), maxPairing)] {
			e := &extra[j]
			if e.moved || e.pixels < least || !near(m.box.Dx(), e.box.Dx()) || !near(m.box.Dy(), e.box.Dy()) ||
				2*min(m.pixels, e.pixels) < max(m.pixels, e.pixels) {
				continue
			}
			// twice the distance of the centers
			c := m.box.Min.Add(m.box.Max).Sub(e.box.Min.Add(e.box.Max))
			d := math.Hypot(float64(c.X), float64(c.Y))
			if d < 2*far || d >= bestD {
				continue
			}
			if sameShape(ref, ivy, m.box, e.box, tol) < sameCorrelation {
				continue
			}
			shift := e.box.Min.Add(e.box.Max).Sub(m.box.Min.Add(m.box.Max)).Div(2)
			if ms.agrees(*m, []int{j}, shift) {
				best, bestD = j, d
			}
		}
		if best < 0 {
			continue
		}
		m.moved, extra[best].moved = true, true
		moves = append(moves, move{miss: i, extra: []int{best}, to: extra[best].box})
	}
	return moves
}

// move is an element that moved: a missing element, the extra elements
// that hold it in ivy, and its box in ivy.
type move struct {
	miss  int
	extra []int
	to    image.Rectangle
}

// movedScores sets the scores of the elements that moved of s from moves,
// whose indexes are into miss and extra. The elements that moved count the
// larger of two areas: the area of the missing elements that moved and the
// area of the extra elements that moved, each element once. words is true
// when the two pages have text. The area outside the text is then the
// larger of the same two areas for the elements that no word covers.
func movedScores(s *PageScore, moves []move, miss, extra []fault, words bool) {
	if len(moves) > 0 && words {
		s.MovedOutsideText = 0
	}
	sums := func(fs []fault) (area, outside float64) {
		for _, f := range fs {
			if f.moved {
				area += f.area
				if !f.covered {
					outside += f.area
				}
			}
		}
		return area, outside
	}
	areaM, outM := sums(miss)
	areaE, outE := sums(extra)
	s.MovedArea, s.MovedParts = min(max(areaM, areaE), 100), len(moves)
	if s.MovedOutsideText >= 0 {
		s.MovedOutsideText = min(max(outM, outE), 100)
	}
	for _, mv := range moves[:min(len(moves), maxBoxes)] {
		s.MovedBoxes = append(s.MovedBoxes, MovedBox{From: miss[mv.miss].box, To: mv.to})
	}
}

// The numbers of the search of a shift (D86).
const (
	// maxSamples is the number of the pixels of an element that the search
	// tests.
	maxSamples = 400
	// moveMargin is the number of the pixels at 96 dots per inch that the
	// search tries past its limit. A best shift past the limit is a larger
	// move, such as a line of text onto the next line, and does not pair.
	moveMargin = 4
)

// moveSearch searches the shift of the missing elements on the maps of the
// distances, up to a small limit (D86). An element that moves by less than
// its own size leaves a missing element at its back and an extra element
// at its front, which have other shapes. So a missing element moved when
// the edges of ivy at a shift cover it: most of its pixels are within edge
// pixels of an edge of ivy at the shift. It pairs with each extra element
// near it that the edges of the references cover at the opposite shift,
// and it needs one such element at least. The text of the elements must
// agree.
type moveSearch struct {
	// miss and extra are the missing and the extra elements, and
	// missLabels and extraLabels the labels of their pixels.
	miss, extra             []fault
	missLabels, extraLabels []int32
	// w and h are the size of the page.
	w, h int
	// limit is the largest shift along each axis, in pixels, margin the
	// pixels that the search tries past the limit, edge the largest
	// distance of a covered pixel, and cover the share of the pixels of an
	// element that must be covered.
	limit  int
	margin int
	edge   float32
	cover  float64
	// least is the number of the pixels of the smallest element that moves.
	// A small element, such as the dot of an i, looks like many others.
	least int
	// text holds the words of the pages, or nil without text.
	text *moveText
}

// shifts returns the elements that moved by a shift of limit pixels or
// less along each axis, and marks them moved. di and dr are the distances
// of each pixel to the nearest edge of ivy and of the references.
func (ms *moveSearch) shifts(di, dr []float32) []move {
	extra := ms.extra[:min(len(ms.extra), maxPairing)]
	pts := make([][]image.Point, len(extra))
	var moves []move
	for i := range ms.miss[:min(len(ms.miss), maxPairing)] {
		m := &ms.miss[i]
		if m.pixels < ms.least || !slices.ContainsFunc(extra, func(e fault) bool { return ms.near(m.box, e.box) }) {
			continue
		}
		shift, ok := ms.best(samples(ms.missLabels, *m, ms.w), di)
		if !ok {
			continue
		}
		var with []int
		for j, e := range extra {
			if e.pixels < ms.least || !ms.near(m.box, e.box) {
				continue
			}
			if pts[j] == nil {
				pts[j] = samples(ms.extraLabels, e, ms.w)
			}
			if ms.covered(pts[j], dr, shift.Mul(-1)) {
				with = append(with, j)
			}
		}
		if len(with) == 0 || !ms.agrees(*m, with, shift) {
			continue
		}
		m.moved = true
		for _, j := range with {
			ms.extra[j].moved = true
		}
		slices.Sort(with)
		moves = append(moves, move{miss: i, extra: with, to: m.box.Add(shift)})
	}
	return moves
}

// near reports whether the elements of the boxes a and b can be one
// element that moved: the gap between them is at most the limit plus the
// largest side of the two boxes.
func (ms *moveSearch) near(a, b image.Rectangle) bool {
	gap := max(a.Min.X-b.Max.X, b.Min.X-a.Max.X, a.Min.Y-b.Max.Y, b.Min.Y-a.Max.Y)
	return gap <= ms.limit+max(a.Dx(), a.Dy(), b.Dx(), b.Dy())
}

// best returns the shift of limit plus margin pixels or less along each
// axis that covers the most points pts on the distances d. Of the shifts
// that cover as many points, it takes the one whose covered points are
// nearest to the edges, then the shortest one. ok is false when the shift
// covers fewer than the share cover of the points, or when it is longer
// than the limit along an axis.
func (ms *moveSearch) best(pts []image.Point, d []float32) (shift image.Point, ok bool) {
	need := int(math.Ceil(ms.cover * float64(len(pts))))
	most, least := -1, 0.0
	reach := ms.limit + ms.margin
	for dy := -reach; dy <= reach; dy++ {
		for dx := -reach; dx <= reach; dx++ {
			if dx == 0 && dy == 0 {
				continue
			}
			n, sum := ms.count(pts, d, image.Pt(dx, dy), len(pts)-need)
			if n > most || n == most && (sum < least || sum == least && dx*dx+dy*dy < shift.X*shift.X+shift.Y*shift.Y) {
				most, least, shift = n, sum, image.Pt(dx, dy)
			}
		}
	}
	return shift, len(pts) > 0 && most >= need && abs(shift.X) <= ms.limit && abs(shift.Y) <= ms.limit
}

// covered reports whether the shift covers the share cover of the points
// pts on the distances d.
func (ms *moveSearch) covered(pts []image.Point, d []float32, shift image.Point) bool {
	need := int(math.Ceil(ms.cover * float64(len(pts))))
	n, _ := ms.count(pts, d, shift, len(pts)-need)
	return len(pts) > 0 && n >= need
}

// count returns the number of the points pts that the shift covers on the
// distances d, and the sum of their distances: the point at the shift is
// within edge pixels of the edges that d measures. It stops when more than
// lose points are not covered.
func (ms *moveSearch) count(pts []image.Point, d []float32, shift image.Point, lose int) (n int, sum float64) {
	lost := 0
	for _, p := range pts {
		x, y := p.X+shift.X, p.Y+shift.Y
		if x >= 0 && x < ms.w && y >= 0 && y < ms.h && d[y*ms.w+x] <= ms.edge {
			n++
			sum += float64(d[y*ms.w+x])
			continue
		}
		if lost++; lost > lose {
			break
		}
	}
	return n, sum
}

// samples returns at most maxSamples pixels of the element f in labels, an
// image of width w, spread evenly over its pixels.
func samples(labels []int32, f fault, w int) []image.Point {
	step := max(1, (f.pixels+maxSamples-1)/maxSamples)
	out := make([]image.Point, 0, min(f.pixels, maxSamples))
	k := 0
	for y := f.box.Min.Y; y < f.box.Max.Y; y++ {
		for x := f.box.Min.X; x < f.box.Max.X; x++ {
			if labels[y*w+x] != f.label {
				continue
			}
			if k%step == 0 {
				out = append(out, image.Pt(x, y))
			}
			k++
		}
	}
	return out
}

// agrees reports whether the text of the missing element m agrees with the
// text of the extra elements with, indexes of ms.extra, at the shift: each
// word of the reference under m is a word of ivy with the same text at its
// box shifted, and each word of ivy under the extra elements is a word of
// the reference with the same text at its box shifted back. So a missing
// word stays missing (D86). The text agrees without the words of the two
// pages.
func (ms *moveSearch) agrees(m fault, with []int, shift image.Point) bool {
	t := ms.text
	if t == nil {
		return true
	}
	for _, j := range t.under(t.refBoxes, ms.missLabels, m, ms.w) {
		if !has(t.ivyKeys, t.ivyBoxes, t.refKeys[j], t.refBoxes[j].Add(shift)) {
			return false
		}
	}
	for _, k := range with {
		for _, i := range t.under(t.ivyBoxes, ms.extraLabels, ms.extra[k], ms.w) {
			if !has(t.refKeys, t.refBoxes, t.ivyKeys[i], t.ivyBoxes[i].Sub(shift)) {
				return false
			}
		}
	}
	return true
}

// moveText holds the words of the two pages, so that an element that moved
// keeps its text (D86).
type moveText struct {
	// refKeys and ivyKeys are the keys of the words of the two pages, and
	// refBoxes and ivyBoxes their boxes.
	refKeys, ivyKeys   []string
	refBoxes, ivyBoxes []image.Rectangle
	// least is the number of the pixels of an element in the box of a word
	// from which the word is under the element.
	least int
}

// newMoveText returns the words ref and ivy of the two pages, with their
// boxes in the pixels of an image of size, or nil when ref or ivy is nil,
// a page without text.
func newMoveText(ref, ivy []Word, size image.Point, least int) *moveText {
	if ref == nil || ivy == nil {
		return nil
	}
	keys := func(words []Word) []string {
		out := make([]string, len(words))
		for i, w := range words {
			out[i] = w.key()
		}
		return out
	}
	return &moveText{refKeys: keys(ref), ivyKeys: keys(ivy), refBoxes: wordBoxes(ref, size, 0), ivyBoxes: wordBoxes(ivy, size, 0), least: least}
}

// under returns the indexes of the boxes of words that hold least pixels
// or more of the element f in labels, an image of width w.
func (t *moveText) under(boxes []image.Rectangle, labels []int32, f fault, w int) []int {
	var out []int
	for i, b := range boxes {
		c := b.Intersect(f.box)
		if c.Dx()*c.Dy() < t.least {
			continue
		}
		n := 0
		for y := c.Min.Y; y < c.Max.Y && n < t.least; y++ {
			for x := c.Min.X; x < c.Max.X; x++ {
				if labels[y*w+x] == f.label {
					n++
				}
			}
		}
		if n >= t.least {
			out = append(out, i)
		}
	}
	return out
}

// has reports whether the words of the keys keys and the boxes boxes hold
// a word of the key at the box b: the two boxes overlap by half of the
// smaller one or more. A word without a key, such as punctuation, is
// always there.
func has(keys []string, boxes []image.Rectangle, key string, b image.Rectangle) bool {
	if key == "" {
		return true
	}
	for i, k := range keys {
		c := boxes[i].Intersect(b)
		if k == key && !c.Empty() && 2*c.Dx()*c.Dy() >= min(b.Dx()*b.Dy(), boxes[i].Dx()*boxes[i].Dy()) {
			return true
		}
	}
	return false
}

// sameShape returns the correlation of the grey levels of ref in the box a
// with the grey levels of ivy in the box b. Both boxes are cut into the
// same grid of cells, of gridPixels or more along each axis and at most
// gridCells by gridCells. The correlation is the Pearson correlation of
// the mean levels of the cells. Two flat elements, such as two lines, have
// a correlation of 1 when their mean levels differ by tol or less, else 0.
// A flat element and one that is not flat have a correlation of 0.
func sameShape(ref, ivy *integral, a, b image.Rectangle, tol int) float64 {
	gw := min(gridCells, max(1, min(a.Dx(), b.Dx())/gridPixels))
	gh := min(gridCells, max(1, min(a.Dy(), b.Dy())/gridPixels))
	cell := func(r image.Rectangle, i, j int) image.Rectangle {
		return image.Rect(r.Min.X+i*r.Dx()/gw, r.Min.Y+j*r.Dy()/gh, r.Min.X+(i+1)*r.Dx()/gw, r.Min.Y+(j+1)*r.Dy()/gh)
	}
	n := gw * gh
	va, vb := make([]float64, 0, n), make([]float64, 0, n)
	var ma, mb float64
	for j := range gh {
		for i := range gw {
			ca, cb := cell(a, i, j), cell(b, i, j)
			x := float64(ref.sum(ca)) / float64(max(1, ca.Dx()*ca.Dy()))
			y := float64(ivy.sum(cb)) / float64(max(1, cb.Dx()*cb.Dy()))
			va, vb = append(va, x), append(vb, y)
			ma, mb = ma+x, mb+y
		}
	}
	ma, mb = ma/float64(n), mb/float64(n)
	var sa, sb, cov float64
	for k := range va {
		da, db := va[k]-ma, vb[k]-mb
		sa, sb, cov = sa+da*da, sb+db*db, cov+da*db
	}
	fa, fb := math.Sqrt(sa/float64(n)) < flatDeviation, math.Sqrt(sb/float64(n)) < flatDeviation
	switch {
	case fa && fb:
		if math.Abs(ma-mb) <= float64(tol) {
			return 1
		}
		return 0
	case fa || fb:
		return 0
	}
	return cov / math.Sqrt(sa*sb)
}

// wordBoxes returns the boxes of words in the pixels of an image of size,
// each grown by pad pixels. It returns nil for nil words, a page without
// text.
func wordBoxes(words []Word, size image.Point, pad int) []image.Rectangle {
	if words == nil {
		return nil
	}
	out := make([]image.Rectangle, 0, len(words))
	for _, w := range words {
		r := image.Rect(int(w.Box[0]*float64(size.X))-pad, int(w.Box[1]*float64(size.Y))-pad,
			int(math.Ceil(w.Box[2]*float64(size.X)))+pad, int(math.Ceil(w.Box[3]*float64(size.Y)))+pad)
		out = append(out, r)
	}
	return out
}

// compareImages sets the scores of s from the page of ivy and the pages of
// the references refs that count, all of the same size.
func compareImages(s *PageScore, ivy *image.RGBA, refs []*image.RGBA, in pageImages, th Thresholds) {
	scale := in.scale
	if scale <= 0 {
		scale = 1
	}
	w, h := ivy.Rect.Dx(), ivy.Rect.Dy()
	n := w * h
	tol := th.Tolerance
	capD := float32(th.Cap * scale)
	far := float32(th.Far * scale)
	join := max(1, int(math.Round(float64(th.Join)*scale)))
	minPixels := max(1, int(math.Round(float64(th.MinPixels)*scale)))
	minArea := int(math.Round(float64(th.MinArea) * scale * scale))

	gi := greyOf(ivy)
	gr := make([]grey, len(refs))
	for i, r := range refs {
		gr[i] = greyOf(r)
	}
	// the band of the references, and the band of ivy
	refMin := slices.Clone(gr[0].pix)
	refMax := slices.Clone(gr[0].pix)
	for _, g := range gr[1:] {
		for i, v := range g.pix {
			refMin[i] = min(refMin[i], v)
			refMax[i] = max(refMax[i], v)
		}
	}
	refLo, refHi := filter3(refMin, w, h, true), filter3(refMax, w, h, false)
	ivyLo, ivyHi := filter3(gi.pix, w, h, true), filter3(gi.pix, w, h, false)
	// An edge is out of the band of the other image when the 3 by 3 box
	// around it holds a pixel darker, or lighter, than any pixel of that
	// box in the other image. The box holds the pixels of a line of one
	// pixel, whose edges are the pixels next to it. Each reference must
	// have such a pixel: allLo is the darkest pixel of the box where each
	// reference is dark, and allHi the lightest where each is light.
	allLo, allHi := filter3(refMax, w, h, true), filter3(refMin, w, h, false)
	outIvy := func(i int) bool {
		return int(ivyLo[i]) < int(refLo[i])-tol || int(ivyHi[i]) > int(refHi[i])+tol
	}
	outRefs := func(i int) bool {
		return int(allLo[i]) < int(ivyLo[i])-tol || int(allHi[i]) > int(ivyHi[i])+tol
	}
	var band int64
	for i, v := range gi.pix {
		band += int64(max(0, int(refLo[i])-tol-int(v), int(v)-int(refHi[i])-tol))
	}
	s.Band = float64(band) / float64(n)

	// the edges: an edge of the references counts as missing when each
	// reference that counts has it, within one pixel
	ei := edges(gi, th.Edge)
	refAny := make([]bool, n)
	refAll := make([]bool, n)
	for i := range refAll {
		refAll[i] = true
	}
	for _, g := range gr {
		e := edges(g, th.Edge)
		near := grow(e, w, h)
		for i := range e {
			refAny[i] = refAny[i] || e[i]
			refAll[i] = refAll[i] && near[i]
		}
	}
	for i := range refAll {
		refAll[i] = refAll[i] && refAny[i]
	}
	di := distances(ei, w, h)
	dr := distances(refAny, w, h)

	missing := make([]bool, n)
	extra := make([]bool, n)
	var sumM, sumE float64
	var cntM, cntE int
	for i := range n {
		if refAll[i] {
			cntM++
			if outRefs(i) {
				d := min(di[i], capD)
				sumM += float64(d)
				missing[i] = d >= far
			}
		}
		if ei[i] {
			cntE++
			if outIvy(i) {
				d := min(dr[i], capD)
				sumE += float64(d)
				extra[i] = d >= far
			}
		}
	}
	size := image.Pt(w, h)
	pad := join
	refWords, ivyWords := wordBoxes(in.refWords, size, pad), wordBoxes(in.ivyWords, size, pad)
	miss, missLabels := faultElements(missing, newIntegral(w, h, outRefs), w, h, refWords, minPixels, minArea, join)
	more, moreLabels := faultElements(extra, newIntegral(w, h, outIvy), w, h, ivyWords, minPixels, minArea, join)

	// An element that moved leaves a missing element and an extra element.
	// The search of a small shift pairs them first (D86), and the match of
	// the shapes then pairs the elements that moved farther (D81). The
	// edges of an element that moved do not count as far.
	ms := &moveSearch{
		miss: miss, extra: more, missLabels: missLabels, extraLabels: moreLabels,
		w: w, h: h, limit: max(1, int(math.Round(th.MoveLimit*scale))), margin: int(math.Round(moveMargin * scale)),
		edge: float32(th.MoveEdge * scale), cover: th.MoveCover, least: pairPixels * minPixels,
		text: newMoveText(in.refText, in.ivyText, size, minPixels),
	}
	moves := ms.shifts(di, dr)
	slack := max(1, int(math.Round(3*scale)))
	moves = append(moves, pairMoved(ms, greyIntegral(grey{w: w, h: h, pix: refMin}), greyIntegral(gi), slack, float64(far), tol)...)
	movedScores(s, moves, miss, more, refWords != nil && ivyWords != nil)
	for _, f := range miss {
		if f.moved {
			sumM -= labelDistance(missLabels, f, di, capD, w)
		}
	}
	for _, f := range more {
		if f.moved {
			sumE -= labelDistance(moreLabels, f, dr, capD, w)
		}
	}
	if cntM > 0 {
		s.MissingDistance = max(0, sumM) / float64(cntM) / scale
	}
	if cntE > 0 {
		s.ExtraDistance = max(0, sumE) / float64(cntE) / scale
	}
	s.MissingArea, s.MissingParts, s.MissingOutsideText, s.MissingBoxes = faultArea(miss, refWords != nil)
	s.ExtraArea, s.ExtraParts, s.ExtraOutsideText, s.ExtraBoxes = faultArea(more, ivyWords != nil)
	style(s, ivy, refs, gi, gr, di, dr, tol, float32(2*scale))
}

// style sets the style scores of s: the difference of the colors of ivy
// from the band of the colors of the references, where ivy or a reference
// fills the page, without the pixels within edge pixels of an edge and
// without the boxes of the faults. A fill without edges, such as the color
// of a page, has no edge to miss, so a missing fill is a fault of style.
func style(s *PageScore, ivy *image.RGBA, refs []*image.RGBA, gi grey, gr []grey, di, dr []float32, tol int, edge float32) {
	w, h := gi.w, gi.h
	skip := make([]bool, w*h)
	boxes := slices.Concat(s.MissingBoxes, s.ExtraBoxes)
	for _, m := range s.MovedBoxes {
		boxes = append(boxes, m.From, m.To)
	}
	for _, b := range boxes {
		b = b.Intersect(image.Rect(0, 0, w, h))
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				skip[y*w+x] = true
			}
		}
	}
	paper := 255 - tol
	var sum float64
	var filledN, differ int
	for y := range h {
		for x := range w {
			i := y*w + x
			if skip[i] || di[i] <= edge || dr[i] <= edge {
				continue
			}
			filled := int(gi.pix[i]) < paper
			for _, g := range gr {
				filled = filled || int(g.pix[i]) < paper
			}
			if !filled {
				continue
			}
			filledN++
			p := ivy.Pix[y*ivy.Stride+4*x:]
			d := 0
			for c := range 3 {
				lo, hi := 255, 0
				for _, r := range refs {
					v := int(r.Pix[y*r.Stride+4*x+c])
					lo, hi = min(lo, v), max(hi, v)
				}
				v := int(p[c])
				d = max(d, lo-tol-v, v-hi-tol)
			}
			if d > 0 {
				sum += float64(d)
				differ++
			}
		}
	}
	page := float64(w) * float64(h)
	// a fill smaller than half a percent of the page has no style
	if filledN == 0 || float64(filledN) < page/200 {
		return
	}
	s.Style = sum / float64(filledN)
	s.StyleArea = float64(differ) / page * 100
}

// integral is the table of the sums of the values of the pixels of an
// image, so that the sum of a box takes four reads.
type integral struct {
	w, h int
	sums []int64
}

// newIntegral returns the table of an image of w by h whose pixel i is 1
// when set returns true for it, else 0.
func newIntegral(w, h int, set func(i int) bool) *integral {
	return integralOf(w, h, func(i int) int64 {
		if set(i) {
			return 1
		}
		return 0
	})
}

// greyIntegral returns the table of the grey levels of g.
func greyIntegral(g grey) *integral {
	return integralOf(g.w, g.h, func(i int) int64 { return int64(g.pix[i]) })
}

// integralOf returns the table of an image of w by h whose pixel i has
// the value value(i).
func integralOf(w, h int, value func(i int) int64) *integral {
	t := &integral{w: w, h: h, sums: make([]int64, (w+1)*(h+1))}
	for y := range h {
		var row int64
		for x := range w {
			row += value(y*w + x)
			t.sums[(y+1)*(w+1)+x+1] = t.sums[y*(w+1)+x+1] + row
		}
	}
	return t
}

// sum returns the sum of the values of the pixels of the box b.
func (t *integral) sum(b image.Rectangle) int64 {
	b = b.Intersect(image.Rect(0, 0, t.w, t.h))
	if b.Empty() {
		return 0
	}
	at := func(x, y int) int64 { return t.sums[y*(t.w+1)+x] }
	return at(b.Max.X, b.Max.Y) - at(b.Min.X, b.Max.Y) - at(b.Max.X, b.Min.Y) + at(b.Min.X, b.Min.Y)
}

// labelDistance returns the sum of the distances d, each capped at capD,
// of the pixels of the element f in labels, an image of width w.
func labelDistance(labels []int32, f fault, d []float32, capD float32, w int) float64 {
	var sum float64
	for y := f.box.Min.Y; y < f.box.Max.Y; y++ {
		for x := f.box.Min.X; x < f.box.Max.X; x++ {
			if i := y*w + x; labels[i] == f.label {
				sum += float64(min(d[i], capD))
			}
		}
	}
	return sum
}
