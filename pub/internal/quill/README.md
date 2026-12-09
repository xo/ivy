# The port of POI HPBF

This folder is a port of the package `org.apache.poi.hpbf.model` of Apache
POI, at the commit 8d9b40ac4cb62b1c61759c900fb422abfeac4367 (D94), with the
notes of "A Guide to the Publisher File Format" of POI. It reads the parts
of the stream `Quill/QuillSub/CONTENTS` of a Publisher file.

`LICENSE` and `NOTICE` are the files of Apache POI at the same commit. The
port is under the Apache License 2.0.

| File | Source |
| --- | --- |
| `quill.go` | `model/QuillContents.java` and `model/qcbits/QCBit.java` |
| `plc.go` | `model/qcbits/QCPLCBit.java` |
| `text.go` | `model/qcbits/QCTextBit.java` |
| `next.go` | the code of ivy, not a port |

The port differs from POI in these ways (D101):

1. POI reads the 20 entries of the first table of the parts. `next.go`
   follows the tables that the first table chains, as the files of the
   corpus hold them, and stops at a table that it already read. The
   comment `ivy:` in `next.go` marks it.
2. The limits of `ivy.Config` bound the number of the parts. POI has no
   limit.
