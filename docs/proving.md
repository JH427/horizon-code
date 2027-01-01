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

## PROVING GROUND III · state and repair

Can an advisory planner reduce retries without seeing solutions? III runs **only in tests**. The original `TestProvingGround` and `TestProvingGroundII` use their previous behavior. This is a follow-up to II, not a repetition of its timing claims.

The new wrapper has access to the supplied ordered paths and files, successful writes and ordinary tool errors. At the start and after a tool result it names the next file, reads the actual current contents, and shows that exact `old_text` as JSON data. A failed write does not advance the worklist. A `check_rules` error naming a known file moves that file to the front for repair; a successful repair does **not** count as verification. No extra calls to the interpreter, no generated replacement expressions from the wrapper, no access to expected functions, and no branching on task name, filename semantics or initial placeholder status. Each stage has the same public positional contract: the first uses `x`, later stages use `y`, independently over 0…1000. The original verifier still reports its first counterexample in the ordinary tool error.

The same restricted `edit_file`, immutable integer checker, eight-step, ten-tool, two-minute budgets, single-call protocol and exact `DONE` requirement apply. A successful write to the last file, a correct final workspace, and even a `PASS` on step eight do **not** count as a completed task without the final `DONE`. The live tests fail on any unsuccessful attempt. All deadlines and failed attempts are included in aggregate task time; model/server startup is not. Files contain only arithmetic data, never executable model programs.

### Experiment design

Two development runs on the six projects from II. Compare verified completions, breaking ties by verified tasks per second over the whole run. No per-task selection. Both modes are shared across the suite:

1. `current`: JSON state with path, current text and variable; exact-copy reminder and silent boundary checks.
2. `domain`: use the tool's JSON field names directly. Reiterate that downstream stages must handle inputs even if unreachable from earlier stages, and restate the single-call rule. This changes multiple prompt details, not an isolated ablation.

Freeze both modes, the selection rule and the new task set before the second development result. Evaluate only the selected mode once on six separate projects: deposit accounting, nested packages, badge numbering, warehouse reserve rounding, shared coordinates and batch counts. Each task runs twice, resetting files and agent state but retaining the server cache between attempts. This is transfer within one expression language and tool protocol, **not** independent software repositories. No tuning on the transfer results. The now-public prompts are no longer blind.

Use the 16K Qwen3.6-35B-A3B server configuration from II and a fresh dedicated instance for each invocation. Set `HORIZON_PROVING_PORT`, `HORIZON_PROVING_CTX=16384` and `HORIZON_PROVING_MODEL` as above. The offline controls require no server.

```sh
go test -count=1 -run '^Test(RecoveryAfterFailedCheck|TransferContracts)$' ./internal/agent
HORIZON_PROVING_RECOVERY=current go test -v -count=1 -run '^TestProvingGroundIII$' ./internal/agent
HORIZON_PROVING_RECOVERY=domain go test -v -count=1 -run '^TestProvingGroundIII$' ./internal/agent
```

### Results · Radeon 8060S

[All attempts and totals](proving3.jsonl) use the same fields as II. `round` 1 and 2 are development, 3 is transfer. The first development run verified both implementation, refactor and calibration attempts. Both debugging attempts ended after one response with no useful edit. Both pixel attempts finished with correct files but without final verification. Both rotation attempts reached a passing check on the last available step and had no step left for `DONE`. This is why reporting correct files alone would overstate success.

| Development mode | Original | Added in II | Total | Elapsed | Verified/s |
|---|---:|---:|---:|---:|---:|
| II · adaptive (historical) | 6/6 | 0/6 | 6/12 | 74.30 s | 0.081 |
| III · current | 4/6 | 2/6 | 6/12 | 60.30 s | 0.100 |
| III · domain | 6/6 | 4/6 | **10/12** | 60.76 s | 0.165 |

`domain` won on completion count. In both rotation attempts, the model encountered one failed check, repaired the files and completed verification within budget. Both calibration attempts passed directly. Pixel decoding failed twice with two failed checks each; the workspace remained incorrect in both attempts. The selected run verified five of six initial attempts in 34.81 s and five of six repeats in 25.95 s. There is no credit for partially fixed files. The historical and current runs were separate sessions, and repeated prompts are not independent; this is not a paired engine speedup. The expanded development test remains red.

### Frozen transfer

```sh
HORIZON_PROVING_RECOVERY=domain go test -v -count=1 -run '^TestProvingGroundIIITransfer$' ./internal/agent
```

The selected mode verified **10/12** in **59.09 s** (0.169 verified tasks/s), five of six initial attempts in 33.90 s and five of six repeats in 25.19 s. Deposit, nesting, badges, coordinates and batching passed in both phases. Both warehouse attempts ended with engine errors, two failed checks apiece and incorrect workspaces. All ten successes passed without a failed check: this is evidence of task completion on new prompts, **not** of successful post-failure repair on the transfer set. No baseline was run on these prompts. The transfer test remains red; no production policy change.

## PROVING GROUND IV · reserve the last two replies

Can a tighter edit window prevent the model spending its last step on a repair it cannot verify? IV adds a **test-only** wrapper around III's domain worklist. All tasks receive the same guidance about truncation order, bounded cyclic quantities and independent input ranges. No task-name dispatch, example solutions, extra oracle calls or automatic repairs. The existing controls still apply: only listed `.rule` data, the same 128-byte editor and arithmetic interpreter, eight replies, ten calls, two minutes, a passing `check_rules` after the last change and a separate exact `DONE`. No model code is executed.

- Count actual model replies from the existing usage meter. Refuse writes on replies seven and eight **before** touching the file. After the sixth edit opportunity, direct the model to check; if a known failing file still needs repair, tell it not to claim success. This reserves space but cannot force the model to use it correctly. The verifier and final response remain model responsibilities.
- When at least three replies remain after a failed check, use the public failing path and current text from III. Ask the model to substitute the counterexample silently and reconsider range and rounding. On another failure for that file, suggest starting again from the contract instead of adding a correction constant. Count only failures with room to edit, check and finish. A four-file task with a first check on reply five permits **one** full repair cycle; the repeated-failure advice cannot help on that schedule.
- Offline tests exercise repeated failures, reserved writes, unchanged verification and positive/negative fixture controls. The advisor receives no expected functions or control expressions. All earlier benchmark entry points retain their previous behavior.

### Reproduce

Use the same dedicated 16K server settings, model and environment as III. Start a fresh server for each live command. Each project has an initial attempt and one cache-eligible repeat with fresh files. A live command fails if **any** attempt fails.

```sh
go test -count=1 -run '^TestReserve(Contracts|Retries)$' ./internal/agent
go test -v -count=1 -run '^TestProvingGroundIV$' ./internal/agent
go test -v -count=1 -run '^TestProvingGroundIVPrevious$' ./internal/agent
go test -v -count=1 -run '^TestProvingGroundIVTransfer$' ./internal/agent
```

### Results

[Attempt and phase receipts](proving4.jsonl) follow III's schema. Rounds 1 and 2 replay the two known suites. Round 3 uses three new tasks written after freezing the planner: shelf coordinates, a rounded rebate and extracting a dispatch calculation. These probe related arithmetic patterns, not a new language or repository workflow. No tuning on transfer, and no III baseline on the new tasks. Times include failures but not server startup. Historical runs were not interleaved controls.

| Suite | III domain (historical) | IV verified | IV elapsed | IV verified/s |
|---|---:|---:|---:|---:|
| 1 · original + II | 10/12 in 60.76 s | 10/12 | 57.00 s | 0.175 |
| 2 · previous transfer | 10/12 in 59.09 s | 10/12 | 60.41 s | 0.166 |
| 3 · new transfer | not run | 4/6 | 35.23 s | 0.114 |

**No additional completions on known tasks.** Both versions verified 20/24. IV took 117.41 s versus 119.85 s historically. Rotation passed twice without a failed check this time, but the same four attempts failed: pixels (three failed checks per attempt) and warehouse (one failed check and five tool errors in total per attempt). Reserving steps does not ensure a usable repair window. In particular, warehouse reached its first failed check too late for an edit, recheck and final answer.

**Transfer:** rebate recovered after one failed check in each attempt. Dispatch passed directly twice. Both shelves attempts ended in engine errors with two failed checks apiece and incorrect files. This shows a successful repair on one new task, not that the repeated-failure reminder helped. No live success followed multiple failed checks. All three live gates remain red. Keep IV test-only; there is no demonstrated reason to change defaults.

## PROVING GROUND V · earlier execution feedback

Can the model use a counterexample **before** moving to the next file? This test-only comparison keeps IV's prompt, editor, worklist, step reservation and final verifier. It adds one source of feedback: after a successful write on replies 1–5, immediately run the trusted single-file arithmetic check on the saved expression. Return only its ordinary first error, if any, and focus the worklist back on that path. On success the tool text is unchanged. No preview on a failed edit or reply six, when another edit, check and `DONE` cannot fit.

This is more verifier access, **not** a gain under equal checker work. A numerical counterexample includes the same input, actual value and expected scalar as a normal `check_rules` error. No reference expression, table of answers, hidden per-task hint, search or automatic rewrite is supplied. The checker reads the same bounded expression data through the same restricted AST interpreter. No generated executable code runs. A preview is neither a tool call by the model nor a successful verification. A wrong write remains a change, not a tool error. Only explicit full `check_rules`, then `DONE` and an independent final workspace check count. The eight-step, ten-tool, two-minute limits, exact replacements, 128-byte limit and strict single-call protocol are unchanged.

[Receipts](proving5.jsonl) include every attempt, with extra work in `Preview`: `Checks` counts single-file previews; `Inputs` counts attempted integer evaluations (zero on parse failure; stop at first counterexample, otherwise 1,001); `Failures` counts failed previews; `Skipped` counts successful sixth-step writes without previews; `Nanos` measures these extra file reads, parses and checks in wall-clock nanoseconds. These are **additional** to unchanged first-useful-edit instrumentation, explicit checks and the final independent check. `FailedChecks` still counts only explicit verifier failures. Attempt times include all preview work and failures, not startup.

### Reproduce

Use the same dedicated 16K model and environment as IV. Start a fresh server for each live command. Rounds 1 and 2 are the two earlier six-task sets. Rounds 3 and 4 share the third server in that order: the three prior transfer tasks, then two new tasks (odometer digit and orchard allocation) designed after freezing the planner. Each attempt starts with fresh files. The two attempts per task are not independent; a repeat can reuse the server cache. No tuning between suites. Compare known tasks against the archived IV receipts, not a randomized timing control. There is no IV baseline on the new tasks.

```sh
go test -count=1 -run '^TestPreview(Contracts|Boundaries)$' ./internal/agent
go test -v -count=1 -run '^TestProvingGroundV$' ./internal/agent
go test -v -count=1 -run '^TestProvingGroundVPrevious$' ./internal/agent
go test -v -count=1 -run '^TestProvingGroundV(Recent|Transfer)$' ./internal/agent
```

### Results

| Round | IV verified | V verified | V seconds | Verified/s | Previews (failed) | Inputs | Preview ms |
|---|---:|---:|---:|---:|---:|---:|---:|
| 1 · original + II | 10/12 | 12/12 | 56.07 | 0.214 | 36 (2) | 34,100 | 3.72 |
| 2 · III transfer | 10/12 | 10/12 | 59.80 | 0.167 | 36 (8) | 28,064 | 2.45 |
| 3 · IV transfer | 4/6 | 4/6 | 38.09 | 0.105 | 22 (10) | 12,184 | 1.31 |
| 4 · new transfer | — | 2/4 | 24.61 | 0.081 | 10 (4) | 6,410 | 0.63 |

**Known tasks: 26/30 versus 24/30.** The only changed outcome was pixels, now verified in both phases after one failed preview each. Both rebate attempts also recovered from one failed preview; IV had solved those with a later explicit check. Warehouse and shelves still failed twice each, with four failed previews per attempt. Across the 30 attempts V used 94 extra checks (74,348 input evaluations, 20 failures, two skipped previews, 7.47 ms measured checker time). Explicit check failures dropped from 14 to two, but that excludes the 20 earlier failures. Counting only tool errors would obscure this shift.

The initial prompt token counts matched for all 30 attempts. IV took 152.65 s for 164 model calls and 6,778 generated tokens (0.157 verified tasks/s); V took 153.95 s for 154 calls and 6,828 tokens (0.169 verified tasks/s). **More completions, not less elapsed time.** A single recovered task repeated twice is not evidence of a general speedup.

**New tasks:** orchard passed twice without needing feedback. Mileage failed twice with two failed previews per attempt. No new transfer success demonstrated a repair. Across all 34 attempts there were 104 extra stage checks, 80,758 evaluated inputs, 24 failed previews, two skips and 8.10 ms measured checker time. Only round 1 passed its all-attempts gate. Keep this experiment test-only.
