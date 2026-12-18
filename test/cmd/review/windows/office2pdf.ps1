<#
.SYNOPSIS
Exports each file of Microsoft Office in a folder to PDF, or each page of
it to a PNG image, for the visual review of ivy.

.DESCRIPTION
office2pdf.ps1 opens each file of the folder -Source with Word, Excel,
PowerPoint, Visio or Publisher, by its extension, through COM. It opens the
file read only, without a window, without prompts and with the macros off,
and exports it to <Out>\<relative path>.pdf. It writes one line for each
file to <Out>\export.tsv and a log to <Out>\export.log.

With -Png, the application draws each page itself, with its own renderer,
to <Out>\<relative path>.p<N>.png, with N from 1 (D109). PowerPoint
exports each slide with Slide.Export, Visio each page with Page.Export, and
Publisher each page with Page.SaveAsPicture. Word and Excel cannot export a
page as an image, so -Png skips their files. The pages are the pages of the
PDF file: PowerPoint leaves out a hidden slide, even when the print options
of the presentation print hidden slides, and Visio leaves out a background
page. A side of an image of PowerPoint is the side of the slide in points,
times -Dpi / 72, rounded up, as MuPDF draws the PDF file. Visio draws the
page at -Dpi dots per inch, and Publisher at 96, 150 or 300 dots per inch.
export.tsv then has a column more, the number of the pages.

A file that fails, hangs or asks a question does not stop the run. Each
file has a time of -TimeoutSeconds. At the end of that time, a watchdog
kills the application, and the next file starts it again. After each
failure, the script closes the application and starts it again.

The script skips a file whose PDF file exists, or with -Png the image of
its first page, unless -Force is given. It exits with 0 when it finished,
even if some files failed, and with 1 when its parameters are wrong.

It runs in Windows PowerShell 5.1 and later, with Office installed. It
needs no console and asks nothing.

.PARAMETER Source
The folder of the files, such as a copy of test/review/cache/files or the
folder that "review bundle" writes.

.PARAMETER Out
The folder of the PDF files or of the images, export.tsv and export.log.

.PARAMETER Passwords
A TSV file of the passwords: on each line, the relative path of a file
with slashes, a tab and its password. "review bundle" writes it as
passwords.tsv.

.PARAMETER TimeoutSeconds
The time that one file can take. The default is 180.

.PARAMETER Force
Export each file again, even if its PDF file or its images exist.

.PARAMETER Png
Export each page of the files of PowerPoint, Visio and Publisher to a PNG
image, and skip the other files.

.PARAMETER Dpi
The resolution of the images of -Png, in dots per inch. The default is 96,
the default of the review.

.EXAMPLE
powershell -NoProfile -ExecutionPolicy Bypass -File office2pdf.ps1 -Source C:\ivy\files -Out C:\ivy\out\msoffice -Passwords C:\ivy\files\passwords.tsv

.EXAMPLE
powershell -NoProfile -ExecutionPolicy Bypass -File office2pdf.ps1 -Source C:\ivy\files -Out C:\ivy\out\msoffice-png -Passwords C:\ivy\files\passwords.tsv -Png
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)] [string] $Source,
    [Parameter(Mandatory = $true)] [string] $Out,
    [string] $Passwords = '',
    [int] $TimeoutSeconds = 180,
    [switch] $Force,
    [switch] $Png,
    [int] $Dpi = 96
)

Set-StrictMode -Version 2
$ErrorActionPreference = 'Stop'

# The numeric constants of the object models of Office. Each one names its
# enumeration in the VBA reference of Microsoft.
$msoAutomationSecurityForceDisable = 3  # MsoAutomationSecurity: no macro runs, and no alert shows
$wdAlertsNone = 0                       # WdAlertLevel: no alert or message box
$wdFormatPDF = 17                       # WdSaveFormat
$wdRevisionsViewFinal = 0               # WdRevisionsView: the text with the revisions applied
$wdDoNotSaveChanges = 0                 # WdSaveOptions
$xlUpdateLinksNever = 0                 # UpdateLinks of Workbooks.Open: do not update the links
$xlTypePDF = 0                          # XlFixedFormatType
$ppAlertsNone = 1                       # PpAlertLevel
$msoTrue = -1                           # MsoTriState
$msoFalse = 0                           # MsoTriState
$ppSaveAsPDF = 32                       # PpSaveAsFileType
$visOpenRO = 0x2                        # VisOpenSaveArgs: read only
$visOpenDontList = 0x8                  # VisOpenSaveArgs: not in the recent files
$visOpenMacrosDisabled = 0x80           # VisOpenSaveArgs: macros off
$visOpenNoWorkspace = 0x100             # VisOpenSaveArgs: no workspace
$visFixedFormatPDF = 1                  # VisFixedFormatTypes
$visDocExIntentPrint = 1                # VisDocExIntent
$visPrintAll = 0                        # VisPrintOutRange
$IDNO = 7                               # AlertResponse of Visio: answer No to each alert
$pbDoNotSaveChanges = 3                 # PbSaveOptions
$pbFixedFormatTypePDF = 2               # PbFixedFormatType
$pbIntentCommercial = 4                 # PbFixedFormatIntent: the page size of the publication
$visRasterUseCustomResolution = 3       # VisRasterExportResolution
$visRasterPixelsPerInch = 0             # VisRasterExportResolutionUnits
$visRasterFitToSourceSize = 2           # VisRasterExportSize: the size of the page at the resolution
$visRasterPixel = 0                     # VisRasterExportSizeUnits
$pbPictureResolutionWeb_96dpi = 1       # PbPictureResolution. 0 is the default, 150 dpi
$pbPictureResolutionDesktopPrint_150dpi = 2
$pbPictureResolutionCommercialPrint_300dpi = 3

# A password for a file without one: an application then fails on a file
# that has a password, and does not ask for it.
$noPassword = 'ivy-review-no-password'

# The applications, with the extensions of their files. Publisher has a
# single document interface, so it starts again for each file. Png says
# whether the application can export a page as an image.
$Apps = @(
    @{ Name = 'Word'; ProgId = 'Word.Application'; Process = 'WINWORD'; PerFile = $false; Png = $false
       Exts = @('docx', 'dotx', 'docm', 'dotm', 'doc', 'dot', 'rtf', 'odt', 'ott') },
    @{ Name = 'Excel'; ProgId = 'Excel.Application'; Process = 'EXCEL'; PerFile = $false; Png = $false
       Exts = @('xlsx', 'xltx', 'xlsm', 'xltm', 'xls', 'xlt', 'ods', 'ots', 'csv') },
    @{ Name = 'PowerPoint'; ProgId = 'PowerPoint.Application'; Process = 'POWERPNT'; PerFile = $false; Png = $true
       Exts = @('pptx', 'potx', 'ppsx', 'pptm', 'ppsm', 'ppt', 'pps', 'pot', 'odp', 'otp') },
    @{ Name = 'Visio'; ProgId = 'Visio.InvisibleApp'; Process = 'VISIO'; PerFile = $false; Png = $true
       Exts = @('vsdx', 'vsdm', 'vstx', 'vstm', 'vsd', 'vst') },
    @{ Name = 'Publisher'; ProgId = 'Publisher.Application'; Process = 'MSPUB'; PerFile = $true; Png = $true
       Exts = @('pub') }
)

# The watchdog kills a process at the end of a time, from a thread of its
# own. A call of COM that waits for the killed application then fails.
Add-Type -TypeDefinition @'
using System;
using System.Diagnostics;
using System.Threading;

public sealed class IvyWatchdog : IDisposable {
    private readonly Timer timer;
    private int fired;

    public IvyWatchdog(int pid, int milliseconds) {
        timer = new Timer(Kill, pid, milliseconds, Timeout.Infinite);
    }

    public bool Fired { get { return Interlocked.CompareExchange(ref fired, 0, 0) != 0; } }

    private void Kill(object state) {
        Interlocked.Exchange(ref fired, 1);
        try { Process.GetProcessById((int)state).Kill(); } catch (Exception) { }
    }

    public void Dispose() { timer.Dispose(); }
}
'@

$utf8 = New-Object System.Text.UTF8Encoding($false)
$missing = [System.Reflection.Missing]::Value

function Write-Log([string] $text) {
    $line = '{0} {1}' -f (Get-Date -Format 'yyyy-MM-dd HH:mm:ss'), $text
    [System.IO.File]::AppendAllText($script:LogFile, $line + "`r`n", $utf8)
}

# Clean returns text for one column of a TSV file.
function Clean([string] $text) {
    if ($null -eq $text) { return '' }
    return ($text -replace "[`t`r`n]+", ' ').Trim()
}

# Write-Result writes the line of a file to export.tsv. With -Png, the line
# has the number of the pages before the error.
function Write-Result([string] $file, [string] $app, [string] $version, [string] $result, [double] $seconds, [string] $err, [string] $pages = '') {
    $cols = @((Clean $file), (Clean $app), (Clean $version), $result, ('{0:0.0}' -f $seconds))
    if ($Png) { $cols += $pages }
    $cols += (Clean $err)
    [System.IO.File]::AppendAllText($script:ResultFile, ($cols -join "`t") + "`r`n", $utf8)
}

# Release releases a COM object, and ignores an object that is gone.
function Release($obj) {
    if ($null -ne $obj -and [System.Runtime.InteropServices.Marshal]::IsComObject($obj)) {
        try { [void][System.Runtime.InteropServices.Marshal]::FinalReleaseComObject($obj) } catch { }
    }
}

# Start-App starts the application app through COM, and returns its state:
# the COM object, the process and the version.
function Start-App($app) {
    $before = @(Get-Process -Name $app.Process -ErrorAction SilentlyContinue | ForEach-Object { $_.Id })
    $com = New-Object -ComObject $app.ProgId
    $proc = $null
    for ($i = 0; $i -lt 50 -and $null -eq $proc; $i++) {
        $proc = Get-Process -Name $app.Process -ErrorAction SilentlyContinue |
            Where-Object { $before -notcontains $_.Id } | Sort-Object StartTime -Descending | Select-Object -First 1
        if ($null -eq $proc) { Start-Sleep -Milliseconds 100 }
    }
    if ($null -eq $proc) {
        Release $com
        throw "the process $($app.Process) of $($app.Name) did not start"
    }
    $state = @{ App = $app; Com = $com; Pid = $proc.Id; Version = '' }
    $dog = [IvyWatchdog]::new([int]$proc.Id, [int](60000))
    try {
        try { $state.Version = '{0} build {1}' -f $com.Version, $com.Build } catch { $state.Version = '' + $com.Version }
        switch ($app.Name) {
            'Word' {
                $com.Visible = $false
                $com.DisplayAlerts = $wdAlertsNone
                $com.AutomationSecurity = $msoAutomationSecurityForceDisable
                # With ScreenUpdating off, SaveAs2 leaves out every border
                # of a paragraph from the PDF file. The text and the pages
                # do not change. So the screen updates stay on, and the
                # window stays hidden.
                $com.ScreenUpdating = $true
            }
            'Excel' {
                $com.Visible = $false
                $com.DisplayAlerts = $false
                $com.AutomationSecurity = $msoAutomationSecurityForceDisable
                $com.AskToUpdateLinks = $false
                $com.EnableEvents = $false
                $com.ScreenUpdating = $false
            }
            'PowerPoint' {
                # PowerPoint refuses Visible = false, so each presentation
                # opens without a window
                $com.DisplayAlerts = $ppAlertsNone
                $com.AutomationSecurity = $msoAutomationSecurityForceDisable
            }
            'Visio' {
                $com.AlertResponse = $IDNO
                $com.EventsEnabled = 0
                try { $com.AutomationSecurity = $msoAutomationSecurityForceDisable } catch { }
            }
            'Publisher' {
                try { $com.AutomationSecurity = $msoAutomationSecurityForceDisable } catch { }
            }
        }
    } finally {
        $dog.Dispose()
    }
    Write-Log "started $($app.Name) $($state.Version), process $($state.Pid)"
    return $state
}

# Stop-App closes the application of state, releases its COM object, and
# kills its process if it still runs.
function Stop-App($state) {
    if ($null -eq $state) { return }
    $dog = [IvyWatchdog]::new([int]$state.Pid, [int](30000))
    try { $state.Com.Quit() } catch { } finally { $dog.Dispose() }
    Release $state.Com
    $state.Com = $null
    [System.GC]::Collect()
    [System.GC]::WaitForPendingFinalizers()
    $proc = Get-Process -Id $state.Pid -ErrorAction SilentlyContinue
    if ($null -ne $proc -and -not $proc.WaitForExit(10000)) {
        try { $proc.Kill() } catch { }
    }
    Write-Log "stopped $($state.App.Name), process $($state.Pid)"
}

# Export-Slides exports each slide of the presentation doc that the PDF file
# shows to the image dir\p<N>.png, and returns the number of the images. The
# PDF file leaves out a hidden slide, even when the print options of the
# presentation print hidden slides (poi/pptx/60810.pptx). A side of an image is the side of the
# slide in points, times -Dpi / 72, rounded up, as MuPDF draws the PDF file.
function Export-Slides($doc, [string] $dir) {
    $setup = $doc.PageSetup
    try {
        $w = [int][Math]::Ceiling($setup.SlideWidth * $Dpi / 72.0 - 0.001)
        $h = [int][Math]::Ceiling($setup.SlideHeight * $Dpi / 72.0 - 0.001)
    } finally {
        Release $setup
    }
    $n = 0
    foreach ($slide in $doc.Slides) {
        try {
            if ($slide.SlideShowTransition.Hidden -eq $msoTrue) { continue }
            $n++
            # FileName, FilterName, ScaleWidth, ScaleHeight in pixels
            $slide.Export((Join-Path $dir ('p{0}.png' -f $n)), 'PNG', $w, $h)
        } finally {
            Release $slide
        }
    }
    return $n
}

# Export-VisioPages exports each foreground page of the drawing doc of the
# Visio application com to the image dir\p<N>.png, at -Dpi dots per inch,
# and returns the number of the images. The PDF file has the same pages: a
# background page shows only behind a foreground page. The settings of the
# raster export belong to the user, so the function gives them back their
# values at the end. It exports nothing when it cannot read them.
function Export-VisioPages($com, $doc, [string] $dir) {
    $set = $com.Settings
    try {
        $r = 0; $x = 0.0; $y = 0.0; $u = 0
        $set.GetRasterExportResolution([ref]$r, [ref]$x, [ref]$y, [ref]$u)
        $s = 0; $w = 0.0; $h = 0.0; $su = 0
        $set.GetRasterExportSize([ref]$s, [ref]$w, [ref]$h, [ref]$su)
        $saved = @{ R = $r; X = $x; Y = $y; U = $u; S = $s; W = $w; H = $h; SU = $su
            Background = $set.RasterExportBackgroundColor; Transparent = $set.RasterExportUseTransparencyColor }
    } catch {
        Release $set
        throw "Visio did not give the settings of its raster export: $($_.Exception.Message)"
    }
    try {
        $set.SetRasterExportResolution($visRasterUseCustomResolution, [double]$Dpi, [double]$Dpi, $visRasterPixelsPerInch)
        $set.SetRasterExportSize($visRasterFitToSourceSize, 0.0, 0.0, $visRasterPixel)
        $set.RasterExportBackgroundColor = 0xFFFFFF
        $set.RasterExportUseTransparencyColor = $false
        $n = 0
        foreach ($page in $doc.Pages) {
            try {
                if ($page.Background -ne 0) { continue }
                $n++
                # Page.Export draws only the area of the visible shapes. A
                # frame of the size of the page, with no line, no shadow and
                # a white fill that is wholly transparent, behind the other
                # shapes, makes it draw the whole page. DynamicsOff of the page
                # and ObjType 4 of the frame keep Visio from routing the
                # connectors again around the frame. The file is read-only,
                # so the change is not saved.
                $frame = $null
                try {
                    $w = $page.PageSheet.CellsU('PageWidth').ResultIU
                    $h = $page.PageSheet.CellsU('PageHeight').ResultIU
                    $page.PageSheet.CellsU('DynamicsOff').FormulaU = 'TRUE'
                    $frame = $page.DrawRectangle(0.0, 0.0, $w, $h)
                    $frame.CellsU('ObjType').FormulaU = '4'
                    foreach ($cell in 'LinePattern', 'ShdwPattern') {
                        $frame.CellsU($cell).FormulaU = '0'
                    }
                    $frame.CellsU('FillPattern').FormulaU = '1'
                    $frame.CellsU('FillForegnd').FormulaU = 'RGB(255,255,255)'
                    $frame.CellsU('FillForegndTrans').FormulaU = '100%'
                    $frame.SendToBack()
                } catch {
                    Write-Log "Visio drew no frame on page $n, so its image holds only the shapes: $($_.Exception.Message)"
                }
                try {
                    $page.Export((Join-Path $dir ('p{0}.png' -f $n)))
                } finally {
                    if ($null -ne $frame) {
                        try { $frame.Delete() } catch { }
                        Release $frame
                    }
                }
            } finally {
                Release $page
            }
        }
        return $n
    } finally {
        try {
            $set.SetRasterExportResolution($saved.R, $saved.X, $saved.Y, $saved.U)
            $set.SetRasterExportSize($saved.S, $saved.W, $saved.H, $saved.SU)
            $set.RasterExportBackgroundColor = $saved.Background
            $set.RasterExportUseTransparencyColor = $saved.Transparent
        } catch {
            Write-Log "Visio did not take back the settings of its raster export: $($_.Exception.Message)"
        }
        Release $set
    }
}

# Export-PubPages exports each page of the publication doc to the image
# dir\p<N>.png, and returns the number of the images. Publisher draws a
# page only at 96, 150 or 300 dots per inch.
function Export-PubPages($doc, [string] $dir) {
    $res = switch ($Dpi) {
        96 { $pbPictureResolutionWeb_96dpi }
        150 { $pbPictureResolutionDesktopPrint_150dpi }
        300 { $pbPictureResolutionCommercialPrint_300dpi }
        default { throw "Publisher draws a page at 96, 150 or 300 dpi, and not at $Dpi dpi" }
    }
    # In the view of two pages, SaveAsPicture draws both pages of a spread
    # in one image. The PDF file has each page apart.
    try { $doc.ViewTwoPageSpread = $false } catch { Write-Log "Publisher kept the view of two pages: $($_.Exception.Message)" }
    $n = 0
    foreach ($page in $doc.Pages) {
        try {
            $n++
            # Filename, pbResolution. The extension gives the format.
            $page.SaveAsPicture((Join-Path $dir ('p{0}.png' -f $n)), $res)
        } finally {
            Release $page
        }
    }
    return $n
}

# Export-File opens the file src with the application of state, and
# exports it to the PDF file dst. With -Png, it exports each page to an
# image in the folder dst instead, and sets $script:Pages to the number of
# the images. It throws an error when it fails.
function Export-File($state, [string] $src, [string] $dst, [string] $password) {
    $com = $state.Com
    $doc = $null
    $pw = $password
    if ($pw -eq '') { $pw = $noPassword }
    try {
        switch ($state.App.Name) {
            'Word' {
                # FileName, ConfirmConversions, ReadOnly, AddToRecentFiles,
                # PasswordDocument, PasswordTemplate. Word takes each
                # parameter by reference, and the binder of PowerShell
                # fails on some of the later ones, such as Revert and
                # Visible, so the call stops after the passwords.
                $doc = $com.Documents.Open($src, $false, $true, $false, $pw, $pw)
                # The PDF shows the document without the markup of the
                # revisions and the comments, as ExportAsFixedFormat does
                # with wdExportDocumentContent.
                try {
                    $doc.ActiveWindow.View.RevisionsView = $wdRevisionsViewFinal
                    $doc.ActiveWindow.View.ShowRevisionsAndComments = $false
                } catch { }
                # ExportAsFixedFormat fails or hangs in the desktop of the
                # scheduled task, and SaveAs2 does not. FileName,
                # FileFormat.
                $doc.SaveAs2([ref]$dst, [ref]$wdFormatPDF)
                $doc.Close([ref]$wdDoNotSaveChanges)
            }
            'Excel' {
                # FileName, UpdateLinks, ReadOnly, Format, Password. Excel
                # refuses to open a file when WriteResPassword or a later
                # parameter is given.
                $doc = $com.Workbooks.Open($src, $xlUpdateLinksNever, $true, $missing, $pw)
                # Type, FileName. The method of the workbook exports each
                # sheet.
                $doc.ExportAsFixedFormat($xlTypePDF, $dst)
                $doc.Close($false)
            }
            'PowerPoint' {
                # PowerPoint takes the password in the name of the file, as
                # "name::password::"
                $name = $src
                if ($password -ne '') { $name = '{0}::{1}::' -f $src, $password }
                # FileName, ReadOnly, Untitled, WithWindow
                $doc = $com.Presentations.Open($name, $msoTrue, $msoFalse, $msoFalse)
                if ($Png) {
                    $script:Pages = Export-Slides $doc $dst
                } else {
                    $doc.SaveAs($dst, $ppSaveAsPDF)
                }
                $doc.Close()
            }
            'Visio' {
                $flags = $visOpenRO + $visOpenDontList + $visOpenMacrosDisabled + $visOpenNoWorkspace
                $doc = $com.Documents.OpenEx($src, $flags)
                if ($Png) {
                    $script:Pages = Export-VisioPages $com $doc $dst
                } else {
                    # FixedFormat, OutputFileName, Intent, PrintRange,
                    # FromPage, ToPage, ColorAsBlack, IncludeBackground,
                    # IncludeDocumentProperties, IncludeStructureTags,
                    # UseISO19005_1
                    $doc.ExportAsFixedFormat($visFixedFormatPDF, $dst, $visDocExIntentPrint, $visPrintAll,
                        1, -1, $false, $true, $true, $true, $false)
                }
                $doc.Saved = $true
                $doc.Close()
            }
            'Publisher' {
                # FileName, ReadOnly, AddToRecentFiles, SaveChanges
                $doc = $com.Open($src, $true, $false, $pbDoNotSaveChanges)
                if ($Png) {
                    $script:Pages = Export-PubPages $doc $dst
                } else {
                    # Format, FileName, Intent, IncludeDocumentProperties
                    # pbIntentPrinting put each A4 page on the Letter paper of
                    # the printer, so the export uses the intent of a
                    # commercial press
                    $doc.ExportAsFixedFormat($pbFixedFormatTypePDF, $dst, $pbIntentCommercial, $true)
                }
                $doc.Close()
            }
        }
    } finally {
        Release $doc
    }
}

# Remove-Pages removes the images base.p<N>.png of an earlier run.
function Remove-Pages([string] $base) {
    $dir = Split-Path -Parent $base
    $leaf = Split-Path -Leaf $base
    Get-ChildItem -LiteralPath $dir -File -ErrorAction SilentlyContinue | Where-Object {
        $_.Name.StartsWith($leaf + '.p') -and $_.Name.EndsWith('.png') -and $_.Name.Length -gt ($leaf.Length + 6) -and
            $_.Name.Substring($leaf.Length + 2, $_.Name.Length - $leaf.Length - 6) -match '^[0-9]+$'
    } | Remove-Item -Force -ErrorAction SilentlyContinue
}

# Check the parameters.
if (-not (Test-Path -LiteralPath $Source -PathType Container)) {
    [Console]::Error.WriteLine("the folder -Source $Source does not exist")
    exit 1
}
if ($Dpi -lt 1) {
    [Console]::Error.WriteLine("-Dpi $Dpi is not a resolution")
    exit 1
}
$Source = (Resolve-Path -LiteralPath $Source).ProviderPath.TrimEnd('\')
New-Item -ItemType Directory -Force -Path $Out | Out-Null
$Out = (Resolve-Path -LiteralPath $Out).ProviderPath.TrimEnd('\')
$script:LogFile = Join-Path $Out 'export.log'
$script:ResultFile = Join-Path $Out 'export.tsv'
if (-not (Test-Path -LiteralPath $script:ResultFile)) {
    $header = "file`tapplication`tversion`tresult`tseconds`terror`r`n"
    if ($Png) { $header = "file`tapplication`tversion`tresult`tseconds`tpages`terror`r`n" }
    [System.IO.File]::WriteAllText($script:ResultFile, $header, $utf8)
}
Write-Log "office2pdf: $Source -> $Out, timeout $TimeoutSeconds s, force $Force, png $Png, $Dpi dpi"
# With -Png, each file exports its images into this folder first.
$tmpPages = Join-Path $Out '.tmp-png'

# Read the passwords.
$pwMap = @{}
if ($Passwords -ne '') {
    foreach ($line in [System.IO.File]::ReadAllLines($Passwords, $utf8)) {
        $parts = $line.Split("`t")
        if ($parts.Count -ge 2 -and $parts[0] -ne '') { $pwMap[$parts[0]] = $parts[1] }
    }
    Write-Log "read $($pwMap.Count) passwords"
}

# The extension of each application.
$appOf = @{}
foreach ($app in $Apps) {
    foreach ($ext in $app.Exts) { $appOf[$ext] = $app }
}

$files = @(Get-ChildItem -LiteralPath $Source -Recurse -File | Where-Object {
    $ext = $_.Extension.TrimStart('.').ToLowerInvariant()
    $appOf.ContainsKey($ext) -and (-not $Png -or $appOf[$ext].Png)
} | Sort-Object FullName)
Write-Log "$($files.Count) files"

# The running applications, by name, and the applications that cannot start.
$running = @{}
$broken = @{}

foreach ($file in $files) {
    $rel = $file.FullName.Substring($Source.Length).TrimStart('\')
    $name = $rel.Replace('\', '/')
    $app = $appOf[$file.Extension.TrimStart('.').ToLowerInvariant()]
    # dst is the PDF file, or with -Png the base name of the images
    $dst = Join-Path $Out ($rel + '.pdf')
    $done = $dst
    if ($Png) {
        $dst = Join-Path $Out $rel
        $done = $dst + '.p1.png'
    }
    if ((Test-Path -LiteralPath $done) -and -not $Force) {
        $why = 'the PDF file exists'
        if ($Png) { $why = 'the images exist' }
        Write-Result $name $app.Name '' 'skipped' 0 $why
        continue
    }
    if ($broken.ContainsKey($app.Name)) {
        Write-Result $name $app.Name '' 'error' 0 $broken[$app.Name]
        continue
    }
    New-Item -ItemType Directory -Force -Path (Split-Path -Parent $dst) | Out-Null
    $tmp = $dst + '.tmp.pdf'
    if ($Png) {
        $tmp = $tmpPages
        Remove-Item -LiteralPath $tmp -Recurse -Force -ErrorAction SilentlyContinue
        New-Item -ItemType Directory -Force -Path $tmp | Out-Null
    } else {
        Remove-Item -LiteralPath $tmp -Force -ErrorAction SilentlyContinue
    }
    $password = ''
    if ($pwMap.ContainsKey($name)) { $password = $pwMap[$name] }
    $start = Get-Date
    $state = $running[$app.Name]
    if ($null -eq $state) {
        try {
            $state = Start-App $app
            $running[$app.Name] = $state
        } catch {
            $msg = "$($app.Name) did not start: $($_.Exception.Message)"
            Write-Log $msg
            # an application that is not installed fails each time
            if ($_.Exception.Message -match '80040154|Class not registered') { $broken[$app.Name] = $msg }
            Write-Result $name $app.Name '' 'error' 0 $msg
            continue
        }
    }
    $dog = [IvyWatchdog]::new([int]$state.Pid, [int]($TimeoutSeconds * 1000))
    $result = 'ok'
    $err = ''
    $script:Pages = 0
    try {
        Export-File $state $file.FullName $tmp $password
        if ($Png) {
            if ($script:Pages -lt 1) { throw "$($app.Name) found no page to export" }
            for ($i = 1; $i -le $script:Pages; $i++) {
                if (-not (Test-Path -LiteralPath (Join-Path $tmp ('p{0}.png' -f $i)))) { throw "$($app.Name) wrote no image of page $i" }
            }
            # the images of an earlier run go, and the new ones take their names
            Remove-Pages $dst
            for ($i = 1; $i -le $script:Pages; $i++) {
                Move-Item -LiteralPath (Join-Path $tmp ('p{0}.png' -f $i)) -Destination ('{0}.p{1}.png' -f $dst, $i) -Force
            }
        } else {
            if (-not (Test-Path -LiteralPath $tmp)) { throw "$($app.Name) wrote no PDF file" }
            Move-Item -LiteralPath $tmp -Destination $dst -Force
        }
    } catch {
        $result = 'error'
        $err = $_.Exception.Message
        if ($dog.Fired) {
            $result = 'timeout'
            $err = "the file took more than $TimeoutSeconds s: $err"
        }
    } finally {
        $dog.Dispose()
    }
    $seconds = ((Get-Date) - $start).TotalSeconds
    # The names of PowerShell ignore case, so $pages would be $script:Pages.
    $count = ''
    if ($Png -and $result -eq 'ok') { $count = '' + $script:Pages }
    Write-Result $name $app.Name $state.Version $result $seconds $err $count
    Write-Log ('{0} {1} {2:0.0} s {3}' -f $result, $name, $seconds, $err)
    if ($result -ne 'ok') {
        Remove-Item -LiteralPath $tmp -Recurse -Force -ErrorAction SilentlyContinue
    }
    if ($result -ne 'ok' -or $app.PerFile) {
        # the application can be in a bad state after a failure
        Stop-App $state
        $running.Remove($app.Name)
    }
}

foreach ($state in @($running.Values)) { Stop-App $state }
Remove-Item -LiteralPath $tmpPages -Recurse -Force -ErrorAction SilentlyContinue
Write-Log 'office2pdf: done'
exit 0
