# Loopcast

1. Start the app and open its web UI.
2. Upload a clip and wait while it is prepared.
3. Choose a TV and press **Play**.

There is nothing to configure. TVs must already be set up in Home Assistant, for example with the Google Cast integration.

The clip should already loop cleanly. Loopcast removes the player's restart gap; it does not hide a visible jump in the clip itself.

**Permissions:** Loopcast uses the Home Assistant API to list your TVs and start playback,
and the Supervisor API to find this machine's network address, which the TVs download the video from.
Port 8098 serves your clips to your local network without a password.
