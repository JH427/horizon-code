# FORGELINK · Horizon Code × SIN

Experimental opt-in for trusted single-user local sessions. Requires a recent [SIN hybrid checkout](https://github.com/JH427/SIN/blob/main/docs/forgelink.md) with `--forgelink`, the `make quad` build, and a supported local Qwen3.6-35B-A3B or Qwen3.8-27B GGUF. Do not point the flag at Qwen4, the conventional `qwen` backend or an older release. The ordinary launcher, capability policy, model files and tool availability are unchanged.

```sh
# Run in the SIN source checkout with prerequisites installed:
make quad
# Run in the Horizon Code checkout:
go build -o horizon-code ./cmd/horizon-code
./horizon-code -sin-command /path/to/sin -sin-model /path/to/model.gguf \
  -sin-pipeline -sin-forgelink -capability safe -workspace /path/to/workspace
```

Horizon starts and stops its own loopback child. `-sin-forgelink` selects Quad tile 128 and a second checkpoint with `--forgelink`. Width 3, 65,536 proposal rows, 4,096 default context and the one-eighth response reserve stay in force. Use `-sin-ctx 16384` with `make quad-long` for a 2,048-token reserve. Omit `-sin-forgelink` to go back to the ordinary tile-16 pipeline. No change to the default server when SIN flags are omitted.

The existing tool registration order and hierarchical `HORIZON.md` content form a stable system segment. Go encodes tool parameter map keys deterministically. User edits, file contents returned by tools and verification results remain ordinary later messages. No project walk or extra source upload by default. The local client sends `sin_prefix: "layered"` and requires `usage.prompt_tokens_details.cached_tokens` in the final streamed usage. The count is not subtracted from the context budget. An unsupported server or bad receipt fails the request rather than changing backends or dispatching unverified tool calls.

SIN uses the longest matching checkpoint from a single live branch. A different task can still reuse the initial segment; later tool calls can reuse more of the conversation. Both checks include exact token IDs through the next successor and the predictor mode. A changed revision marker within the system root invalidates it; an edit after the checkpoint is replayed. This is **not** a Git or filesystem watcher. Restart to reload workspace instructions, or to change workspaces and trust boundaries. Do not use a shared service. The additional device allocation depends on model architecture, not repository size.

## FORGELINK III: explicit project context

With a SIN build supporting `sin_prefix: "source"`, list small trusted files in dependency order (dependencies first):

```sh
./horizon-code -sin-command /path/to/sin -sin-model /path/to/model.gguf \
  -sin-pipeline -sin-forgelink -sin-ctx 16384 -workspace /path/to/workspace \
  -sin-source go.mod -sin-source pkg/types.go -sin-source pkg/parser.go
```

`-sin-source` requires `-sin-forgelink` and selects `source` instead of `layered`, with the same receipt requirement. Only the named paths are read for this snapshot. There is no dependency discovery, glob expansion, Git lookup or ignore filtering for selection. Do not select secrets. Use a trusted tree: this is not a sandbox against concurrent writers, hard links or bind mounts.

- Up to eight distinct clean workspace-relative paths (256 bytes each), regular UTF-8 files without NULs or symlink components. Combined limits: 8 KiB raw and 12 KiB of encoded JSON lines. Missing, unsafe or oversized inputs fail the turn; no truncation or stale fallback. The normal context budget still applies.
- Each user turn rereads the files in flag order. `FORGELINK_SOURCE_V1` includes a SHA-256 revision over ordered JSON lines containing paths and contents, not timestamps or a Git commit. Changing a selected byte, path or order changes the prefix. Unselected edits do not. Exact token checks still govern reuse.
- The snapshot prefixes the first user message for model requests only. It is not a system instruction or a stored history entry. It stays fixed across tool calls until the next user turn; use tool results for newer edits. Model replies and tool events can still quote data in session logs. `HORIZON.md` instructions continue to load separately at startup.

## Isolated edit-and-test pilot

![Elapsed time per three verified edits across four rounds](forgelink.svg)

[Per-task counts and durations](forgelink.jsonl) · Ryzen AI Max+ 395, Radeon 8060S, Qwen3.6-35B-A3B-UD-Q4_K_XL, ROCm 7.2. The Go integration fixture uses the real agent loop, HTTP/SSE model client, file editing and verification tools. It runs a fresh agent per task against a shared resident local model. Only two tools are registered and gated: literal modification of one temporary `settings.ini`, then exactly `go test` against a fixed Go test checking the whole file. The model cannot edit executable files or choose a shell command. The test also requires the expected tool order, final file and `DONE` response. This is not a measurement of unrestricted agent behavior, autonomous code generation or a general repository workload.

| Configuration | Median three-edit time | Restored / prompt IDs | Hit requests / 36 |
|---|---:|---:|---:|
| Existing pipeline, tile 16 auto | 15.342 s | 19,312 / 30,904 | 24 |
| Quad 128 auto | 9.927 s | 19,200 / 30,904 | 24 |
| Quad 128 system only | 10.021 s | 19,264 / 30,904 | 28 |
| **Quad 128 layered** | **8.509 s** | **21,952 / 30,904** | **28** |

Median paired time savings over four three-edit rounds: **44.55% vs the existing pipeline**, **14.14% vs Quad auto** and **14.79% vs system only**. The first figure includes the change to wider prefill. More hits alone don't imply less work: system-only reuse restores fewer IDs than layered on tool follow-ups. The control requests add `sin_prefix: "auto"` solely to report actual restored counts. All arms produced 1,220 output IDs per arm across measured tasks, not necessarily identical sequences. All 48 timed tasks and eight warmups passed.

Each block used fresh resident servers. First block: system only, Quad auto, existing, layered; second block reversed. The layered policy was added after inspecting the earlier arms, so this is exploratory. Each arm has one warmup task (session 0, excluded), then two three-task rounds. Task 0 starts with new workspace instructions, task 1 keeps that revision and changes the request, task 2 changes the revision. Revision numbers are synthetic, not real commits. Each edit uses the same small template and a fixed instruction to issue a tool call without preamble. An earlier exploratory prompt with narration did not produce a recognized tool call; strict parsing was retained. Results are not independent across template repetitions.

`Millis` measures `Engine.Run` including HTTP, model processing, tool execution and the verifier, excluding server startup, fixture creation and the harness's postcondition check. Sum by `Block,Arm,Session` for sessions 1 and 2; compare corresponding session sums before taking the median. Arrays `Cached`, `Prompt`, `Output` give receipt counts for the three model calls per edit. No output text, temporary paths, model files or tool transcripts are in the records.

## Reproduce the fixture

Unlike normal CLI mode, this opt-in test connects to a **dedicated manually started local** SIN server. Use trusted software and an unused loopback port. The fixture never starts an external provider or downloads a model. Use the same GGUF in each run. To reproduce the server configuration from the SIN checkout:

```sh
# base:    --tile 16
# quad:    --tile 128 --quad
# pinned:  --tile 128 --quad
# layered: --tile 128 --quad --forgelink
SIN_STAGED_LOAD=1 ./sin pipeline "$MODEL" --serve 8090 --ctx 4096 --tools \
  --mtp --width 3 --draft-vocab 65536 --prefix-cache --tile 128 --quad --forgelink
```

In the Horizon Code checkout, with the same `MODEL` path, select the corresponding arm. The Go module dependencies and toolchain must already be available. Stop the test server before changing arms. Never enable the live fixture in hosted CI.

```sh
HORIZON_PILOT_PORT=8090 HORIZON_PILOT_ARM=layered \
HORIZON_PILOT_MODEL="$(basename "$MODEL" .gguf)" \
  go test -v -count=1 -run '^TestForgeLinkPilot$' ./internal/agent
```

## Failed-test recovery

A separate [recovery screen](forgelink-recovery.jsonl) requests a deliberately incorrect first edit. The real verifier returns a failure and the expected setting; the agent must read that feedback, edit again, run the test successfully and finish. Five model requests per task. Set `HORIZON_PILOT_RECOVERY=1` in addition to the test variables above. One warmup per arm, then two two-task rounds, layered → Quad auto → existing; no reversal. Each round starts a new instruction revision and retains it for the second task. No best-of retries. All 12 timed tasks passed, as did three warmups.

| Pipeline | Mean two-task time | Verified recoveries/s | Restored / prompt IDs |
|---|---:|---:|---:|
| Existing | 14.938 s | 0.134 | 15,192 / 20,168 |
| Quad auto | 10.362 s | 0.193 | 15,104 / 20,168 |
| Layered | 8.798 s | 0.227 | 16,480 / 20,168 |

Throughput counts only correctly repaired, tested and completed tasks over total `Engine.Run` time. The verifier gives a direct correction; this does not measure independent bug diagnosis. `FirstEditMS` here is the deliberately wrong change, **not** useful output. The ordinary edit pilot was recorded before adding that field and the expected-value message on failure.

## First useful action

One additional [short round](forgelink-first.jsonl) per arm with `HORIZON_PILOT_SHORT=1` timed the **first completed correct edit** from `Engine.Run` entry, not first text, draft or token. Existing → Quad auto → layered, one discarded warmup each, one new revision then one new request on that revision. All six measured tasks went on to pass their verifier. Times in milliseconds:

| Arm | New revision | Same revision, new task |
|---|---:|---:|
| Existing | 3,707 | 3,754 |
| Quad auto | 2,257 | 2,327 |
| Layered | 2,290 | 755 |

This is one observation per cell, not a percentile or an expected interactive speedup. Layered did not improve the revision miss against Quad auto. It restored 688 system IDs on the second task, then 752 and 848 on tool follow-ups. Like the recovery run it uses a separate timing block, not additional samples for the main comparison.

## Source-revision integration test

With an isolated `make quad-long` server at `--ctx 16384 --quad --tile 128 --prefix-cache --forgelink --mtp --tools --width 3 --draft-vocab 65536` and no prior requests, exercise the Go snapshot loader, actual HTTP client and cache receipts above 4,096 input IDs:

```sh
HORIZON_SOURCE_PORT=8090 HORIZON_SOURCE_MODEL="$(basename "$MODEL" .gguf)" \
  go test -count=1 -v -run '^TestSINSourceLive$' ./cmd/horizon-code
```

The fixture selects a synthetic arithmetic table and a configuration file. It changes the question on the second call, rewrites a six-letter value without changing file size on the third, and changes the question again on the fourth. It requires the exact value after every request and a cold/hit/cold/hit pattern with both hits restoring over 4,096 IDs. No tools are executed. This is a cache-correctness probe, not a general retrieval benchmark. A separate [PROVING GROUND](proving.md) test exercises multi-file agent edits.

The 35B Q4_K_XL probe on Strix Halo completed all four checks. Input lengths were 4,563 / 4,560 / 4,562 / 4,559 IDs; restored counts **0 / 4,512 / 0 / 4,512**. Elapsed times through response were 11,433 / 300 / 11,710 / 301 ms respectively. This highly repetitive fixture uses two synthetic values and tiny outputs. Do not extrapolate to real project latency. It tests the source protocol directly, not a four-turn agent conversation.

The opt-in FORGELINK agent instructs the model to wait after one tool call. Raw XML is never treated as executable. When a malformed reply interrupts required verification, the agent stops with an error and leaves verification pending rather than replaying rejected tool-call markup. This does not add a command or a tool to any capability level. The older edit pilot predates that prompt change.
