# User-Facing Text

Mavry keeps user-visible text owned by the product and separate from daemon technical errors.

## Rules

- Store reusable UI text under `contracts/i18n`.
- Use stable dotted keys with lower camel segments, such as `daemon.statusReady`.
- Keep daemon error codes technical and map them to UI text in the client.
- Do not render raw daemon error messages directly in the desktop UI.
- Add or update catalog entries when a new screen, action, or recoverable error becomes visible to users.

## Catalog Shape

Each locale file is a JSON object:

```json
{
  "daemon.statusReady": "Daemon is ready."
}
```

Values must be non-empty strings. Keys must be stable enough for tests and future translations.
