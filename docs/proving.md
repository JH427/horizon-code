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

## PROVING GROUND II · one action at a time

Run `TestProvingGroundII` instead of `TestProvingGround` to use the test-only planner. The original test, [pilot receipts](proving.jsonl), production prompts and tool permissions are unchanged. II always enables single-call guidance. The first three tasks are exactly the original problems. Three more exercise unrelated transformations:

| Task | Changed files required | Contract |
|---|---:|---|
| `pixels` | 4 | Decode low-byte RGB332 into separate color channels using integer arithmetic. |
| `rotation` | 3 | Fix a wrapping sequencer with different bar and beat numbering conventions. |
| `calibration` | 3 | Factor a shared integer calibration out of two sensor readouts without changing truncation order. |

The planner takes the ordered paths already listed in the request. It suggests the first untouched path at the end of that request and updates its suggestion after a successful write. After all files have changed, it prompts for a separate verification call. Paths can be revisited. The worklist tracks **writes, not correctness**: even a wrong replacement advances it, a failed write does not. It supplies no replacement text, expected answers, evaluator feedback or new tool calls. Only `check_rules` reports errors to the model. All edits still go through the same restricted editor. This is an experiment for tasks with a known write set, not automatic source discovery.

The verifier, step limit, tool budget, output limit, exact `DONE` criterion and timing boundaries are identical to the pilot. Independent input domains still include **all** 1,001 values at each stage. The benchmark does not run generated programs or modify checked-out files. Run offline controls with `go test -count=1 -run '^TestProving(Verifier|PlanTracksWritesNotAnswers|Hints|AdaptiveHints)$' ./internal/agent`.

For the live experiment, use a new dedicated Qwen3.6-35B-A3B UD-Q4_K_XL server (SIN `make quad-long`) on trusted loopback, no other clients, `--serve 8090 --ctx 16384 --tools --mtp --tile 128 --width 3 --draft-vocab 65536 --prefix-cache --quad --forgelink`. Then from the Horizon Code root:

```sh
HORIZON_PROVING_PORT=8090 HORIZON_PROVING_CTX=16384 \
HORIZON_PROVING_MODEL="$(basename "$MODEL" .gguf)" \
  go test -v -count=1 -timeout=30m -run '^TestProvingGroundII$' ./internal/agent
```

Read [II receipts](proving2.jsonl) using the same fields as above. Each round contains six tasks, two attempts each and three totals. The binary fails if **any** attempt fails. Repeats are not independent projects. These are small arithmetic fixtures, not an estimate of general coding performance or a comparison between inference engines.

### Guidance experiments · Radeon 8060S

Set `HORIZON_PROVING_GUIDE` to reproduce each round. The same template is used for every task within a mode, without access to the expected functions. These are **development results**: we adjusted the guidance after observing failures, not a blinded benchmark.

1. `queue` — name the next file, restate the integer-only grammar and request a single action. The implementation pair now produced a correct first edit, but failed both attempts after two failed checks each.
2. `order` — also remind the model of the input variable, independent input range, exact text matching and integer division order (`a*(b/c)` need not equal `a*b/c`). This solved both implementation attempts in four responses each. It also solved the rotation pair, **but regressed from 2/2 to 0/2 on debugging**.
3. `adaptive` (II default) — use the extra reminders only for files whose entire supplied initial content is `0`, the placeholder convention in this suite. For initialized files, suggest just the next edit. The first prompt asks for silent boundary checks when its first file is a placeholder. This heuristic depends on the fixture convention, not a general distinction between bugs and new code.

| Round | Original verified | Added verified | Total time including failures | Verified/s |
|---|---:|---:|---:|---:|
| 1 · queue | 4/6 | 0/6 | 68.18 s | 0.059 |
| 2 · order | 4/6 | 2/6 | 88.70 s | 0.068 |
| 3 · adaptive | 6/6 | 0/6 | 74.30 s | 0.081 |

On the original six attempts, round 3 took about 27.45 s (0.219 verified/s) versus the historical `stop` result of 25.49 s (0.157 verified/s). **More work completed, not lower latency.** Both implementation attempts passed on the first verifier call. Both refactor attempts needed repair after a failed check and consumed all eight model steps. The six initial requests in each round started with zero restored tokens, all repeats with 656. These timings are exploratory observations from separate runs.

**The expanded test is still red: 6/12.** Round 3 recovered debugging but lost both rotation attempts relative to round 2. Each rotation attempt recorded three tool errors without a completed verifier check. Pixels and calibration each reached eight responses, with two and three failed checks per attempt respectively. All six added attempts ended in engine errors with incorrect files despite a useful first edit. No round solved either pixels or calibration. There is no per-task best-of selection, no success credit for partial edits, and no production change.
