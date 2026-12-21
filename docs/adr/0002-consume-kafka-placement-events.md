# 0002. Consume Kafka placement events

## Status

Accepted

## Context

Kotiki compares a direct HTTP stack with a Kafka stack. In Kafka mode the
game publishes one event for a placement, and the metering bridge and
Kotiki Hub need independent progress through the placement topic.

## Decision

When Kafka bootstrap servers are configured, consume `cat.placed` with the
`kotiki-hub` group. Validate the field payload and publish only its public
fields through the existing hub. Commit offsets after publication and skip
invalid placement records. The HTTP API still supports direct delivery.

## Alternatives considered

A separate Kafka-to-HTTP adapter could call the existing publish endpoint.
The hub can consume directly with the same stream and replay implementation,
so this local profile uses one fewer service.

## Consequences

The Kafka profile uses one hub instance because the SSE replay buffer belongs
to its process. Retried Kafka records can result in repeated field
notifications. Clients already refresh the authoritative field snapshot in
response to these notifications.
