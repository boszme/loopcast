# 2. Cast through Home Assistant first

**Status:** accepted, 22 December 2026.

**Context:** Native casting needs a Cast client, an AirPlay 2 client, device discovery and pairing. Home Assistant already has all four.

**Decision:** The first `target.Backend` calls Home Assistant's API. Other backends can be added behind the same interface.

**Consequences:** One small implementation covers both TVs without host networking. Standalone use still needs a Home Assistant to cast. Apple TV support depends on pyatv.
