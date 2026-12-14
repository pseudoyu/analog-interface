#!/bin/zsh
# Xcode Cloud runs this after it clones the repository: it builds the iOS app with MyGo, signs it for the App Store
# and sends it to TestFlight. The Xcode project beside it only gives Xcode Cloud the scheme a workflow needs.
#
# The workflow's environment:
#   ASC_KEY_ID, ASC_ISSUER_ID   the team's App Store Connect API key
#   ASC_KEY_P8                  secret: the key's .p8, as pasted
#   DIST_P12_BASE64             secret: the Apple Distribution certificate and its key, a .p12 in base64
#   DIST_P12_PASSWORD           secret: the .p12's password
# The App Store profile "Analog Interface App Store" comes from the API. CI_BUILD_NUMBER is the build number.
set -euo pipefail
trap 'print -u2 "ci_post_clone.sh: line $LINENO failed"' ZERR
: ${CI_PRIMARY_REPOSITORY_PATH:?} ${CI_BUILD_NUMBER:?} ${ASC_KEY_ID:?} ${ASC_ISSUER_ID:?} ${ASC_KEY_P8:?}
: ${DIST_P12_BASE64:?} ${DIST_P12_PASSWORD:?}
here=${0:A:h}
repo=$CI_PRIMARY_REPOSITORY_PATH
work=$(mktemp -d)
kc=$work/signing.keychain-db
searched=(${(f)"$(security list-keychains -d user | tr -d ' "')"})
cleanup() {
  security list-keychains -d user -s $searched
  security delete-keychain $kc 2>/dev/null || true
  rm -rf $work
}
trap cleanup EXIT

echo "Go, as go.mod asks"
go_version=$(awk '$1 == "go" { print $2 }' $repo/go.mod)
arch=$(uname -m)
[[ $arch == x86_64 ]] && arch=amd64
# Xcode Cloud's link to go.dev drops: a reset after 1 s and an HTTP/2 framing error after 3 min on 2026-12-15.
# HTTP/1.1, retries, and a file rather than a pipe, so a retry never feeds tar half an archive.
curl -fsSL --http1.1 --retry 5 --retry-all-errors --retry-delay 5 -o $work/go.tar.gz https://go.dev/dl/go$go_version.darwin-$arch.tar.gz
tar -xzf $work/go.tar.gz -C $work
export PATH=$work/go/bin:$PATH GOTOOLCHAIN=local
go version

echo "The certificate, in a keychain of this build's own"
password=$(openssl rand -hex 16)
security create-keychain -p $password $kc
security set-keychain-settings -lut 3600 $kc
security unlock-keychain -p $password $kc
print -rn -- ${DIST_P12_BASE64//[[:space:]]/} | base64 --decode > $work/dist.p12
security import $work/dist.p12 -k $kc -P "$DIST_P12_PASSWORD" -T /usr/bin/codesign >/dev/null
# Apple's intermediate the certificate is issued by: a Mac with only the old one finds no valid identity
curl -fsSL https://www.apple.com/certificateauthority/AppleWWDRCAG3.cer -o $work/wwdr-g3.cer
security import $work/wwdr-g3.cer -k $kc >/dev/null
security set-key-partition-list -S apple-tool:,apple:,codesign: -s -k $password $kc >/dev/null
security list-keychains -d user -s $kc $searched
security find-identity -v -p codesigning $kc | grep 'Apple Distribution' >/dev/null

echo "The API key; a paste may have lost the .p8's line breaks"
mkdir $work/asc
p8=$work/asc/AuthKey_$ASC_KEY_ID.p8
body=${${ASC_KEY_P8//-----BEGIN PRIVATE KEY-----/}//-----END PRIVATE KEY-----/}
{
  print -- '-----BEGIN PRIVATE KEY-----'
  print -rn -- ${body//[[:space:]]/} | fold -w 64
  print
  print -- '-----END PRIVATE KEY-----'
} > $p8

echo "The App Store profile"
profiles="$HOME/Library/MobileDevice/Provisioning Profiles"
mkdir -p $profiles
curl -fsS -H "Authorization: Bearer $(python3 $here/asc.py $p8 $ASC_KEY_ID $ASC_ISSUER_ID)" \
  'https://api.appstoreconnect.apple.com/v1/profiles?filter%5Bname%5D=Analog%20Interface%20App%20Store&filter%5BprofileState%5D=ACTIVE&fields%5Bprofiles%5D=profileContent' |
  python3 -c 'import base64, json, sys; sys.stdout.buffer.write(base64.b64decode(json.load(sys.stdin)["data"][0]["attributes"]["profileContent"]))' \
  > "$profiles/analog-interface-app-store.mobileprovision"

cd $repo
echo "Build $CI_BUILD_NUMBER"
python3 - $CI_BUILD_NUMBER <<'PY'
import json, sys
c = json.load(open("mygo.json"))
c.setdefault("ios", {})["buildNumber"] = sys.argv[1]
json.dump(c, open("mygo.json", "w"), indent=2, ensure_ascii=False)
PY
mygo=github.com/egoist/mygo/cmd/mygo@$(go list -m -f '{{.Version}}' github.com/egoist/mygo)
go test ./...
go run $mygo build -platform ios
MYGO_ASC_KEY_ID=$ASC_KEY_ID MYGO_ASC_ISSUER_ID=$ASC_ISSUER_ID MYGO_ASC_KEY=$p8 go run $mygo publish -platform ios
