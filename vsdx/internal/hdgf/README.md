# The port of POI HDGF

This folder is a port of the stream layers of the package
`org.apache.poi.hdgf` of Apache POI, at the commit
8d9b40ac4cb62b1c61759c900fb422abfeac4367 (D94). It reads the stream
VisioDocument of a binary Visio file. The package `vsdx/internal/vsd`
reads its chunks into a drawing.

`LICENSE` and `NOTICE` are the files of `legal/` of Apache POI at the same
commit, byte for byte. The port is under the Apache License 2.0.

| File | Source |
| --- | --- |
| `diagram.go` | `HDGFDiagram.java`, `extractor/VisioTextExtractor.java` and `exceptions/OldVisioFormatException.java` |
| `pointers.go` | `pointers/Pointer.java`, `PointerFactory.java`, `PointerV5.java` and `PointerV6.java` |
| `streams.go` | `streams/Stream.java`, `StreamStore.java`, `CompressedStreamStore.java`, `PointerContainingStream.java`, `TrailerStream.java`, `ChunkStream.java`, `StringsStream.java` and `UnknownStream.java` |
| `chunks.go` | `chunks/ChunkHeader.java`, `ChunkHeaderV4V5.java`, `ChunkHeaderV6.java`, `ChunkHeaderV11.java`, `ChunkTrailer.java`, `ChunkSeparator.java`, `Chunk.java` and `ChunkFactory.java` |
| `hdgflzw.go` | `HDGFLZW.java` and its base class `org.apache.poi.util.LZWDecompresser` |
| `chunks_parse_cmds.tbl` | `poi-scratchpad/src/main/resources/org/apache/poi/hdgf/chunks_parse_cmds.tbl`, byte for byte |

The table `chunks_parse_cmds.tbl` comes from vsdump. POI takes it under the
Apache License 2.0, and the port takes it under the same license.

The checkout of POI in `upstream/poi` holds only `poi-scratchpad`. The port
of `LZWDecompresser`, which is in the module `poi`, follows the algorithm
that `HDGFLZW` names: a flag byte whose set bits mark literal bytes, codes
of 12 bits of position and 4 bits of length, and a dictionary of 4096
bytes.

The port differs from POI in these ways:

1. A pointer to a stream that the reader already created gets that
   stream, so that a loop of pointers ends. The comment `ivy:` in
   `streams.go` marks it.
2. The limits of `ivy.Limits` bound the streams, the chunks, the
   decompressed bytes and the nesting of the streams. POI throws an
   exception, and the port returns an error that wraps `ivy.ErrLimit` or
   `ivy.ErrFormat`.
3. The port leaves out the writing of the streams and the classes of the
   debug output of POI.
4. A chunk of the type 0x2d, a name of a name list, has no separator. POI
   gives a separator to such a name at the level 3, and then reads the
   next chunk 4 bytes too far. The comment `ivy:` in `chunks.go` marks it.
5. From Visio 2000, the reader skips the bytes 0 before the header of a
   chunk. Some chunks have 4 bytes 0 after them that the rules of POI do
   not give, and POI then reads the bytes 0 as a header. The comment
   `ivy:` in `streams.go` marks it.
