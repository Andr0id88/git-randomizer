# Demo GIFs

The GIFs in `docs/assets/` are recorded with [vhs](https://github.com/charmbracelet/vhs)
from the tapes in this folder:

| Tape | GIF | Shows |
|------|-----|-------|
| `commit.tape` | `docs/assets/commit.gif` | interactive `gitr commit -s yoda`: a limp first draft, a re-roll, the commit and a tagline |
| `branch.tape` | `docs/assets/branch.gif` | `gitr branch` naming a branch in Jim Lahey's voice, then Doge naming one with `-y` |
| `chaos.tape`  | `docs/assets/chaos.gif`  | three unattended commits in three voices, then a `git log --oneline` with ten |

## Render

```bash
make demo         # builds bin/gitr, renders every tape
make demo-clean   # removes the GIFs and bin/fakellm
vhs demo/chaos.tape   # one tape, from the repo root
```

Needs on `PATH`: `vhs`, `ttyd`, `ffmpeg`, plus `go`, `git`, `curl` and `make`.
vhs drives a headless Chromium; if it fails with "Socket path too long",
point `TMPDIR` at a short directory.

## No real model involved

Nothing in a recording talks to a real LLM. Every tape sources `demo/setup.sh`
in a hidden step, which:

- builds `bin/gitr` and `bin/fakellm` (stdlib only). The server is `demo/fakellm`,
  behind the `demo` build tag so `go build ./...` and `go install` skip it; its
  script of lines lives in `demo/internal/fakellm`;
- sources `demo/env.sh`, which moves `HOME` and `XDG_CONFIG_HOME` into a fresh
  temp dir (your real gitr config is never read), writes a config pointing at the
  fake (`provider: openai`, `base_url: http://127.0.0.1:<port>/v1`, `pass_secret: ""`),
  unsets the API key variables, puts a failing `pass` shim first on `PATH`, empties
  `PASSWORD_STORE_DIR`, and points every proxy variable at a dead port so only
  loopback traffic gets anywhere;
- starts the fake on loopback (it exits by itself after 15 minutes) and builds a
  throwaway `~/my-project` repo for the scenario.

The fake answers with hand-written lines, picked by persona, by request kind
(commit, branch or tagline) and by topic (login typo, flaky tests, deps, ...).
Asking again with the same persona rotates to the next line, so a re-roll shows
something new (the first Yoda line in `commit.gif` is limp on purpose). Every
commit in the chaos log, including the hidden older ones, is written by gitr
against the fake, each by a different persona, and each gets a line written for
its topic. `go test ./demo/...` checks that against `setup.sh` and the tapes, so
a new seed or tape run without a matching line fails the tests.

The fake ignores mood, so the demo config pins `default_mood: playful` to keep
the label on screen honest. Personas are always picked with `-s`: `-r` or a
group would pick from the whole catalog, and most of it would get a polite
filler line.

If anything in the hidden setup fails (the build, the fake, a seed commit), it
stops before setting the prompt, so the tape's `Wait` times out and `make demo`
fails instead of recording a broken scene.

Set `GITR_DEMO_LOG=/some/file` to keep the fake's request log; each line records
the host, path, persona, kind and reply. `GITR_DEMO_PORT` pins the port.

To tinker by hand: `source demo/setup.sh commit` (or `branch`, `chaos`) in a bash
shell, then run gitr. Close that shell when done.
