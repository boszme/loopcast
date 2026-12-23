# Development

Loopcast is a Home Assistant app. The app itself is in `loopcast/`, and `repository.yaml` makes this repository an app repository.

## Try a change in Home Assistant

1. Install and start the **Samba share** app, then connect to it (macOS: Finder, Cmd+K, `smb://homeassistant.local`).
2. Copy the `loopcast/` folder into the `local_apps` share (`addons` on older versions), so that `local_apps/loopcast/config.yaml` exists.
3. In the copy's `config.yaml`, comment out `image`, or Home Assistant downloads the published image instead of building your copy. Change `name` too, such as to `Loopcast (test)`, to tell the two apart.
4. Stop the published app. Both use port 8098 and the same media folder.
5. Open **Settings → Apps → App store → ⋮ → Check for updates**. Your copy appears under **Local apps**.
6. Install it. Home Assistant builds the image on the device, so this takes several minutes. Then start it.

To test another change, copy the folder again and choose **Rebuild** on the app's page. If `config.yaml` or `apparmor.txt` changed, raise `version` and update instead.

## Run it on your computer

This is quicker for work on the page or the streams. It needs Go 1.25+ and ffmpeg 6+.

```sh
cd loopcast
go test ./...
go vet ./... && gofmt -l .
LOOPCAST_DATA=./data LOOPCAST_MEDIA_URL=http://<your-LAN-IP>:8098 go run ./cmd/loopcast
```

Open http://localhost:8099, add a clip, then open its stream URL in Safari or VLC. To cast as well, set `HA_URL` and `HA_TOKEN` (a long-lived access token) for your Home Assistant.

## Without Home Assistant OS

Home Assistant Container has no apps. There, Loopcast can run as a plain Docker container beside it: see [`compose.yaml`](../compose.yaml). You then have to give it both addresses and an access token yourself, and its page has no login.

## Release

1. On a branch, raise `version` in `loopcast/config.yaml` and describe the changes in `loopcast/CHANGELOG.md`.
2. Open a pull request, and merge it when the checks are green.
3. Straight away, publish a GitHub release from `main` whose tag is exactly that version, such as `0.7.1`. This builds, signs and publishes the images. Don't wait, because Home Assistant offers the update as soon as `main` has the new version, and can't install it before the images exist.

Changes to the docs alone need no new version.

The published image is scanned for known vulnerabilities every week. If that scan fails, a fix is available: release a new version to pick it up.
