package e2e

import "os"

// deshiKey is a made-up key of a vendor's shape, joined here.
const deshiKey = "sk-" + "rye-0123456789abcdef"

// deshiEnv is what deshi's commands run in; its connection takes its key
// from BAKERY_KEY there, so no key store is asked.
func deshiEnv() []string { return append(os.Environ(), "BAKERY_KEY="+deshiKey) }
