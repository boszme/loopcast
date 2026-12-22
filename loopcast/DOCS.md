# Loopcast

1. In the **Configuration** tab, set **media_url** (under the optional settings) to the address of your Home Assistant machine, such as `http://192.168.1.50:8098`.
   TVs download the video from there, so don't enter the TV's own address. You choose the TV later, on the Loopcast page.
   Use an IP address. Names ending in `.local` do not work on Chromecast.
2. Start the app and open its web UI.
3. Upload a clip, wait while it is prepared, then choose a TV and press **Play**.

The clip should already loop cleanly. Loopcast removes the player's restart gap; it does not hide a visible jump in the clip itself.

**Permissions:** Loopcast uses the Home Assistant API to list your TVs and start playback.
Port 8098 serves your clips to your local network without a password.
