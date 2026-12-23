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

To use your loops in dashboards and automations too, add the [integration](#dashboards-and-automations).

## Use

1. Add a starter loop, or upload a clip of your own.
2. Choose your TV and press **Play**.

There is nothing to set up first. Your clips are kept in the `loopcast` folder of your Home Assistant media. Loopcast can also resume a loop after a restart. That is off by default; turn it on under **Settings → Apps → Loopcast → Configuration**.

The [app's documentation](loopcast/DOCS.md) covers settings, storage, permissions and what to do when a loop doesn't play. It is also in the app's **Documentation** tab. For what's new, see the [changelog](loopcast/CHANGELOG.md).

## Dashboards and automations

The [Loopcast integration](https://github.com/boszme/loopcast-integration) is optional. It gives each TV a **Loop** dropdown with all your loops and `Off`, for dashboards, automations, scenes and scripts.

You need Loopcast 0.8.0 or newer and Home Assistant 2026.10 or newer. Install the app first, then:

1. Open **Settings → Marketplace** and add `https://github.com/boszme/loopcast-integration` as a custom repository, of the type integration. Before Home Assistant 2026.11, use [HACS](https://www.hacs.xyz/).
2. Install **Loopcast** there and restart Home Assistant.
3. Open **Settings → Apps → Loopcast → Configuration**, turn on **Connect the Loopcast integration**, save, and restart the app.
4. Open **Settings → Devices & services** and press **Add** next to Loopcast.

The dropdown is on your TV's device page. This automation lights the fire at sunset:

```yaml
triggers:
  - trigger: sun
    event: sunset
actions:
  - action: select.select_option
    target:
      entity_id: select.living_room_tv_loop # your TV's dropdown
    data:
      option: Fireplace
```

To stop the loop, use the option `"Off"`, with the quotes. The [integration's page](https://github.com/boszme/loopcast-integration#readme) has more, including how to remove it.

## Status

Early, but working. It runs on an Odroid N2+ and has played overnight on a Chromecast with Google TV (4K). Other Chromecast models haven't been tried yet. Apple TV is untested, and known not to work on tvOS 26. The integration is new, and has been tried in one home so far. The [roadmap](docs/ROADMAP.md) lists what's next.

Something wrong? [Open an issue](https://github.com/boszme/loopcast/issues) and include the app's log, after removing anything private.

## For developers

- [Development](docs/DEVELOPMENT.md): run, test and release Loopcast, or use it without Home Assistant OS
- [Architecture](docs/ARCHITECTURE.md) and [dependencies](docs/DEPENDENCIES.md)
- [Adding starter loops](docs/STARTER_PACK.md)
- Decisions: [1. Endless HLS](docs/adr/0001-endless-hls.md), [2. Cast through Home Assistant first](docs/adr/0002-cast-through-home-assistant.md), [3. An integration for Home Assistant's own UI](docs/adr/0003-integration.md)

## Licence

[MIT](LICENSE). ffmpeg is a separate program with its own licence (GPL as packaged by Alpine).
