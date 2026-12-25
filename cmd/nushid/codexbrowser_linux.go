package main

import "github.com/afrase/nushi/internal/browser"

// openSignInPage opens Codex's sign-in page outside the sign-in agent's
// process group: the daemon ends that group right after the login, and a
// browser that xdg-open started would die with it.
var openSignInPage = browser.Open
