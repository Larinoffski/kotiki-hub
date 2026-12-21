# Kotiki Hub

Go service for broadcasting live updates to the Kotiki field and leaderboard.

## Development

Development and CI use Docker Compose. Copy `.env.example` to `.env.dev`
and set the listed values, including a publish token of at least 32
characters. Run `make up` to start the development container and
`make serve` to run the service. Use `make lint` to check formatting
and run Go vet.

Start the test environment with `make up ENV=test` and run `make test`.
See [environment setup](envs/README.md) for the test fixture.

## HTTP contract

- `POST /v1/publish` takes a bearer token and JSON with a `topic` of `field`
  or `leaderboard` and a `data` value. Use `Content-Type: application/json`
  and keep the body within 16 KiB. Success is HTTP 202. Publish only after
  the game transaction commits. Consumers treat events as invalidations and
  fetch the authoritative state from the game API.
- `GET /v1/stream?topic=field` (or `leaderboard`) streams SSE events. A
  `message` event carries the published JSON. IDs are opaque. On reconnect,
  send `Last-Event-ID` to replay missing events from the selected topic.
  A `snapshot-required` event tells the consumer to refresh from the game API.
  When the stream connection limit is reached, the response is HTTP 503 with
  `Retry-After`.
- `GET /metrics` exposes Prometheus metrics for connections, publish and
  delivery counts, dropped messages, overflow disconnects and delivery latency.
  A delivery is an event flushed to a subscriber, including replay. A drop is
  a failed enqueue that disconnects a subscriber with a full queue. Restrict
  this endpoint to internal monitoring.

The game proxy should expose the stream on the same origin and forward events
without buffering. Route publishes and metrics over the internal network.
See [ADR 0001](docs/adr/0001-use-server-sent-events-for-board-updates.md).

## Kafka field events

If `KAFKA_BOOTSTRAP_SERVERS` is configured, the hub reads `cat.placed` in the
`kotiki-hub` consumer group. The existing `field` stream receives only the
coordinates, color, and team. The HTTP API is available in both modes and
the local Kafka profile uses one hub instance.
The internal `GET /readyz` endpoint returns HTTP 503 while the Kafka consumer
has no assigned partitions and HTTP 204 once the hub is ready. HTTP mode
returns 204 as soon as the server is running.
See [ADR 0002](docs/adr/0002-consume-kafka-placement-events.md).

## Image

After CI passes on `main`, `.github/workflows/publish-image.yml` publishes
`ghcr.io/larinoffski/kotiki-hub:sha-<commit>` to GHCR.

Each published tag supports Linux on AMD64 and ARM64. Use the image index
digest when pinning the image in Kotiki.
