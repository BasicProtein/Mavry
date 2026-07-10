# Module Size Boundaries

Mavry modules should stay small enough to test, review, and replace independently.

## Limits

- React component files over 500 lines require a split plan before more behavior is added.
- Controller or service files over 800 lines require a split plan before more behavior is added.
- Test files over 2000 lines should be split by behavior area.
- Generated files may exceed these limits, but generated output must live under an obvious generated path.

## Dependency Direction

- UI renders state and dispatches user intent.
- Feature services own side effects and daemon calls.
- Domain models stay independent of HTTP DTOs.
- Electron main owns desktop lifecycle only.
- The daemon owns durable business state.

## Split Order

1. Pure projection functions.
2. Command handlers.
3. View model builders.
4. UI child components.
5. Store reducers.
