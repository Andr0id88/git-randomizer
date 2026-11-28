# gitr commit, interactive: a limp first try, a re-roll, a commit, a tagline.
# Render from the repo root: make demo (or: vhs demo/commit.tape)

Output docs/assets/commit.gif

Require git
Require curl

Set Shell bash
Set FontFamily "JetBrains Mono"
Set FontSize 22
Set Width 1160
Set Height 730
Set Padding 24
Set Theme "Catppuccin Mocha"
Set WindowBar Colorful
Set TypingSpeed 50ms
Set Framerate 24
Set WaitTimeout 120s

Hide
Type "source demo/setup.sh commit && clear"
Enter
Wait /❯\s*$/
Show

Sleep 800ms
Type "gitr commit -s yoda"
Sleep 400ms
Enter
Wait+Screen /Commit message/
Sleep 700ms
Type "fix typo in login form"
Sleep 400ms
Enter
Wait+Screen /Use this message/
Sleep 3s
Type "n"
Sleep 300ms
Enter
Wait+Screen /What next/
Sleep 1.8s
Enter
Wait+Screen /Strong in spelling/
Sleep 3s
Type "y"
Sleep 300ms
Enter
Wait+Screen /says:/
Sleep 4s
