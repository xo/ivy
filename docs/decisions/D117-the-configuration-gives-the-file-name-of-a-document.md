# D117. The configuration gives the file name of a document

Status: Decided.

Excel prints the field &F of a header or a footer as the file name of the
workbook. Word has the field FILENAME, and PowerPoint can put the file name
in a footer. ivy opens a document from its bytes, so it does not know the
name, and it prints these fields empty. Round 16 of the review found the
missing footer of `poi/xlsx/45540-classic-header.xlsx`.

## The decision

The maintainers decided on 2026-12-17:

1. `ivy.Config` holds an optional file name of the document, without its
   folder, such as `report.xlsx`. A program that knows the name gives it.
2. The fields of a format that print the file name print this name. Without
   it, they stay empty, as today.
3. The name is only text for these fields. ivy does not open a file by
   this name, and it does not take the type of the file from it (D8).

The field and its comment go in `docs/API.md` before the code, as D11
asks.

Round 18 of the review built it as `ivy.Config.Name`. On 2026-12-17 the
maintainers added:

4. The field &F of Excel and the field FILENAME of Word print the name
   without its extension, as Excel and Word print it on Windows, which
   hides the known extensions. The fields of OpenDocument print the whole
   name, unless the field asks for the name without the extension.
5. A field FILENAME in the body of a Word document keeps the result that
   Word stored in the file. A field in a header or a footer prints the
   name, as Word does.
