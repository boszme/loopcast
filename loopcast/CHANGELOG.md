# Changelog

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
