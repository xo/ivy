package engine

import (
	"errors"
	"strings"
	"testing"

	"github.com/xo/ivy"
)

// TestIvyLimits makes sure that each limit of ivy.Config bounds a run, and
// that a run inside the limit is not stopped (D125).
func TestIvyLimits(t *testing.T) {
	t.Parallel()
	faces := latinModern(t)
	for _, test := range []struct {
		name string
		src  string
		// low and high are the options of a run past the limit and of a
		// run inside it.
		low, high RunOptions
	}{
		{
			// a loop that defines a control sequence on each turn
			name: "names",
			src: `\count1=0 \def\l{\advance\count1 by1 \expandafter\def\csname c\the\count1\endcsname{y}%
\ifnum\count1<3000 \expandafter\l\fi}\l x\bye`,
			low:  RunOptions{MaxObjects: 1000},
			high: RunOptions{MaxObjects: 10000},
		},
		{
			// a replacement text that doubles on each \edef
			name: "tokens",
			src:  strings.Repeat(`\edef\x{\x\x}`, 12) + `x\bye`,
			low:  RunOptions{MaxObjects: 1000},
			high: RunOptions{MaxObjects: 10000},
		},
		{
			// a paragraph of 300 words
			name: "paragraph",
			src:  `\def\a{x x x x x x x x x x }` + strings.Repeat(`\a`, 30) + `\bye`,
			low:  RunOptions{MaxMemory: 100 * parNodeBytes},
			high: RunOptions{MaxMemory: 10000 * parNodeBytes},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			src := test.src
			if test.name == "tokens" {
				src = `\def\x{a}` + src
			}
			test.low.Faces, test.high.Faces = faces, faces
			if _, err := Compile(t.Context(), []byte(src), test.low); !errors.Is(err, ivy.ErrLimit) {
				t.Errorf("expected ErrLimit, got: %v", err)
			}
			doc, err := Compile(t.Context(), []byte(src), test.high)
			if err != nil {
				t.Fatal(err)
			}
			if doc.PageCount() == 0 {
				t.Error("expected a page")
			}
		})
	}
}

// TestIvyStepLimit makes sure that MaxObjects bounds the steps of
// expansion: a loop of many turns stops before the text after it.
func TestIvyStepLimit(t *testing.T) {
	t.Parallel()
	src := []byte(`\count1=0 \def\l{\advance\count1 by1 \ifnum\count1<200000 \expandafter\l\fi}\l x\bye`)
	low, err := Compile(t.Context(), src, RunOptions{Faces: latinModern(t), MaxObjects: 1000})
	if err != nil && !errors.Is(err, ivy.ErrFormat) {
		t.Fatal(err)
	}
	if low != nil && (low.e.tripCeiling == "" || low.PageCount() > 0 && strings.Contains(glyphText(drawGlyphs(t, low, 0)), "x")) {
		t.Errorf("expected the loop to stop before the text, got the ceiling %q", low.e.tripCeiling)
	}
	high, err := Compile(t.Context(), src, RunOptions{Faces: latinModern(t), MaxObjects: 100000})
	if err != nil {
		t.Fatal(err)
	}
	if high.e.tripCeiling != "" || !strings.Contains(glyphText(drawGlyphs(t, high, 0)), "x") {
		t.Errorf("expected the text and no ceiling, got the ceiling %q", high.e.tripCeiling)
	}
	// the steps of the formats do not count against the limit
	short, err := Compile(t.Context(), []byte(`\documentclass{article}\begin{document}x\end{document}`),
		RunOptions{Faces: latinModern(t), MaxObjects: 100})
	if err != nil {
		t.Fatal(err)
	}
	if short.e.tripCeiling != "" || !strings.Contains(glyphText(drawGlyphs(t, short, 0)), "x") {
		t.Errorf("expected the text and no ceiling, got the ceiling %q", short.e.tripCeiling)
	}
}

// TestIvyLimitValues makes sure that the default limits of ivy.Config keep
// the ceilings of the engine.
func TestIvyLimitValues(t *testing.T) {
	t.Parallel()
	steps, noProgress := stepLimits(ivy.DefaultMaxObjects)
	if steps != maxExpandSteps || noProgress != tightLoopSteps {
		t.Errorf("expected the ceilings of the engine, got %d and %d", steps, noProgress)
	}
	if steps, _ := stepLimits(0); steps != 0 {
		t.Errorf("expected no limit, got %d", steps)
	}
	e := &Engine{eq: map[string]*meaning{}}
	e.setLimits(ivy.DefaultMaxObjects, ivy.DefaultMaxMemory)
	if e.nameLimit() != maxControlSequences || e.tokenListLimit() != maxTokenList || e.parNodeLimit() != maxParNodes {
		t.Errorf("expected the ceilings of the engine, got %d, %d and %d", e.nameLimit(), e.tokenListLimit(), e.parNodeLimit())
	}
}
