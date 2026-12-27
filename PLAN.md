# Load tester implementation plan

> Historical design proposal. See the [user guide](GUIDE.md) for the current Windows application. Some proposed features differ from the shipped controls.

 The first release runs locally and targets HTTP and HTTPS APIs, including JSON, forms and plain text.

## First-release requirements

All six features below are required for release. Phases 1 and 2 introduce them, Phase 3 verifies their behavior under load, and Phase 4 validates the complete journey.

| Essential feature | Delivery | Acceptance check |
| --- | --- | --- |
| Environment management | Phase 1 | Switch between local and staging without editing the workflow. Resolve the selected base URL and secret references, flag missing values before execution and pin the configuration for the run. |
| Session management | Phase 1 | Two users retain separate cookies and authentication state across steps. A new user starts with a clean session. |
| Response correlation | Phase 1 | Extract a token and product ID from earlier responses and reuse them in headers, paths or bodies. A missing required value triggers the configured failure action before sending the dependent request. |
| Think time | Phase 2 | Configure fixed or random waits between steps. A waiting user does not block other users. |
| Conditional execution | Phase 2 | Branch on a saved value, a check result or a percentage of journeys. Record why a step was skipped and exclude skips from request failures. |
| CSV datasets | Phase 2 | Preview and map columns to request fields, allocate rows per user or iteration, and explicitly choose whether to stop or reuse rows at exhaustion. Verify unique allocation under concurrency when reuse is disabled. |

## 1. Design around a user journey

Build a workflow once, try it with one user, then choose how traffic arrives. Each virtual user has private cookies, variables and credentials. Steps run in order within a journey. Users can progress independently.

Example journey

1. Sign in with a unique account from a CSV. Require HTTP 200 and a nonempty token. Save the token for later requests.
2. Search with a generated query and the saved token. Require HTTP 200, a response within 800 ms and at least one result. Save the first product ID.
3. Wait a random 2–5 seconds to simulate reading.
4. Add the product to the cart for 30% of journeys. Accept 200 or 201 and check the returned product ID. Stop that journey if authentication failed.

## 2. Make the editor approachable

Use a three-panel desktop layout with a collapsible preview. Keep advanced options closed initially.

    Checkout journey                 [Try once] [Review & run]
    Steps              Request | Checks | Traffic        Preview
    1 Sign in          GET   {{baseUrl}}/search         Resolved URL
    2 Search  <        Query   q      [Random item ▾]    Sample request
    3 Wait             Header  Auth   [Saved token ▾]    Last response
    4 Add to cart      [+ Add field]                    Check results
    + Add step         [Test step]                       Saved values

- Support drag to reorder, duplicate, disable, rename and delete. Flag references broken by reordering. Autosave drafts locally.
- Request tab includes method, URL, path and query parameters, authentication, headers, body, timeout and redirect settings. Offer a nested JSON tree and raw JSON editor. Preserve number, boolean, array and null types.
- Every field has the same value picker. Choose literal, environment variable, secret, earlier response, CSV column, built-in generator or custom code. Include UUID, timestamp, counter, random range, weighted choice and sample names. Allow interpolation in strings.
- Choose when to generate a value — once per run, user, journey or request. Show sample outputs and allow reuse by name. Allow seeded randomness and explicit CSV exhaustion behavior. Mask secrets in previews and reports.
- Offer JavaScript snippets with templates, examples, autocomplete, test inputs and an output preview. Run in an isolated runtime with time and memory limits, no network, filesystem or host APIs, and only explicitly supplied inputs.
- Checks tab uses field, operator and expected value controls. Support status lists/ranges, duration, headers, text, JSON paths, type, existence, equality and numeric comparisons. Pick fields from a sample response. Combine rules with all/any. Default to 2xx. Show expected and actual values for each failure.
- Extract named values from response headers or JSON. On failure choose continue, end journey or stop test. Retries are opt-in with limits and backoff. Report every attempt separately.

## 3. Define traffic precisely

Choose a workflow mode. Fixed users repeat journeys as they finish. Arrival rate starts journeys per second or minute independently of response time, subject to a concurrency cap. Support a total journey count or duration, warm-up, ramp, steady load and cool-down. Show the planned schedule as a chart.

Step settings inherit the workflow schedule. Expose these optional controls with a plain-language summary.

| Control | Meaning |
| --- | --- |
| Repeat | Calls per visit or shared total call budget across users. Show what happens when exhausted. |
| Spacing | Fixed or random wait between calls per user. Choose sequential calls or independent parallel calls. |
| Concurrency | Maximum in-flight requests for this step across all users. |
| Rate | Maximum starts per second or minute across users. Space starts evenly by default. |
| Batches | Start up to N calls together, wait for the batch to finish, then pause. Allow a smaller final batch. |
| Conditions | Run based on a previous result or a percentage of journeys. |

Use the tightest applicable limit. Show when settings prevent a requested burst. A concurrency cap alone never creates demand. For parallel calls keep outputs separate by index. Require an explicit selection before using a single output downstream.

Provide a single-step preset for 1,000 calls in 10 batches of 100, with 1 second after each completed batch except the last. Provide steady, ramp, spike and soak presets. Show the expected request count or range before running. Report missed arrivals when capacity is exhausted and avoid catch-up bursts.

## 4. Run and understand results

- Review target hosts, environment, estimated volume, peak concurrency, duration and stop limits before sending traffic. Require explicit start. Try once sends real requests and clearly flags writes. Provide a separate offline preview.
- Set maximum duration, request count and concurrency. Support immediate stop, graceful drain and automatic stop on sustained error rates. Restrict requests and redirects to approved destinations. Prevent credentials crossing origins.
- Show scheduled versus achieved starts, completed requests, active users, dropped arrivals, errors, p50/p95/p99 latency, throughput and journey completion over time. Break down by step, status, transport error and failed check. Show generator saturation separately.
- Distinguish individual checks from run thresholds. For example, require 95% of searches under 500 ms and fewer than 1% failed journeys. Exclude warm-up from scored metrics. Show sample counts and redacted failure examples.
- Save versioned workflow snapshots and results locally. Export workflow JSON without secrets and summary CSV/JSON. Keep body capture off by default.

## 5. Proposed implementation and milestones

Use React and TypeScript for the editor, a local Go process for scheduling and HTTP execution, and SQLite for drafts and run history. Keep the runner independent of the UI for future CLI and CI use. Bind the controller to loopback, protect local control endpoints, and keep secrets outside workflow files.

1. **Editor, environments and sessions.** Implement the workflow schema, local save/load, mock API, request builder, response checks and one-user execution. Add an environment selector and variable editor, per-user sessions and response extraction. Verify sign-in to search across two environments and independent sessions.
2. **Data and user behavior.** Add generators, CSV mapping and allocation, visual conditions, think time and isolated custom code. Verify type preservation, seeded replay, secret masking, dataset exhaustion, branch selection, wait ranges and termination of runaway snippets.
3. **Traffic engine.** Implement both scheduling modes, step limits, presets, cancellation and stop limits. Use a simulated clock and local recording server to verify timestamps, exact counts, concurrency and slow-server behavior. Verify the batch example has nine pauses.
4. **Reporting and release.** Add live charts, thresholds, exports and history. Validate percentiles against known samples, exercise cancellation under load, and benchmark runner capacity on documented hardware before claiming throughput.

### Release verification

In Phase 3, run concurrent journeys against the local mock service. Verify unique CSV assignments, session isolation, correct token reuse and independent waits and branches. Confirm that changing the active environment leaves an ongoing run unchanged.

In Phase 4, replay the example journey with a seeded dataset across two mock environments. Verify that reports distinguish skipped steps from failed calls, that actual request counts match recorded calls and that exported results contain no credentials. Complete all six acceptance checks before release.

### Later phases

5. **Productivity.** Add cURL/OpenAPI import, workflow templates, weighted mixes of multiple workflows, baseline comparisons and setup/cleanup hooks.
6. **Scaling and integrations.** Add distributed workers, CLI and CI exit codes, shared workspaces and additional protocols such as WebSockets and gRPC. Evaluate browser journeys separately.
