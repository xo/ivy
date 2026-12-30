package docx

import (
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/xo/okage/roxmltree"

	"github.com/xo/ivy/internal/ooxml"
)

// props holds the properties of a level of formatting, such as a style or
// the direct formatting of a run, by name. A level above another one
// replaces each property that it sets. The names are those of
// WordprocessingML, with a dot before the name of an attribute, such as
// "ind.left" for the attribute left of w:ind.
type props map[string]string

// over returns the properties of p with the properties of top over them. It
// changes neither map.
func (p props) over(top props) props {
	out := make(props, len(p)+len(top))
	maps.Copy(out, p)
	for k, v := range top {
		switch k {
		// The indent of the first line and the hanging indent exclude each
		// other.
		case "ind.firstLine":
			delete(out, "ind.hanging")
		case "ind.hanging":
			delete(out, "ind.firstLine")
		}
		out[k] = v
	}
	return out
}

// on reports whether the property name is on: a toggle property, such as
// w:b, without the value false.
func (p props) on(name string) bool {
	v, ok := p[name]
	return ok && v != "0" && v != "false" && v != "off"
}

// num returns the number of the property name, or def.
func (p props) num(name string, def float64) float64 {
	v, ok := p[name]
	if !ok {
		return def
	}
	return number(v, def)
}

// number parses a number of WordprocessingML, or returns def. A number can
// carry a unit, such as "12pt", in the strict form of ECMA-376.
func number(s string, def float64) float64 {
	s = strings.TrimSpace(s)
	scale := 1.0
	for _, u := range [...]struct {
		suffix string
		scale  float64
	}{{"pt", 20}, {"in", 1440}, {"cm", 1440 / 2.54}, {"mm", 144 / 2.54}, {"pc", 240}, {"pi", 240}, {"%", 1}} {
		if rest, ok := strings.CutSuffix(s, u.suffix); ok {
			s, scale = rest, u.scale
			break
		}
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f != f {
		return def
	}
	return f * scale
}

// toggles are the properties of a run that are on or off.
var toggles = map[string]bool{
	"b": true, "i": true, "caps": true, "smallCaps": true, "strike": true,
	"dstrike": true, "vanish": true, "specVanish": true, "outline": true,
	"emboss": true, "imprint": true, "shadow": true,
	"bCs": true, "iCs": true, "rtl": true, "cs": true,
}

// parseRPr reads the properties of a w:rPr element.
func parseRPr(n roxmltree.Node) props {
	p := props{}
	for c := range n.Children() {
		if !c.IsElement() {
			continue
		}
		name := c.TagName().Name()
		switch {
		case toggles[name]:
			v := ooxml.Attr(c, "val")
			if v == "" {
				v = "1"
			}
			p[name] = v
		case name == "rFonts":
			fonts(p, c)
		case name == "lang":
			if v := ooxml.Attr(c, "val"); v != "" {
				p["lang"] = v
			}
			if v := ooxml.Attr(c, "eastAsia"); v != "" {
				p["lang.ea"] = v
			}
			if v := ooxml.Attr(c, "bidi"); v != "" {
				p["lang.bidi"] = v
			}
		case name == "sz" || name == "szCs" || name == "u" || name == "highlight" || name == "vertAlign" ||
			name == "spacing" || name == "position" || name == "rStyle" || name == "kern":
			p[name] = ooxml.Attr(c, "val")
		case name == "color":
			p["color"] = ooxml.Attr(c, "val")
			if t := ooxml.Attr(c, "themeColor"); t != "" {
				p["color.theme"] = t
			}
		case name == "shd":
			if fill := shading(c); fill != "" {
				p["shd"] = fill
			}
		case name == "bdr":
			if v := borderOf(c); v != "" {
				p["bdr"] = v
			}
		case name == "textOutline":
			p["textOutline"] = textOutline(c)
		case name == "textFill":
			if v := textFill(c); v != "" {
				p["textFill"] = v
			}
		case name == "ligatures":
			p["ligatures"] = ooxml.Attr(c, "val")
		case name == "cntxtAlts":
			v := ooxml.Attr(c, "val")
			if v == "" {
				v = "1"
			}
			p["cntxtAlts"] = v
		}
	}
	return p
}

// textOutline returns the line of the glyphs of a run, from w14:textOutline
// of Word 2010: its width in EMUs and the hex or the theme color of its
// solid fill, such as "9525 FF0000" or "9525 theme:accent1", or "none" for
// a line of w14:noFill or without a fill. A gradient takes its first color
// (D82).
func textOutline(n roxmltree.Node) string {
	w := number(ooxml.Attr(n, "w"), 0)
	if !(w >= 0) || w > 12700*100 {
		w = 0
	}
	for e := range n.Children() {
		if !e.IsElement() {
			continue
		}
		switch e.TagName().Name() {
		case "solidFill", "gradFill":
			for d := range e.Descendants() {
				if !d.IsElement() {
					continue
				}
				switch d.TagName().Name() {
				case "srgbClr":
					return strconv.FormatFloat(w, 'f', -1, 64) + " " + ooxml.Attr(d, "val")
				case "schemeClr":
					return strconv.FormatFloat(w, 'f', -1, 64) + " theme:" + ooxml.Attr(d, "val")
				}
			}
			return "none"
		case "noFill":
			return "none"
		}
	}
	return "none"
}

// textFill returns the color of the glyphs of a run, from w14:textFill of
// Word 2010, as the XML of a color element of DrawingML without its
// namespace, such as `<schemeClr val="accent6"><tint val="90000"/></schemeClr>`,
// or "" for no color. A gradient takes the color of its stop nearest to its
// middle, as most of the glyphs show it: the orange of the titles of
// libreoffice/docx/tdf164905.docx, which fade to a dark top.
func textFill(n roxmltree.Node) string {
	for e := range n.Children() {
		if !e.IsElement() {
			continue
		}
		switch e.TagName().Name() {
		case "solidFill":
			return colorXML(e)
		case "gradFill":
			best, dist := "", math.Inf(1)
			for gs := range e.Descendants() {
				if !gs.IsElement() || gs.TagName().Name() != "gs" {
					continue
				}
				d := math.Abs(number(ooxml.Attr(gs, "pos"), 0) - 50000)
				if v := colorXML(gs); v != "" && d < dist {
					best, dist = v, d
				}
			}
			return best
		}
	}
	return ""
}

// maxColorTransforms is the number of the transforms of a color of
// w14:textFill that the conversion reads.
const maxColorTransforms = 16

// colorXML returns the first color element of DrawingML in n, such as
// w14:schemeClr, with the attributes val of its transforms, as XML without
// a namespace, or "".
func colorXML(n roxmltree.Node) string {
	for e := range n.Children() {
		if !e.IsElement() {
			continue
		}
		switch name := e.TagName().Name(); name {
		case "srgbClr", "schemeClr", "prstClr":
			var b strings.Builder
			b.WriteString("<" + name + ` val="` + xmlName(ooxml.Attr(e, "val")) + `">`)
			n := 0
			for t := range e.Children() {
				if t.IsElement() && n < maxColorTransforms {
					n++
					b.WriteString("<" + xmlName(t.TagName().Name()) + ` val="` + xmlName(ooxml.Attr(t, "val")) + `"/>`)
				}
			}
			b.WriteString("</" + name + ">")
			return b.String()
		}
	}
	return ""
}

// xmlName returns s with only its ASCII letters, digits and hyphens, and
// at most 32 bytes, so that it is safe as a value of XML. A name that it
// makes invalid makes the color invalid.
func xmlName(s string) string {
	s = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' {
			return r
		}
		return -1
	}, s)
	return s[:min(len(s), 32)]
}

// fonts reads the fonts of w:rFonts into p: "font" for the Latin text,
// "font.ea" for the East Asian text and "font.cs" for the text of complex
// script. A font of the theme comes before a
// font that the element names, and the font of ASCII before the font of
// the other Latin text.
func fonts(p props, n roxmltree.Node) {
	for key, attrs := range map[string][]string{
		"font":    {"asciiTheme", "ascii", "hAnsiTheme", "hAnsi"},
		"font.ea": {"eastAsiaTheme", "eastAsia"},
		"font.cs": {"cstheme", "cs"},
	} {
		for _, a := range attrs {
			v := ooxml.Attr(n, a)
			if v == "" {
				continue
			}
			if strings.HasSuffix(a, "Theme") {
				v = "theme:" + v
			}
			p[key] = v
			break
		}
	}
}

// shading returns the color of a w:shd element: its fill, or its color for
// a solid pattern. It returns "" for no shading.
func shading(n roxmltree.Node) string {
	fill := ooxml.Attr(n, "fill")
	if ooxml.Attr(n, "val") == "solid" {
		fill = ooxml.Attr(n, "color")
	}
	if fill == "" || fill == "auto" {
		if ooxml.Attr(n, "val") == "nil" {
			return "none"
		}
		return ""
	}
	return fill
}

// parsePPr reads the properties of a w:pPr element.
func parsePPr(n roxmltree.Node) props {
	p := props{}
	for c := range n.Children() {
		if !c.IsElement() {
			continue
		}
		name := c.TagName().Name()
		switch name {
		case "jc", "pStyle", "outlineLvl":
			p[name] = ooxml.Attr(c, "val")
		case "keepNext", "keepLines", "pageBreakBefore", "contextualSpacing", "widowControl", "suppressAutoHyphens", "snapToGrid",
			"autoSpaceDE", "autoSpaceDN", "suppressLineNumbers", "bidi":
			v := ooxml.Attr(c, "val")
			if v == "" {
				v = "1"
			}
			p[name] = v
		case "ind":
			for _, a := range [...][2]string{
				{"left", "left"}, {"start", "left"}, {"right", "right"}, {"end", "right"},
				{"firstLine", "firstLine"}, {"hanging", "hanging"},
			} {
				if v := ooxml.Attr(c, a[0]); v != "" {
					switch a[1] {
					case "firstLine":
						delete(p, "ind.hanging")
					case "hanging":
						delete(p, "ind.firstLine")
					}
					p["ind."+a[1]] = v
				}
			}
		case "spacing":
			for _, a := range [...]string{"before", "after", "line", "lineRule", "beforeAutospacing", "afterAutospacing"} {
				if v := ooxml.Attr(c, a); v != "" {
					p["spacing."+a] = v
				}
			}
		case "pBdr":
			borders(p, "bdr.", c)
		case "tabs":
			// A tab stop is the key "tab." and its position, so that the
			// stops of a style and of a paragraph merge by position, and
			// "clear" removes a stop of the style (ECMA-376 Part 1,
			// 17.3.1.37 and 17.3.1.38).
			for e := range c.Children() {
				if e.IsElement() && e.TagName().Name() == "tab" {
					if pos, err := strconv.Atoi(ooxml.Attr(e, "pos")); err == nil {
						p["tab."+strconv.Itoa(pos)] = ooxml.Attr(e, "val") + " " + ooxml.Attr(e, "leader")
					}
				}
			}
		case "shd":
			if fill := shading(c); fill != "" {
				p["shd"] = fill
			}
		case "numPr":
			for e := range c.Children() {
				if !e.IsElement() {
					continue
				}
				switch e.TagName().Name() {
				case "numId":
					p["numId"] = ooxml.Attr(e, "val")
				case "ilvl":
					p["ilvl"] = ooxml.Attr(e, "val")
				}
			}
		}
	}
	return p
}

// borders reads the borders of an element such as w:pBdr or w:tblBorders
// into p, as "val sz color space" under the prefix and the side. w:start
// and w:end are the left and the right side.
func borders(p props, prefix string, n roxmltree.Node) {
	for c := range n.Children() {
		if !c.IsElement() {
			continue
		}
		side := c.TagName().Name()
		switch side {
		case "start":
			side = "left"
		case "end":
			side = "right"
		}
		if v := borderOf(c); v != "" {
			p[prefix+side] = v
		}
	}
}

// borderOf returns a border element, such as w:top or w:bdr, as "val sz
// color space", or "" for an element without w:val.
func borderOf(n roxmltree.Node) string {
	val := ooxml.Attr(n, "val")
	if val == "" {
		return ""
	}
	color := ooxml.Attr(n, "color")
	if color == "" {
		color = "auto"
	}
	sz := ooxml.Attr(n, "sz")
	if sz == "" {
		sz = "4"
	}
	space := ooxml.Attr(n, "space")
	if space == "" {
		space = "0"
	}
	return val + " " + sz + " " + color + " " + space
}

// parseTblPr reads the properties of a w:tblPr element.
func parseTblPr(n roxmltree.Node) props {
	p := props{}
	for c := range n.Children() {
		if !c.IsElement() {
			continue
		}
		switch name := c.TagName().Name(); name {
		case "tblStyle", "jc", "tblStyleRowBandSize", "tblStyleColBandSize":
			p[name] = ooxml.Attr(c, "val")
		case "tblLayout":
			p[name] = ooxml.Attr(c, "type")
		case "tblW", "tblInd":
			p[name] = ooxml.Attr(c, "w")
			p[name+".type"] = ooxml.Attr(c, "type")
		case "tblBorders":
			borders(p, "tbl.", c)
		case "tblCellMar":
			margins(p, "mar.", c)
		case "shd":
			if fill := shading(c); fill != "" {
				p["shd"] = fill
			}
		case "tblLook":
			look(p, c)
		case "bidiVisual":
			v := ooxml.Attr(c, "val")
			if v == "" {
				v = "1"
			}
			p[name] = v
		}
	}
	return p
}

// margins reads the margins of an element such as w:tblCellMar into p,
// under the prefix and the side, in twips.
func margins(p props, prefix string, n roxmltree.Node) {
	for c := range n.Children() {
		if !c.IsElement() {
			continue
		}
		side := c.TagName().Name()
		switch side {
		case "start":
			side = "left"
		case "end":
			side = "right"
		}
		if t := ooxml.Attr(c, "type"); t == "dxa" || t == "" {
			p[prefix+side] = ooxml.Attr(c, "w")
		}
	}
}

// look reads w:tblLook, which tells the parts of a table style that apply,
// as attributes or as a number of flags.
func look(p props, n roxmltree.Node) {
	flags := map[string]uint64{
		"firstRow": 0x20, "lastRow": 0x40, "firstColumn": 0x80, "lastColumn": 0x100,
		"noHBand": 0x200, "noVBand": 0x400,
	}
	val, _ := strconv.ParseUint(ooxml.Attr(n, "val"), 16, 32)
	for name, flag := range flags {
		v := ooxml.Attr(n, name)
		switch {
		case v != "":
			p["look."+name] = v
		case val&flag != 0:
			p["look."+name] = "1"
		default:
			p["look."+name] = "0"
		}
	}
}

// parseTcPr reads the properties of a w:tcPr element, or of the w:tcPr of
// a conditional part of a table style.
func parseTcPr(n roxmltree.Node) props {
	p := props{}
	for c := range n.Children() {
		if !c.IsElement() {
			continue
		}
		switch name := c.TagName().Name(); name {
		case "gridSpan", "vAlign", "textDirection":
			p[name] = ooxml.Attr(c, "val")
		case "vMerge":
			v := ooxml.Attr(c, "val")
			if v == "" {
				v = "continue"
			}
			p["vMerge"] = v
		case "hMerge":
			v := ooxml.Attr(c, "val")
			if v == "" {
				v = "continue"
			}
			p["hMerge"] = v
		case "tcW":
			p["tcW"] = ooxml.Attr(c, "w")
			p["tcW.type"] = ooxml.Attr(c, "type")
		case "tcBorders":
			borders(p, "tc.", c)
		case "tcMar":
			margins(p, "mar.", c)
		case "shd":
			if fill := shading(c); fill != "" {
				p["shd"] = fill
			}
		case "noWrap":
			p["noWrap"] = "1"
		}
	}
	return p
}

// style is a style of styles.xml.
type style struct {
	id, typ, basedOn string
	ppr, rpr         props
	// tbl and tc are the properties of a table style for the table and for
	// its cells.
	tbl, tc props
	// conds holds the conditional parts of a table style, by type, such as
	// firstRow.
	conds map[string]*condition
}

// condition is a conditional part of a table style, w:tblStylePr.
type condition struct {
	ppr, rpr, tc props
}

// styles holds the styles of a document, with their inheritance resolved.
type styles struct {
	byID map[string]*style
	// pDefault, rDefault are the properties of w:docDefaults.
	pDefault, rDefault props
	// defaults are the ids of the default style of each type.
	defaults map[string]string
	// resolved holds the styles whose inheritance is resolved.
	resolved map[string]*style
	maxDepth int
}

// defaultNames are the names of the built-in default styles of Word, by
// type.
var defaultNames = map[string]string{
	"paragraph": "Normal", "table": "Normal Table", "character": "Default Paragraph Font", "numbering": "No List",
}

// parseStyles reads styles.xml. A nil document gives no style, and the
// defaults of a document without styles.xml in Word 2024: Aptos at 12
// points, 8 points after a paragraph and lines of 1.16 (278/240), as the
// c190 probe of round 32 shows.
func parseStyles(doc *roxmltree.Document, maxDepth int) *styles {
	s := &styles{
		byID:     map[string]*style{},
		pDefault: props{},
		rDefault: props{},
		defaults: map[string]string{},
		resolved: map[string]*style{},
		maxDepth: maxDepth,
	}
	if doc == nil {
		s.rDefault = props{"font": "Aptos", "sz": "24", "szCs": "24"}
		s.pDefault = props{"spacing.after": "160", "spacing.line": "278", "spacing.lineRule": "auto"}
		return s
	}
	// builtin holds the ids of the styles of the names of defaultNames.
	builtin := map[string]string{}
	for n := range doc.RootElement().Children() {
		if !n.IsElement() {
			continue
		}
		switch n.TagName().Name() {
		case "docDefaults":
			for c := range n.Descendants() {
				if !c.IsElement() {
					continue
				}
				switch c.TagName().Name() {
				case "rPr":
					s.rDefault = parseRPr(c)
				case "pPr":
					s.pDefault = parsePPr(c)
				}
			}
		case "style":
			st := parseStyle(n)
			if st.id == "" {
				continue
			}
			if _, ok := s.byID[st.id]; !ok {
				s.byID[st.id] = st
			}
			if name, ok := child(n, "name"); ok && builtin[st.typ] == "" {
				if strings.EqualFold(ooxml.Attr(name, "val"), defaultNames[st.typ]) {
					builtin[st.typ] = st.id
				}
			}
			if v := ooxml.Attr(n, "default"); v == "1" || v == "true" {
				if _, ok := s.defaults[st.typ]; !ok {
					s.defaults[st.typ] = st.id
				}
			}
		}
	}
	// Without a default style of a type, Word takes the style of the
	// built-in name, such as Normal, as the default
	// (libreoffice/docx/no-default.docx). A table style named Normal
	// Table that is not the default does not give its cell margins to
	// a table without a style, as the c183 probe of round 31 shows.
	for typ, id := range builtin {
		if s.defaults[typ] == "" && typ != "table" {
			s.defaults[typ] = id
		}
	}
	return s
}

// parseStyle reads a w:style element.
func parseStyle(n roxmltree.Node) *style {
	st := &style{
		id:  ooxml.Attr(n, "styleId"),
		typ: ooxml.Attr(n, "type"),
		ppr: props{}, rpr: props{}, tbl: props{}, tc: props{},
	}
	if st.typ == "" {
		st.typ = "paragraph"
	}
	for c := range n.Children() {
		if !c.IsElement() {
			continue
		}
		switch c.TagName().Name() {
		case "name":
			// Word gives a style without an id the id of its name without
			// the spaces, which a paragraph can name.
			if st.id == "" {
				st.id = strings.ReplaceAll(ooxml.Attr(c, "val"), " ", "")
			}
		case "basedOn":
			st.basedOn = ooxml.Attr(c, "val")
		case "pPr":
			st.ppr = parsePPr(c)
		case "rPr":
			st.rpr = parseRPr(c)
		case "tblPr":
			st.tbl = parseTblPr(c)
		case "tcPr":
			st.tc = parseTcPr(c)
		case "tblStylePr":
			if st.conds == nil {
				st.conds = map[string]*condition{}
			}
			cond := &condition{ppr: props{}, rpr: props{}, tc: props{}}
			for e := range c.Children() {
				if !e.IsElement() {
					continue
				}
				switch e.TagName().Name() {
				case "pPr":
					cond.ppr = parsePPr(e)
				case "rPr":
					cond.rpr = parseRPr(e)
				case "tcPr":
					cond.tc = parseTcPr(e)
				case "tblPr":
					// The borders of a conditional part apply to its cells.
					for k, v := range parseTblPr(e) {
						if side, ok := strings.CutPrefix(k, "tbl."); ok {
							cond.tc["tc."+side] = v
						}
					}
				}
			}
			st.conds[ooxml.Attr(c, "type")] = cond
		}
	}
	return st
}

// get returns the style id with its inheritance resolved, or nil. A style
// of another type than typ is not used. An empty id is the default style of
// the type.
func (s *styles) get(id, typ string) *style {
	if id == "" {
		id = s.defaults[typ]
	}
	st := s.resolve(id, 0)
	if st == nil || st.typ != typ {
		if id != s.defaults[typ] && s.defaults[typ] != "" {
			return s.resolve(s.defaults[typ], 0)
		}
		return nil
	}
	return st
}

// numberingIndent returns the indent that the paragraph style id and the
// styles that it is based on set, up to the style that sets its numbering.
// In Word, the indent of such a style comes before the indent of the level
// of its numbering, and the indent of a style below it comes after it
// (libreoffice/docx/tdf164905.docx). It returns nil when the style chain
// sets no numbering.
func (s *styles) numberingIndent(id string) props {
	if id == "" {
		id = s.defaults["paragraph"]
	}
	var chain []*style
	for range s.maxDepth + 1 {
		st, ok := s.byID[id]
		if !ok || st.typ != "paragraph" || slices.Contains(chain, st) {
			return nil
		}
		chain = append(chain, st)
		if _, ok := st.ppr["numId"]; ok {
			out := props{}
			for i := len(chain) - 1; i >= 0; i-- {
				for _, k := range [...]string{"ind.left", "ind.right", "ind.firstLine", "ind.hanging"} {
					if v, ok := chain[i].ppr[k]; ok {
						out = out.over(props{k: v})
					}
				}
			}
			return out
		}
		id = st.basedOn
	}
	return nil
}

// resolve returns the style id with the properties of the styles it is
// based on under its own. It stops at a loop or past the limit of depth.
func (s *styles) resolve(id string, depth int) *style {
	if st, ok := s.resolved[id]; ok {
		return st
	}
	st, ok := s.byID[id]
	if !ok {
		return nil
	}
	// A loop of basedOn resolves to the style without its base.
	s.resolved[id] = st
	if st.basedOn == "" || st.basedOn == id || depth >= s.maxDepth {
		return st
	}
	base := s.resolve(st.basedOn, depth+1)
	if base == nil || base == st {
		return st
	}
	out := &style{
		id: st.id, typ: st.typ, basedOn: st.basedOn,
		ppr: base.ppr.over(st.ppr),
		rpr: base.rpr.over(st.rpr),
		tbl: base.tbl.over(st.tbl),
		tc:  base.tc.over(st.tc),
	}
	if len(base.conds) > 0 || len(st.conds) > 0 {
		out.conds = map[string]*condition{}
		maps.Copy(out.conds, base.conds)
		for k, c := range st.conds {
			if b, ok := base.conds[k]; ok {
				c = &condition{ppr: b.ppr.over(c.ppr), rpr: b.rpr.over(c.rpr), tc: b.tc.over(c.tc)}
			}
			out.conds[k] = c
		}
	}
	s.resolved[id] = out
	return out
}
