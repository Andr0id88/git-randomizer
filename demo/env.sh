# shellcheck shell=bash
# Sourced by demo/setup.sh (and nothing else should need it directly).
#
# Seals the current shell off from the real world before gitr runs:
#   - HOME and XDG_CONFIG_HOME live in a fresh temp dir, so the real
#     ~/.config/git-randomizer is never read or written;
#   - the config points gitr at the local fake (demo/fakellm), with no
#     pass_secret;
#   - API key env vars are unset, `pass` is a shim that always fails and
#     PASSWORD_STORE_DIR is an empty dir;
#   - every proxy variable points at a dead port, so anything that is not
#     the loopback fake has nowhere to go.
#
# Exports DEMO_TMP, DEMO_PORT, DEMO_LOG and GITR_DEMO_ROOT for setup.sh.

if [ "${BASH_SOURCE[0]}" = "$0" ]; then
	echo "demo/env.sh must be sourced, not executed" >&2
	exit 1
fi

GITR_DEMO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DEMO_TMP="$(mktemp -d "${TMPDIR:-/tmp}/gitr-demo.XXXXXX")" || return 1
DEMO_PORT="${GITR_DEMO_PORT:-$((20000 + RANDOM % 20000))}"
DEMO_LOG="${GITR_DEMO_LOG:-$DEMO_TMP/fakellm.log}"
export GITR_DEMO_ROOT DEMO_TMP DEMO_PORT DEMO_LOG

# Keys: none, from anywhere.
unset GEMINI_API_KEY OPENAI_API_KEY GOOGLE_API_KEY ANTHROPIC_API_KEY OPENROUTER_API_KEY
mkdir -p "$DEMO_TMP/password-store" "$DEMO_TMP/shim"
export PASSWORD_STORE_DIR="$DEMO_TMP/password-store"
cat >"$DEMO_TMP/shim/pass" <<'EOF'
#!/bin/sh
echo "pass is disabled in the gitr demo sandbox" >&2
exit 1
EOF
chmod +x "$DEMO_TMP/shim/pass"
export PATH="$DEMO_TMP/shim:$GITR_DEMO_ROOT/bin:$PATH"

# Network: only loopback gets through.
for v in HTTPS_PROXY HTTP_PROXY ALL_PROXY https_proxy http_proxy all_proxy; do
	export "$v=http://127.0.0.1:9"
done
export NO_PROXY=127.0.0.1,localhost no_proxy=127.0.0.1,localhost

# A throwaway home with its own git identity and config.
export HOME="$DEMO_TMP/home"
export XDG_CONFIG_HOME="$HOME/.config"
export GIT_CONFIG_NOSYSTEM=1
export HISTFILE=/dev/null
unset GIT_CONFIG_GLOBAL GIT_DIR GIT_WORK_TREE
mkdir -p "$XDG_CONFIG_HOME/git-randomizer"
cat >"$HOME/.gitconfig" <<'EOF'
[user]
	name = Demo Dev
	email = dev@example.com
[init]
	defaultBranch = main
[color]
	ui = auto
[advice]
	detachedHead = false
[core]
	pager = cat
EOF

cat >"$XDG_CONFIG_HOME/git-randomizer/git-randomizer.yaml" <<EOF
# gitr demo config: talks only to the local fake in demo/fakellm.
provider: openai
model: demo
base_url: http://127.0.0.1:$DEMO_PORT/v1
api_key_env: ""
pass_secret: ""
include_diff: true
diff_max_bytes: 8000
confirm: true
default_character: random
default_group: ""
# The fake ignores mood and its lines are written playful, so the label
# on screen matches what the persona says.
default_mood: playful
default_length: medium
tagline_enabled: true
tagline_persona: jim lahey
branch_persona: random
branch_persona_group: ""
branch_mood: ""
branch_length: short
custom_groups: {}
extra_personas: []
extra_moods: []
EOF
