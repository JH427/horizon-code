# Local SIN inference

Use `-sin-model PATH` for one invocation. This selects the local SIN Qwen
server instead of the normal launcher, for both interactive and headless use.
It requires a working SIN checkout with `qwen --serve` or `pipeline --serve` support and a compatible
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

For the optional Qwen3.8-27B or Qwen3.6-35B hybrid engine, add `-sin-pipeline`
after `-sin-model "$MODEL"` above and use a compatible hybrid GGUF.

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

### Hybrid pipeline

`horizon-code -sin-model PATH -sin-pipeline` instead runs:

```sh
"$HOME/projects/sin/sin" pipeline "$MODEL" --serve 8090 --ctx 4096 --tools --mtp --tile 16 --width 3 --draft-vocab 65536 --prefix-cache
```

`-sin-command` and `-sin-port` still apply. The default context is 4096 and
two-branch caching is disabled. `--prefix-cache` instead lets SIN keep one
GPU prompt checkpoint for a trusted single-user session. SIN reuses it only
when the prefix token IDs match exactly and discards it on cancellation.
With `make pipeline-long pipeline27-long` (tile 16) or `make quad-long` (FORGELINK), `-sin-ctx 16384` selects the
larger window with or without `-sin-forgelink`. Only 4096 and 16384 are
accepted in hybrid mode; `-sin-branch-mib` must be zero if specified. SIN's Qwen XML adapter must expose
standard streamed tool calls. Horizon does not parse raw XML replies.

See [FORGELINK](forgelink.md) for the optional `-sin-forgelink` hybrid flag. It switches to Quad tile 128 and keeps a second checkpoint for repeated tool calls. Repeat `-sin-source PATH` to explicitly include small trusted workspace files.

### Both modes

Horizon checks `/health`, then verifies the resolved filename stem, owner
`sin`, and context via `/v1/models` before sending prompts to
`/v1/chat/completions` on `127.0.0.1`. Redirects are not followed. Conflicting
launcher, URL, and model flags are rejected. Failure does not trigger another
backend. SIN is single-slot and greedy: no sampling or thinking parameters are
sent. Streamed tool calls and usage use the usual Horizon agent loop.

Each reply gets at most one eighth of the context, capped at 4096 tokens
(512 by default). Horizon reserves that space before each request. Context
estimates are approximate; tool schemas, workspace instructions, and file
contents also take space. At 4096, the agent checks estimated input against
3584 tokens before each step and rejects reported total usage (including the
reply) above 3584 afterward. Keep prompts and tool results small. For example,
with default `safe` tools, no workspace instructions and a short prompt, the
harness estimated about 1050 tokens before the first call (1180 with Git
tools). These are JSON size estimates, not Qwen tokenizer measurements.
Long file reads or command output can exhaust the next step's budget. At
16384, the reply reserve is 2048 and the agent budget is 14336. Check
that the engine, model and available memory support the larger context.
