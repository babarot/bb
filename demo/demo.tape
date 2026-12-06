# The README's recording of tfx, run on the made-up home directory of
# ./demo. Record it from the top of the repository:
#
#   vhs demo/demo.tape

Output docs/demo.gif

Require go

Set Shell "bash"
Set FontSize 15
Set Width 1200
Set Height 640
Set Padding 12
Set TypingSpeed 80ms
Set Theme "Catppuccin Mocha"

Hide
Type "go build -o /tmp/tfx-demo ./demo && clear && /tmp/tfx-demo"
Enter
Sleep 4s
Show
Sleep 1.5s

# A preview of the file under the cursor, highlighted.
Type "jjj"
Sleep 500ms
Type "v"
Sleep 2.5s
Type "j"
Sleep 2s

# The other pane: up to the home directory, and pictures.
Tab
Sleep 500ms
Backspace
Sleep 400ms
Backspace
Sleep 1s
Type "k"
Enter
Sleep 1s
Type "j"
Sleep 1.5s
Type "j"
Sleep 1.5s
Backspace
Sleep 500ms

# Another directory.
Type "k"
Sleep 300ms
Type "k"
Enter
Sleep 2.5s
Backspace
Sleep 800ms
Type "v"
Sleep 500ms

# Mark two files on the left and copy them to the right.
Tab
Sleep 500ms
Type "g"
Sleep 300ms
Type "jj"
Sleep 300ms
Space
Sleep 300ms
Space
Sleep 1s
Type "c"
Sleep 2.5s

# A new directory, then a search.
Type "K"
Sleep 600ms
Type "plans"
Sleep 500ms
Enter
Sleep 1.5s
Type "/"
Sleep 400ms
Type "rea"
Sleep 1.2s
Enter
Sleep 1.5s

# A tab of its own: a new one, up a directory, back to the first and to
# the new one again, which is then closed.
Type "t"
Sleep 1s
Backspace
Sleep 1.5s
Type "1"
Sleep 1.2s
Type "2"
Sleep 1.2s
Type "x"
Sleep 1s

# Every key, one press away.
Type "?"
Sleep 3s
Escape
Sleep 800ms
Type "q"
Sleep 500ms
