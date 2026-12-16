<p align="center"><img src="assets/icon-256.png" width="96" alt="Ninety logo"></p>

# Ninety for Mplus

Ninety is a free, open-source editor for Mplus inputs. You point `DATA` at the file
you already have, an SPSS `.sav`, an Excel `.xlsx` or a `.csv`, write your model, and
press Run. Ninety prepares everything else Mplus needs and runs your own copy of Mplus.

![Ninety with an input, its SPSS data and the Mplus output](docs/screenshots/ninety-light.png)

## Why

Mplus is one of the most capable programs for latent variable modeling, and its
syntax is a good way to describe a model. Much of the time spent in Mplus, though,
goes into work that has little to do with the model:

- exporting the data to a text file without a header, with one missing-value code
  and with no text columns;
- typing `NAMES` in exactly the order of the columns, and keeping it in step
  whenever the data change;
- updating `USEVARIABLES` every time a variable enters or leaves the model;
- keeping every line under 90 characters, including long file paths;
- tracking down silent mistakes: a header row read as data, `-999` treated as a
  real value, a decimal comma, a shifted column, an invisible byte at the start of
  a file saved by SPSS.

These are the problems that come back again and again in course notes and on the Mplus
discussion forum. Ninety takes them over, so you write only the model, and you can
spend your attention on the analysis.

## What it does

**Reads the data you already have.** SPSS (`.sav`, `.zsav`, with variable labels,
value labels and declared missing values), Excel (`.xlsx`), and CSV or text files
with commas, semicolons, tabs or spaces, decimal commas, `NA` and the other usual
ways of writing a missing value. It converts the file to Mplus data only when the file
changed, in a hidden `.ninety` folder next to your input. Your data file is never
changed.

**Writes the parts of the input Mplus needs.** `NAMES` from the file's own columns,
`USEVARIABLES` from your model, `MISSING`, and lines wrapped under 90 characters.
Names that are too long or not allowed in Mplus get a short name
(`teacher_support` becomes `teachsup`), and you can keep using the original name
in your model.

**Catches mistakes before Mplus runs**, in plain words, with the row or value
that causes them:

| Ninety notices | Instead of |
|---|---|
| A value such as `-999` that looks like an undeclared missing code, and asks once | Means and variances computed with `-999` as a real value |
| A text column used in the model, with the first text value and its row | `Invalid symbol in data file` |
| A variance above the 1,000,000 Mplus accepts, with a `DEFINE` line that rescales it | An error after the run |
| A `BETWEEN` variable that differs within a cluster | A warning in the output |
| An ID variable with the same value twice | Two rows silently merged in saved scores |
| A mixture or EFA model without `USEVARIABLES` | All columns, including the ID, in the analysis |
| An old `.xls`, Stata or R file | `Invalid symbol` on the first byte |

**Keeps the familiar Mplus Editor layout.** The same buttons in the same order (New,
Open, Save, Print, Run, plots, diagram), the same menus (File, Edit, View, Mplus,
Plot, Diagram, Window, Help) and the same shortcuts (Alt+R runs, Alt+V shows plots,
Alt+D the diagram). Plots and diagrams open in Mplus's own Mplus Editor and
Diagrammer, so nothing is lost by switching.

**Shows the output as Mplus wrote it,** next to the input, with jumps to the input
Mplus ran, the summary, the fit, the results and the standardized results, and
errors and warnings marked. The output always starts with the complete input Mplus
actually ran, so nothing Ninety does is hidden.

**Lists the variables** with their SPSS labels. Click one to insert it; while you
type, names are suggested with their labels.

**Exports for sharing.** One click writes a folder with the complete, ordinary input,
the data as an Mplus `.dat` file (only the variables in the model, or all of them),
and a codebook. It runs in plain Mplus, without Ninety, for co-authors, reviewers or
a data repository.

**Welcomes R users.** Paste a lavaan model and Ninety offers to convert it to Mplus
syntax (`=~`, `~`, `~~`, intercepts, thresholds, labels, fixed and free values,
`:=` and constraints). CSV files written by `write.csv()` work as they are, including
the unnamed column of row numbers.

## Install

**Windows 10 and 11:** download `Ninety.exe` from
[Releases](https://github.com/ArneBouten/ninety/releases) and open it. It needs no
administrator rights and finds Mplus on its own.

Ninety needs a licensed copy of Mplus 8 or 9 (or the free Mplus Demo). It does not
include, change or unlock any part of Mplus; it writes the input and starts your copy.

A macOS version is planned (see below). The right-click tool from version 0.1
(*Tidy and run in Mplus*, for people who keep using the Mplus Editor) is still
available under [Releases](https://github.com/ArneBouten/ninety/releases).

## Is it correct?

Ninety is tested at three levels:

- unit tests for the data readers (SPSS files written uncompressed, bytecode- and
  zlib-compressed; Excel; CSV files from Excel in European locales and from R) and
  for every step that builds the input;
- tests that run the built inputs through Mplus 9.1.1 and check the number of
  observations, including folders with long and accented names;
- the Mplus User's Guide examples: the data are generated with their Monte Carlo
  counterparts, then each example runs twice, once as written by Muthén & Muthén and
  once the Ninety way, from a CSV file and without `NAMES`, `USEVARIABLES` and
  `MISSING`. Both runs must give the same number of observations, parameters,
  loglikelihood and chi-square. `go run ./tools/ugcheck -examples <folder>` repeats this.
  In December 2026, all 155 examples that could be compared this way gave the same
  results, including two- and three-level, cross-classified, mixture, survival and
  Bayesian models. The other 40 are skipped for now because their Monte Carlo data
  have extra columns or variable-specific missing codes that the test cannot yet
  turn into a CSV file.

The data stay on your computer. Ninety has no accounts, no telemetry and works offline.

## Plans

- buttons in the Mplus menu that write common syntax for you, such as a two-level
  model (asking for the cluster variable), the estimator, or categorical outcomes;
- a macOS build, and signed installers;
- conversion from Mplus to lavaan for the models lavaan supports, with a clear note
  for features that only Mplus has (mixture models, DSEM, random slopes with
  categorical outcomes);
- reading Stata and R data files;
- an optional summary of model fit that reports what the output means, alongside
  the usual indices, without hiding Mplus's own output.

Suggestions and bug reports are welcome as
[issues](https://github.com/ArneBouten/ninety/issues).

## Build from source

Go 1.27 and Node 22 or later. On Windows, `app\build.ps1` builds `dist\Ninety.exe`
(the interface is built with Vite and embedded with [Wails](https://wails.io)).
`go test ./...` runs the tests; `go test -tags mplus ./prep` also runs them through
Mplus. The right-click tool is in `cmd/ninety` and builds with `./build.sh`.

## About

Ninety is made by Arne Bouten and released under the MIT license. It is an
independent project, not made, endorsed or supported by Muthén & Muthén. Mplus is a
registered trademark of Muthén & Muthén.
