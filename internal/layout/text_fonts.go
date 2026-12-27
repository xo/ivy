// Copyright (c) 2011-2021, Simon Sapin and contributors.
//
// Use of this source code is governed by the BSD-3-Clause license that can be
// found in the LICENSE file.

// This file ports weasyprint/text/fonts.py: the fonts of a document, with
// the fonts of the @font-face rules of its style sheets.
//
// Port: upstream keeps the fonts in Fontconfig and Pango. The port keeps
// them in a FontDatabase of okage, which selects a face for a list of
// families, a weight, a style and a stretch, and resolves the generic
// families (okage D46). The fallback for a character that the fonts of the
// style do not draw is the fallback selector of okage (okage D39). The
// database parses each font once with go-text, and gives the faces for the
// shaping and the metrics, and the character maps (okage D57). The other
// differences are marked with Port: in the code.

package layout

import (
	"bytes"
	"crypto/md5"
	"fmt"
	"image/color"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"unicode"

	"github.com/xo/okage/svg"
	"github.com/xo/okage/tinycss2"
	"github.com/xo/okage/typesetting/font"
	ot "github.com/xo/okage/typesetting/font/opentype"
	"github.com/xo/okage/typesetting/language"
	"github.com/xo/okage/typesetting/segmenter"
	"github.com/xo/okage/typesetting/shaping"
	"github.com/xo/okage/webfont"

	"github.com/xo/ivy"
	ivyfont "github.com/xo/ivy/internal/font"
	"github.com/xo/ivy/internal/fontdb"
)

// FontConfiguration is FontConfiguration in weasyprint/text/fonts.py: the
// fonts of a document. It holds the fonts that the program gives, such as
// the fonts of the system, and the fonts of the @font-face rules of the
// style sheets of the document.
//
// A FontConfiguration is both the FontConfig and the TextMetrics of the
// cascade: give it to ComputedStylesOptions as both, so that the @font-face
// rules load their fonts into it, and the units of the fonts measure them.
//
// It is not safe for concurrent use, as the styles that use it are not.
// Several books can share one configuration, such as the text bodies of a
// slide (D54). These books lock mu for each access to the configuration.
//
// Port: upstream has no mu and no prog. It lays out one document at a time,
// and makes no configuration from another one.
type FontConfiguration struct {
	// mu is the lock of the books that use the configuration. A book holds
	// it while it lays out or draws its pages.
	mu sync.Mutex
	// prog is the database of the program, which db copies. A book makes
	// the configurations of its goroutines from it (D48).
	prog *svg.FontDatabase
	// db holds the faces. It is a copy of the database of the program, so
	// that the fonts of a document do not go into the database of another
	// one.
	db     *svg.FontDatabase
	limits ivy.Limits
	log    *logger
	// first is the number of the faces at the start of db that come before
	// the other faces of the program, and base is the number of the faces
	// of the program. The faces from base on are the faces of the @font-face
	// rules.
	first, base int

	// rules holds the @font-face rules that are loaded, by the key of their
	// descriptors. It is the folder of the fonts of upstream, whose files
	// are named by the digest of the descriptors.
	rules map[string]bool
	// fontData counts the bytes of the fonts that the rules loaded.
	fontData int64
	// faceRules holds the unicode-range and the features of the faces that
	// an @font-face rule loaded.
	faceRules map[svg.FontKey]*faceRule
	// loaded holds the key of each @font-face rule that loaded faces, and
	// the number of its faces, in the order of the loads. The galley
	// compares the faces of two configurations with it (D57).
	loaded []string
	// faces holds the faces of go-text, by font and variations. A face is
	// not safe for concurrent use, so the configuration keeps its own faces
	// of the fonts that the database parses.
	faces map[faceKey]*font.Face
	// colorFonts tells for each font whether it has the table COLR or the
	// table SVG, which hold color glyphs.
	colorFonts map[svg.FontKey]bool
	// winRatios holds for each font the share of its Windows ascent in its
	// Windows ascent and descent, or 0, for -ivy-line-baseline (D71).
	winRatios map[svg.FontKey]float64
	// colorGlyphs holds the color glyphs that the drawing drew, and nil for
	// a glyph that has none, by colorGlyphKey. It holds at most
	// maxColorGlyphs glyphs.
	colorGlyphs map[colorGlyphKey]*svg.Tree
	// chains holds the faces of the families of a style, by the key of the
	// font of the style.
	chains map[string][]svg.FontKey
	// widthScales holds the scale of the width of each face of a chain
	// that a family draws at a share of its width, such as Liberation Sans
	// for Arial Narrow, by the key of chains (D110). A chain without such
	// a face has no entry.
	widthScales map[string]map[svg.FontKey]float64
	// namedExtents holds the ascent, the descent and the line gap in em of
	// each face of a chain that draws a font of the table of the fonts of
	// Windows through an alias or a substitute, such as Nimbus Sans Narrow
	// for Arial Narrow, by the key of chains (D110, D111). A chain without
	// such a face has no entry.
	namedExtents map[string]map[svg.FontKey][3]float64
	// windowsAdvances holds the font of the table of widths of D114 that
	// each face of a chain draws, such as Liberation Sans for Rockwell
	// Condensed, by the key of chains. A chain without such a face has no
	// entry.
	windowsAdvances map[string]map[svg.FontKey]windowsAdvanceFont
	// fallbacks holds the fallback faces of a character, by the first face
	// of a chain and the character. A missing face is -1.
	fallbacks map[fallbackKey]int
	// eastAsian holds the East Asian faces of the program, which
	// eastAsianFaces reads on first use.
	eastAsian *fontdb.EastAsian
	// eastAsianChains holds the East Asian faces of the program for a kind,
	// a language and a query, the best first.
	eastAsianChains map[eastAsianKey][]svg.FontKey
	// shaper shapes the text.
	shaper shaping.HarfbuzzShaper
	// segmenter splits the text into runs.
	segmenter shaping.Segmenter
	// shaped caches the shaped texts, and shapedBytes counts the bytes of
	// their texts and of their parents. shapedGen counts the times that
	// the cache was cleared.
	shaped      map[shapeKey]*shapedText
	shapedBytes int
	shapedGen   int
	// parents holds the last long text of one paragraph that the
	// configuration shaped, for each font of a style. A later text that is
	// a part of it takes its glyphs (okage D70).
	parents map[parentKey]*shapedParent
	// hint is the text that SplitFirstLine breaks, and hintStyle is its
	// style. A text of the style that starts the hint shapes the hint as
	// its parent, in text_shape_slice.go.
	hint      string
	hintStyle *Style
	// shapeRunes, shapeBytes, shapeGlyphs, shapeItems, shapeClusters,
	// shapeFound and shapeIndex are the buffers of shapeText, which it
	// reuses for each text.
	shapeRunes    []rune
	shapeBytes    []int32
	shapeGlyphs   []shaping.Glyph
	shapeItems    []parentRun
	shapeClusters []textCluster
	shapeFound    []bool
	shapeIndex    []int32
	// breakRunes and breaker are the buffer and the segmenter of
	// lineBreaks, which it reuses for each text.
	breakRunes []rune
	breaker    segmenter.Segmenter

	// strutLayouts is the cache strut_layouts of upstream.
	strutLayouts map[string][2]float64
}

// faceRule holds what an @font-face rule gives a face: its unicode-range
// and its features.
type faceRule struct {
	ranges   [][2]rune
	features []shaping.FontFeature
}

// faceKey is the key of a face of go-text: a font and its variations.
type faceKey struct {
	id         svg.FontKey
	variations string
}

// colorGlyphKey is the key of a color glyph: a font, a glyph, the
// variations of the font, and the color of the text. The palette is always
// the default palette, because the port has no font-palette.
type colorGlyphKey struct {
	id         svg.FontKey
	glyph      uint32
	variations string
	color      color.NRGBA
}

// maxColorGlyphs bounds the color glyphs that a FontConfiguration keeps.
const maxColorGlyphs = 256

// fallbackKey is the key of a fallback face: the first face of a chain, the
// character, the kind and the language of the East Asian text of the
// style, and whether the style takes the fallback of a browser
// (-ivy-font-fallback).
type fallbackKey struct {
	first   svg.FontKey
	r       rune
	kind    fontdb.Kind
	lang    fontdb.Lang
	browser bool
}

// FontConfigurationOptions holds the options of NewFontConfiguration.
type FontConfigurationOptions struct {
	// Limits bound the fonts that the @font-face rules load. A zero field
	// takes its default.
	Limits ivy.Limits
	// Logger receives the log of the fonts, or nil.
	Logger *slog.Logger
	// FirstFaces is the number of the faces at the start of db that come
	// before the other faces of db, such as the fonts of ivy.Config.Fonts.
	// For a family that font-family names, these faces also give the
	// substitute of ivy/internal/font.Substitute, such as Carlito for
	// Calibri, before the other faces of db give the family (D24).
	FirstFaces int

	// log is the logger of a document, for the configurations that the
	// package makes.
	log *logger
}

// NewFontConfiguration is FontConfiguration.__init__ in
// weasyprint/text/fonts.py. db holds the fonts of the program, such as the
// fonts of the system that FontDatabase.LoadOSFonts loads, or nil for no
// font. The configuration copies db, so that the fonts of the document do
// not change it.
//
// Port: upstream reads the fonts of the system from Fontconfig. ivy does
// not read the system, so the program gives the fonts (D1).
func NewFontConfiguration(db *svg.FontDatabase, opts FontConfigurationOptions) *FontConfiguration {
	if db == nil {
		db = svg.NewFontDatabase()
	}
	log := opts.log
	if log == nil {
		log = newLogger(opts.Logger)
	}
	return &FontConfiguration{
		prog:         db,
		db:           db.Clone(),
		limits:       opts.Limits.WithDefaults(),
		log:          log,
		first:        min(max(opts.FirstFaces, 0), db.Len()),
		base:         db.Len(),
		rules:        map[string]bool{},
		faceRules:    map[svg.FontKey]*faceRule{},
		faces:        map[faceKey]*font.Face{},
		chains:       map[string][]svg.FontKey{},
		fallbacks:    map[fallbackKey]int{},
		shaped:       map[shapeKey]*shapedText{},
		parents:      map[parentKey]*shapedParent{},
		strutLayouts: map[string][2]float64{},
	}
}

// FontDatabase returns the fonts of the configuration, with the fonts of
// the @font-face rules. The drawing reads the data of the faces of the
// glyph runs from it.
func (fc *FontConfiguration) FontDatabase() *svg.FontDatabase {
	return fc.db
}

// noFontsKey is the key of the configuration without fonts in the cache of
// a StyleContext.
type noFontsKey struct{}

// fontConfigOf returns the FontConfiguration of a style: its FontConfig or
// its TextMetrics. A style without one gets a configuration without fonts,
// which measures the text with the default metrics, kept in the cache of
// its context.
//
// Port: upstream reads style.font_config.
func fontConfigOf(style *Style) *FontConfiguration {
	ctx := style.Context()
	if ctx == nil {
		return NewFontConfiguration(nil, FontConfigurationOptions{})
	}
	if fc, ok := ctx.FontConfig.(*FontConfiguration); ok {
		return fc
	}
	if fc, ok := ctx.Metrics.(*FontConfiguration); ok {
		return fc
	}
	if ctx.Cache == nil {
		ctx.Cache = map[any]any{}
	}
	if fc, ok := ctx.Cache[noFontsKey{}].(*FontConfiguration); ok {
		return fc
	}
	fc := NewFontConfiguration(nil, FontConfigurationOptions{log: ctx.log})
	ctx.Cache[noFontsKey{}] = fc
	return fc
}

// AddFontFace is FontConfiguration.add_font_face in
// weasyprint/text/fonts.py. It adds the font of an @font-face rule to the
// configuration. It satisfies FontConfig.
//
// Port: upstream writes the font into a temporary folder and a
// configuration of Fontconfig. The port loads the font into the database,
// with the family, the style, the weight and the stretch of the rule. A
// font is read with the fetcher of the document, at most Limits.MaxMemory
// bytes in all.
func (fc *FontConfiguration) AddFontFace(ruleDescriptors map[string]Value, urlFetcher *URLFetcher) {
	defer func() {
		// Port: a panic in the reader of a font is a font that cannot be
		// loaded.
		if r := recover(); r != nil {
			fc.log.debug("Failed to load font: %v", r)
		}
	}()

	// Define the key of the font, depending on the rule descriptors.
	configKey := descriptorsKey(ruleDescriptors)
	configDigest := fmt.Sprintf("%x", md5.Sum([]byte(configKey)))
	if fc.rules[configDigest] {
		// Font already exists, we have nothing more to do.
		return
	}

	family := str(ruleDescriptors["font_family"])
	src, _ := ruleDescriptors["src"].(Tuple)
	// Try values in "src" descriptor until one works.
	for _, item := range src {
		pair, ok := item.(Tuple)
		if !ok || len(pair) != 2 {
			continue
		}
		fontType, u := str(pair[0]), pair[1]
		// Abort if font URL is broken.
		if u == nil || fontType == "internal" {
			continue
		}

		var ids []svg.FontKey
		if fontType == "local" {
			// Try to find a font installed on the system that matches
			// descriptors.
			id, ok := fc.localFont(str(u))
			if !ok {
				fc.log.debug("Failed to load local font %q", str(u))
				continue
			}
			// Port: upstream registers the file of the local font again,
			// with the family of the rule. The port copies its face.
			info, _ := fc.db.Face(id)
			ids = []svg.FontKey{fc.db.PushFaceInfo(*info)}
		} else {
			url := str(u)
			// Get font content.
			response, err := urlFetcher.Fetch(url)
			if err != nil {
				fc.log.debug("Failed to load font at %q (%v)", url, err)
				continue
			}
			data := response.Body
			if fc.fontData+int64(len(data)) > fc.limits.MaxMemory {
				// Port: upstream has no limit.
				fc.log.debug("Failed to load font at %q (%v)", url, ivy.ErrLimit)
				continue
			}
			// Decode woff, woff2 and eot fonts.
			switch webfont.DetectFormat(data) {
			case webfont.FormatWOFF, webfont.FormatWOFF2, webfont.FormatEOT:
				data, err = webfont.Convert(data)
				if err != nil {
					fc.log.debug("Failed to handle woff font at %q (%v)", url, err)
					continue
				}
			}
			ids = fc.db.LoadFontData(data)
			if len(ids) == 0 {
				fc.log.debug("Failed to load font at %q", url)
				continue
			}
			fc.fontData += int64(len(data))
		}

		rule := &faceRule{features: fontFeaturesOfRule(ruleDescriptors)}
		if ranges, ok := ruleDescriptors["unicode_range"].(Tuple); ok {
			for _, r := range ranges {
				if t, ok := r.(Token); ok {
					if u, ok := t.Node.(*tinycss2.UnicodeRangeToken); ok {
						rule.ranges = append(rule.ranges, [2]rune{rune(u.Start), rune(u.End)})
					}
				}
			}
		}
		for _, id := range ids {
			info, _ := fc.db.Face(id)
			// Prepend the family of the rule, as upstream does: replacing
			// the font family breaks Pango, see #2510.
			info.Families = append([]svg.FontFamilyName{{Name: family, Language: svg.FontLanguageEnglishUnitedStates}}, info.Families...)
			if style, ok := ruleDescriptors["font_style"]; ok {
				info.Style = fontStyle(str(style))
			}
			if weight, ok := ruleDescriptors["font_weight"]; ok {
				info.Weight = uint16(fontWeight(weight))
			}
			if stretch, ok := ruleDescriptors["font_stretch"]; ok {
				info.Stretch = fontStretch(str(stretch))
			}
			fc.faceRules[id] = rule
		}
		fc.rules[configDigest] = true
		fc.loaded = append(fc.loaded, fmt.Sprintf("%s:%d", configDigest, len(ids)))
		// The new faces change the faces of the families.
		clear(fc.chains)
		clear(fc.widthScales)
		clear(fc.namedExtents)
		clear(fc.windowsAdvances)
		clear(fc.fallbacks)
		fc.clearShaped()
		clear(fc.parents)
		clear(fc.strutLayouts)
		return
	}
	fc.log.warning("Font-face %q cannot be loaded", family)
}

// descriptorsKey is str(rule_descriptors) of upstream: a key that is the
// same for the same descriptors.
func descriptorsKey(descriptors map[string]Value) string {
	keys := make([]string, 0, len(descriptors))
	for key := range descriptors {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	var b strings.Builder
	for _, key := range keys {
		fmt.Fprintf(&b, "%s=%s;", key, ValueString(descriptors[key]))
	}
	return b.String()
}

// localFont returns the face whose full name or PostScript name is name, as
// Fontconfig matches the fullname and the postscriptname of a local font.
func (fc *FontConfiguration) localFont(name string) (svg.FontKey, bool) {
	lower := strings.ToLower(name)
	for face := range fc.db.Faces() {
		if strings.ToLower(face.PostScriptName) == lower {
			return face.ID, true
		}
		if full, ok := fc.db.FaceName(face.ID, 4); ok && strings.ToLower(full) == lower {
			return face.ID, true
		}
	}
	return 0, false
}

// fontFeaturesOfRule returns the features that the descriptors
// font-variant and font-feature-settings of an @font-face rule set: steps 2
// and 3 of https://www.w3.org/TR/css-fonts-3/#feature-precedence.
func fontFeaturesOfRule(descriptors map[string]Value) []shaping.FontFeature {
	args := fontFeatureArgs{
		kerning: String("normal"), ligatures: String("normal"), position: String("normal"),
		caps: String("normal"), numeric: String("normal"), alternates: String("normal"),
		eastAsian: String("normal"), settings: String("normal"),
	}
	if variants, ok := descriptors["font_variant"].(Tuple); ok {
		for _, rules := range variants {
			// Each item is the list of the declarations of the expander of
			// font-variant: ((name, value),).
			r, ok := rules.(Tuple)
			if !ok || len(r) == 0 {
				continue
			}
			pair, ok := r[0].(Tuple)
			if !ok || len(pair) != 2 {
				continue
			}
			switch strings.ReplaceAll(str(pair[0]), "-", "_") {
			case "font_variant_ligatures":
				args.ligatures = pair[1]
			case "font_variant_position":
				args.position = pair[1]
			case "font_variant_caps":
				args.caps = pair[1]
			case "font_variant_numeric":
				args.numeric = pair[1]
			case "font_variant_alternates":
				args.alternates = pair[1]
			case "font_variant_east_asian":
				args.eastAsian = pair[1]
			}
		}
	}
	if settings, ok := descriptors["font_feature_settings"]; ok {
		args.settings = settings
	}
	return toShapingFeatures(fontFeatures(args))
}

// fontFeatureArgs are the arguments of font_features in
// weasyprint/text/fonts.py.
type fontFeatureArgs struct {
	kerning, ligatures, position, caps, numeric, alternates, eastAsian, settings Value
}

// fontFeature is a feature of font_features: an OpenType tag and its
// value.
type fontFeature struct {
	tag   string
	value int
}

// fontFeatures is font_features in weasyprint/text/fonts.py. It returns the
// font features of the properties of a style, in the order of upstream. See
// https://www.w3.org/TR/css-fonts-3/#feature-precedence.
func fontFeatures(args fontFeatureArgs) []fontFeature {
	var features []fontFeature
	set := func(key string, value int) {
		for i := range features {
			if features[i].tag == key {
				features[i].value = value
				return
			}
		}
		features = append(features, fontFeature{key, value})
	}

	// Step 1: getting the default, we rely on Pango for this.
	// Step 2: @font-face font-variant, done in fonts.add_font_face.
	// Step 3: @font-face font-feature-settings, done in fonts.add_font_face.

	// Step 4: font-variant and OpenType features.

	if !isStr(args.kerning, "auto") {
		if isStr(args.kerning, "normal") {
			set("kern", 1)
		} else {
			set("kern", 0)
		}
	}

	switch {
	case isStr(args.ligatures, "none"):
		for _, key := range ligatureKeysOrder {
			for _, tag := range ligatureKeys[key] {
				set(tag, 0)
			}
		}
	case !isStr(args.ligatures, "normal"):
		for _, ligatureType := range valueStrings(args.ligatures) {
			value := 1
			if strings.HasPrefix(ligatureType, "no-") {
				value = 0
				ligatureType = ligatureType[3:]
			}
			for _, key := range ligatureKeys[ligatureType] {
				set(key, value)
			}
		}
	}

	switch {
	case isStr(args.position, "sub"):
		// TODO: the specification asks for additional checks
		// https://www.w3.org/TR/css-fonts-3/#font-variant-position-prop
		set("subs", 1)
	case isStr(args.position, "super"):
		set("sups", 1)
	}

	if !isStr(args.caps, "normal") {
		// TODO: the specification asks for additional checks
		// https://www.w3.org/TR/css-fonts-3/#font-variant-caps-prop
		for _, key := range capsKeys[str(args.caps)] {
			set(key, 1)
		}
	}

	if !isStr(args.numeric, "normal") {
		for _, key := range valueStrings(args.numeric) {
			if tag, ok := numericKeys[key]; ok {
				set(tag, 1)
			}
		}
	}

	if !isStr(args.alternates, "normal") {
		// TODO: support other values
		// See https://drafts.csswg.org/css-fonts/#font-variant-alternates-prop
		if isStr(args.alternates, "historical-forms") {
			set("hist", 1)
		}
	}

	if !isStr(args.eastAsian, "normal") {
		for _, key := range valueStrings(args.eastAsian) {
			if tag, ok := eastAsianKeys[key]; ok {
				set(tag, 1)
			}
		}
	}

	// Step 5: incompatible non-OpenType features, already handled by Pango.

	// Step 6: font-feature-settings.

	if t, ok := args.settings.(Tuple); ok {
		for _, item := range t {
			if pair, ok := item.(Tuple); ok && len(pair) == 2 {
				set(str(pair[0]), int(num(pair[1])))
			}
		}
	}

	return features
}

// valueStrings returns the strings of a Tuple or of a StringSet.
func valueStrings(v Value) []string {
	switch v := v.(type) {
	case Tuple:
		strs := make([]string, 0, len(v))
		for _, item := range v {
			strs = append(strs, str(item))
		}
		return strs
	case StringSet:
		return v
	case String:
		return []string{string(v)}
	}
	return nil
}

// toShapingFeatures converts the features to the features of go-text. A
// tag that is not 4 characters long is ignored.
func toShapingFeatures(features []fontFeature) []shaping.FontFeature {
	out := make([]shaping.FontFeature, 0, len(features))
	for _, f := range features {
		if len(f.tag) != 4 {
			continue
		}
		out = append(out, shaping.FontFeature{Tag: ot.MustNewTag(f.tag), Value: uint32(max(f.value, 0))})
	}
	return out
}

// styleFeatures returns the font features of a style, as Layout.setup of
// weasyprint/text/line_break.py gives them.
func styleFeatures(style *Style) []shaping.FontFeature {
	return toShapingFeatures(fontFeatures(fontFeatureArgs{
		kerning:    style.Get("font_kerning"),
		ligatures:  style.Get("font_variant_ligatures"),
		position:   style.Get("font_variant_position"),
		caps:       style.Get("font_variant_caps"),
		numeric:    style.Get("font_variant_numeric"),
		alternates: style.Get("font_variant_alternates"),
		eastAsian:  style.Get("font_variant_east_asian"),
		settings:   style.Get("font_feature_settings"),
	}))
}

// fontStyle returns the style of okage of a value of font-style.
func fontStyle(style string) svg.FontStyle {
	switch style {
	case "italic":
		return svg.FontStyleItalic
	case "oblique":
		return svg.FontStyleOblique
	}
	return svg.FontStyleNormal
}

// fontWeight returns the weight of a value of font-weight, from 1 to 1000.
func fontWeight(weight Value) int {
	switch {
	case isStr(weight, "normal"):
		return 400
	case isStr(weight, "bold"):
		return 700
	}
	return min(max(int(num(weight)), 1), 1000)
}

// fontStretches are the keywords of font-stretch, in the order of the
// stretches of okage.
var fontStretches = []string{
	"ultra-condensed", "extra-condensed", "condensed", "semi-condensed",
	"normal", "semi-expanded", "expanded", "extra-expanded", "ultra-expanded",
}

// fontStretch returns the stretch of okage of a keyword of font-stretch.
func fontStretch(stretch string) svg.FontStretch {
	if i := slices.Index(fontStretches, stretch); i >= 0 {
		return svg.FontStretchUltraCondensed + svg.FontStretch(i)
	}
	return svg.FontStretchNormal
}

// genericFamilies maps the generic families of CSS, and the aliases that
// Fontconfig knows, to the generic families of okage.
var genericFamilies = map[string]svg.FontFamily{
	"serif":         {Kind: svg.FontFamilySerif},
	"sans-serif":    {Kind: svg.FontFamilySansSerif},
	"sans":          {Kind: svg.FontFamilySansSerif},
	"system-ui":     {Kind: svg.FontFamilySansSerif},
	"ui-sans-serif": {Kind: svg.FontFamilySansSerif},
	"ui-serif":      {Kind: svg.FontFamilySerif},
	"monospace":     {Kind: svg.FontFamilyMonospace},
	"mono":          {Kind: svg.FontFamilyMonospace},
	"ui-monospace":  {Kind: svg.FontFamilyMonospace},
	"cursive":       {Kind: svg.FontFamilyCursive},
	"fantasy":       {Kind: svg.FontFamilyFantasy},
}

// browserUnknownFamilies are the generic families of genericFamilies that
// Chromium on Linux does not know. A style with the fallback of a browser
// (-ivy-font-fallback: browser) skips them, as Chromium skips a family
// that it does not find, so that the next family of font-family applies.
// The style sheet of GitHub for Markdown gives ui-monospace before
// Consolas, which Chromium then takes for code.
var browserUnknownFamilies = map[string]bool{
	"ui-monospace":  true,
	"ui-sans-serif": true,
	"ui-serif":      true,
}

// fontKey is _font_style_cache_key in weasyprint/text/line_break.py,
// without the size: the key of the font of a style.
//
// The key of a style with the fallback of a browser in a document that keeps
// its fallback fonts tells the document (keepBrowserFallbacks).
func fontKey(style *Style) string {
	var b strings.Builder
	for _, name := range fontKeyProperties {
		b.WriteString(ValueString(style.Get(name)))
		b.WriteByte(0)
	}
	if isStr(style.Get("font_fallback"), "browser") {
		if kept := documentFallbacks(style); kept != nil {
			b.WriteString(kept.key)
		}
	}
	return b.String()
}

// fontKeyProperties are the properties whose values make the key of
// fontKey. Each one is inherited.
var fontKeyProperties = [...]string{
	"font_family", "font_style", "font_stretch", "font_weight",
	"font_variant_ligatures", "font_variant_position",
	"font_variant_caps", "font_variant_numeric",
	"font_variant_alternates", "font_variant_east_asian",
	"font_feature_settings", "font_variation_settings",
	"font_language_override", "lang", "font_fallback", "font_metrics",
	"font_charset",
}

// maxFamilies bounds the families of font-family that select the faces.
const maxFamilies = 64

// chain returns the faces of the families of a style, in the order of the
// families, with the default font of the database at the end. It is the
// font description of get_font_description in weasyprint/text/fonts.py.
//
// Port: Fontconfig sorts all the fonts of the system for a pattern. The
// port takes the best face of each family of font-family, with the query of
// okage, and then the default serif family, as the font selector of okage
// does. The query looks for each family in the faces in the order of
// FontConfiguration.query.
func (fc *FontConfiguration) chain(style *Style) []svg.FontKey {
	ids, _, _ := fc.scaledChain(style)
	return ids
}

// scaledChain returns the chain of a style, and the scale of the width of
// each face of the chain that draws its family at a share of its width,
// or nil when the chain has none (D110). The face of a generic family that
// follows a font of Windows that the program lacks, such as sans-serif
// after Gill Sans MT, draws that font at its width, when the font is
// narrower (fontdb.WidthScale, D111). A style with the fallback of a
// browser keeps the width of the face.
//
// It also returns the ascent, the descent and the line gap in em of each
// face of the chain that draws a family of the table of the fonts of
// Windows through an alias or a substitute, or with -ivy-font-metrics:
// win as the face of the generic family after that family, or nil when
// the chain has none (namedExtent).
// A style with the fallback of a browser keeps the metrics of the face.
func (fc *FontConfiguration) scaledChain(style *Style) ([]svg.FontKey, map[svg.FontKey]float64, map[svg.FontKey][3]float64) {
	key := fontStyleCacheKey(style, false)
	if ids, ok := fc.chains[key]; ok {
		return ids, fc.widthScales[key], fc.namedExtents[key]
	}
	weight := uint16(fontWeight(style.Get("font_weight")))
	fstyle := fontStyle(str(style.Get("font_style")))
	stretch := fontStretch(str(style.Get("font_stretch")))
	var families []svg.FontFamily
	names := valueStrings(style.Get("font_family"))
	// Port: upstream gives all the families to Fontconfig. The port reads
	// at most maxFamilies of them.
	names = names[:min(len(names), maxFamilies)]
	browser := isStr(style.Get("font_fallback"), "browser")
	win := isStr(style.Get("font_metrics"), "win")
	for _, name := range names {
		if browser && browserUnknownFamilies[strings.ToLower(name)] {
			continue
		}
		if generic, ok := genericFamilies[strings.ToLower(name)]; ok {
			families = append(families, generic)
		} else {
			families = append(families, svg.FontFamily{Kind: svg.FontFamilyNamed, Name: name})
		}
	}
	// Use the default font as fallback.
	families = append(families, svg.FontFamily{Kind: svg.FontFamilySerif})
	var ids []svg.FontKey
	var scales map[svg.FontKey]float64
	var extents map[svg.FontKey][3]float64
	var advances map[svg.FontKey]windowsAdvanceFont
	// missing is the first family of the table of the fonts of Windows
	// that the chain lacks. The face of the next generic family draws it,
	// at its width (D111).
	missing := ""
	query := svg.FontQuery{Weight: weight, Stretch: stretch, Style: fstyle}
	for _, family := range families {
		// named is the family whose metrics the face takes: the family
		// itself, or the missing family that a generic face draws
		named := ""
		id, ok := fc.query(family, query)
		scale := 1.0
		if !ok && family.Kind == svg.FontFamilyNamed {
			if nid, s, found := fc.queryNarrow(family.Name, query); found {
				id, scale, ok = nid, s, true
			}
		}
		if !ok && family.Kind == svg.FontFamilyNamed {
			id, ok = fc.eastAsianSubstitute(family.Name, styleLang(style), query, style)
		}
		if !ok && family.Kind == svg.FontFamilyNamed {
			// Port: Fontconfig has no such substitute. A font that
			// neither the program nor the Windows VM of the review has
			// takes the font that Office draws for it, with the metrics
			// of that font (D104).
			if sub, found := ivyfont.OfficeCharsetSubstitute(family.Name, fontCharset(style)); found {
				named := svg.FontFamily{Kind: svg.FontFamilyNamed, Name: sub}
				if id, ok = fc.query(named, query); !ok {
					id, ok = fc.eastAsianSubstitute(sub, styleLang(style), query, style)
				}
				family = named
			}
		}
		if !ok && family.Kind == svg.FontFamilyNamed && missing == "" {
			if _, win := ivyfont.WindowsMetricsOf(family.Name); win {
				missing = family.Name
			}
		}
		if !ok {
			continue
		}
		if missing != "" && family.Kind != svg.FontFamilyNamed && !browser && !slices.Contains(ids, id) {
			// Port: Fontconfig gives the face its own width. A family
			// that the document names and that the program has keeps
			// its width, and so does the fallback of a browser, which
			// Chromium does not scale (D90).
			scale = fontdb.WidthScale(fc.db, id, missing)
			if ivyfont.HasWindowsWidths(missing) {
				// Port: as for the scale. The characters of the table of
				// widths of the font take their advances from it (D114).
				if advances == nil {
					advances = map[svg.FontKey]windowsAdvanceFont{}
				}
				advances[id] = windowsAdvanceFont{missing, weight >= 600}
			}
			// Port: as for the scale. With -ivy-font-metrics: win, the
			// face also takes the usWinAscent and the usWinDescent of
			// the missing family, as Word places the text of a font of
			// Windows that the program lacks with the metrics of that
			// font (c111-lines of round 21, Lucida Handwriting beside
			// Courier New). With 'auto', the face keeps its metrics: the
			// metrics of Century and Aptos made the docx documents of
			// round 22 worse.
			if win {
				named = missing
			}
		}
		missing = ""
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
			if scale != 1 {
				if scales == nil {
					scales = map[svg.FontKey]float64{}
				}
				scales[id] = scale
			}
			if family.Kind == svg.FontFamilyNamed && !browser {
				named = family.Name
			}
			if named != "" {
				// Port: Fontconfig gives an alias the metrics of its own
				// face. ivy gives it the metrics of the font that the
				// document names (D110).
				e, ok := fc.namedExtent(id, named)
				if w, found := winExtent(named); win && found {
					e, ok = w, true
				}
				if ok {
					if extents == nil {
						extents = map[svg.FontKey][3]float64{}
					}
					extents[id] = e
				}
			}
		}
	}
	if len(ids) == 0 {
		// Port: Fontconfig always gives a font. Take the first face.
		for face := range fc.db.Faces() {
			ids = append(ids, face.ID)
			break
		}
	}
	fc.chains[key] = ids
	if advances != nil {
		if fc.windowsAdvances == nil {
			fc.windowsAdvances = map[string]map[svg.FontKey]windowsAdvanceFont{}
		}
		fc.windowsAdvances[key] = advances
	}
	if scales != nil {
		if fc.widthScales == nil {
			fc.widthScales = map[string]map[svg.FontKey]float64{}
		}
		fc.widthScales[key] = scales
	}
	if extents != nil {
		if fc.namedExtents == nil {
			fc.namedExtents = map[string]map[svg.FontKey][3]float64{}
		}
		fc.namedExtents[key] = extents
	}
	return ids, scales, extents
}

// namedExtent returns the ascent, the descent and the line gap in em of
// the font of the table of the fonts of Windows that the face id draws in
// place of the family name, and true, when the face is not a face of that
// family: an alias of fontdb.Alias, such as Nimbus Sans Narrow for Arial
// Narrow, a substitute of ivyfont.Substitute or of
// ivyfont.NarrowSubstitute, or an East Asian substitute. The lines of the
// text then take the height of the font that the document names, as on the
// Windows VM of the review (D110, D111). The values are those that go-text
// reads from a font: the typographic values of the OS/2 table with
// USE_TYPO_METRICS, else the values of the table hhea, else usWinAscent and
// usWinDescent for a font of the table without them. It returns false for
// a face of the family, and for a family that the table does not hold.
func (fc *FontConfiguration) namedExtent(id svg.FontKey, name string) ([3]float64, bool) {
	m, ok := ivyfont.WindowsMetricsOf(name)
	if !ok || m.UnitsPerEm == 0 {
		return [3]float64{}, false
	}
	face, ok := fc.db.Face(id)
	if !ok || slices.ContainsFunc(face.Families, func(f svg.FontFamilyName) bool {
		return strings.EqualFold(f.Name, name)
	}) {
		return [3]float64{}, false
	}
	if base, _, ok := fontdb.WeightFamily(name); ok && slices.ContainsFunc(face.Families, func(f svg.FontFamilyName) bool {
		return strings.EqualFold(f.Name, base)
	}) {
		// a face of the family at a weight, such as Calibri for Calibri
		// Light
		return [3]float64{}, false
	}
	upem := float64(m.UnitsPerEm)
	switch {
	case m.UseTypo:
		return [3]float64{float64(m.TypoAscender) / upem, -float64(m.TypoDescender) / upem, max(float64(m.TypoLineGap)/upem, 0)}, true
	case m.Ascender != 0 || m.Descender != 0:
		return [3]float64{float64(m.Ascender) / upem, -float64(m.Descender) / upem, max(float64(m.LineGap)/upem, 0)}, true
	}
	return [3]float64{float64(m.WinAscent) / upem, float64(m.WinDescent) / upem, 0}, true
}

// fontCharset returns the charset of Windows of -ivy-font-charset of a
// style, or -1 for 'auto'.
func fontCharset(style *Style) int {
	if v, ok := style.Get("font_charset").(Float); ok {
		return int(v)
	}
	return -1
}

// winExtent returns the ascent and the descent in em of the font name of
// the table of the fonts of Windows, usWinAscent and usWinDescent, and the
// part of the line gap of the table hhea that they do not cover, and true,
// for -ivy-font-metrics: win. Word gives a line of several fonts the
// largest usWinAscent plus the largest usWinDescent of its fonts, so the
// layout places the text of each font of the line with them. A font of
// East Asia has a line of 1.3 times usWinAscent plus usWinDescent
// (ivyfont.WindowsMetrics.EastAsianLine), and Word puts half of the 0.3
// above the text and half below, without a line gap. So MS Gothic has
// 1.009 em above the baseline and 0.291 em below, and Malgun Gothic 1.288
// em and 0.441 em: Word 2024 on the Windows VM gives 1.012 em and 1.292
// em above the baseline, alone and next to Times New Roman or Segoe UI.
// It returns false for a font that the Windows VM of the review does not
// have, and for a font whose lines Word sets by other rules: a font
// without the code page Latin 1 and Cambria Math (ivyfont.WindowsLine,
// D111).
func winExtent(name string) ([3]float64, bool) {
	line, ok := ivyfont.WindowsLine(name)
	if !ok {
		return [3]float64{}, false
	}
	m, _ := ivyfont.WindowsMetricsOf(name)
	if m.UnitsPerEm == 0 {
		return [3]float64{}, false
	}
	upem := float64(m.UnitsPerEm)
	ascent, descent := float64(m.WinAscent)/upem, float64(m.WinDescent)/upem
	if _, east := m.EastAsianLine(); east {
		half := max(line-ascent-descent, 0) / 2
		return [3]float64{ascent + half, descent + half, 0}, true
	}
	return [3]float64{ascent, descent, max(line-ascent-descent, 0)}, true
}

// queryNarrow returns the best face for q of the narrow substitute of the
// family name among the first faces of the program, such as Liberation
// Sans for Arial Narrow, and the scale of its width, such as 0.82
// (ivy/internal/font.NarrowSubstitute). The chain takes it only when the
// query finds neither the family nor its alias (D110).
//
// Port: Fontconfig has no such substitute.
func (fc *FontConfiguration) queryNarrow(name string, q svg.FontQuery) (svg.FontKey, float64, bool) {
	sub, scale, ok := ivyfont.NarrowSubstitute(name)
	if !ok {
		return 0, 0, false
	}
	id, ok := fc.queryRange(0, fc.first, sub, q)
	return id, scale, ok
}

// query returns the best face of a family for the weight, the stretch and
// the style of q. It looks for the family in these faces, in this order:
//
//  1. The faces of the @font-face rules of the document.
//  2. The first faces of the program, FontConfigurationOptions.FirstFaces,
//     such as the fonts of ivy.Config.Fonts.
//  3. The first faces of the program again, for the substitute of the family
//     that ivy/internal/font.Substitute gives, such as Carlito for Calibri.
//  4. The other faces of the program, such as the Go fonts and the fonts of
//     the system.
//  5. All the faces of the program, for the alias of the family that
//     fontdb.Alias gives, such as URW Gothic for Century Gothic.
//  6. The family without the name of its weight, at that weight, such as
//     Calibri at 300 for Calibri Light (fontdb.WeightFamily).
//  7. The family without the name of its width, at that width, such as
//     the condensed faces of DejaVu Sans for DejaVu Sans Condensed
//     (fontdb.StretchFamily), when the family has a face of that width.
//
// A family of the faces of a step hides the same family in the faces of the
// later steps, as the fonts of @font-face rules do in CSS.
//
// Port: Fontconfig matches the names of the families without regard to
// case, and so does the query. The query of okage matches the case.
func (fc *FontConfiguration) query(family svg.FontFamily, q svg.FontQuery) (svg.FontKey, bool) {
	name := fc.db.FamilyName(family)
	if id, ok := fc.queryRange(fc.base, fc.db.Len(), name, q); ok {
		return id, true
	}
	if id, ok := fc.queryRange(0, fc.first, name, q); ok {
		return id, true
	}
	if sub, ok := ivyfont.Substitute(name); ok && family.Kind == svg.FontFamilyNamed {
		if id, ok := fc.queryRange(0, fc.first, sub, q); ok {
			return id, true
		}
	}
	if id, ok := fc.queryRange(fc.first, fc.base, name, q); ok {
		return id, true
	}
	if alias, ok := fontdb.Alias(name); ok && family.Kind == svg.FontFamilyNamed {
		if id, ok := fc.queryRange(0, fc.base, alias, q); ok {
			return id, true
		}
	}
	if base, w, ok := fontdb.WeightFamily(name); ok && family.Kind == svg.FontFamilyNamed {
		// Port: Fontconfig knows a face by each family of its table name,
		// such as Calibri Light, and okage by its typographic family, such
		// as Calibri, see fontdb.WeightFamily.
		if q.Weight == 400 {
			q.Weight = w
		}
		return fc.query(svg.FontFamily{Kind: svg.FontFamilyNamed, Name: base}, q)
	}
	if base, stretch, ok := fontdb.StretchFamily(name); ok && family.Kind == svg.FontFamilyNamed {
		// Port: as for the weight, okage knows DejaVu Sans Condensed by
		// its typographic family, DejaVu Sans, with the width of the face.
		q.Stretch = stretch
		if id, ok := fc.query(svg.FontFamily{Kind: svg.FontFamilyNamed, Name: base}, q); ok && fontdb.HasStretch(fc.db, id, stretch) {
			return id, true
		}
	}
	return 0, false
}

// eastAsianFaces returns the East Asian faces of the program, such as the
// fonts of the system for Japanese, Chinese and Korean text.
func (fc *FontConfiguration) eastAsianFaces() *fontdb.EastAsian {
	if fc.eastAsian == nil {
		fc.eastAsian = fontdb.NewEastAsian(fc.db, 0, fc.base)
	}
	return fc.eastAsian
}

// eastAsianKey is the key of the East Asian faces for a kind, a language
// and a query.
type eastAsianKey struct {
	kind    fontdb.Kind
	lang    fontdb.Lang
	weight  uint16
	stretch svg.FontStretch
	style   svg.FontStyle
}

// eastAsianChain returns the best face for q of each East Asian family of
// the program, the best family for kind and lang first
// (fontdb.EastAsian.Families).
func (fc *FontConfiguration) eastAsianChain(kind fontdb.Kind, lang fontdb.Lang, q svg.FontQuery) []svg.FontKey {
	key := eastAsianKey{kind, lang, q.Weight, q.Stretch, q.Style}
	if ids, ok := fc.eastAsianChains[key]; ok {
		return ids
	}
	var ids []svg.FontKey
	for _, family := range fc.eastAsianFaces().Families(kind, lang) {
		if id, ok := fc.query(svg.FontFamily{Kind: svg.FontFamilyNamed, Name: family}, q); ok && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	if fc.eastAsianChains == nil {
		fc.eastAsianChains = map[eastAsianKey][]svg.FontKey{}
	}
	fc.eastAsianChains[key] = ids
	return ids
}

// eastAsianSubstitute returns the substitute of an East Asian font that the
// program does not hold, such as MS Mincho: the best face for q of an East
// Asian family of the program of the same kind (fontdb.ClassifyName). It
// prefers the language of the text, lang, or else the language of the
// font. A font of fontdb.LookupEastAsian takes its own face first, by
// another of its names. The face must draw the fontdb.Probe of the
// language. It returns false for a family that is not an East Asian font,
// and when the program holds no East Asian face, as without the fonts of
// the system (D23).
//
// Port: Fontconfig gives such a family the fonts of its language and of
// its generic family. ivy reads no configuration of Fontconfig (D1).
func (fc *FontConfiguration) eastAsianSubstitute(name string, lang fontdb.Lang, q svg.FontQuery, style *Style) (svg.FontKey, bool) {
	kind, fontLang, ok := fontdb.ClassifyName(name)
	if !ok || fc.eastAsianFaces().Len() == 0 {
		return 0, false
	}
	if f, ok := fontdb.LookupEastAsian(name); ok {
		// Another name of the same font, such as MS PGothic for
		// MS Pゴシック, which differs from ＭＳ Ｐゴシック in the width of its
		// letters.
		for _, n := range append([]string{f.Family}, f.Names...) {
			if id, ok := fc.query(svg.FontFamily{Kind: svg.FontFamilyNamed, Name: n}, q); ok {
				return id, true
			}
		}
	}
	if lang == fontdb.NoLang {
		lang = fontLang
	}
	probe := fontdb.Probe(lang)
	for _, id := range fc.eastAsianChain(kind, lang, q) {
		if fc.covers(id, probe) && fc.face(id, style) != nil {
			return id, true
		}
	}
	return 0, false
}

// styleLang returns the East Asian language of the lang of a style, or
// fontdb.NoLang.
func styleLang(style *Style) fontdb.Lang {
	if lang, ok := style.Get("lang").(String); ok {
		return fontdb.ParseLang(string(lang))
	}
	return fontdb.NoLang
}

// eastAsianStyle returns the kind and the language of the East Asian text
// of a style, for the fallback of an East Asian character. The language is
// the lang of the style, or else the language of the first East Asian font
// of font-family. The kind is the kind of that font, or else the kind of
// the first generic family of font-family, or else serif, as the default
// family of the chain.
func eastAsianStyle(style *Style) (fontdb.Kind, fontdb.Lang) {
	kind, lang := fontdb.NoKind, styleLang(style)
	generic := fontdb.NoKind
	for _, name := range valueStrings(style.Get("font_family")) {
		if g, ok := genericFamilies[strings.ToLower(name)]; ok {
			if generic == fontdb.NoKind {
				generic = fontdb.Serif
				if g.Kind != svg.FontFamilySerif && g.Kind != svg.FontFamilyCursive && g.Kind != svg.FontFamilyFantasy {
					generic = fontdb.Sans
				}
			}
			continue
		}
		k, l, ok := fontdb.ClassifyName(name)
		if !ok {
			continue
		}
		if lang == fontdb.NoLang {
			lang = l
		}
		if kind == fontdb.NoKind {
			kind = k
		}
		break
	}
	if kind == fontdb.NoKind {
		kind = generic
	}
	if kind == fontdb.NoKind {
		kind = fontdb.Serif
	}
	return kind, lang
}

// queryRange returns the best face of the family name among the faces from
// lo to hi of the database, with the query of okage.
func (fc *FontConfiguration) queryRange(lo, hi int, name string, q svg.FontQuery) (svg.FontKey, bool) {
	var sub *svg.FontDatabase
	var ids []svg.FontKey
	for id := lo; id < hi; id++ {
		face, ok := fc.db.Face(svg.FontKey(id))
		if !ok || !slices.ContainsFunc(face.Families, func(f svg.FontFamilyName) bool {
			return strings.EqualFold(f.Name, name)
		}) {
			continue
		}
		if sub == nil {
			sub = svg.NewFontDatabase()
		}
		// The copy shares the bytes of the face. It has one family, so that
		// the query of okage matches it whatever the case.
		info := *face
		info.Families = []svg.FontFamilyName{{Name: name, Language: svg.FontLanguageEnglishUnitedStates}}
		sub.PushFaceInfo(info)
		ids = append(ids, face.ID)
	}
	if sub == nil {
		return 0, false
	}
	q.Families = []svg.FontFamily{{Kind: svg.FontFamilyNamed, Name: name}}
	i, ok := sub.Query(q)
	if !ok || int(i) >= len(ids) {
		return 0, false
	}
	return ids[i], true
}

// face returns the face of go-text of a font, with the variations of a
// style, or nil when the font cannot be parsed. The face shares the font
// that the database parses once (okage D57).
//
// A style that keeps a fontmap of fc gives the face of that fontmap, whose
// variations are computed once.
func (fc *FontConfiguration) face(id svg.FontKey, style *Style) *font.Face {
	if style != nil {
		if sf := style.fonts; sf != nil && sf.fc == fc {
			return sf.m.face(id)
		}
	}
	variations := fontVariations(style)
	return fc.faceWith(id, variations, variationsKey(variations))
}

// faceWith returns the face of a font with variations, whose key is key.
func (fc *FontConfiguration) faceWith(id svg.FontKey, variations []svg.FontVariation, key string) *font.Face {
	k := faceKey{id, key}
	if f, ok := fc.faces[k]; ok {
		return f
	}
	f := newFace(fc.db, id, variations)
	fc.faces[k] = f
	return f
}

// newFace returns a new face of the font id of db with variations, or nil.
func newFace(db *svg.FontDatabase, id svg.FontKey, variations []svg.FontVariation) (f *font.Face) {
	defer func() {
		// Port: a panic in the reader of a font is a font that cannot be
		// parsed.
		if r := recover(); r != nil {
			f = nil
		}
	}()
	f, ok := db.NewFace(id, variations)
	if !ok {
		return nil
	}
	return f
}

// colorGlyph returns the color glyph of the table COLR or of the table SVG
// of the glyph of the font id, with variations and the color of the text,
// or nil when the glyph has none. The tree is in em units, with the origin
// of the glyph at (0, 0) on the baseline (okage D57).
//
// Port: upstream draws the color glyphs with Cairo.
func (fc *FontConfiguration) colorGlyph(id svg.FontKey, glyph uint32, variations []svg.FontVariation, fg color.NRGBA) *svg.Tree {
	if !fc.hasColorGlyphs(id) {
		return nil
	}
	key := colorGlyphKey{id, glyph, variationsKey(variations), fg}
	if tree, ok := fc.colorGlyphs[key]; ok {
		return tree
	}
	tree := colorGlyph(fc.db, id, glyph, svg.ColorGlyphStyle{Variations: variations, Foreground: fg})
	if fc.colorGlyphs == nil || len(fc.colorGlyphs) >= maxColorGlyphs {
		fc.colorGlyphs = map[colorGlyphKey]*svg.Tree{}
	}
	fc.colorGlyphs[key] = tree
	return tree
}

// colorGlyph returns the color glyph of db, or nil.
func colorGlyph(db *svg.FontDatabase, id svg.FontKey, glyph uint32, style svg.ColorGlyphStyle) (tree *svg.Tree) {
	defer func() {
		// Port: a panic in the reader of a font is a glyph without color.
		if recover() != nil {
			tree = nil
		}
	}()
	tree, ok := db.ColorGlyph(id, svg.GlyphID(glyph), style)
	if !ok {
		return nil
	}
	return tree
}

// hasColorGlyphs reports whether the font id has the table COLR or the
// table SVG. It reads the table directory of the font once, so that the
// glyphs of the other fonts do not ask for a color glyph.
func (fc *FontConfiguration) hasColorGlyphs(id svg.FontKey) bool {
	if ok, found := fc.colorFonts[id]; found {
		return ok
	}
	ok := hasColorTables(fc.db, id)
	if fc.colorFonts == nil {
		fc.colorFonts = map[svg.FontKey]bool{}
	}
	fc.colorFonts[id] = ok
	return ok
}

// hasColorTables reports whether the font id of db has the table COLR or
// the table SVG.
func hasColorTables(db *svg.FontDatabase, id svg.FontKey) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	fd, found := db.Load(id)
	data, index := fd.Data, fd.Index
	if !found {
		return false
	}
	loaders, err := ot.NewLoaders(bytes.NewReader(data))
	if err != nil || int(index) >= len(loaders) {
		return false
	}
	ld := loaders[index]
	return ld.HasTable(ot.MustNewTag("COLR")) || ld.HasTable(ot.MustNewTag("SVG "))
}

// syntheticBold reports whether the text of a style draws the face id in a
// synthetic bold: the style asks for a bold weight, the face is not bold,
// and the face has no variations that make it bold. A family without a
// bold face, such as SimSun, then still draws its bold text bold.
//
// Port: upstream draws with Pango, which emboldens such a face with Cairo.
func (fc *FontConfiguration) syntheticBold(id svg.FontKey, style *Style) bool {
	if fontWeight(style.Get("font_weight")) < 600 || fc.db == nil {
		return false
	}
	info, ok := fc.db.Face(id)
	if !ok || info.Weight >= 600 {
		return false
	}
	f := fc.face(id, style)
	return f != nil && len(f.Coords()) == 0
}

// syntheticBoldWidth returns the width of the stroke around the outlines
// of a synthetic bold, as a share of the size of the font. The stroke grows
// the outlines by half of it on each side. Office writes its synthetic bold
// to PDF as a stroke of a 35th of the size, and LibreOffice as a stroke of
// a 30th. With -ivy-font-fallback: browser, the stroke is a 24th of the
// size, as FreeType emboldens a glyph and close to what Chromium gives a
// text of 9 to 16 pixels.
func syntheticBoldWidth(style *Style) float64 {
	if isStr(style.Get("font_fallback"), "browser") {
		return 1.0 / 24
	}
	return 1.0 / 35
}

// syntheticSlant is the slant of a synthetic italic: the share of the
// height of a point above the baseline that it moves to the right. It is
// the slant of the matrix of fontconfig, and of internal/metafile.
const syntheticSlant = 0.2

// syntheticItalic reports whether the text of a style draws the face id
// in a synthetic italic: the style asks for an italic or an oblique style,
// the face is upright, and the face has no variations that slant it. A
// family without an italic face, such as Tahoma or Lucida Sans Unicode,
// then still draws its italic text slanted, as Office does.
//
// Port: upstream draws with Pango, which slants such a face with the
// matrix of fontconfig.
func (fc *FontConfiguration) syntheticItalic(id svg.FontKey, style *Style) bool {
	if fontStyle(str(style.Get("font_style"))) == svg.FontStyleNormal || fc.db == nil {
		return false
	}
	info, ok := fc.db.Face(id)
	if !ok || info.Style != svg.FontStyleNormal {
		return false
	}
	f := fc.face(id, style)
	return f != nil && len(f.Coords()) == 0
}

// fontVariations returns the variations of a style: the axes of
// font-variation-settings, as get_font_description in
// weasyprint/text/fonts.py sets them, and the axes of the weight, the
// stretch and the style that svg.AutoFontVariations adds.
//
// Port: Pango sets the axis wght of the weight only. The port also sets the
// axes wdth, ital and slnt, as okage does for the text of SVG (okage D57).
func fontVariations(style *Style) []svg.FontVariation {
	if style == nil {
		return nil
	}
	var variations []svg.FontVariation
	if settings, ok := style.Get("font_variation_settings").(Tuple); ok {
		for _, item := range settings {
			pair, ok := item.(Tuple)
			if !ok || len(pair) != 2 || len(str(pair[0])) != 4 {
				continue
			}
			variations = append(variations, svg.NewFontVariation([4]byte([]byte(str(pair[0]))), float32(num(pair[1]))))
		}
	}
	return svg.AutoFontVariations(variations,
		uint16(fontWeight(style.Get("font_weight"))),
		fontStretch(str(style.Get("font_stretch"))),
		fontStyle(str(style.Get("font_style"))))
}

// variationsKey returns a key for variations.
func variationsKey(variations []svg.FontVariation) string {
	var b strings.Builder
	for _, v := range variations {
		b.Write(v.Tag[:])
		b.WriteString(strconv.FormatFloat(float64(v.Value), 'g', -1, 32))
		b.WriteByte(' ')
	}
	return b.String()
}

// covers reports whether the font id draws the character r, within the
// unicode-range of its @font-face rule. It reads the character map that the
// database keeps for each font file, and it does not parse the face (okage
// D57).
func (fc *FontConfiguration) covers(id svg.FontKey, r rune) (ok bool) {
	if rule, ok := fc.faceRules[id]; ok && len(rule.ranges) > 0 {
		in := false
		for _, rg := range rule.ranges {
			if r >= rg[0] && r <= rg[1] {
				in = true
				break
			}
		}
		if !in {
			return false
		}
	}
	defer func() {
		// Port: a panic in the reader of a font is a font that draws
		// nothing.
		if recover() != nil {
			ok = false
		}
	}()
	_, ok = fc.db.NominalGlyph(id, r)
	return ok
}

// fontmap is the Fontmap of go-text of a style: it gives the face of each
// character, as Pango selects it from the font description.
type fontmap struct {
	fc     *FontConfiguration
	style  *Style
	chain  []svg.FontKey
	byFace map[*font.Face]svg.FontKey
	// scales holds the scale of the width of the faces of the chain that
	// draw their family at a share of its width, or is nil (D110).
	scales map[svg.FontKey]float64
	// extents holds the ascent, the descent and the line gap in em of the
	// faces of the chain that draw a font of the table of the fonts of
	// Windows through an alias or a substitute, or is nil (namedExtent).
	extents map[svg.FontKey][3]float64
	// advances holds the font of the table of widths of D114 that the
	// faces of the chain draw, or is nil (FontConfiguration.windowsAdvances).
	advances map[svg.FontKey]windowsAdvanceFont
	// kind and lang are the kind and the language of the East Asian text
	// of the style (eastAsianStyle).
	kind fontdb.Kind
	lang fontdb.Lang
	// browser is true when the style takes the fallback of a browser,
	// with -ivy-font-fallback: browser.
	browser bool
	// variations are the variations of the faces of the style, and
	// variationsKey is their key. newFontmap computes them once.
	variations    []svg.FontVariation
	variationsKey string
	// faces holds the face of each font that the fontmap asked for, and nil
	// for a font that go-text cannot parse.
	faces []fontmapFace
}

// fontmapFace is a font and its face, in a fontmap.
type fontmapFace struct {
	id   svg.FontKey
	face *font.Face
}

// newFontmap returns the fontmap of a style.
func (fc *FontConfiguration) newFontmap(style *Style) *fontmap {
	m := &fontmap{fc: fc, style: style, byFace: map[*font.Face]svg.FontKey{}}
	m.chain, m.scales, m.extents = fc.scaledChain(style)
	m.advances = fc.windowsAdvances[fontStyleCacheKey(style, false)]
	m.kind, m.lang = eastAsianStyle(style)
	if isStr(style.Get("font_fallback"), "browser") {
		// Port: Chromium asks Fontconfig for a font of the character
		// without the families of the text, so the fallback is a font of
		// the generic family sans-serif.
		m.browser, m.kind = true, fontdb.Sans
	}
	m.variations = fontVariations(style)
	m.variationsKey = variationsKey(m.variations)
	return m
}

// windowsAdvanceFont is a font of the table of widths of D114 that a face
// draws, and whether the text is bold.
type windowsAdvanceFont struct {
	family string
	bold   bool
}

// windowsAdvance returns the advance in em of the rune r in the face id,
// and true, when the face draws a font of the table of widths of D114 that
// holds r (ivyfont.WindowsAdvance), such as Liberation Sans for Rockwell
// Condensed.
func (m *fontmap) windowsAdvance(id svg.FontKey, r rune) (float64, bool) {
	f, ok := m.advances[id]
	if !ok {
		return 0, false
	}
	return ivyfont.WindowsAdvance(f.family, f.bold, r)
}

// widthScale returns the scale of the width of the face id in the text of
// the fontmap: the share of its width that the face draws the family
// with, such as 0.82 for Liberation Sans in place of Arial Narrow, and 1
// for any other face (D110).
func (m *fontmap) widthScale(id svg.FontKey) float64 {
	if s, ok := m.scales[id]; ok {
		return s
	}
	return 1
}

// faceExtents returns the ascent, the descent and the line gap of the face
// f of the font id in the text of the fontmap, in em: the metrics of the
// font that the face draws through an alias or a substitute (namedExtent),
// else the metrics of the face (faceExtents and faceLineGap).
func (m *fontmap) faceExtents(id svg.FontKey, f *font.Face) (ascent, descent, gap float64) {
	if e, ok := m.extents[id]; ok {
		return e[0], e[1], e[2]
	}
	ascent, descent = faceExtents(f)
	return ascent, descent, faceLineGap(f)
}

// face returns the face of a font with the variations of the style of the
// fontmap, or nil when the font cannot be parsed. It is face of
// FontConfiguration, without the computation of the variations for each
// call.
func (m *fontmap) face(id svg.FontKey) *font.Face {
	for _, f := range m.faces {
		if f.id == id {
			return f.face
		}
	}
	f := m.fc.faceWith(id, m.variations, m.variationsKey)
	m.faces = append(m.faces, fontmapFace{id, f})
	return f
}

// ResolveFace satisfies shaping.Fontmap. It returns the first face of the
// families that draws r, then the fallback font that the document keeps for
// r (keptFallback), then the fallback font of r (fallback), then the first
// face.
func (m *fontmap) ResolveFace(r rune) *font.Face {
	for _, id := range m.chain {
		if !m.fc.covers(id, r) {
			continue
		}
		if f := m.face(id); f != nil {
			m.byFace[f] = id
			return f
		}
	}
	if len(m.chain) == 0 {
		return nil
	}
	var id int
	if kept, ok := m.keptFallback(r); ok {
		id = int(kept)
	} else {
		id = m.fallback(r)
	}
	if id >= 0 {
		if f := m.face(svg.FontKey(id)); f != nil {
			m.byFace[f] = svg.FontKey(id)
			return f
		}
	}
	for _, id := range m.chain {
		if f := m.face(id); f != nil {
			m.byFace[f] = id
			return f
		}
	}
	return nil
}

// fallback returns the fallback font of the character r, which no face of
// the chain draws, or -1: the East Asian face of the program that draws it
// (eastAsianFallback), then the face of the fallback of a browser
// (browserFallback), then the fallback face of okage. The configuration
// keeps it for the first face of the chain.
func (m *fontmap) fallback(r rune) int {
	key := fallbackKey{first: m.chain[0], r: r, browser: m.browser}
	if fontdb.IsCJK(r) {
		key.kind, key.lang = m.kind, m.lang
	}
	if id, ok := m.fc.fallbacks[key]; ok {
		return id
	}
	id := -1
	if fallback, found := m.eastAsianFallback(r); found {
		id = int(fallback)
	} else if fallback, found := m.browserFallback(r); found {
		id = int(fallback)
	} else if fallback, found := m.fc.db.SelectFallback(r, nil, m.chain); found {
		id = int(fallback)
		// The selector of okage takes the first face that draws r,
		// such as NotoNaskhArabic-Bold.ttf before
		// NotoNaskhArabic-Regular.ttf. Take the face of its family
		// with the weight and the style of the text (D74).
		if base, ok := m.fc.db.Face(m.chain[0]); ok {
			italic := base.Style != svg.FontStyleNormal
			if s, ok := fontdb.Styled(m.fc.db, fallback, base.Weight, italic); ok && fontdb.Draws(m.fc.db, s, r) {
				id = int(s)
			}
		}
	}
	m.fc.fallbacks[key] = id
	return id
}

// keptFallback returns the face of the family that the document of the
// style keeps for r (keepBrowserFallbacks), with the weight, the style and
// the stretch of the style, when the style takes the fallback of a browser.
// It returns false when the document keeps no family for r, and when no
// face of the family draws r.
func (m *fontmap) keptFallback(r rune) (svg.FontKey, bool) {
	if !m.browser {
		return 0, false
	}
	kept := documentFallbacks(m.style)
	if kept == nil {
		return 0, false
	}
	family, ok := kept.families[r]
	if !ok {
		return 0, false
	}
	q := svg.FontQuery{
		Weight:  uint16(fontWeight(m.style.Get("font_weight"))),
		Stretch: fontStretch(str(m.style.Get("font_stretch"))),
		Style:   fontStyle(str(m.style.Get("font_style"))),
	}
	id, ok := m.fc.query(svg.FontFamily{Kind: svg.FontFamilyNamed, Name: family}, q)
	if !ok || !m.fc.covers(id, r) || m.face(id) == nil {
		return 0, false
	}
	return id, true
}

// eastAsianFallback returns the East Asian face of the program that draws
// the East Asian character r, the best for the kind and the language of the
// style (fontdb.EastAsian.Families), with the weight, the style and the
// stretch of the style. A style without a language takes the order of
// fontdb.EastAsian.Families for no language for each character, so that
// the kana and the Han characters of a text take the same face when it
// draws them. It returns false for another character, and when no East
// Asian face draws r.
//
// The East Asian faces come before the other fallback faces, so that a
// Japanese text takes a Japanese font of the system, and not Droid Sans
// Fallback of the module github.com/xo/ivy/fonts, which draws the Han
// characters in their Chinese forms. Without the fonts of the system,
// the program holds no East Asian face, and the fallback does not change
// (D23).
//
// Port: Fontconfig sorts the fonts of the system by the language of the
// text for a fallback. ivy prefers the language and the kind of the text.
func (m *fontmap) eastAsianFallback(r rune) (svg.FontKey, bool) {
	if !fontdb.IsCJK(r) || m.fc.eastAsianFaces().Len() == 0 {
		return 0, false
	}
	q := svg.FontQuery{
		Weight:  uint16(fontWeight(m.style.Get("font_weight"))),
		Stretch: fontStretch(str(m.style.Get("font_stretch"))),
		Style:   fontStyle(str(m.style.Get("font_style"))),
	}
	if m.browser {
		// Port: Fontconfig prefers its own family of the language, and
		// takes the order of its list without a language.
		families := browserEastAsianOrder[:]
		if family, ok := browserEastAsianFamilies[m.lang]; ok {
			families = []string{family}
		}
		for _, family := range families {
			id, ok := m.fc.query(svg.FontFamily{Kind: svg.FontFamilyNamed, Name: family}, q)
			if ok && m.fc.covers(id, r) && m.face(id) != nil {
				return id, true
			}
		}
	}
	for _, id := range m.fc.eastAsianChain(m.kind, m.lang, q) {
		if m.fc.covers(id, r) && m.face(id) != nil {
			return id, true
		}
	}
	return 0, false
}

// browserEastAsianFamilies are the families that the default configuration
// of Fontconfig gives an East Asian character of each language for the
// generic family sans-serif, as Chromium of calibre draws it: MS Gothic,
// the first family of its list in 65-nonlatin.conf, for Japanese, and the
// family of the language for Chinese and Korean, which MS Gothic does not
// cover. Fontconfig sorts the fonts by the language before the order of
// the list. A text without a language takes browserEastAsianOrder.
var browserEastAsianFamilies = map[fontdb.Lang]string{
	fontdb.Japanese:           "MS Gothic",
	fontdb.SimplifiedChinese:  "Microsoft YaHei",
	fontdb.TraditionalChinese: "Microsoft JhengHei",
	fontdb.Korean:             "Malgun Gothic",
}

// browserEastAsianOrder are the East Asian families of the list of
// sans-serif in 65-nonlatin.conf of Fontconfig, in its order, which
// Chromium of calibre takes for a character of a text without a language.
// calibre gives no language to the HTML of an FB2 book, and it ignores
// xml:lang and the language of the package of an EPUB book. The PDF files
// of calibre of gutenberg/epub/pg24264-images-3.epub and
// fbreaderj/fb2/minihelp.zh.fb2 draw most of their Chinese text with MS
// Gothic, and the characters that MS Gothic does not draw with Microsoft
// YaHei.
var browserEastAsianOrder = [...]string{
	"MS Gothic", "Microsoft YaHei", "Microsoft JhengHei",
}

// browserFallbackFamilies are the families that the default configuration
// of Fontconfig prefers for the generic family sans-serif, in its order, in
// 60-latin.conf.
var browserFallbackFamilies = [...]string{
	"DejaVu Sans", "Bitstream Vera Sans", "Verdana", "Arial", "Albany AMT",
	"Luxi Sans", "Nimbus Sans L", "Nimbus Sans", "Helvetica",
	"Lucida Sans Unicode", "BPG Glaho International", "Tahoma",
}

// browserFallback returns the face of the first family of
// browserFallbackFamilies that draws r, with the weight, the style and the
// stretch of the style, when the style takes the fallback of a browser
// (-ivy-font-fallback: browser). Chromium on Linux asks Fontconfig for a
// font that draws the character without the families of the text, so
// Fontconfig gives a font of its families of sans-serif, such as DejaVu
// Sans for Arabic and Tahoma for Thai. It returns false when no such
// family draws r, as without the fonts of the system.
//
// Port: Fontconfig sorts the fonts that draw r by the language of the
// text, then by its families. ivy reads no configuration of Fontconfig
// (D1), and takes the order of its default configuration.
func (m *fontmap) browserFallback(r rune) (svg.FontKey, bool) {
	if !m.browser {
		return 0, false
	}
	q := svg.FontQuery{
		Weight:  uint16(fontWeight(m.style.Get("font_weight"))),
		Stretch: fontStretch(str(m.style.Get("font_stretch"))),
		Style:   fontStyle(str(m.style.Get("font_style"))),
	}
	for _, family := range browserFallbackFamilies {
		id, ok := m.fc.query(svg.FontFamily{Kind: svg.FontFamilyNamed, Name: family}, q)
		if ok && m.fc.covers(id, r) && m.face(id) != nil {
			return id, true
		}
	}
	return 0, false
}

// primary returns the first face of the families that go-text can use, and
// its font, or nil.
func (m *fontmap) primary() (*font.Face, svg.FontKey) {
	for _, id := range m.chain {
		if f := m.face(id); f != nil {
			// The shaper gives the primary face to the runs of the
			// characters that it does not resolve, such as a space, and
			// their font is the font of the face (D110).
			m.byFace[f] = id
			return f, id
		}
	}
	return nil, 0
}

// languageOf returns the language of a style, as Layout.setup of
// weasyprint/text/line_break.py sets it on the context of Pango.
func languageOf(style *Style) language.Language {
	if override := style.Get("font_language_override"); !isStr(override, "normal") && override != nil {
		lang := str(override)
		if iso, ok := lstToISO[strings.ToLower(lang)]; ok {
			lang = iso
		}
		return language.NewLanguage(lang)
	}
	if lang, ok := style.Get("lang").(String); ok && lang != "" {
		return language.NewLanguage(string(lang))
	}
	return language.DefaultLanguage()
}

// browserFallbacks are the fallback fonts that a document keeps: the family
// of the first fallback font of each character, in the order of the
// document.
type browserFallbacks struct {
	// key is the part of the key of fontKey that tells the fonts of the
	// document from the fonts of the other documents.
	key      string
	families map[rune]string
}

// browserFallbacksKey is the key of the browserFallbacks of a document in
// the cache of its StyleContext.
type browserFallbacksKey struct{}

// browserFallbacksID numbers the documents that keep fallback fonts, so
// that their texts do not share the shaped texts of a FontConfiguration.
var browserFallbacksID atomic.Int64

// maxKeptFallbacks bounds the characters whose fallback font a document
// keeps.
const maxKeptFallbacks = 1 << 16

// documentFallbacks returns the fallback fonts that the document of a style
// keeps, or nil.
func documentFallbacks(style *Style) *browserFallbacks {
	ctx := style.Context()
	if ctx == nil || ctx.Cache == nil {
		return nil
	}
	kept, _ := ctx.Cache[browserFallbacksKey{}].(*browserFallbacks)
	return kept
}

// keepBrowserFallbacks makes the text of the document of root keep the
// first fallback font of each character, when its style takes the fallback
// of a browser (-ivy-font-fallback: browser). styleFor gives the computed
// styles, and fc is the font configuration of the document. The book calls
// it for each document before its layout, so that the parts of a document
// that the layout lays out at the same time keep the same fonts.
//
// Chromium keeps the fallback font of a character for the rest of the
// document, whatever the language, the weight or the style of the text
// that comes later. Probes of calibre of 2026-12-27 showed it: after a bold
// Chinese 紅 in Microsoft YaHei, the 紅 of a text without a language takes
// Microsoft YaHei and not MS Gothic, and so does the 紅 of a Japanese
// text. After a 紅 of a text without a language in MS Gothic, a Chinese 紅
// takes MS Gothic. Each character keeps its own font, and the next
// document of the spine starts again. The heading 紅樓夢 of
// gutenberg/epub/pg24264-images-3.epub shows it.
//
// The face of the kept family takes the weight, the style and the stretch
// of each text.
func keepBrowserFallbacks(root *Element, styleFor *StyleFor, fc *FontConfiguration) {
	if root == nil || styleFor == nil || fc == nil {
		return
	}
	type task struct {
		e     *Element
		text  string
		style *Style
	}
	kept := &browserFallbacks{families: map[rune]string{}}
	maps := map[*Style]*fontmap{}
	var visited []*Style
	scan := func(text string, style *Style) {
		if !isStr(style.Get("font_fallback"), "browser") {
			return
		}
		m := maps[style]
		for _, r := range text {
			if r < 0x80 || len(kept.families) >= maxKeptFallbacks || unicode.IsSpace(r) {
				continue
			}
			if _, ok := kept.families[r]; ok {
				continue
			}
			if m == nil {
				m = fc.newFontmap(style)
				maps[style] = m
			}
			if len(m.chain) == 0 || slices.ContainsFunc(m.chain, func(id svg.FontKey) bool { return fc.covers(id, r) }) {
				continue
			}
			id := m.fallback(r)
			if id < 0 || id >= fc.base {
				// A font of an @font-face rule is not a fallback font of
				// the program.
				continue
			}
			if face, ok := fc.db.Face(svg.FontKey(id)); ok && len(face.Families) > 0 {
				kept.families[r] = face.Families[0].Name
			}
		}
	}
	stack := []task{{e: root}}
	for len(stack) > 0 {
		t := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if t.e == nil {
			scan(t.text, t.style)
			continue
		}
		style := styleFor.Get(t.e, "")
		if style == nil || tupleHas(style.Get("display"), "none") {
			continue
		}
		visited = append(visited, style)
		for i := len(t.e.Children) - 1; i >= 0; i-- {
			c := t.e.Children[i]
			if c.Tail != "" {
				stack = append(stack, task{text: c.Tail, style: style})
			}
			stack = append(stack, task{e: c})
		}
		if t.e.Text != "" {
			stack = append(stack, task{text: t.e.Text, style: style})
		}
	}
	if len(kept.families) == 0 {
		return
	}
	kept.key = "\x00kept" + strconv.FormatInt(browserFallbacksID.Add(1), 10)
	ctx := visited[0].Context()
	if ctx == nil {
		return
	}
	if ctx.Cache == nil {
		ctx.Cache = map[any]any{}
	}
	ctx.Cache[browserFallbacksKey{}] = kept
	// The keys of the fonts that the cascade and the fontmaps above computed
	// do not tell the document.
	for _, style := range visited {
		style.fontKeysSet = 0
		style.fonts = nil
	}
}
