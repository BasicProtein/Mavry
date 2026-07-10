# API And Event Contracts

Contracts are the source of truth between the desktop client, daemon, CLI, and future workspace apps.

## HTTP

- OpenAPI documents live under `contracts/openapi`.
- Daemon handlers decode requests, call services, and encode responses.
- Error responses use `code`, `message`, and optional `detail`.
- User-facing text is mapped by the client; daemon errors stay technical and stable.

## Events

- Event schemas live under `contracts/events`.
- Business events carry update signals and compact metadata.
- Durable state is read through HTTP after an event signal.
- Terminal byte streams use a separate channel from business events.

## Versioning

- Every public contract includes a schema version.
- Breaking changes require a new version and a migration note.
- Contract checks run before build checks.
