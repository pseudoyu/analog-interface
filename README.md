# Analog Interface

The Machine of [www.pseudoyu.com](https://www.pseudoyu.com) in the macOS menu bar. A square counts the admin's running
agents; click it, or press ⌥⌘M, and a small CRT drops down on the site's four channels: TERM (ask the Machine), DAILY,
TRACE (the admin's machines and Asakusa) and ASSETS (the records). DESK pulls the CRT out as a window for the desk.

Line 4 rings, as a notification, when a new Daily post or record arrives.

## What it sends

It reads `/api/now`, `/api/daily` and `/machine.json` from the site, and posts questions to `/api/ask` marked as coming
from the app. The site counts those questions and keeps nothing else. Settings, the visitor number and what Line 4 has
rung stay in the app's own folder.

## Build

Native UI in Go with [MyGo](https://github.com/egoist/mygo). Go 1.27 or later, on macOS 13 or later.

```sh
go run .                                   # run it
go test ./...                              # tests
go run github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.4 build   # .app and .dmg in build/
```

## Known issues

- v0.1 is signed ad hoc, not notarized: the first time, macOS asks you to allow it in System Settings › Privacy &
  Security (Open Anyway). Releases signed with a Developer ID come later.
- On a Mac with a notch and a full menu bar, macOS hides the square behind the notch or in the menu bar's overflow.
  The app can't move it there: hide a few other menu bar items, or press ⌥⌘M, which opens the panel from any app.

## License

MIT for the code. The fonts and sounds keep their own licenses, listed in `internal/look/fonts/` and `internal/sound/files/`.
