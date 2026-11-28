# shellcheck shell=bash
# Hidden setup for the demo tapes. Source it from the repo root:
#
#   source demo/setup.sh commit|branch|chaos
#
# It builds bin/gitr and the fake model, seals the shell with demo/env.sh,
# starts the fake on loopback, and leaves you in ~/my-project (a throwaway
# repo in the sandbox home) with the scenario's changes ready.

if [ "${BASH_SOURCE[0]}" = "$0" ]; then
	echo "demo/setup.sh must be sourced, not executed" >&2
	exit 1
fi

__demo_scenario="${1:-commit}"
__demo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

# Build with the real environment (Go module and build caches live in the
# real HOME), before env.sh swaps HOME out.
make -s -C "$__demo_root" build >/dev/null || return 1
(cd "$__demo_root" && CGO_ENABLED=0 go build -tags demo -o bin/fakellm ./demo/fakellm) || return 1

# shellcheck source=demo/env.sh
source "$__demo_root/demo/env.sh" || return 1

"$GITR_DEMO_ROOT/bin/fakellm" -addr "127.0.0.1:$DEMO_PORT" -log "$DEMO_LOG" -ttl 15m &
DEMO_FAKE_PID=$!
disown "$DEMO_FAKE_PID" 2>/dev/null
trap 'kill "$DEMO_FAKE_PID" 2>/dev/null' EXIT HUP TERM
for _ in $(seq 50); do
	curl -fsS --noproxy '*' -o /dev/null "http://127.0.0.1:$DEMO_PORT/v1/models" 2>/dev/null && break
	sleep 0.1
done
# Any failure from here on returns before the prompt is set, so the tape's
# Wait for ❯ times out and vhs (and make demo) fails instead of recording
# a broken scene.
curl -fsS --noproxy '*' -o /dev/null "http://127.0.0.1:$DEMO_PORT/v1/models" ||
	{ echo "fakellm did not start on 127.0.0.1:$DEMO_PORT" >&2; return 1; }

# A small, believable project.
mkdir -p "$HOME/my-project/src" "$HOME/my-project/test"
cd "$HOME/my-project" || return 1
git init -q

cat >README.md <<'EOF'
# my-project

A tiny web app with a login form. Mostly login form.
EOF
cat >package.json <<'EOF'
{
  "name": "my-project",
  "version": "0.3.1",
  "scripts": { "test": "vitest run" },
  "dependencies": { "react": "^18.2.0", "zod": "^3.22.4" },
  "devDependencies": { "vitest": "^1.2.0" }
}
EOF
cat >src/LoginForm.jsx <<'EOF'
export function LoginForm({ onSubmit }) {
  return (
    <form onSubmit={onSubmit}>
      <label htmlFor="email">Email</label>
      <input id="email" type="email" required />
      <label htmlFor="password">Pasword</label>
      <input id="password" type="password" required />
      <button type="submit">Log in</button>
    </form>
  );
}
EOF
cat >src/api.js <<'EOF'
export async function login(email, password) {
  console.log("logging in", email, password);
  const res = await fetch("/api/login", {
    method: "POST",
    body: JSON.stringify({ email, password }),
  });
  return res.json();
}
EOF
cat >test/login.test.js <<'EOF'
import { test, expect } from "vitest";
import { login } from "../src/api.js";

test("login resolves", async () => {
  setTimeout(() => expect(login).toBeDefined(), 50);
});
EOF

# Every commit in the log is written by gitr against the fake, even the
# hidden ones. -T keeps the seeds from using up tagline lines. Output is
# only shown when a seed fails. Keep each call on one line with persona
# and message as the last two quoted words: demo/internal/fakellm's tests
# parse them to check every seed gets a line written for its topic.
__demo_seed() { # persona message
	local out
	out="$(gitr commit -s "$1" -y -T -m "$2" 2>&1)" || { printf 'seed commit failed:\n%s\n' "$out" >&2; return 1; }
}
git add -A || return 1
__demo_seed "bob ross" "initial commit" || return 1

case "$__demo_scenario" in
commit)
	sed -i 's/>Pasword</>Password</' src/LoginForm.jsx
	git add src/LoginForm.jsx || return 1
	;;
branch) ;;
chaos)
	# A believable history: one gitr commit per change, one voice per
	# commit. The three personas on screen (eric cartman, alex jones,
	# glados) are kept out of here so the log never repeats a voice.
	__demo_change() { # file line persona message
		printf '%s\n' "$2" >>"$1" && git add -A && __demo_seed "$3" "$4"
	}
	__demo_change src/LoginForm.jsx '// TODO: extract <Field />' "gandalf" "refactor form fields" || return 1
	__demo_change src/api.js 'export const cache = new Map();' "deadpool" "invalidate stale cache" || return 1
	__demo_change README.md 'Run `npm test` before you push. Please.' "donald trump" "update readme" || return 1
	__demo_change src/api.js 'export const BASE = "/api";' "yoda" "wip" || return 1
	sed -i 's/>Pasword</>Password</' src/LoginForm.jsx
	git add -A && __demo_seed "shakespeare" "fix typo in login form" || return 1
	__demo_change src/theme.css 'button { border-radius: 6px; }' "doge" "tweak button styles" || return 1
	unset -f __demo_change
	# Left unstaged for the visible runs.
	sed -i 's/  setTimeout(() => expect(login).toBeDefined(), 50);/  expect(login).toBeDefined();/' test/login.test.js
	sed -i 's/"zod": "^3.22.4"/"zod": "^3.23.8"/; s/"vitest": "^1.2.0"/"vitest": "^2.1.4"/' package.json
	sed -i '/console.log/d' src/api.js
	;;
*)
	echo "unknown scenario '$__demo_scenario' (want commit, branch or chaos)" >&2
	return 1
	;;
esac
unset -f __demo_seed
unset __demo_scenario __demo_root

# A short, clean prompt: my-project (main) ❯
__demo_ps1() {
	local b
	b="$(git branch --show-current 2>/dev/null)"
	PS1='\[\e[1;34m\]\W\[\e[0m\]'
	[ -n "$b" ] && PS1+=' \[\e[0;35m\]('"$b"')\[\e[0m\]'
	PS1+=' \[\e[1;32m\]❯\[\e[0m\] '
}
PROMPT_COMMAND=__demo_ps1
