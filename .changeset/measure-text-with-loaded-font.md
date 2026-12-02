---
"@tumaet/apollon": patch
---

Diagrams no longer change when they are opened before the editor's font has loaded, or when it fails to load. Classes, objects and SFC jumps used to save a width measured in the browser's fallback font, which differs between operating systems, and wrapped labels kept the fallback's line breaks. Both now update once the font arrives, and a size measured with any other font is drawn but never saved, so it can't reach collaborators either.
