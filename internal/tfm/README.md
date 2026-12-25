# tfm

This folder is a copy of [github.com/go-tex/tfm](https://github.com/go-tex/tfm)
at the commit `009ed36c1f1daff8a9babe90f39c62800ace95ec`, the tag `v0.1.1`,
under the BSD-3-Clause license in `LICENSE` (D7, D122). The rules for a copy
are in [`docs/UPSTREAM.md`](../../docs/UPSTREAM.md).

It reads a TeX Font Metric file (TFM), which holds the metrics of a font of
TeX and no outlines. It scales the metrics to a size with the arithmetic of
TeX. The engine of TeX in `latex/internal/engine` reads the TFM files of
Latin Modern with it, in `tfm_embed.go` and `tfm_face.go` of the engine.

The code imports only `errors`, `fmt` and `strings` of the standard
library. It uses no cgo, no assembly and no package `unsafe`.

## The files

The folder holds `tfm.go`, `scale.go`, `params.go` and `synthetic_test.go`
of upstream, with the same names. The copy has no change of them.

The copy leaves out these files of upstream:

| File | Why |
| --- | --- |
| `notice_test.go`, `oracle_test.go`, `security_test.go`, `tfm_test.go` and the folder `testdata` | They read the TFM files of Computer Modern in `testdata`, the output of tectonic, or the module golang.org/x/mod, which ivy does not require |
| `README.md`, the folders `.github` and `tools` | They are not code of the package |

The files of ivy start with `ivy_`. An update of the copy keeps them:

| File | What it holds |
| --- | --- |
| `ivy_test.go` | the fuzz test of `Parse`, with the TFM files of the engine as seeds (D5, D41), and `patch` of `security_test.go`, which `synthetic_test.go` calls |
