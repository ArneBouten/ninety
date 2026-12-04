# Ninety for Mplus

Ninety tidies Mplus input files before they run. It wraps lines that are longer
than the 90 characters Mplus reads, writes USEVARIABLES from the variables in
your model, and finds typos, missing semicolons and data files that don't match
NAMES. Right-click an `.inp` file and choose **Tidy and run in Mplus**.

Ninety is free, open source (MIT) and works offline. It edits your `.inp` text
file and starts your own licensed copy of Mplus; it does not include, change or
unlock any part of Mplus. Before every change it keeps a copy of your file, and
**Undo last tidy** puts it back.

Ninety is an independent project. It is not made, endorsed or supported by
Muthén & Muthén. Mplus is a registered trademark of Muthén & Muthén.

## Install

- **Windows 10 and 11:** download `Ninety-Setup-Windows-x64.exe` (or the ARM64
  version) from Releases and open it once. It installs for your account only.
  On Windows 11 the menu is under *Show more options*. Remove it in Settings,
  Apps, Installed apps.
- **macOS 13 or later:** download `Ninety-macOS.zip`, unzip it and open
  `Ninety` once. It adds three Quick Actions to Finder. Remove it with
  `~/Library/Application\ Support/Ninety/ninety uninstall`.

Until the programs are code-signed, Windows and macOS ask you to confirm the
first time you open them.

## Command line

    ninety tidy model.inp     tidy in place and print what changed
    ninety check *.inp        report problems, change nothing (exit 1 on errors)
    ninety run model.inp      tidy, run Mplus, open the output
    ninety undo model.inp     put back the version from before the last tidy

## What it changes and what it checks

| | |
|---|---|
| Lines over 90 characters | wrapped at a space; long comments move to their own line |
| Long file paths | quoted and split after a folder separator, so Mplus reads one path |
| USEVARIABLES | written from MODEL, CATEGORICAL, WITHIN, BETWEEN and related lists, with new DEFINE variables last; a list you wrote yourself is only checked |
| Names in MODEL | checked against NAMES, factors, random effects and DEFINE |
| Semicolons | statements that run into each other |
| Data file | rows with fewer values than NAMES (Mplus would read across rows), and a header row of variable names |
| Text encoding | a byte order mark is removed; on Windows, a UTF-8 file with accented letters is saved as Windows-1252, the encoding Mplus reads |
| Names over 8 characters | flagged, because Mplus output shortens them |

Ninety leaves USEVARIABLES to you for mixture models, EFA and BASIC runs,
Monte Carlo inputs and DATA transformations, where the model doesn't name every
analysis variable.

## Build

Go 1.27 or later. `./build.sh 0.1.0` builds every release file into `dist/`
(it needs `go-winres` and `lipo` from `go install github.com/tc-hib/go-winres@latest`
and `go install github.com/konoui/lipo@latest`). `go test ./tidy` runs the tests;
they also run over the Mplus User's Guide examples when those are in `$NINETY_EXAMPLES`.
`go test ./tidy -run '^$' -fuzz FuzzTidy` checks that tidying never changes what Mplus
reads, is stable on a second run, and leaves no line over 90 characters unreported.
The website is in `site/`.
