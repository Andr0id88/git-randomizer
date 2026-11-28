# Changelog

All notable changes to this project will be documented in this file.

---

## [2.0.0] - 2026-11-28

The "your persona can finally read" release. Rewritten from the ground up, same chaos.

### Breaking
- Module path is now `github.com/Andr0id88/git-randomizer/v2` (was `git-randomizer`), and the main package moved to `cmd/gitr`. Install with `go install github.com/Andr0id88/git-randomizer/v2/cmd/gitr@latest`. The `/v2` suffix is what lets Go accept the v2.0.0 tag.
- Mood moved from `-m` to `-M` on both `commit` and `branch`. `commit -m` now means *message*, like `git commit -m`. On `branch`, the old `-m` fails loudly.
- Config handling rewritten without Viper: the config is only written on first run (never over an existing file) and by `--save`. A config that fails to parse is now a clear error instead of being overwritten with the sample. `$XDG_CONFIG_HOME` is respected.
- Custom personas, groups and moods now come from the config file (`custom_groups`, `extra_personas`, `extra_moods`) instead of editing `styles.go` and rebuilding.

### Added
- Diff-aware commits: the trimmed staged diff (`include_diff`, `diff_max_bytes`) is sent along so the joke matches the change. `-m ""` lets the persona write the whole message from the diff. `diff_max_bytes` caps the whole thing, `--stat` summary included. Configs from 1.x have no `include_diff` key and stay in privacy mode until you opt in.
- Provider support: `gemini` (default model `gemini-3.8-flash`) and `openai` for anything that speaks `/v1/chat/completions` (OpenAI, OpenRouter, LM Studio, Ollama). New config keys `provider`, `model`, `base_url`, `api_key_env` and matching `--provider`, `--model`, `--base-url` flags. Local servers can run without a key.
- `commit` flags: `-m/--message`, `--dry-run`, `--no-diff`.
- `branch` takes the description as arguments, and gains `--dry-run`, `-l/--length` (short, medium, long) and `-y/--yes`. New config keys `branch_mood` and `branch_length`.
- `gitr list [personas|groups|moods|<group>]`, global `--list-moods`, and `gitr -v/--version`, which also shows the commit and build date when the build knows them (release binaries and `make build`).
- Piped stdin is read as the message or branch description.
- An existing branch name gets a `-2` (`-3`, ...) suffix instead of failing.
- `<think>` blocks from reasoning models are stripped from the output, including replies that only carry the closing `</think>`.
- Æ, ø, å (and friends) are transliterated in branch slugs.
- `--save` now covers every persona, group, mood, length, tagline, diff and provider flag you pass (branch: persona, group, mood, length and provider flags) and edits the file in place, keeping comments and other keys. It follows a symlinked config instead of replacing the link. One-shot flags like `-y`, `-m` and `--dry-run` are never saved, and neither is an invalid `--length`.
- Tagline persona can be `random`.
- Unit and end-to-end tests using `httptest` fakes, a Makefile, GoReleaser config, CI workflow (gofmt, vet, race tests, lint, cross-build) and Dependabot.
- Demo GIFs in the README, recorded with vhs by `make demo` against a scripted local fake model (`demo/`), so no key or network is involved.
- Personas show up with their proper spelling (GLaDOS, HAL 9000, WALL-E, ...), and the "What next?" menu leaves your choice on screen.

### Changed
- Release pipeline moved to GoReleaser, triggered by `v*.*.*` tags. Asset names are unchanged and a `checksums.txt` is published.
- `install.sh` rewritten: verifies sha256 checksums, installs to `~/.local/bin` by default, only uses sudo with `GITR_USE_SUDO=1`, and supports `GITR_VERSION`, `GITR_INSTALL_DIR` and `GITR_DOWNLOAD_BASE`.
- `make build` also works outside a git checkout (source tarball, "Download ZIP").
- Requires Go 1.26. Dependencies updated; Viper removed in favour of plain YAML.
- Length handling: a valid flag wins, then config, then a fallback, with a warning when a value is ignored.

### Fixed
- Repo detection works from subdirectories and worktrees (`git rev-parse --is-inside-work-tree`).
- Staged changes are checked before the LLM is called, so no tokens are wasted on an empty commit.
- Non-interactive runs without `-y` fail before any LLM call instead of hanging on a prompt.
- `--pass-secret` now beats `GEMINI_API_KEY` (the env var used to win), and a failed lookup is a hard error.
- A failed tagline prints a short "speechless" notice instead of an error.
- Help text shows the real config path (it used to advertise `gitrandomizer/gitrandomizer.yaml`).
- Replaced deprecated `strings.Title` and `rand.Seed`.
- Ctrl-C and Cancel exit non-zero (130 and 1) instead of 0, so `gitr branch && git push` no longer pushes after you bail out.
- Input typed while the model is thinking no longer answers the confirm prompt, and the prompt no longer reads "Use this message??".
- Output from git hooks is shown even when the commit succeeds. When a hook rejects the commit, the generated message is printed and saved to `.git/GITR_MSG` so you don't pay for it twice.
- Commits use `--cleanup=whitespace`, so a `#hashtag` subject survives `commit.cleanup=strip`.
- A merge resolved entirely to "ours" can be committed (it used to be "nothing staged").
- A generated branch name that clashes with a branch directory (`fix` vs `fix/thing`) gets a suffix instead of a git error.
- Replies wrapped in `"""` lose the quotes, and "Sure, ...:" style openers only eat text up to their first colon.
- `provider: google` finds the legacy `gemini_api_key` pass entry like `provider: gemini` does.
- Gemini model ids pasted as `models/gemini-...` work.
- OpenAI-compatible replies whose `content` is an array of parts are understood.
- `gitr completion` and `gitr help` no longer create the config file or fail on a broken one.

### Security
- The API key is sent in a request header (`x-goog-api-key` or `Authorization: Bearer`) instead of the URL query string, and is scrubbed from error messages.
- The legacy `gemini_api_key` pass entry is only used with the Gemini provider, so a Gemini key is never sent to another endpoint.
- `install.sh` verifies release checksums and no longer reaches for sudo on its own.
- `--no-diff` / `include_diff: false` keep your code from leaving the machine.
- API keys are never forwarded when a `base_url` redirects to another host.

---

## [1.0.2] - 2025-05-18
### Added
- New personas introduced to expand character variety.
- Additional moods added to enhance response customization.

## [1.0.1] - 2025-05-17
### Changed
- Upgraded build to use the latest stable Go release.
- Updated all Go modules and their dependencies to their latest versions.

---

## [1.0.0] - 2025-05-17
### Initial release
- Core impersonation script with support for persona selection and mood-based responses.
