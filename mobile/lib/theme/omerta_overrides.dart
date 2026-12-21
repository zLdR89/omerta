// Omerta "Vault Brass" accent override for the vendored brandkit theme.
// Mirrors web/src/styles/brand-overrides.css. Contrast: #D4AE61 on #0B0E19 = 9.2:1,
// #8A651C on #FFFFFF = 5.3:1 (WCAG AA).
import 'package:material_ui/material_ui.dart';

import 'brand_theme.dart';

const omertaLightOverrides = BrandAccentOverrides(primary: Color(0xFF8A651C), onPrimary: Color(0xFFFFFFFF));

const omertaDarkOverrides = BrandAccentOverrides(primary: Color(0xFFD4AE61), onPrimary: Color(0xFF0B0E19));
