# Choreo Studio (web)

React + Vite frontend for Choreo Studio. The UI talks to the Go studio server over `/api` and WebSocket endpoints proxied in dev.

## Layout

```
src/
├── app/           App shell, routing, providers
├── pages/         Top-level route pages
├── features/      Feature modules (device, flows, agent, ux, …)
├── shared/        API client, hooks, types, shared components
├── styles/        Global CSS (Tailwind)
└── main.tsx       Entry point
```

Imports use the `@/*` path alias (configured in `tsconfig.json` and `vite.config.ts`).

## Scripts

| Command                | Description                                |
| ---------------------- | ------------------------------------------ |
| `npm run dev`          | Vite dev server with API proxy to `:9080`  |
| `npm run build`        | Production bundle → `internal/studio/assets/dist` |
| `npm run typecheck`    | TypeScript `--noEmit`                      |
| `npm run lint`         | ESLint                                     |
| `npm run test`         | Vitest unit tests                          |
| `npm run format:check` | Prettier check                             |

## Development

```bash
cd web/studio
npm install
npm run dev
```

Open `/` for Studio, `/launcher` for the preflight screen, `/ux-preview` for the UX harness preview.

## Contributing

- Colocate feature code under `src/features/<name>/`.
- Put transport helpers in `src/shared/api/` (`client.ts` for JSON/fetch, `sse.ts` for streaming).
- Add shared types in `src/shared/types/` and export from the barrel `index.ts`.
- Prefer `@/` imports over deep relative paths.
