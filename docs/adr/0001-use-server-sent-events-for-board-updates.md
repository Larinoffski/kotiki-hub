# 0001. Use server-sent events for board updates

## Status

Accepted

## Context

The game API is the publisher. The browser follows updates to the shared
field and leaderboard. Player actions already reach the game API through
HTTP requests.

## Decision

Expose one Server-Sent Events stream per topic and use the browser's
`EventSource` API. Event IDs combine a hub process generation and a sequence
number for the topic. Keep a bounded replay buffer per topic. Send
`snapshot-required` when a cursor is missing or its events cannot be replayed.

## Alternatives considered

WebSocket provides bidirectional messaging. It would also require a browser
reconnect and resume protocol for updates which only travel from the hub to
the browser.

## Consequences

A same-origin reverse proxy can route only the stream endpoint to the hub.
It must flush events without buffering. Kotiki remains the authority for
snapshots. Each hub instance manages its own streams and replay history, so
the initial deployment uses one instance.
