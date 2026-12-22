# Test fonts for label comparisons

These small subsets cover the [Unicode cases](../../tools/label-cases.mjs). Only the tests load them. The renderer embeds Inter and callers supply their own fallback fonts. The original Noto faces and these modified copies use the [SIL Open Font License](OFL.txt).

## Rebuilding the subsets

Use Python with `fonttools==4.51.0` and a checkout of [google/fonts at ba5b6e57](https://github.com/google/fonts/tree/ba5b6e57f9ba58c967fbe54dafb5eaa12fcc77c9/ofl). From this directory, set `GOOGLE_FONTS` to the checkout root and run the following Python code. Each source directory contains one variable TTF. Keep shaping and name tables and freeze each axis at its default. If you add another family, check the license and update the attribution in `OFL.txt`.

```python
import os
from pathlib import Path
from fontTools import subset
from fontTools.ttLib import TTFont
from fontTools.varLib.instancer import instantiateVariableFont

root = Path(os.environ["GOOGLE_FONTS"]) / "ofl"
samples = {
    "notoemoji": "👩🏽‍💻🇩🇪👨‍👩‍👧‍👦",
    "notosansjp": "東京の注文ＡＢＣ１２３新規ユーザーを登録する中文",
    "notosanssc": "客户订单管理",
    "notosanskr": "한글주문",
    "notosansarabic": "مرحبابالعالمالعربية",
    "notosanshebrew": "שלוםעולם",
    "notosansdevanagari": "हिन्दीपरीक्षणबैंकखाता",
    "notosansthai": "สวัสดีค่ะ",
}
for family, text in samples.items():
    source, = (root / family).glob("*.ttf")
    font = TTFont(source, recalcTimestamp=False)
    options = subset.Options()
    options.layout_features = ["*"]
    options.name_IDs = ["*"]
    keep = subset.Subsetter(options=options)
    keep.populate(text=text + " ")
    keep.subset(font)
    axes = {a.axisTag: a.defaultValue for a in font["fvar"].axes}
    instantiateVariableFont(font, axes, inplace=True)
    font.save(family + ".ttf")
```
