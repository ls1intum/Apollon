---
"@tumaet/apollon": patch
---

Diagrams no longer change when they are opened before the editor's font has loaded. Classes, objects and SFC jumps used to save a width measured in the browser's fallback font, and wrapped labels kept the fallback's line breaks. Both now update once the font arrives, and only sizes measured with it are saved.
