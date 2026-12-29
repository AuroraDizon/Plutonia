# Building Plutonia

Needs Go and Python 3. The version is in `web/app.js` (`VERSION`) and `main.go` (`appVersion`).

    python tools/winres.py plutonia.ico 0.3.0
    GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-H windowsgui" -o Plutonia.exe .

`synchome/`, and `sync.js`, `friends.js`, `invite.js`, `words.js`, `notebooks.js`, `paper.js`, `draw.js` and `update.js` in `web/vendor/`, are copies from Gravity: change them there first.

The pictures are made by `tools/art.py` from NASA's photograph.

Tests need Node.js with Playwright, and Edge: `node test/write.js`, `node test/friends.js` `node test/together.js`, `node test/neptune.js` and `node test/saturna.js` (their tops say what they need). They use made-up folders, never your own bibles.
