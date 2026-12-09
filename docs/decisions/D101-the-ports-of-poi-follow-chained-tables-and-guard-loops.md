# D101. The ports of POI follow chained tables and guard against loops

Status: Decided.

D94 ports the stream layers of HDGF and HPBF of Apache POI into
`vsdx/internal/hdgf` and `pub/internal/quill`. `docs/UPSTREAM.md` makes a
deliberate difference between a port and its source a decision of the
maintainers. Phase 10 found two such differences:

1. POI reads the 20 entries of the first table of the parts of
   `Quill/QuillSub/CONTENTS`. The Publisher files of the corpus chain more
   tables after it, and the text of a file can be in them.
2. POI follows the pointers of the stream `VisioDocument` with no check.
   A file can hold pointers that make a loop, and then the reader does not
   stop.

## The decision

The maintainers decided on 2026-12-09 that the ports keep these
differences:

1. `pub/internal/quill` follows every chained table of the parts of
   CONTENTS.
2. `vsdx/internal/hdgf` stops at a pointer that it already followed, and
   takes its limits from `ivy.Config`, as each decoder does (D5).

The `README.md` of each port lists its differences, and an `ivy:` comment
marks each one in the code.
