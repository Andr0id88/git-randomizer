package config

// Sample is the commented config written on first run. Keep it in sync with
// Defaults(); a test makes sure they agree.
const Sample = `# ------------------------------------------------------------
# git-randomizer configuration -- every CLI flag has a YAML twin.
# Anything here is overridden by command-line flags at runtime.
# Set a value to 'random' to enable randomisation.
# 'gitr <command> --save' writes the flags you used back into this file.
# ------------------------------------------------------------

# --- Commit defaults ----------------------------------------
default_character: random   # persona, e.g. "yoda" or "donald trump"
default_group: ""           # e.g. "cartoons" - random within group
default_mood: playful       # 'playful', 'sarcastic', or 'random'
default_length: medium      # short | medium | long
confirm: true               # true = ask before committing / branching

# --- What the persona gets to read --------------------------
include_diff: true          # send the staged diff so the joke matches the code
                            # (false = privacy mode, persona only sees your message)
diff_max_bytes: 8000        # bigger diffs get a --stat summary plus the first bytes

# --- Brain (LLM provider) -----------------------------------
provider: gemini            # gemini | openai (anything that speaks /v1/chat/completions)
model: ""                   # empty = provider default (gemini: gemini-3.8-flash)
                            # openai-compatible needs one, e.g. "gpt-4o-mini" or "llama3.2"
base_url: ""                # empty = official API. Ollama: http://localhost:11434/v1
                            # LM Studio: http://localhost:1234/v1, OpenRouter: https://openrouter.ai/api/v1
api_key_env: ""             # env var holding the key; empty = GEMINI_API_KEY / OPENAI_API_KEY

# --- API key storage ----------------------------------------
# Where the key comes from, first match wins:
#   1. --pass-secret flag   2. the env var above   3. pass_secret below
# Local servers (Ollama, LM Studio) need no key at all. Lucky them.
pass_secret: "gemini_api_key"   # path in 'pass' (https://www.passwordstore.org)

# --- Success tagline ----------------------------------------
tagline_enabled: true
tagline_persona: yoda           # persona for the one-liner after commit, or 'random'

# --- Branch-name generator ----------------------------------
branch_persona: random          # fixed persona OR 'random'
branch_persona_group: ""        # e.g. "trailer_park_boys"
branch_mood: ""                 # empty = same as default_mood
branch_length: short            # short | medium | long

# --- Bring your own cast ------------------------------------
# Merged with the built-ins. Reusing a built-in group name extends it.
custom_groups: {}
#  my_buddies:
#    - grandma in caps lock
#    - steve the intern
#    - maria the barista
extra_personas: []              # e.g. ["the build server", "a very tired SRE"]
extra_moods: []                 # e.g. ["caffeinated", "post-incident"]
`
