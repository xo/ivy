// Package smartart lays out a diagram of SmartArt whose file holds no
// drawing, from the data model, the layout definition, the style and the
// colors of the diagram, as ECMA-376 Part 1, 21.4 describes them (D76).
//
// The layout walks the layout definition over the points of the data model
// and makes a tree of layout nodes. Each node takes its size and its place
// from its constraints and from the algorithm of its parent, such as lin or
// snake. The package gives the shapes of the tree as a part dsp:drawing, so
// the code of internal/drawingml that draws the drawing of a diagram draws
// them too.
package smartart
