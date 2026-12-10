# Releasing

## Now: ad-hoc builds

```sh
go run github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.4 build -platform darwin/universal
```

This gives `build/darwin-universal/Analog Interface.app` and `analog-interface-<version>.dmg`, signed ad hoc. Another
Mac's Gatekeeper blocks it until the user clicks Open Anyway in System Settings › Privacy & Security, as the site's
/machine page says. The app does not update itself: Settings › UPDATES says so.

Pushing a tag `v<version>` (the `version` in mygo.json) runs `.github/workflows/release.yml`. It tests, builds and keeps
the disk image as the run's artifact. It uploads nothing to a release.

To put out a version by hand: bump `version` in mygo.json, commit, tag, push the tag, download the run's artifact,
create the GitHub release and attach the dmg. The /machine page links to `releases/latest`.

## iPhone: TestFlight

The iOS app goes to TestFlight under Lyratech's team (RF2W9WTWCQ). Xcode Cloud runs a workflow only on an Xcode
project's scheme, so `xcode-cloud/` holds a project that builds nothing of ours; its `ci_scripts/ci_post_clone.sh`
builds the Go app with `mygo build -platform ios`, signs it with the App Store profile "Analog Interface App Store" and
uploads it with `mygo publish -platform ios`. The workflow builds `main` and gives the script ASC_KEY_ID,
ASC_ISSUER_ID, and as secrets ASC_KEY_P8, DIST_P12_BASE64 and DIST_P12_PASSWORD; none of them is in this repository.
Xcode Cloud's build number is the app's.

## Later: signed, notarized, updating itself

Each of these waits for a decision:

1. **Developer ID.** Signing and notarizing use Lyratech's Apple developer account, once it is approved. Then set
   `macos.signingIdentity` and `macos.notarize` in mygo.json, add the certificate and the notary credentials to the
   repository's secrets, and import them in the workflow as MyGo's `docs/github-actions.md` describes ("Signing and
   notarizing macOS apps"). Gatekeeper then opens the app without Open Anyway; drop that section from /machine.
2. **The update key.** `mygo keygen` makes `mygo-update.key` and `mygo-update.pub`. The public key goes in mygo.json
   as `updates.publicKey`, with `updates.github` set to this repository; the private key goes only into the secret
   `MYGO_UPDATER_PRIVATE_KEY`, never into the repository (`.gitignore` keeps `*.key` out). Losing it means no update
   can reach the apps already installed.
3. **Uploading.** With both, give the build `-upload`, give the workflow `contents: write`, and create the draft
   release before the build, as in MyGo's workflow. Publishing the draft is what makes apps update to it.

Ship nothing signed with a personal Apple account in the meantime.
