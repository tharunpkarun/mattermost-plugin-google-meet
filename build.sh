#!/bin/sh
# Builds the plugin bundle using the official Go image (no local Go needed).
# Usage: ./build.sh   -> dist/com.lifology.googlemeet-<version>.tar.gz
set -eu
cd "$(dirname "$0")"
ID=$(sed -n 's/.*"id": *"\([^"]*\)".*/\1/p' plugin.json | head -1)
VER=$(sed -n 's/.*"version": *"\([^"]*\)".*/\1/p' plugin.json | head -1)

docker run --rm -v "$PWD/server":/src -w /src -e CGO_ENABLED=0 -e GOOS=linux -e GOARCH=amd64 \
  golang:1.26 sh -c '
    [ -f go.mod ] || go mod init github.com/tharunpkarun/mattermost-plugin-google-meet/server
    go get github.com/mattermost/mattermost/server/public@latest golang.org/x/oauth2@latest
    go mod tidy
    go vet ./...
    go build -trimpath -ldflags "-s -w" -o dist/plugin-linux-amd64 .
  '

rm -rf dist/bundle && mkdir -p "dist/bundle/$ID/server/dist" "dist/bundle/$ID/webapp/dist"
cp plugin.json "dist/bundle/$ID/"
cp server/dist/plugin-linux-amd64 "dist/bundle/$ID/server/dist/"
cp webapp/dist/main.js "dist/bundle/$ID/webapp/dist/"
tar -C dist/bundle -czf "dist/$ID-$VER.tar.gz" "$ID"
echo "built dist/$ID-$VER.tar.gz"
