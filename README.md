# <img src="loopcast/icon.png" alt="" width="40"> Loopcast

A Home Assistant app (formerly "add-on") that plays short video clips on your TV as endless loops: a fireplace, an aquarium, or a clip of your own.

Telling a TV to repeat a file leaves a pause at every loop. Loopcast sends one live stream that never ends, so there is no pause.

| Fireplace | Rain on the window | Northern lights | Aquarium |
|---|---|---|---|
| ![Fireplace](loopcast/internal/starter/pack/fireplace.jpg) | ![Rain on the window](loopcast/internal/starter/pack/rain.jpg) | ![Northern lights](loopcast/internal/starter/pack/aurora.jpg) | ![Aquarium](loopcast/internal/starter/pack/aquarium.jpg) |

These four starter loops can be added with one press.

## Install

You need:

- Home Assistant OS on a 64-bit ARM (`aarch64`) or Intel/AMD (`amd64`) machine.
- A Chromecast that is already set up in Home Assistant, through the Google Cast integration.

[![Add this repository to Home Assistant](https://my.home-assistant.io/badges/supervisor_add_addon_repository.svg)](https://my.home-assistant.io/redirect/supervisor_add_addon_repository/?repository_url=https%3A%2F%2Fgithub.com%2Fboszme%2Floopcast)

1. Press the button above and confirm. Or go to **Settings → Apps → App store → ⋮ → Repositories** and add `https://github.com/boszme/loopcast`.
2. Find **Loopcast** in the store, install it and start it.
3. Open its web UI. Turn on **Show in sidebar** on the app's page to keep it within reach.

Loopcast is not in HACS, which doesn't install apps.

## Use

1. Add a starter loop, or upload a clip of your own.
2. Choose your TV and press **Play**.

There is nothing to set up first. Your clips are kept in the `loopcast` folder of your Home Assistant media. Loopcast can also resume a loop after a restart. That is off by default; turn it on under **Settings → Apps → Loopcast → Configuration**.

To start loops from dashboards and automations, add the [Loopcast integration](https://github.com/boszme/loopcast-integration), which is new and still early.

The [app's documentation](loopcast/DOCS.md) covers settings, storage, permissions and what to do when a loop doesn't play. It is also in the app's **Documentation** tab. For what's new, see the [changelog](loopcast/CHANGELOG.md).

## Status

Early, but working. It runs on an Odroid N2+ and has played overnight on a Chromecast with Google TV (4K). Other Chromecast models haven't been tried yet. Apple TV is untested, and known not to work on tvOS 26. The [roadmap](docs/ROADMAP.md) lists what's next.

Something wrong? [Open an issue](https://github.com/boszme/loopcast/issues) and include the app's log, after removing anything private.

## For developers

- [Development](docs/DEVELOPMENT.md): run, test and release Loopcast, or use it without Home Assistant OS
- [Architecture](docs/ARCHITECTURE.md) and [dependencies](docs/DEPENDENCIES.md)
- [Adding starter loops](docs/STARTER_PACK.md)
- Decisions: [1. Endless HLS](docs/adr/0001-endless-hls.md), [2. Cast through Home Assistant first](docs/adr/0002-cast-through-home-assistant.md)

## Licence

[MIT](LICENSE). ffmpeg is a separate program with its own licence (GPL as packaged by Alpine).
