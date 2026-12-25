# 0009. Agent questions are real, answerable cards

## Context
Claude's AskUserQuestion reaches ACP clients as a form elicitation. Rendering it as text, or answering it automatically, loses the agent's most useful moment of collaboration.

## Decision
An agent question shows as a card: its options, multi-select, an "Other" answer, keyboard navigation. The agent receives exactly what was chosen, nothing more.

## Consequences
- The ACP client must support elicitation requests from day one of Milestone A.

## Amended 2026-12-25: previews, and one thing for each question
- **An option's preview is drawn** (Claude's and Deshi's): that of the option in focus, beside the options or under them. It is content of the agent's like a message's, with the same rules for links and pictures.
- **The card stands for the call that asks.** Where the agent asks through a tool and its form names that call (`HarnessInfo.QuestionTool`), the transcript shows the card and not the call. A form that comes in the middle of any other call, as from an MCP server, hides nothing: the call may do more than ask.
