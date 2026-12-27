# Pulse user guide

Use Pulse to answer questions such as “Can ten shoppers search and add items to a cart without errors?” Start with the built-in example. You do not need an API key or a running server for it.

[Run the demo](#run-the-demo) · [Test your API](#test-your-api) · [Generate data](#generate-data) · [Shape traffic](#shape-traffic) · [Read results](#read-results) · [Troubleshooting](#troubleshooting)

## Open Pulse

On Windows x64, double-click **Pulse.exe** for the portable app or **PulseSetup.exe** for a Start menu shortcut. Both require the WebView2 runtime. If you downloaded the source repository, follow the [build instructions](README.md#build-from-source) first.

A **workflow** is an ordered list of steps. One **journey** or **visit** is one trip through that list. A **virtual user** has its own cookies and variables and can make several visits. A **run** is the whole test, across all users.

## Run the demo

1. Open **Builder**. On a fresh profile, **Storefront checkout** is selected. Confirm the environment in the top right is **Local demo**.
2. Select **Preview** to see the requests without sending them. Later steps may show missing variables because sign-in has not run yet.
3. Select **Try once → Start**. Watch **Monitor**. The example signs in, searches for products, waits two to five seconds, and adds a product to the cart.
4. Expand **Run details**. Expect three API calls with status 200. The wait step sends no request. The demo runs in memory, so near-zero latency is normal.
5. Return to **Builder**. Select **Sign in → Extract** to see how the response token is saved. Select **Search products → Request → Auth** to see how the next step uses it.

**Try once** runs each eligible request once, ignoring probability, repeat counts and retries. Conditions still apply. **Test** beside the URL runs only that step. On an external environment, both actions send real requests and can change data. Use **Preview** for an offline check.

### Run ten shoppers

Under **Traffic profile**, select **Configure**. Choose **Constant**, **Fixed**, **10** max virtual users, **1** visit per user, **30** seconds duration and **100** maximum requests. Set warm-up to zero. Select **Done → Run test**, review the destination, then select **Start**.

Expect 10 sign-ins, 10 searches and between 0 and 10 cart calls. The cart step runs with 30% probability. Ten journeys therefore average about 23 API requests. Skipped carts are normal. The run can finish before 30 seconds because each user makes only one visit.

## Test your API

Use a staging service you have permission to test. Start with one user and one visit. Use synthetic accounts and avoid requests that trigger purchases, emails or other irreversible actions.

### 1. Set up an environment

1. Open **Environments → New environment**. Give it a name such as **Shop staging**.
2. Set `baseUrl` to your service's base URL, for example `https://api.example.com/v1`. Replace the example with your own address.
3. Set **Approved origins** to `https://api.example.com`. An origin includes the scheme, host and port if applicable. Leave off the path. Separate multiple authorized origins with commas.
4. Add variables such as `apiKey`. Mark sensitive values **Secret** before entering them. Re-enter them after restarting Pulse.
5. Confirm the selected environment in the top-right menu. A running test retains its starting configuration.

### 2. Build the first request

Open **Workflows → New workflow**. Use the pencil beside the title to rename the workflow. Select the first step, edit its name and choose a method and URL. For a service with a product search endpoint, try the following configuration.

| Control | Example |
| --- | --- |
| Method | GET |
| URL | `{{baseUrl}}/products` |
| Request → Query | Add `q`, choose **Fixed**, enter `headphones` |
| Request → Headers | Add `Accept`, choose **Fixed**, enter `application/json` |
| Request → Auth | If your API uses bearer authentication, enter `{{apiKey}}` without the word Bearer |
| Options | Set the timeout in seconds and choose what happens on failure |

For a different authentication scheme, leave **Auth** empty and configure the required header directly. Use **Preview** before testing.

### 3. Decide what counts as success

Suppose a successful response looks like this.

```json
{"items": [{"id": 123, "name": "Headphones"}]}
```

In **Checks**, select **All** and configure these rules.

| Check | Field | Operator | Expected |
| --- | --- | --- | --- |
| Status | — | one of | `200` |
| Duration (ms) | — | < | `800` |
| Length | `items` | > | `0` |
| JSON | `items[0].id` | exists | Leave empty |

Use **Any** only if one matching rule is sufficient. Without explicit rules, a 2xx response passes. Status checks also accept lists and ranges such as `200,201,204` or `200-299`. You can inspect headers and body text too.

Under **Options**, choose **End journey** when later steps depend on this response. **Continue** lets later steps run. **Stop test** ends the entire run. Retries add requests, so enable them only when repeating the operation is safe.

### 4. Reuse a response field

1. Run **Try once**. Return to **Extract** and pick `items[0].id` from the latest trial, or add the JSON path manually. Name it `productId`.
2. Choose **Add step → API request** and enter `GET {{baseUrl}}/products/{{productId}}`.
3. Choose **Try once** again to run both steps in order. Testing the second step alone cannot supply the first response.
4. To simulate reading time, add a **Wait** step. Set **Wait (seconds)** to 2 and **Random maximum** to 5. Drag it between the requests.

Extracted values belong to a single user's journey. Cookies persist for that virtual user across visits. Drag steps to reorder them. The three-dot menu lets you duplicate, disable or delete a step.

## Generate data

For query parameters, headers and body fields, select a **Value source**. The settings icon controls how often Pulse generates the value.

| Source | Example or use |
| --- | --- |
| Fixed | Literal text or a template such as `order-{{productId}}` |
| Variable | An environment variable or saved response field |
| CSV | A column from the workflow's dataset |
| JSON | A typed value such as `true`, `42` or `["red","blue"]` |
| Number / String | An integer range or random string length |
| Choice | `mobile:70, desktop:30` for weighted choices |
| UUID / Counter / Timestamp | Identifiers, sequential values or timestamps |
| Email / Name | Synthetic user data |
| JavaScript | A custom generator with a testable sample input |

Choose **Request** for a fresh value each call, **Journey** for one visit, **User** for the same simulated person, or **Run** for one shared value. In a JSON body, use dotted keys such as `shipping.city` to nest fields. **Fixed** produces text. Use **JSON** for numbers and booleans. **Raw** accepts a complete payload, and **Form** sends form fields.

### Use a CSV dataset

Open **Dataset → Choose CSV file** or paste a header and rows.

```csv
email,region
alex@example.test,west
sam@example.test,east
```

Assign one row per **User** to keep an identity across visits, or per **Journey** for a new row each visit. Leave **Reuse when exhausted** off for unique accounts. With the two rows above, use at most two users in User mode unless you intend to reuse rows. Return to the request, choose **CSV**, and select the column.

### Write a custom value

Choose **JavaScript**, open the settings icon and try this generator.

```javascript
return random.int(1, 5);
```

For a value based on another field, select an input variable, enter a sample input and test `return String(input).toUpperCase();`. Select **Test code** before running. Return JSON-compatible data. Scripts have a 150 ms execution limit and run in separate processes. Prefer built-in generators for high-volume tests. Use only trusted code.

## Shape traffic

**Traffic profile → Configure** controls the whole workflow. A step's **Timing** tab controls calls within that step.

| Goal | Setting |
| --- | --- |
| Keep a pool of users revisiting the workflow | **Fixed** with visits per user set to 0 until the duration or request limit |
| Start five journeys per second | **Arrival**, 5 new journeys per second, with a user cap high enough for overlapping journeys |
| Increase load gradually | **Ramp** with ramp-up and ramp-down in seconds |
| Vary traffic over time | **Steps**, **Spike**, **Wave**, **Soak** or **Custom** |
| Set a custom schedule | `0:20, 10:100, 40:50` starts at 20% of peak, reaches 100% at 10 seconds and drops to 50% at 40 seconds |
| Run a step occasionally | Set **Run probability (%)** or **Only run if** using a saved variable or `lastOK` |

A journey may make multiple requests. Five journeys per second with three calls each can produce roughly 15 requests per second. A concurrency cap limits in-flight calls. A rate limit controls how often calls start. Neither creates extra calls.

### Example: 100 calls, pause one second, repeat

Use a single read-only step against an authorized test system. First verify a smaller batch. For the full example, set **Constant**, **Fixed**, one user, one visit, no warm-up, a long enough duration and a maximum request limit above 1,000.

| Step → Timing | Value |
| --- | --- |
| Calls per visit | 1,000 |
| Parallel batch size | 100 |
| Concurrency cap | 100 |
| Wait (seconds) | 1 |
| Random maximum | Leave blank |
| Rate limit and shared call limit | 0 |
| Run probability | 100% |

With retries off and no early stop, Pulse sends 10 batches with nine pauses. It waits for the current batch to finish before the pause starts. If extracting data from a parallel batch, choose which numbered result to keep.

## Read results

Open **Monitor** during a test. Use **Drain** to stop starting journeys and let active ones finish, or **Stop now** to cancel in-flight work. Duration is a hard deadline. Minimizing Pulse keeps tests running in the tray. Click the tray icon or launch Pulse again to restore it.

- **Requests/s** is the average achieved request rate. **Dropped** counts scheduled arrivals that could not start because the user pool was full.
- **P95** is the latency at or below which 95% of measured requests finished. In the step table, compare P50, P95 and P99 to spot occasional slow responses.
- **Errors** include failed checks, setup issues, transport failures and timeouts. A 200 response can fail a duration or body check. **Skipped** steps did not run.
- **Warm-up** excludes initial calls from scored request metrics. Total sent and scored counts can differ.
- **Success thresholds** decide the overall result. Check the P95 limit, error percentage, failed journeys and minimum throughput. The automatic error stop checks cumulative errors for three consecutive seconds after at least ten scored calls.

Open **History** for the latest 100 load runs. Trials do not appear there. Use **Restore workflow as copy** to revisit a configuration, then reattach the CSV and select an environment. From a completed result, choose **CSV** for per-step metrics or **JSON** for a summary.

## Data and backups

Pulse saves drafts, datasets and history locally in `%LOCALAPPDATA%\Pulse\pulse.db`. Both Windows builds share it. Close Pulse fully before copying this file for backup. To restore a backup, close Pulse, keep a separate copy of the current database, and place the backup at the same path.

On first launch with no desktop database, Pulse looks for a legacy `pulse.db` beside the executable or in the parent of the `dist` folder. It copies the database once. Later desktop edits do not update the old copy.

Drafts and CSV data are stored in plaintext. Secret environment values clear on restart. Avoid pasting credentials into literal fields, names, URLs or scripts. Trial samples can contain sensitive data. Review exports before sharing.

## Troubleshooting

| Symptom | What to check |
| --- | --- |
| Destination rejected | Match the scheme, hostname and port in **Approved origins**. Remove the path. Redirects must stay on the same origin. |
| Missing variable | Check spelling, step order, skipped steps, secret values and CSV headers. Run the whole journey to populate extractions. |
| Dataset exhausted | Supply more rows, reduce visits or deliberately allow reuse. |
| Fewer calls than expected | Inspect duration, waits, shared limits, branch probability, failures, dropped arrivals and the automatic stop threshold. |
| No response fields to pick | Try once with a JSON response under 64 KiB, or enter a path manually. Body inspection reads up to 2 MiB. |
| Pulse disappeared after minimizing | Check the Windows notification area or launch Pulse again. |
| No completion alert | Check Windows notification settings and Do Not Disturb. Results remain in Pulse. |
