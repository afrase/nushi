# 0007. The harness owns permissions; its mode is the only control

## Context
The POC first had a Nushi permission level that mapped onto the agent's mode and answered some prompts itself. In use it was the harness's mode under another name. The user: "Can we just remove permissions from Nushi? This feels like a harness responsibility not ours."

## Decision
- Nushi has no permission level, policy, auto-approval or command gating.
- The agent's own Mode (its `mode` config option, or legacy ACP modes) is the only control, shown once.
- Nushi shows the agent's permission prompts as cards with the agent's own options and never answers one by itself.
- Each agent starts new chats in the mode the user last picked for it; the agent's default until then. A mode change the agent makes on its own is not remembered. (The model and effort are kept the same way since 2026-10-28: [0060](0060-a-chat-keeps-its-picks.md).)

## Consequences
- An agent with no full-access mode asks about everything it asks about; the user answers in the chat or configures the harness.

## Alternatives considered
- Keep a Nushi level and show it only where it maps one-to-one: a second vocabulary for the same thing.

## Amendment (2026-12-13): the dream's mode
The assistant's dream ([ADR 0168](0168-the-assistant-one-endless-chat.md)) is Nushi's own turn in a hidden session that nobody watches, so nobody could answer a card in it. It runs in the agent's mode that asks nothing (a harness's `NoAskMode`: Claude's Bypass permissions; an agent with none runs it in the chat's mode). That mode is set on the hidden session alone, as a side chat's is, never as the agent's remembered mode, so later chats still start where the user left them. A permission the agent asks there anyway is answered cancelled and a question declined, as a commit message's fork's always were: the agent goes on with what it can do. A chat the user sees still has every card answered by the user alone.
