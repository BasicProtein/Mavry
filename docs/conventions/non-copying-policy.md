# Source Independence Policy

Mavry is built from its own product requirements, contracts, tests, and implementation choices.

## Rules

- Do not import code, generated artifacts, schema files, tests, product copy, images, icons, or internal naming from another product.
- Do not use another product's file tree as a starting point.
- Treat outside products as behavior inputs only; Mavry code must be written from Mavry contracts and tests.
- Keep product-facing text, API names, database schema, event names, and package names owned by Mavry.
- When behavior is unclear, choose the simplest local-first workflow that fits the Mavry blueprint.

## Review Checklist

- New code has tests or a clear verification command.
- New names are product-owned and do not mirror another project.
- New docs describe Mavry decisions rather than another codebase.
- New assets are original or explicitly licensed for Mavry.
