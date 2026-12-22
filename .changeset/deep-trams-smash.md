---
"@tumaet/server": patch
"@tumaet/apollon": patch
---

Keep connectors attached to intermediate points on a node when exporting diagrams to SVG, PNG or PDF on a server. If a connector refers to a connection point that does not exist, the export now reports an error instead of leaving the connector out.
