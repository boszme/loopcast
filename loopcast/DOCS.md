# Loopcast

1. Start the app and open its web UI.
2. Upload a clip and wait while it is prepared.
3. Choose a TV and press **Play**.

There is nothing to configure. TVs must already be set up in Home Assistant, for example with the Google Cast integration.

The clip should already loop cleanly. Loopcast removes the player's restart gap; it does not hide a visible jump in the clip itself.

**Storage:** clips are kept in the `loopcast` folder of the `media` share, already cut up for streaming, so each one is a folder and not a single video file. Delete clips on the Loopcast page.
Home Assistant's backups contain them only if you include the media folder. Uninstalling Loopcast leaves them in place.

**Permissions:** Loopcast uses the Home Assistant API to list your TVs and start playback,
and the Supervisor API to find this machine's network address, which the TVs download the video from.
Port 8098 serves your clips to your local network without a password.
