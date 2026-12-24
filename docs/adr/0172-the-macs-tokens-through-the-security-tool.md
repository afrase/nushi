# 0172. The Mac's tokens are kept through macOS's security tool

Status: accepted, 2026-12-24. Amends [0042](0042-jira-cloud-through-our-own-client-tokens-in-the-keychain.md) and [0045](0045-github-through-our-own-client-gh-login-first.md) (where the Mac keeps a token) and [0055](0055-releases-and-the-homebrew-cask.md) (what signing gives the keychain).

## Context
macOS asked for the login password after every update before Nushi could read its Jira token or a pasted GitHub token, although releases are signed with one certificate (0055's 2026-12-02 amendment). An item has two lists. Its access list matches the certificate. Its partition list doesn't: Apple's securityd (`clientid.cpp`'s `partitionIdForProcess`, checked in `acls.cpp`'s `validatePartition`) names a program signed without an Apple team `cdhash:<the hash of this build>`, so each build is a stranger. Only an Apple team's signature changes that. 0055's check with a throwaway certificate missed it.

0042 turned down `/usr/bin/security` because any process of the user's could then read the token without a prompt. That prompt has turned out to cost more than it protects:

- It came with every update and asked for the login password, which teaches giving that password to a dialog.
- It guarded against programs that already run as the user. Those can use the daemon's own API with its token file ([0024](0024-the-agent-can-read-the-token.md)), and read the user's other logins, gh's among them.
- Linux and Windows never had it.

## Decision
- **The Mac's items are made and read by `/usr/bin/security`**, as gh's are: macOS gives an item to the program that made it, and that one stays the same through every update of Nushi.
- **The secret goes in on stdin** (a line of `security -i`) **and comes back on stdout** (`find-generic-password -w`), never as an argument, in a file, a log or an error. It is stored as `base64:` and its base64, since `-w` prints what isn't plain ASCII as hex. A line over 4,095 bytes is refused, as the tool would cut it and run the rest as a command. A save is read back before it counts, since `security -i` may exit 0 after a failure.
- **New items have a service of their own**, "Nushi Jira token" and "Nushi GitHub token"; "Nushi Jira" and "Nushi GitHub" are the ones earlier builds made. The name tells them apart with no secret read, so the tool never meets an item that would make it prompt, and both can be there at once: the old one is deleted only when the new one was read back.
- **An old item moves on its first read**: silently if macOS allows that, else after Allow, for the last time.
- **The Security framework (cgo) stays for what the tool can't do unasked**: finding an item, seeing whether its keychain is locked (the tool would prompt), deleting, and reading old items.

## Consequences
- **Any program running as the user, an agent included, can read the tokens without a prompt**, with `security find-generic-password -s "Nushi Jira token" -w`.
- Allow is left for an old item, once, and for a locked keychain. Saving to a locked keychain fails and says to unlock it.
- An earlier build doesn't find a moved token. A token added again there is not used after the next update: the moved one is, until one is added or the site is removed.
- A keychain that locks between the check and the tool's run could still make the tool ask to unlock it.

## Alternatives considered
- A Developer ID, whose team is a partition that stays: Apple's yearly fee, and it stays open for notarization.
- Adding each build to the item's partition list (`set-generic-password-partition-list`): it needs the login password, each time.
- A file in the data folder: no better guarded, and readable in every backup.
- `zalando/go-keyring`, which gh uses: it runs the same tool on the Mac, but would ask to unlock a locked keychain unasked and can't move the old items; Linux and Windows have their own code here already.
- A store of Nushi's own, encrypted: its key would lie beside it, or be a password to type.
