# Building Plutonia Archive

Needs Go and Python 3. The version is in `web/app.js` (`VERSION`) and `main.go` (`appVersion`).

    python tools/winres.py plutonia.ico 0.4.2
    GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-H windowsgui" -o Plutonia.exe .

For Android, `android/build.py` (Google's tools, on Windows or Linux) or `android/build.sh` (Debian's packages); their tops say what they need. The app is the same Go program, started by a small Java part that shows its pages (`android/src`, `droid.go`). The version is in `android/AndroidManifest.xml` too: raise both numbers. A fork needs its own signing key and its own address in `Fresh.java`.

`synchome/`, and `sync.js`, `friends.js`, `invite.js`, `words.js`, `notebooks.js`, `paper.js`, `draw.js` and `update.js` in `web/vendor/`, are copies from Gravity: change them there first.

The pictures are made by `tools/art.py` from NASA's photograph; `tools/heart.py` lays the violet heart over the logo and writes all the icons.

The program, its folder and this repository keep the name Plutonia from before 0.4.2, so that updates and bibles carry on.

Tests need Node.js with Playwright, and Edge: `node test/write.js`, `node test/friends.js` `node test/together.js`, `node test/neptune.js`, `node test/phone.js` and `node test/saturna.js` (their tops say what they need). They use made-up folders, never your own bibles.
