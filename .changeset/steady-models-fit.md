---
"@tumaet/server": patch
---

The converter now checks diagrams before rendering them. Requests that aren't JSON get a clear `415`, diagrams that are unreasonably large get a `422` that says what was exceeded, and very large PNGs are rendered at a lower scale instead of failing.
