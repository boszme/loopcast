# 3. Our own integration for dashboards and automations

**Status:** accepted, 23 December 2026.

**Context:** People want to start loops from dashboards and automations. An app can't add entities to Home Assistant by itself. The ways around that:

- MQTT discovery needs a broker, which many people don't have.
- Dropdown helpers made through the WebSocket API are loose from the TV, can be edited by anyone, stay behind after uninstalling, and need a WebSocket library.
- An integration is a second thing to install, in Python, and has to follow Home Assistant's changes.

**Decision:** An integration in its own repository, `loopcast-integration`. The app stays in charge of playing; the integration only calls its API.

**Consequences:** The dropdown is on the TV's own device page, and the media browser can follow. The integration sees what a TV plays without asking, so the app needs no WebSocket connection. An app release doesn't show up as an integration update. The three API calls it uses must stay compatible.
