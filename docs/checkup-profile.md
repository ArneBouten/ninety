# Checkup profile

- **Repo:** github.com/ArneBouten/ninety (private), working copy in `OneDrive\Personal\Software\Ninety`.
- **Stack:** Go 1.27, one engine package (`tidy`), one program (`cmd/ninety`) with a host file per platform, a WebAssembly build (`cmd/wasm`) for the website.
- **Commands:** `go test ./tidy` (set `NINETY_EXAMPLES` to a folder of Mplus User's Guide inputs to include them), `go vet ./...` per GOOS, `staticcheck ./...`, `govulncheck ./...`, `./build.sh <version>` for all release files.
- **Where it runs:** on the user's computer only. No server, no database, no network calls. Windows installs per user in `%LOCALAPPDATA%\Programs\Ninety` with menu keys under `HKCU\Software\Classes\SystemFileAssociations\.inp\shell\Ninety`; backups in `%LOCALAPPDATA%\Ninety\backups`. Mac installs in `~/Library/Application Support/Ninety` and `~/Library/Services`.
- **Website:** a claude.ai artifact (static page plus `ninety.wasm`), source in `site/`.
- **Test environment:** Arne's desktop with Mplus 9.1.1 in `C:\Program Files\Mplus`. Test inputs in `testdata/`; the Mplus examples zip in `local-tests/` (not in git: Muthén & Muthén's files).
- **Test account:** none needed.
- **Personal data:** Ninety reads users' input files and the first 64 KB of their data file to count columns, and keeps backups of input files on the same computer. No real users yet.
- **Main journeys:** `.ux/cujs/` (index in SPEC.md).
- **Languages:** English.
- **Active security scope:** the program's handling of hostile input files and paths, and the install and uninstall steps. The website has no server side.
