// Package smartart lays out a diagram of SmartArt from the data model, the
// layout definition, the style and the colors of the diagram, as ECMA-376
// Part 1, 21.4 describes them (D76).
//
// The layout walks the layout definition over the points of the data model
// and makes a tree of layout nodes. Each node takes its size and its place
// from its constraints and from the algorithm of its parent, such as lin or
// snake. The package gives the shapes of the tree as a part dsp:drawing, so
// the code of internal/drawingml that draws the drawing of a diagram draws
// them too.
//
// A file keeps a drawing of each diagram, and ivy draws that drawing when
// it agrees with the data model. PowerPoint lays out a diagram again from
// its data model when it opens a file, so a stale drawing does not show in
// PowerPoint (D89). Stale holds the rule and the evidence of the files of
// the review: a drawing is stale when it is empty, when it holds a shape
// or a word that the data model lacks, when a node has no presentation
// point, when a shape has no fill, or when text has the color of the fill
// of its shape.
package smartart
