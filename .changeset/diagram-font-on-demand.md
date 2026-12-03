---
"@tumaet/apollon": minor
---

Adds `@tumaet/apollon/editor.css`, the editor's stylesheet without the bundled Inter font. With it, an editor loads only the font faces a diagram uses when it shows one: regular and bold, and italic only when needed. Pages without an editor download no font at all. The editor now declares its faces under its own family name, `Apollon Inter`, so a page's own Inter can no longer change how diagrams measure; `FONT_FAMILY` leads with it. `style.css` keeps working, declares the same faces under that name, and is deprecated in favour of `editor.css`. Standalone SVG exports embed the faces used in the diagram. Exports explain when a required diagram font fails to load, and text outside the bundled font’s coverage uses normal glyph fallback.
