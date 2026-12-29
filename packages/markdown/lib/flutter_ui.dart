// Flutter's Material library, which this package imports from here, never
// directly (the repository's tools/flutter-ui rewrites and checks the
// imports).
//
// Flutter 3.50 deprecates it for the material_ui package, whose classes are
// copies of its own, not the same ones. The app's re_editor, xterm2
// and diff_view still build on Flutter's, so this package
// can't move before they do: this export is the only place the deprecation
// is ignored. When all three have moved, export material_ui here instead,
// then import it directly and remove this file and tools/flutter-ui
// (docs/agents/conventions.md's Lint exclusions).

// Deprecated in Flutter 3.50; see above.
// ignore: deprecated_member_use
export 'package:flutter/material.dart';
