# Theme

`brand_tokens.dart` and `brand_theme.dart` are vendored from the MIT-licensed
zldr-brandkit v1.0.0 Flutter target. The only local change is the import line:
`package:flutter/material.dart` became `package:material_ui/material_ui.dart`,
because Flutter 3.47+ ships Material as the separate `material_ui` package and
mixing both copies would produce two incompatible `ThemeData` types.

- `omerta_overrides.dart`: brass accent (same values as the web UI).
- `omerta_theme.dart`: app-level semantic layer (text-safe status inks, glass
  surfaces, component themes). Widgets use only these semantic tokens; no raw
  hex values outside `lib/theme/`.
