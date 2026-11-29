# D75. The module fonts holds the slanted and the small capital faces of Latin Modern

Status: Decided.

On 2026-11-26 go-tex/engine bound the font switches of LaTeX to more faces
of Latin Modern Roman: `\slshape`, `\scshape`, `\bfseries\itshape`,
`\bfseries\slshape` and `\scshape\slshape`. ivy took this engine on
2026-11-29, in `latex/internal/engine/nfss.go` and `ivy_fonts.go`. The
module `fonts` held none of these faces, so the engine set them in the
nearest face that it had, such as the upright face for `\slshape`.
Question 32 asked whether the module holds them.

## The facts

1. The folder `fonts/lm` of go-tex/engine, at the commit
   `a29375ee1625334e2642e2757598346d4c954cac`, holds 9 more files of Latin
   Modern Roman 2.004:
   - the slanted shape at five optical sizes: `lmromanslant8-regular`,
     `lmromanslant9-regular`, `lmromanslant10-regular`,
     `lmromanslant12-regular` and `lmromanslant17-regular`;
   - the bold slanted shape at one size: `lmromanslant10-bold`;
   - the small capitals at one size: `lmromancaps10-regular` and
     `lmromancaps10-oblique`;
   - the bold italic shape at one size: `lmroman10-bolditalic`.
2. The 9 files have 1053860 bytes, about 1.1 MB. They have the same
   SHA-256 as the files of TeX Live 2026.
3. The files are under the GUST Font License, as the files of D65 and D72
   are. The MANIFEST of Latin Modern in `fonts/lm` already lists them.
4. The package `latex` finds each face by the name of its file in
   `Config.Fonts` or `Config.TeX`, so the faces need no change of code.

## The decision

The module `fonts` holds the 9 files in `fonts/lm`, and `fonts.TeX` gives
them. The module grows from about 19.1 MB to about 20.1 MB.
`fonts/README.md` lists each file with its size and its SHA-256, and
`fonts/fonts_test.go` makes sure of them.

The maintainers chose this on 2026-11-29.
