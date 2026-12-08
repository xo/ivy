// Copyright (c) 2011-2021, Simon Sapin and contributors.
//
// Use of this source code is governed by the BSD-3-Clause license that can be
// found in the LICENSE file.

// This file ports weasyprint/css/media_queries.py. See
// https://www.w3.org/TR/mediaqueries-4/.

package layout

import (
	"slices"
	"strings"

	"github.com/xo/okage/tinycss2"
)

// evaluateMediaQuery is evaluate_media_query in
// weasyprint/css/media_queries.py. It reports whether the query list matches
// the media type of the device.
//
// Port: the device can have more than one media type, separated by commas,
// such as "screen, amzn-kf8" for an ebook, and a query "not" and a media
// type, such as "not print", matches a device without that media type.
// Upstream has one media type, and does not read "not".
func evaluateMediaQuery(queryList []string, deviceMediaType string) bool {
	// TODO: actual support for media queries, not just media types
	if slices.Contains(queryList, "all") {
		return true
	}
	var types []string
	for t := range strings.SplitSeq(deviceMediaType, ",") {
		types = append(types, strings.ToLower(strings.TrimSpace(t)))
	}
	for _, query := range queryList {
		if negated, ok := strings.CutPrefix(query, "not "); ok {
			if !slices.Contains(types, negated) {
				return true
			}
			continue
		}
		if slices.Contains(types, query) {
			return true
		}
	}
	return false
}

// parseMediaQuery is parse_media_query in weasyprint/css/media_queries.py.
// It returns the media types of a query, and false for None.
func parseMediaQuery(log *logger, tokens []tinycss2.Node) ([]string, bool) {
	tokens = removeWhitespace(tokens)
	if len(tokens) == 0 {
		return []string{"all"}, true
	}
	var media []string
	if ident, ok := tokens[0].(*tinycss2.IdentToken); ok && ident.LowerValue == "only" {
		tokens = tokens[1:]
	}
	for _, part := range splitOnComma(tokens) {
		if len(part) == 1 {
			if ident, ok := part[0].(*tinycss2.IdentToken); ok {
				media = append(media, ident.LowerValue)
				continue
			}
		}
		// Port: upstream does not read "not" and a media type, such as
		// "not print".
		if len(part) == 2 {
			not, ok1 := part[0].(*tinycss2.IdentToken)
			ident, ok2 := part[1].(*tinycss2.IdentToken)
			if ok1 && ok2 && not.LowerValue == "not" {
				media = append(media, "not "+ident.LowerValue)
				continue
			}
		}
		log.warning("Expected a media type, got %q", tinycss2.Serialize(part))
		return nil, false
	}
	return media, true
}
