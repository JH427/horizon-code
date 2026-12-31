# PROVING GROUND · live SIN agent benchmark

Three small independent programming tasks, each run twice. The agent implements carton and fee rules from a specification, debugs elapsed time and minute rollover, then extracts a shared calculation and migrates two consumers. It gets the current files in the prompt, not the replacements. This measures constrained expression programming and tool use, not repository discovery or unrestricted software development.

## Run

The offline verifier test needs no server:

```sh
go test -count=1 -run '^TestProvingVerifier$' ./internal/agent
```

For the live test use a fresh, dedicated, trusted loopback SIN hybrid server with tools and layered FORGELINK enabled. See [FORGELINK](forgelink.md#reproduce-the-fixture) for the layered server command. Never enable this in hosted CI. From the Horizon Code checkout, with the same local GGUF path in `MODEL`:

```sh
HORIZON_PROVING_PORT=8090 HORIZON_PROVING_CTX=4096 \
HORIZON_PROVING_MODEL="$(basename "$MODEL" .gguf)" \
  go test -v -count=1 -timeout=15m -run '^TestProvingGround$' ./internal/agent
```

Without the port the live test skips. Only `127.0.0.1` is used, without redirects or proxies. The client checks the model ID, SIN owner and context before starting. For a supporting server, change **both** `--ctx` and `HORIZON_PROVING_CTX` to `16384`; default is `4096`. Same short tasks in either case, not a long-context stress test. Each attempt allows eight model steps, ten tool calls and two minutes. The estimated prompt budget reserves 512 tokens for the response; the server enforces actual context limits.

## Trust boundary

A new temporary directory and real agent loop per attempt. Only `edit_file` on the exact listed `.rule` names (128 bytes per file) and `check_rules` with `{}` are registered. No shell, command runner, compiler or model-provided tests. The verifier lives in the test binary. It parses a single expression as data and interprets only decimal integers, one input variable, parentheses and binary `+ - * / %` with integer semantics. Division by zero and magnitudes above one million fail. Every stage must match its independent reference for **all** inputs 0 through 1000. Stage one takes `x` and produces `y`; downstream stages accept only `y`, including values unreachable from the current first stage. A failed check reports the first failing file and, for mismatches, a counterexample.

## Reading `PROVING` JSON lines

- `cold` starts a new instruction revision on the resident server. `repeat` immediately replays the identical task from pristine files, not from the solved state. These labels describe order, not guaranteed cache behavior or model startup. Inspect `Cached[0]` for actual first-request reuse. `Cached`, `Prompt`, `Output` are token counts for model calls with successful receipts; a failed stream can leave a partial or empty series.
- `FirstUsefulMS` ends at the first edit whose changed file passes its complete stage contract, not merely a successful write. Null means none. Later regression or task failure does not erase that timestamp. `Millis` spans `Engine.Run` through independent final verification, excluding fixture setup and server discovery.
- `Correct` records final file correctness; `Checked` requires a passing agent-requested check since the last edit. `verified` requires both, a clean run and final `DONE`. `FailedChecks` counts rejected rule sets; `ToolErrors` counts tool failure events, including failed checks. A recovered task can still pass.
- Phase and combined `VerifiedPerSecond` divide verified tasks by summed elapsed seconds **including failures**. No warmup exclusions or best-of retries. The test reports all six attempts and totals before failing on any unsuccessful outcome. Setup failures abort instead. Keep the paired records together; three synthetic pairs do not establish general speedups.

## Pilot log · Qwen3.6-35B-A3B UD-Q4_K_XL

Strix Halo 8060S, 16K Quad, width 3, 65,536 proposal rows, layered cache. [All attempts, including failures](proving.jsonl). No testing on private repositories. Separate exploratory runs below are **not** independent holdouts. We revised protocol handling after seeing these tasks. `HORIZON_PROVING_LEGACY=1` disables explicit single-call guidance for comparison.

1. `original` — **0/6** verified. The model stopped after one text reply each time. No edit executed. A fast text response does not count as work.
2. `legacy` — **0/6** in a repeat with tag counts recorded. Each unrecognized reply contained two or three tool-call openings. SIN only accepts a single complete structured call. No raw text was executed.
3. `guidance` — **4/6** after explicitly asking for a single call per turn. Debugging and refactoring passed twice each. Refactoring recovered after a failing verifier both times. Implementation hit engine errors twice. The reported throughput of 0.156 verified tasks/s includes those failures. These runs used the same resident server as `legacy` with different system prompts. They did not measure model startup.

A malformed response while the workspace is already dirty still needs a verification reminder. Replaying rejected XML in chat history can invalidate the next template. An experimental retry replaced that unstructured assistant text in the pending-verification history with an inert notice and asked for one new action at a time. It does not split XML, execute text, change tool permissions, increase the step limit, or drop verification. `UnparsedCalls` counts literal opening tags in the returned final text only, not all intermediate replies, and was absent in `original`.

4. `repair` — **4/6** again in 45.52 s. The retry avoided the HTTP template rejection but both implementation attempts still exhausted eight steps. We rejected this change: more elapsed time with no increase in useful work. The selected behavior instead stops on an unaccepted tool-call opening during pending verification, keeps that verification pending, and does not keep rejected XML in the conversation.
5. `stop` (selected) — **4/6** in 25.49 s, or 0.157 verified tasks/s including both failures. Initial attempts: 2/3 in 14.96 s; repeats: 2/3 in 10.52 s. The initial requests of all three pairs restored zero IDs, repeats restored 656 on the first model step. Both debug and refactor attempts passed in each phase. Both implementation attempts failed after two model responses, so **the opt-in live test returns a failure**. The original and attempted fixes remain visible. These are not six different projects and this is not a speed comparison against another backend.
