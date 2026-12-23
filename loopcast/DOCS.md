# Loopcast

1. Start the app and open its web UI. Turn on **Show in sidebar** to keep it within reach.
2. Add a starter loop, or upload your own clip, and wait while it is prepared.
3. Choose a TV and press **Play**.

You don't need to configure anything first. TVs must already be set up in Home Assistant, for example with the Google Cast integration.

The clip should already loop cleanly. Loopcast removes the player's restart gap; it does not hide a visible jump in the clip itself.

**Starter loops:** these are downloaded from GitHub, and only when you press **Add**. Loopcast checks that each file is the expected one. They are AI-generated and free to use (CC0).

**Resuming:** Loopcast can start a loop again by itself after a Chromecast or Home Assistant was restarted. This is off by default. To use it, open **Settings → Apps → Loopcast → Configuration** in Home Assistant (not the Loopcast page), turn on **Resume after a restart**, save, and restart Loopcast.
It then resumes within about a minute, but leaves the TV alone if you stopped the loop, if another app is playing, or if the break was longer than 15 minutes, which you can change. To see what it decided, look in the app's log.

**Dashboards and automations:** the [Loopcast integration](https://github.com/boszme/loopcast-integration) adds a dropdown with your loops to each TV. Install it first, then turn on **Connect the Loopcast integration** in the **Configuration** tab and restart Loopcast.
This lets the integration see, play and stop loops, with a key that Loopcast makes. Without the integration, leave it off, or Home Assistant logs an error at each start.

**Storage:** the videos you upload are kept in the `loopcast` folder of the `media` share, so they also appear under My media. The files for streaming are in a hidden folder beside them, `.streams`, and take up about as much space again.
Delete clips on the Loopcast page, which removes both. If you delete only the video in the media folder, the clip can still be played on your TVs.
Home Assistant's backups contain them only if you include the media folder. Uninstalling Loopcast leaves them in place.

**Permissions:** Loopcast uses the Home Assistant API to list your TVs and start playback,
and the Supervisor API to find this machine's network address, which the TVs download the video from.
Port 8098 serves your clips to your local network without a password.

**If something goes wrong,** open the app's **Log** tab. For a loop that doesn't play, look for these lines after you press **Play**:

- `sent to the TV`: Home Assistant accepted the request.
- `a player started fetching`: a player, normally the TV, reached Loopcast and is loading the video. If this line is missing, the TV probably can't reach port 8098 on your Home Assistant machine.
- `a player stopped fetching`: it stopped loading, and `after` says how long it had been fetching. `skipped_segments` above 0 means that it missed parts of the video, for example because of weak Wi-Fi.

When you report a problem, include the log. It contains the names of your TVs and clips and addresses in your home network, so remove what you don't want to share.
