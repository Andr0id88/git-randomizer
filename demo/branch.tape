# gitr branch: describe the idea, let Jim Lahey name it, switch to it;
# then a second voice, unattended.
# Render from the repo root: make demo (or: vhs demo/branch.tape)

Output docs/assets/branch.gif

Require git
Require curl

Set Shell bash
Set FontFamily "JetBrains Mono"
Set FontSize 22
Set Width 1160
Set Height 440
Set Padding 24
Set Theme "Catppuccin Mocha"
Set WindowBar Colorful
Set TypingSpeed 50ms
Set Framerate 24
Set WaitTimeout 120s

Hide
Type "source demo/setup.sh branch && clear"
Enter
Wait /❯\s*$/
Show

Sleep 800ms
Type 'gitr branch -s "jim lahey" fix the flaky login tests'
Sleep 400ms
Enter
Wait+Screen /Use this branch name/
Sleep 3s
Type "y"
Sleep 300ms
Enter
Wait+Screen /Switched to new branch/
Sleep 1.8s
Type "gitr branch -s doge -y add dark mode"
Sleep 400ms
Enter
Wait+Screen /such-dark-very-mode\)/
Sleep 3s
