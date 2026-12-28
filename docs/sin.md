# Local SIN inference

Use `-sin-model PATH` for one invocation. This selects the local SIN Qwen
server instead of the normal launcher, for both interactive and headless use.
It requires a working SIN checkout with `qwen --serve` support and a compatible
local GGUF. Horizon does not install SIN, download weights, or change your
launcher, settings, or services. **Switch back** by omitting all `-sin-*` flags.

## Smoke test

From the Horizon Code repository root, substitute your executable and model
paths. The following starts real inference in a fresh, small workspace:

```sh
SIN="$HOME/projects/sin/sin"
MODEL=/absolute/path/to/compatible.gguf
scratch=$(mktemp -d) || exit 1
mkdir "$scratch/work"
printf 'violet-73\n' > "$scratch/work/probe.txt"
go build -o "$scratch/horizon-code" ./cmd/horizon-code
"$scratch/horizon-code" -sin-command "$SIN" -sin-model "$MODEL" \
  -workspace "$scratch/work" -session-dir "$scratch/sessions" \
  -capability safe -max-steps 4 \
  -prompt 'Call read_file on probe.txt, then reply with only its contents.'
```

Look for the local SIN endpoint, a successful `read_file` call, `violet-73`
in the answer, and server shutdown. A guessed answer without a tool call does
not verify tool use. For the TUI, omit `-prompt` and its argument. For a CPU-only
protocol check, run `go test ./cmd/horizon-code ./internal/model -run SIN`;
these tests use a fake server, not the model.

## What runs

By default Horizon executes the equivalent of:

```sh
"$HOME/projects/sin/sin" qwen "$MODEL" --serve 8090 --ctx 4096 --branch-mib 64
```

Override those defaults with `-sin-command`, `-sin-port`, `-sin-ctx`
(4096–16384), and `-sin-branch-mib` (0–4096; 0 disables branch caching). Use the cache only
for a trusted single-user session. Do not pre-start SIN: Horizon owns the child,
refuses an already healthy endpoint, and stops its own process group on exit.
Use a free port. The executable and weights must be trusted.

Horizon checks `/health`, then verifies the resolved filename stem, owner
`sin`, and context via `/v1/models` before sending prompts to
`/v1/chat/completions` on `127.0.0.1`. Redirects are not followed. Conflicting
launcher, URL, and model flags are rejected. Failure does not trigger another
backend. SIN is single-slot and greedy: no sampling or thinking parameters are
sent. Streamed tool calls and usage use the usual Horizon agent loop.

Each reply gets at most one eighth of the context, capped at 4096 tokens
(512 by default). Horizon reserves that space before each request. Context
estimates are approximate; tool schemas, workspace instructions, and file
contents also take space. If a request exceeds the budget, try a smaller
workspace or increase `-sin-ctx` if the model and available memory allow it.
