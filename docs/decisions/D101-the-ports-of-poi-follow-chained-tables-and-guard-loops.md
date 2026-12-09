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

On the same day the maintainers added two differences of
`vsdx/internal/hdgf`, which the drawing of `poi/vsd/44501e.vsd` needs:

3. A chunk of the type 0x2d, a name of a name list, has no separator. POI
   reads a separator after such a name, and then reads the next chunk 4
   bytes too far.
4. From Visio 2000, the reader skips the bytes 0 before the header of a
   chunk. POI reads such bytes as a header.

The `README.md` of each port lists its differences, and an `ivy:` comment
marks each one in the code.
