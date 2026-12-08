// pdfjs.mjs draws one page of a PDF file with pdf.js, for the review of
// ivy. node runs it:
//
//	node pdfjs.mjs MODULES PDF PAGE OUT DPI [PASSWORD]
//
// MODULES is the folder node_modules that holds pdfjs-dist and
// @napi-rs/canvas. PAGE counts from 1. The page is the CropBox with its
// rotation, on white, as MuPDF draws it. The annotations draw their
// appearance streams, the fields of a form too.
import fs from "node:fs";
import path from "node:path";
import { createRequire } from "node:module";
import { pathToFileURL } from "node:url";

const [modulesArg, file, pageArg, out, dpiArg, password] = process.argv.slice(2);
const modules = path.resolve(modulesArg);
const base = path.join(modules, "pdfjs-dist");
const pdfjs = await import(pathToFileURL(path.join(base, "legacy", "build", "pdf.mjs")).href);
const { createCanvas } = createRequire(path.join(modules, "..", "x.js"))("@napi-rs/canvas");

const doc = await pdfjs.getDocument({
  data: new Uint8Array(fs.readFileSync(file)),
  password: password || undefined,
  standardFontDataUrl: path.join(base, "standard_fonts") + path.sep,
  cMapUrl: path.join(base, "cmaps") + path.sep,
  cMapPacked: true,
  useSystemFonts: false,
  isEvalSupported: false,
  verbosity: 0,
}).promise;
const page = await doc.getPage(Number(pageArg));
const vp = page.getViewport({ scale: Number(dpiArg) / 72 });
const canvas = createCanvas(Math.max(1, Math.ceil(vp.width)), Math.max(1, Math.ceil(vp.height)));
const ctx = canvas.getContext("2d");
ctx.fillStyle = "white";
ctx.fillRect(0, 0, canvas.width, canvas.height);
await page.render({ canvasContext: ctx, viewport: vp, annotationMode: pdfjs.AnnotationMode.ENABLE }).promise;
fs.writeFileSync(out, canvas.toBuffer("image/png"));
await doc.destroy();
// node can fail as it ends after the canvas of @napi-rs, so the script
// ends here, after the image.
process.exit(0);
