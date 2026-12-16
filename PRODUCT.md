# Product

<!-- impeccable:product-schema 1 -->

<!-- Written from the repository, README, CUJs and Arne's decisions in the design conversation of 15-16 December 2026; not yet confirmed field by field. -->

## Platform

web

The editor is a desktop app (Windows 10/11 first, macOS 13+) whose interface is a web view inside a Go program (Wails v3). The right-click menu and the command line stay for people who keep the Mplus Editor.

## Users

Researchers who already use Mplus: PhD students, postdocs and methodologists in psychology, education and sport sciences, mostly on Windows laptops, often university machines without administrator rights. They chose a syntax program on purpose, learned it in courses, exchange `.inp` files with supervisors and co-authors and publish syntax with papers. Some run a model a few times a year (occasional users); others iterate on models daily (regular users).

## Product Purpose

Write only the model; Ninety keeps everything else correct on every run. The editor removes the work Mplus asks for that has nothing to do with the model: exporting data to a headerless text file, typing NAMES, keeping USEVARIABLES in step with MODEL, declaring missing codes, keeping lines under 90 characters, quoting long paths. Success: a researcher points DATA at the `.sav`, `.xlsx` or `.csv` they already have, writes the model, presses Run, and reads correct output, with no silent data mistake possible.

## Positioning

Every existing route either converts data once (N2Mplus, the Joshanloo web app, DeCoster's SPSS functions) or needs R, Stata or SPSS (MplusAutomation, misty, runmplus). Ninety works from the user's own data file on every run, outside any other program and offline, and checks the data for the mistakes Mplus reads silently.

## Operating Context

- Mplus 8 or 9 installed separately with the user's own licence; Ninety starts `Mplus.exe` and never includes, changes or unlocks any part of Mplus.
- Inputs and data sit together in project folders, often on OneDrive or a network drive.
- Output is read in the `.out` file; plots open in the Mplus Editor from the `.out`; the Mplus Diagrammer is a separate program.
- Sharing means sending a full, ordinary `.inp` plus an Mplus data file that runs without Ninety.

## Capabilities and Constraints

- Inputs may leave out NAMES, USEVARIABLES and MISSING and may run past 90 characters; Ninety builds the full input in a hidden `.ninety` folder next to the file and runs that. A complete, ordinary input runs unchanged.
- Data: `.sav`/`.zsav` (labels, user-missing codes), `.xlsx`, `.csv`/`.txt` (comma, semicolon, tab, decimal comma), `.dat`. Converted again only when the source changed.
- Checks: shifted rows, header rows, text in used columns, undeclared missing codes, decimal commas, thousands separators, an R row-number column, duplicate IDs, names over 8 characters, typos in MODEL.
- Export writes the full input, the data (used variables or all) and a codebook of names and labels.
- Mplus Editor functions are kept: new, open, save, print, run, plots (hand-off to the Mplus Editor), Diagrammer (hand-off), help (Mplus User's Guide online).
- Offline; no accounts, no telemetry; reads the user's data only on their own computer.
- Undecided: helper buttons that write syntax (two-level, estimator) come after the first version; model-results features (fit reporting standard, multiverse) come later still.

## Brand Commitments

- Name: "Ninety for Mplus". Always "an independent project, not made, endorsed or supported by Muthén & Muthén". No Mplus logo, icons, colours or a name that reads as official.
- Existing visual identity on the website (`site/index.html`): cobalt, an amber column-90 ruler, Inter and JetBrains Mono (Space Grotesk for website titles).
- Free and open source (MIT), by Arne Bouten.

## Evidence on Hand

- Test inputs in `testdata/`; the Mplus User's Guide examples (local only, not in git).
- Real Mplus 9.1.1 behaviour tested on Arne's desktop for data formats and silent mistakes (December 2026).
- No users, testimonials or download figures yet; none may be invented.

## Product Principles

1. Prevent, don't point out: problems that Ninety can solve it solves silently; it only asks when the user must decide.
2. The syntax stays visible and ordinary; nothing becomes a format only Ninety can run, because Export always gives the plain version.
3. Familiar to Mplus users; nobody loses a function of the Mplus Editor by switching.
4. The user's data never leaves their computer.

## Accessibility & Inclusion

Keyboard-complete (every action has a shortcut and a focus order), follows the system light/dark setting and text size, WCAG 2.2 AA contrast.
