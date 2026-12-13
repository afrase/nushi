import 'package:nushi/chats/panel_widgets.dart';
import 'package:nushi/daemon/daemon.dart';

/// Today's Offers card (spec 9.3, lean call 14): shown only while the
/// assistant's offers are off or its `options.json` doesn't read, saying
/// so with a way back; null otherwise, and Today's column leaves it out.
/// Beta 2's offers package (U4) fills it: none shows yet.
PanelWidget? offersCard(Daemon daemon) => null;
