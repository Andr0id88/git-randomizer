# The hero: three unattended commits in three voices, then the cursed scroll.
# -yT: no confirmation, no tagline (commit.gif shows the tagline).
# The older commits in the log were also written by gitr (hidden, in setup.sh).
# Render from the repo root: make demo (or: vhs demo/chaos.tape)

Output docs/assets/chaos.gif

Require git
Require curl

Set Shell bash
Set FontFamily "JetBrains Mono"
Set FontSize 22
Set Width 1360
Set Height 580
Set Padding 24
Set Theme "Catppuccin Mocha"
Set WindowBar Colorful
Set TypingSpeed 35ms
Set Framerate 24
Set WaitTimeout 120s

Hide
Type "source demo/setup.sh chaos && clear"
Enter
Wait /❯\s*$/
Show

Sleep 800ms
Type 'git add test && gitr commit -s "eric cartman" -yT -m "fix flaky tests"'
Sleep 300ms
Enter
Wait /❯\s*$/
Sleep 2s
Type 'git add package.json && gitr commit -s "alex jones" -yT -m "bump deps"'
Sleep 300ms
Enter
Wait /❯\s*$/
Sleep 2s
Type 'git add src && gitr commit -s glados -yT -m "remove console.log"'
Sleep 300ms
Enter
Wait /❯\s*$/
Sleep 2s
Type "clear"
Enter
Sleep 400ms
Type "git log --oneline"
Sleep 300ms
Enter
Sleep 7s
