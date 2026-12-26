# D128. The package comic reads CBR with the RAR reader of magic

Status: Decided.

A CBR file is a comic book archive in RAR. `docs/API.md` planned it as the
module `comic/cbr`, because point 2 of D6 gives a module of its own to a
package that needs a heavy outside dependency, and RAR then needed one,
such as nwaples/rardecode.

## The facts

1. magic v0.13.0, tagged on 2026-12-25, holds the package `compress/rar`.
   It is a port of the Rust crate rars, under the Apache License 2.0. It
   reads every version of RAR from 1.3 to 7, with solid archives, encrypted
   files and encrypted headers. It also writes archives.
2. `compress/rar` is in the main module of magic, which ivy requires
   already. ivy needs no outside package and no new module for it (D7,
   D8).
3. magic detects a CBR file as a RAR archive. Its package `container`
   names CBZ, but not CBR.

## The decision

On 2026-12-26 a maintainer asked for CBR in the package `comic`:

1. `comic` reads CBR with `compress/rar` of magic. The module `comic/cbr`
   of `docs/API.md` goes. `comic.Format` lists the extension `cbr` and the
   MIME types `application/vnd.comicbook-rar` and `application/x-cbr`.
2. `comic` asks for a password as it does for CBZ (D12). It takes the
   limits of `ivy.Config`: `MaxObjects` for the files, and `MaxMemory` for
   a file and for the dictionary of RAR 5.
3. A file of a solid archive needs the files before it. Each page reads
   its whole file once, and `comic` keeps the last file, so that pages read
   in order decode each file once.
4. `ivy` requires magic v0.13.0.

CB7 still needs a decoder of 7z, and CBA a decoder of ACE. Neither is in
magic. Each is a request in "Work for magic" of `docs/BACKLOG.md`.
