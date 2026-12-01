---
"@tumaet/apollon": minor
---

Adds `@tumaet/apollon/editor.css`, the editor's stylesheet without the bundled Inter font. With it, an editor loads only the font faces a diagram uses when it shows one: regular and bold, italic and the Greek/Cyrillic files only when needed. Pages without an editor download no font at all. `style.css` keeps working, still carries every face, and is deprecated in favour of `editor.css`. Standalone SVG exports now embed only the faces the diagram uses, including italic for abstract elements.
