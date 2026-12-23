# Changelog

## 0.8.0 - 2026-12-23

### Added

- Support for the new [Loopcast integration](https://github.com/boszme/loopcast-integration), which adds a dropdown with your loops to each TV, for dashboards and automations. It is installed separately and off by default: turn on **Connect the Loopcast integration** in the Configuration tab.

## 0.7.3 - 2026-12-23

### Changed

- The sidebar icon is a flame in a circle, like the logo.

## 0.7.2 - 2026-12-23

### Changed

- The page shows whether loops resume after a restart, and where to change it.
- Progress and messages appear on the card where you pressed the button, not at the top of the page. The other **Add** buttons say what they are waiting for.
- A starter loop you just added stays where it is, with a **Play** button.
- On a phone, **Play on** stays next to the list of TVs.

## 0.7.1 - 2026-12-23

### Changed

- The page shows the same logo as Home Assistant.
- Starter loops have a description. The cards no longer show the length, author and licence.

## 0.7.0 - 2026-12-23

### Added

- Starter loops: a fireplace, rain on a window, northern lights and an aquarium, which you can add with one press. They are downloaded only when you add them.
- Every loop shows a picture, and which TV it is playing on.
- The app's log shows what happens: clips being added, plays and stops, which players fetch a stream and for how long, and problems.

### Changed

- The page has a new look.

## 0.6.0 - 2026-12-23

### Added

- Optional: a loop starts again by itself after the Chromecast or Home Assistant was restarted, for example by an update or a power cut. It does not if someone stopped it, if another app is playing, or if the break was longer than 15 minutes. Off by default: turn on **Resume after a restart** in the app's configuration, where you can also change that time.

## 0.5.0 - 2026-12-23

### Added

- The original video is kept in the `loopcast` folder of your media, so you can find and play it under My media. Clips take up about twice the space.

### Changed

- Streaming files are in a hidden folder, so they no longer clutter My media. Existing clips are moved and keep working, but their original videos were not kept: upload a clip again if you want it to appear.
- Deleting a clip also deletes its original video. The page says so before you confirm.

## 0.4.0 - 2026-12-23

### Changed

- Home Assistant downloads a ready-made image instead of building one on your device, so installing is much faster.

### Added

- An AppArmor profile, so Loopcast can only use its own folder in the media share.
- An icon and a logo.

## 0.3.0 - 2026-12-22

### Changed

- Clips are stored in the `media` share, under `loopcast`, instead of the app's private data. They no longer add to every backup of the app. **Clips from earlier versions are not moved:** delete them on the Loopcast page before updating, then upload them again.
- Built with Go 1.27, because 1.25 no longer gets security fixes.
- Based on Alpine 3.25 with ffmpeg 9.1, including the latest security fixes.

### Fixed

- Uploads cut short by a restart no longer leave files behind.
- The video port no longer shows internal file paths in error messages.

## 0.2.0 - 2026-12-22

### Added

- This changelog.
- A message on the page when Loopcast can't work out its own address, instead of a stream link that leads to a 404 page.

### Changed

- Loopcast finds this machine's address by itself, through the Supervisor. This needs a new read-only permission.

### Removed

- The `media_url` setting. There is nothing to configure any more.

## 0.1.0 - 2026-12-22

First version that can be installed in Home Assistant.

### Added

- Endless, gapless playback of uploaded clips on TVs that are set up in Home Assistant.
- Progress and time left while a clip is uploaded and prepared.

### Fixed

- Clips longer than a few seconds could have no sound in their first segments, which made players stall.
