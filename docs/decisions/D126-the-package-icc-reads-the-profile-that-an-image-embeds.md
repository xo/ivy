# D126. The package icc reads the profile that an image embeds

Status: Decided. Amends D61.

Item 10 of D61 says that ivy reads no ICC profile that a JPEG, PNG or WebP
file embeds, and that the package `icc` exports no function that finds an
embedded profile. iv reads the profile itself, and then gives it to
`icc`. Round 25 of the review proposed a function that finds the profile,
so that iv and other programs do not need a reader of their own.

## The decision

The maintainers decided on 2026-12-25:

1. The package `icc` exports `func Embedded(data []byte) ([]byte, error)`.
   It returns the bytes of the ICC profile that an image file embeds:
   - the APP2 segments `ICC_PROFILE` of JPEG, which can split one profile
     across several segments,
   - the `iCCP` chunk of PNG, which holds the profile compressed,
   - the TIFF tag 34675,
   - the `ICCP` chunk of WebP.
2. If the file embeds no profile, `Embedded` returns nil and no error. If
   the file is not one of these four formats, it also returns nil and no
   error.
3. A file that is damaged gives an error that wraps `ivy.ErrFormat`. A
   profile that is larger than the limit of `icc` for a profile gives an
   error that wraps `ivy.ErrLimit`. `Embedded` never makes the package
   panic.
4. `Embedded` returns the bytes and does not parse them. A program gives
   the bytes to the function of `icc` that reads a profile.
5. `Embedded` reads the image file in pure Go, with the decoders of the
   standard library or of okage and magic where they give the chunk, under
   D1, D7 and D8.

This replaces item 10 of D61. Item 2 of "Left by the package icc" in
`docs/BACKLOG.md` holds the work until a round builds it.
