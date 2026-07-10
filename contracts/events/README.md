# Event Contracts

This directory will hold business event schemas. Event frames are update signals; durable state remains available through HTTP APIs.

## Dirty Topics

- `agent.session.changed`: agent session list or session metadata changed.
- `agent.message.changed`: agent messages or message activity changed.
- `agent.request.changed`: approvals or interactive prompts changed.
- `task.changed`: task list or task metadata changed.
- `task.run.changed`: task run state or run logs changed.
- `app.changed`: app installation state, runtime URL, or package metadata changed.
- `app.factory.job.changed`: app factory job state or validation details changed.

Clients should treat these topics as refresh signals and fetch current durable state through HTTP APIs.
