import React, { useState as state, useEffect as effect } from "react";
import { createRoot } from "react-dom/client";
import {
  Activity,
  Workflow,
  History,
  Globe2,
  Database,
  ChartNoAxesCombined,
  Play,
  Plus,
  ChevronRight,
  ChevronDown,
  Check,
  Trash2,
  Copy,
  Settings2,
  GripVertical,
  Timer,
  Eye,
  EyeOff,
  X,
  ArrowLeft,
  ArrowUpRight,
  Square,
  SlidersHorizontal,
  Pencil,
  Layers,
  LayoutGrid,
  Clock3,
  Users,
  FileJson,
  Download,
  Zap,
  Braces,
  Ellipsis,
  PanelLeft,
} from "lucide-react";
const uid = () => crypto.randomUUID(),
  clone = structuredClone;
const step = (name = "New request", method = "GET", path = "") => ({
  id: uid(),
  name,
  method,
  url: "{{baseUrl}}/" + path,
  headers: [],
  query: [],
  body: [],
  checks: [{ kind: "Status", op: "one of", value: "200-299" }],
  extract: [],
  timeout: 30,
  failure: "End journey",
  chance: 100,
  repeat: 1,
  batch: 1,
  cap: 100,
  format: "JSON",
  wait: 0,
  ifOp: "=",
});
const field = (name = "", value = "", source = "Fixed") => ({
  name,
  value,
  source,
  id: uid(),
  scope: "Request",
  min: 1,
  max: 10,
});
function flow(demo = false) {
  const login = step("Sign in", "POST", "login"),
    search = step("Search products", "GET", "search"),
    wait = step("Think time", "WAIT"),
    cart = step("Add to cart", "POST", "cart");
  login.body = [field("email", "", "Email"), field("password", "demo")];
  login.extract = [{ name: "token", path: "token", kind: "JSON" }];
  search.query = [
    field("q", "Headphones,Keyboard,Mouse", "Choice"),
    field("limit", "20"),
  ];
  search.auth = "{{token}}";
  search.checks.push({ kind: "Duration (ms)", op: "<", value: "800" });
  search.extract = [{ name: "productId", path: "items[0].id", kind: "JSON" }];
  wait.wait = 2;
  wait.waitMax = 5;
  cart.auth = "{{token}}";
  cart.body = [field("productId", "productId", "Variable")];
  cart.chance = 30;
  return {
    id: uid(),
    name: demo ? "Storefront checkout" : "Untitled workflow",
    steps: demo ? [login, search, wait, cart] : [step()],
    users: 10,
    duration: 60,
    ramp: 10,
    down: 10,
    iterations: 0,
    profile: "Ramp",
    mode: "Fixed",
    arrival: 10,
    unit: "second",
    limit: 10000,
    errors: 1,
    p95: 500,
    journeyErrors: 5,
    abort: 30,
    seed: 42,
    allocation: "User",
    gap: 1,
    schedule: "0:20, 10:100, 40:50",
  };
}
const env = (name, url) => ({
  name,
  hosts: "http://127.0.0.1:7431",
  env: [
    { name: "baseUrl", value: url },
    { name: "password", secret: true, value: "" },
  ],
});
const initial = {
  flows: [flow(true)],
  envs: [
    env("Local demo", "http://127.0.0.1:7431" + "/demo"),
    env("Staging", ""),
    env("Production", ""),
  ],
  fi: 0,
  ei: 0,
};
const desktop = window.go.main.Desktop;
async function api(path, data = {}) {
  try {
    return JSON.parse(await desktop.Call(path, JSON.stringify(data)));
  } catch (reason) {
    throw new Error(String(reason));
  }
}
async function download(file, data) {
  try {
    await desktop.Export(file, data);
  } catch (reason) {
    alert(String(reason));
  }
}
const ops = [
  "=",
  "!=",
  "one of",
  "contains",
  "matches",
  "exists",
  "missing",
  "<",
  "<=",
  ">",
  ">=",
  "type",
];
function Chart({ values, color = "#7055ec", h = 80 }) {
  let peak = Math.max(...values, 1),
    d = values
      .map(
        (v, i) =>
          (i ? "L" : "M") +
          (i * 600) / (values.length - 1 || 1) +
          " " +
          (96 - (90 * v) / peak),
      )
      .join(" ");
  return (
    <svg
      className="chart"
      viewBox="0 0 600 100"
      preserveAspectRatio="none"
      style={{ height: h }}
    >
      <defs>
        <linearGradient id="shade" x2="0" y2="1">
          <stop stopColor={color} stopOpacity=".21" />
          <stop offset="1" stopColor={color} stopOpacity=".02" />
        </linearGradient>
      </defs>
      {[6, 51, 96].map((y) => (
        <path
          key={y}
          d={"M0 " + y + "H600"}
          stroke="#e5e7f0"
          strokeDasharray="4 4"
        />
      ))}
      <path d={d + " L600 100H0Z"} fill="url(#shade)" />
      <path
        d={d}
        fill="none"
        stroke={color}
        strokeWidth="2.4"
        vectorEffect="non-scaling-stroke"
      />
    </svg>
  );
}
function App({ data }) {
  let [d, set] = state(data),
    [page, nav] = state("Builder"),
    [si, select] = state(0),
    [tab, T] = state("Request"),
    [part, P] = state(
      data.flows[data.fi].steps[0].method == "GET" ? "Query" : "Body",
    ),
    [dialog, D] = state(""),
    [msg, M] = state(""),
    [run, R] = state({}),
    [history, H] = state([]),
    [preview, V] = state(null),
    [csv, C] = state([]),
    [gen, G] = state(null),
    [sample, S] = state(""),
    [saved, A] = state("Saved"),
    [report, B] = state(null),
    [hide, J] = state(false);
  let f = d.flows[d.fi],
    e = d.envs[d.ei],
    st = f.steps[si] || f.steps[0],
    busy = !!run.start && !run.finished;
  const refresh = () => set({ ...d }),
    change = (o, k, v) => {
      o[k] = v;
      refresh();
    },
    error = (x) => M(x.message),
    close = () => {
      D("");
      M("");
      S("");
    };
  effect(() => {
    const persist = () => {
      A("Saving…");
      let copy = clone(d);
      copy.envs.forEach((a) =>
        a.env.forEach((b) => {
          if (b.secret) b.value = "";
        }),
      );
      return api("save", copy)
        .then(() => {
          A("Saved");
          return true;
        })
        .catch((x) => {
          A("Unsaved");
          error(x);
          return false;
        });
    };
    let timer = setTimeout(persist, 350);
    const off = window.runtime.EventsOn("flushDraft", async () => {
      clearTimeout(timer);
      await desktop.Flushed(await persist());
    });
    return () => {
      clearTimeout(timer);
      off();
    };
  }, [d]);
  effect(() => {
    let live = true;
    async function poll() {
      try {
        let r = await api("status");
        if (live) R(r);
      } catch {}
      if (live) setTimeout(poll, 1000);
    }
    poll();
    return () => {
      live = false;
    };
  }, []);
  effect(() => {
    if (page == "History") api("history").then(H).catch(error);
  }, [page, busy]);
  effect(() => {
    C([]);
    if (f.csv) api("csv", { csv: f.csv }).then(C).catch(error);
  }, [f.csv]);
  const show = (p) => {
    nav(p);
    B(null);
    M("");
    D("");
  };
  const pick = (i) => {
    select(i);
    T("Request");
    P(f.steps[i]?.method == "GET" ? "Query" : "Body");
  };
  const open = (i) => {
    d.fi = i;
    refresh();
    select(0);
    T("Request");
    P(d.flows[i].steps[0].method == "GET" ? "Query" : "Body");
    show("Builder");
  };
  const input = (o, k, label = "", hint = "", type = "text", attrs = {}) => (
    <label>
      {label && <span>{label}</span>}
      <input
        aria-label={label || hint || k}
        type={type}
        min={type == "number" ? 0 : undefined}
        placeholder={hint}
        value={o[k] ?? ""}
        onChange={(a) =>
          change(
            o,
            k,
            type == "number" && a.target.value !== ""
              ? +a.target.value
              : a.target.value,
          )
        }
        {...attrs}
      />
    </label>
  );
  const number = (o, k, l) => input(o, k, l, "0", "number");
  const list = (o, k, options, label = "", on = null) => (
    <label>
      {label && <span>{label}</span>}
      <select
        aria-label={label || k}
        value={o[k] ?? options[0]}
        onChange={(a) => {
          change(o, k, a.target.value);
          on?.(a.target.value);
        }}
      >
        {options.map((x) => (
          <option key={x}>{x}</option>
        ))}
      </select>
    </label>
  );
  const check = (o, k, l) => (
    <label className="check">
      <input
        type="checkbox"
        checked={!!o[k]}
        onChange={(a) => change(o, k, a.target.checked)}
      />
      {l}
    </label>
  );
  const del = (arr, i) => (
    <button
      className="icon"
      title="Remove"
      onClick={() => {
        arr.splice(i, 1);
        refresh();
      }}
    >
      <Trash2 />
    </button>
  );
  const add = (arr, item, l) => (
    <button
      className="link"
      onClick={() => {
        arr.push(item);
        refresh();
      }}
    >
      <Plus />
      {l}
    </button>
  );
  let vars = [
    ...e.env.map((x) => x.name),
    ...f.steps.slice(0, si).flatMap((x) => x.extract.map((y) => y.name)),
    "lastOK",
  ];
  const fields = (arr, title) => (
    <>
      <div className="fields head">
        <span>Field name</span>
        <span>Value source</span>
        <span>Value</span>
        <span />
      </div>
      {arr.map((x, i) => (
        <div className="fields" key={x.id}>
          {input(x, "name", "", "Key")}
          {list(
            x,
            "source",
            [
              "Fixed",
              "Variable",
              "CSV",
              "JSON",
              "Number",
              "Choice",
              "String",
              "UUID",
              "Name",
              "Email",
              "Timestamp",
              "Counter",
              "JavaScript",
            ],
            "",
            (v) => {
              x.value =
                {
                  Variable: vars[0],
                  CSV: csv[0]?.[0],
                  JavaScript: "return random.int(1, 10)",
                  Choice: "Red:60, Blue:40",
                  String: "8",
                }[v] || "";
              refresh();
            },
          )}
          <div className="row tight">
            {x.source == "Variable" ? (
              list(x, "value", vars)
            ) : x.source == "CSV" ? (
              csv.length ? (
                list(x, "value", csv[0])
              ) : (
                <button onClick={() => show("Dataset")}>Add CSV</button>
              )
            ) : x.source == "Number" ? (
              <>
                {number(x, "min", "")}
                {number(x, "max", "")}
              </>
            ) : [
                "UUID",
                "Name",
                "Email",
                "Timestamp",
                "Counter",
                "JavaScript",
              ].includes(x.source) ? (
              <small>{x.source == "JavaScript" ? "Code" : "Auto"}</small>
            ) : (
              input(x, "value", "", "Value")
            )}
            <button
              className="icon"
              title="Configure value"
              onClick={() => {
                G(x);
                D("Value settings");
              }}
            >
              <Settings2 />
            </button>
          </div>
          {del(arr, i)}
        </div>
      ))}
      {add(arr, field(), "Add " + title)}
    </>
  );
  const config = () => ({ ...f, env: e.env, hosts: e.hosts });
  const samplePaths = () => {
    const paths: string[] = [];
    const visit = (val, path, depth) => {
      if (depth > 6 || paths.length > 120) return;
      if (path) paths.push(path);
      if (Array.isArray(val)) {
        if (val.length) visit(val[0], path + "[0]", depth + 1);
      } else if (val && typeof val == "object")
        Object.entries(val).forEach(([k, v]) =>
          visit(v, path ? path + "." + k : k, depth + 1),
        );
    };
    try {
      visit(
        JSON.parse(run.logs?.find((x) => x.id == st.id && x.sample)?.sample),
        "",
        0,
      );
    } catch {}
    return paths;
  };
  const journeys = f.iterations
    ? (f.mode == "Fixed" ? f.users : 1) * f.iterations
    : 0;
  const expected = f.steps
    .filter((x) => !x.disabled && x.method != "WAIT")
    .reduce((v, x) => v + (x.repeat * (x.chance ?? 100)) / 100, 0);
  function start(trial = false, one = false) {
    let m = config();
    if (trial) {
      Object.assign(m, {
        trial: true,
        mode: "Fixed",
        users: 1,
        iterations: 1,
        warm: 0,
        ramp: 0,
        down: 0,
        duration: 180,
        profile: "Constant",
        steps: (one ? [st] : f.steps).map((a) => ({
          ...a,
          retries: 0,
          chance: 100,
        })),
      });
    }
    if (
      e.env.some(
        (a) =>
          a.name &&
          !a.value &&
          JSON.stringify(m.steps).includes("{{" + a.name + "}}"),
      )
    )
      return M("Fill in missing environment values before running.");
    api("start", m)
      .then((r) => {
        R(r);
        show("Monitor");
      })
      .catch(error);
  }
  function inspect() {
    api("preview", config())
      .then((a) => {
        V(a);
        D("Offline preview");
      })
      .catch(error);
  }
  let peak = f.mode == "Arrival" ? f.arrival : f.users;
  let curve = Array.from({ length: 101 }, (_, i) => {
    let t = (i * f.duration) / 100,
      v = Math.min(
        1,
        f.ramp ? t / f.ramp : 1,
        f.down ? (f.duration - t) / f.down : 1,
      );
    if (f.profile == "Spike" && (i < 40 || i > 60)) v *= 0.1;
    if (f.profile == "Wave") v *= 0.55 - 0.45 * Math.cos(i * 0.06 * Math.PI);
    if (f.profile == "Steps") v *= Math.ceil(i / 20) / 5;
    if (f.profile == "Custom")
      for (let p of f.schedule.split(",")) {
        let [a, b] = p.split(":");
        if (t >= +a) v = +b / 100;
      }
    return peak * v || 0;
  });
  const graph = (
    <div className="plot">
      <Chart values={curve} />
      <div className="row between">
        <small>0s</small>
        <small>{f.duration / 2}s</small>
        <small>{f.duration}s</small>
      </div>
    </div>
  );
  const traffic = (
    <section>
      <div className="row between">
        <h2>
          <Activity /> Traffic profile
        </h2>
        <button onClick={() => D("Traffic settings")}>
          <SlidersHorizontal />
          Configure
        </button>
      </div>
      <div className="traffic">
        <div className="grid">
          <div>
            <small>Pattern</small>
            <b>{f.profile}</b>
          </div>
          <div>
            <small>Virtual users</small>
            <b>{f.users}</b>
          </div>
          <div>
            <small>Duration</small>
            <b>{f.duration}s</b>
          </div>
          <div>
            <small>{f.mode == "Arrival" ? "Arrival rate" : "Ramp up"}</small>
            <b>
              {f.mode == "Arrival" ? f.arrival + "/" + f.unit : f.ramp + "s"}
            </b>
          </div>
        </div>
        {graph}
      </div>
    </section>
  );
  const tabs = (items, value, fn) => (
    <div className="tabs">
      {items.map((x) => (
        <button
          key={x}
          className={value == x ? "on" : ""}
          onClick={() => fn(x)}
        >
          {x}
        </button>
      ))}
    </div>
  );
  function move(i, j) {
    if (i == j) return;
    f.steps.splice(j, 0, ...f.steps.splice(i, 1));
    pick(j);
    refresh();
  }
  const editor = (
    <>
      <div className="title">
        <div>
          <h1>
            {f.name}
            <button
              className="icon"
              title="Rename workflow"
              onClick={() => D("Workflow settings")}
            >
              <Pencil />
            </button>
          </h1>
          <small>
            {f.steps.length} steps　·　
            <Check /> {saved}
          </small>
        </div>
        <div className="row">
          <button onClick={inspect} title="Offline preview">
            <Eye />
            Preview
          </button>
          <button disabled={busy} onClick={() => D("Try once")}>
            <Play />
            Try once
          </button>
          <button
            disabled={busy}
            className="primary"
            onClick={() => D("Review load test")}
          >
            <Zap />
            Run test
          </button>
        </div>
      </div>
      <div className="workspace">
        <section className="steps">
          <h2>
            <Layers />
            Workflow steps <em>{f.steps.length}</em>
          </h2>
          {f.steps.map((a, i) => (
            <div
              key={a.id}
              draggable
              onDragStart={(x) =>
                x.dataTransfer.setData("text/plain", String(i))
              }
              onDragOver={(x) => x.preventDefault()}
              onDrop={(x) => move(+x.dataTransfer.getData("text/plain"), i)}
              className={
                "step " +
                (st == a ? "selected " : "") +
                (a.disabled ? "muted" : "")
              }
              onClick={() => pick(i)}
            >
              <GripVertical />
              <i>{i + 1}</i>
              <div>
                <strong>{a.name || "Untitled"}</strong>
                <small className={a.method}>
                  {a.method == "WAIT"
                    ? a.wait + "–" + (a.waitMax || a.wait) + "s wait"
                    : a.method}
                </small>
              </div>
              {a.disabled ? <EyeOff /> : <ChevronRight />}
            </div>
          ))}
          <button className="dash" onClick={() => D("Add step")}>
            <Plus />
            Add step
          </button>
        </section>
        <section className="request">
          <div className="row">
            <input
              className="name"
              aria-label="Step name"
              value={st.name}
              onChange={(a) => change(st, "name", a.target.value)}
            />
            <button
              className="icon"
              title="Step options"
              onClick={() => D("Step options")}
            >
              <Ellipsis />
            </button>
          </div>
          {st.method != "WAIT" && (
            <div className="url">
              {list(st, "method", [
                "GET",
                "POST",
                "PUT",
                "PATCH",
                "DELETE",
                "HEAD",
                "OPTIONS",
              ])}
              {input(st, "url", "", "Request URL")}
              <button
                title="Test step"
                disabled={busy}
                onClick={() => D("Test step")}
              >
                <Play />
                Test
              </button>
            </div>
          )}
          {tabs(
            st.method == "WAIT"
              ? ["Timing"]
              : ["Request", "Checks", "Extract", "Timing", "Options"],
            st.method == "WAIT" ? "Timing" : tab,
            T,
          )}
          {tab == "Request" && st.method != "WAIT" && (
            <>
              <div className="segments">
                {["Query", "Headers", "Body", "Auth"].map((x) => (
                  <button
                    key={x}
                    className={part == x ? "active" : ""}
                    onClick={() => P(x)}
                  >
                    {x}{" "}
                    {st[x.toLowerCase()]?.length > 0 && (
                      <em>{x == "Auth" ? 1 : st[x.toLowerCase()].length}</em>
                    )}
                  </button>
                ))}
              </div>
              {part == "Query" && fields(st.query, "parameter")}
              {part == "Headers" && fields(st.headers, "header")}
              {part == "Body" && (
                <>
                  {list(st, "format", ["JSON", "Form", "Raw"], "Body format")}
                  {st.format == "Raw" ? (
                    <textarea
                      placeholder="JSON or plain text"
                      value={st.raw || ""}
                      onChange={(a) => change(st, "raw", a.target.value)}
                    />
                  ) : (
                    <>
                      <p>
                        Use dots for nested keys and JSON for typed values or
                        arrays.
                      </p>
                      {fields(st.body, "field")}
                    </>
                  )}
                </>
              )}
              {part == "Auth" && (
                <>
                  {input(st, "auth", "Bearer token", "{{token}}")}
                  <p>
                    Use a variable from an earlier step or the environment. For
                    other schemes add an Authorization header.
                  </p>
                </>
              )}
            </>
          )}
          {tab == "Checks" && st.method != "WAIT" && (
            <>
              {list(st, "combine", ["All", "Any"], "Required checks")}
              {st.checks.map((x, i) => (
                <div className="row line" key={i}>
                  {list(x, "kind", [
                    "Status",
                    "Duration (ms)",
                    "JSON",
                    "Header",
                    "Body",
                    "Length",
                  ])}
                  {["JSON", "Header", "Length"].includes(x.kind) &&
                    input(x, "path", "", "Field path")}
                  {list(x, "op", ops)}
                  {!["exists", "missing"].includes(x.op) &&
                    input(x, "value", "", "Expected")}
                  {del(st.checks, i)}
                </div>
              ))}
              {add(
                st.checks,
                { kind: "Status", op: "one of", value: "200-299" },
                "check",
              )}
              <p>
                Default success is 200–299. Enter comma-separated codes or
                ranges for “one of”.
              </p>
            </>
          )}
          {tab == "Extract" && st.method != "WAIT" && (
            <>
              <p>
                Save response fields for later steps. Reference a saved token as{" "}
                <code>{"{{token}}"}</code>.
              </p>
              {st.extract.map((x, i) => (
                <div className="row line" key={i}>
                  {list(x, "kind", ["JSON", "Header"])}
                  {input(x, "path", "", "items[0].id")}
                  {input(x, "name", "", "Save as")}
                  {del(st.extract, i)}
                </div>
              ))}
              {add(st.extract, { kind: "JSON" }, "saved value")}
              <h3>Pick from the latest trial</h3>
              {samplePaths().length ? (
                <select
                  value=""
                  onChange={(event) => {
                    const path = event.target.value;
                    if (path) {
                      st.extract.push({
                        kind: "JSON",
                        path,
                        name: path.split(".").pop(),
                      });
                      refresh();
                    }
                  }}
                >
                  <option value="">Choose a response field…</option>
                  {samplePaths().map((path) => (
                    <option key={path}>{path}</option>
                  ))}
                </select>
              ) : (
                <p>Run Try once to load response fields from this step.</p>
              )}
            </>
          )}
          {(tab == "Timing" || st.method == "WAIT") && (
            <>
              <div className="grid">
                {st.method != "WAIT" && (
                  <>
                    {number(st, "repeat", "Calls per visit")}
                    {number(st, "batch", "Parallel batch size")}
                    {number(st, "cap", "Concurrency cap")}
                    {number(st, "budget", "Shared call limit · 0 unlimited")}
                    {number(st, "rate", "Rate limit · 0 unlimited")}
                    {list(st, "unit", ["second", "minute"], "Per")}
                    {st.batch > 1 &&
                      number(st, "output", "Keep result # (default 1)")}
                  </>
                )}
                {number(st, "wait", "Wait (seconds)")}
                {number(st, "waitMax", "Random maximum (optional)")}
                {number(st, "chance", "Run probability (%)")}
              </div>
              {st.method != "WAIT" && (
                <p>
                  {Math.ceil(st.repeat / Math.max(1, st.batch))} batches per
                  visit · wait {st.wait}s between batches. The shared limit
                  skips subsequent calls.
                </p>
              )}
              <h3>Only run if</h3>
              <div className="row">
                {input(st, "ifKey", "", "Variable (optional)")}
                {list(st, "ifOp", ops)}
                {input(st, "ifValue", "", "Value")}
              </div>
            </>
          )}
          {tab == "Options" && st.method != "WAIT" && (
            <div className="grid">
              {number(st, "timeout", "Timeout (seconds)")}
              {list(
                st,
                "failure",
                ["End journey", "Continue", "Stop test"],
                "On failure",
              )}
              {number(st, "retries", "Retries · exponential delay")}
              {check(st, "redirect", "Follow same-origin redirects")}
            </div>
          )}
        </section>
      </div>
      {traffic}
    </>
  );
  const mask = (value) => {
    let z = JSON.stringify(value, null, 2);
    for (let a of e.env)
      if (a.secret && a.value) z = z.replaceAll(a.value, "••••");
    return z.replace(
      /("(?:authorization|password|cookie|token|secret|api[-_]?key)"\s*:\s*)(?:\[[^\]]*\]|"[^"]*")/gi,
      '$1"••••"',
    );
  };
  function results(r) {
    if (!r.start)
      return (
        <section>No test yet. Open the builder and select Try once.</section>
      );
    let a = r.stats;
    return (
      <>
        <div className="title">
          <div>
            <h1>{r.name}</h1>
            <p>
              {r.finished
                ? r.reason || (r.pass ? "Passed" : "Thresholds missed")
                : "Running"}{" "}
              · {r.duration.toFixed(1)}s · {new Date(r.start).toLocaleString()}
            </p>
          </div>
          <div className="row">
            {!r.finished ? (
              <>
                <button onClick={() => api("stop")}>Drain</button>
                <button
                  className="danger"
                  onClick={() => api("stop", { now: true })}
                >
                  <Square />
                  Stop now
                </button>
              </>
            ) : (
              <>
                <button
                  onClick={() =>
                    download(
                      "summary.json",
                      JSON.stringify(
                        { ...r, snapshot: undefined, logs: undefined },
                        null,
                        2,
                      ),
                    )
                  }
                >
                  <Download />
                  JSON
                </button>
                <button
                  onClick={() =>
                    download(
                      "steps.csv",
                      [
                        "step,count,errors,p50,p95,p99",
                        ...r.steps.map((x) =>
                          [
                            '"' +
                              x.name
                                .replace(/"/g, '""')
                                .replace(/^[=+@-]/, "'_") +
                              '"',
                            x.count,
                            x.errors,
                            x.p50,
                            x.p95,
                            x.p99,
                          ].join(","),
                        ),
                      ].join("\n"),
                    )
                  }
                >
                  CSV
                </button>
              </>
            )}
          </div>
        </div>
        <section>
          <div className="metrics">
            {Object.entries({
              Requests: r.sent,
              "Requests/s": (r.sent / Math.max(0.01, r.duration)).toFixed(1),
              "Error rate": a.rate.toFixed(2) + "%",
              P95: (a.p95 || 0) + " ms",
              "Active users": r.users,
              Dropped: r.dropped,
            }).map(([k, v]) => (
              <div key={k}>
                <small>{k}</small>
                <b>{v}</b>
              </div>
            ))}
          </div>
          <p>
            {r.scheduled} scheduled journeys · {r.journeys} completed ·{" "}
            {r.failed} failed · {a.count} scored calls · {r.memory} MB heap ·{" "}
            {r.workers} goroutines
          </p>
          <div className="grid">
            {["count", "p95", "users", "errors"].map((k, i) => (
              <div key={k}>
                <h3>
                  {
                    [
                      "Request starts / second",
                      "Cumulative P95 (ms)",
                      "Active users",
                      "Total errors",
                    ][i]
                  }
                </h3>
                <Chart
                  values={[0, ...r.points.map((x) => x[k] || 0)]}
                  color={["#6d53ed", "#168d89", "#4087da", "#ed7663"][i]}
                />
              </div>
            ))}
          </div>
        </section>
        <section className="scroll">
          <h2>Step performance</h2>
          <table>
            <thead>
              <tr>
                {[
                  "Step",
                  "Calls",
                  "Skipped",
                  "Errors",
                  "Min",
                  "Avg",
                  "P50",
                  "P90",
                  "P95",
                  "P99",
                  "Max",
                  "Outcomes",
                ].map((x) => (
                  <th key={x}>{x}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {r.steps.map((x, i) => (
                <tr key={i}>
                  {[
                    "name",
                    "count",
                    "skip",
                    "errors",
                    "min",
                    "avg",
                    "p50",
                    "p90",
                    "p95",
                    "p99",
                    "max",
                    "codes",
                  ].map((k) => (
                    <td key={k}>{x[k] ?? "–"}</td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
          <p>Latency in milliseconds. Scored metrics exclude warm-up.</p>
        </section>
        {r.logs?.length > 0 && (
          <section>
            <h2>Run details</h2>
            {r.logs.map((x, i) => (
              <details key={i}>
                <summary>
                  {x.name} · {x.code} {x.ms != null ? "· " + x.ms + " ms" : ""}
                  　{mask(x.error || "Passed").slice(1, -1)}
                </summary>
                {x.sample && (
                  <pre>
                    {mask(
                      (() => {
                        try {
                          return JSON.parse(x.sample);
                        } catch {
                          return x.sample;
                        }
                      })(),
                    )}
                  </pre>
                )}
              </details>
            ))}
          </section>
        )}
        {r.snapshot && (
          <section>
            <button
              onClick={() => {
                d.flows.push({
                  ...r.snapshot,
                  id: uid(),
                  name: r.name + " copy",
                });
                open(d.flows.length - 1);
              }}
            >
              <Copy />
              Restore workflow as copy
            </button>
            <p>
              Reattach the dataset and select the environment before running.
            </p>
          </section>
        )}
      </>
    );
  }
  const menus = [
    ["Workflows", LayoutGrid],
    ["Builder", Workflow],
    ["Monitor", Activity],
    ["History", History],
    ["Environments", Globe2],
    ["Dataset", Database],
  ];
  return (
    <div className={hide ? "collapsed" : ""}>
      <aside>
        <div className="brand">
          <span>
            <Activity />
          </span>
          Pulse
        </div>
        <small>WORKSPACE</small>
        {menus.map(([x, Icon], i) => (
          <React.Fragment key={x}>
            {i == 4 && <small>CONFIGURATION</small>}
            <button
              className={page == x ? "current" : ""}
              onClick={() => show(x)}
            >
              <Icon />
              {x}
              {x == "Monitor" && busy && <i />}
            </button>
          </React.Fragment>
        ))}
        <footer>
          <i />
          Local runner <small>Desktop</small>
        </footer>
      </aside>
      <main>
        <header>
          <button className="icon" onClick={() => J(!hide)}>
            <PanelLeft />
          </button>
          <button className="plain" onClick={() => show("Workflows")}>
            Workspace
          </button>
          <ChevronRight />
          {page}
          <div className="env">
            <i />
            <select
              aria-label="Environment"
              value={d.ei}
              onChange={(a) => change(d, "ei", +a.target.value)}
            >
              {d.envs.map((x, i) => (
                <option key={i} value={i}>
                  {x.name}
                </option>
              ))}
            </select>
          </div>
        </header>
        <article>
          {page == "Builder" && editor}
          {page == "Workflows" && (
            <>
              <div className="title">
                <h1>Workflows</h1>
                <button
                  className="primary"
                  onClick={() => {
                    d.flows.push(flow());
                    open(d.flows.length - 1);
                  }}
                >
                  <Plus />
                  New workflow
                </button>
              </div>
              {d.flows.map((x, i) => (
                <section className="row" key={x.id}>
                  <Workflow />
                  <button className="plain grow" onClick={() => open(i)}>
                    {x.name}
                  </button>
                  <small>
                    {x.steps.length} steps · {x.users} users
                  </small>
                  <button
                    title="Duplicate"
                    onClick={() => {
                      d.flows.push({
                        ...clone(x),
                        id: uid(),
                        name: x.name + " copy",
                      });
                      refresh();
                    }}
                  >
                    <Copy />
                  </button>
                  {d.flows.length > 1 && (
                    <button
                      title="Delete"
                      onClick={() => {
                        if (confirm("Delete " + x.name + "?")) {
                          d.flows.splice(i, 1);
                          d.fi = 0;
                          select(0);
                          refresh();
                        }
                      }}
                    >
                      <Trash2 />
                    </button>
                  )}
                  <button onClick={() => open(i)}>
                    Open
                    <ArrowUpRight />
                  </button>
                </section>
              ))}
            </>
          )}
          {page == "Monitor" && results(run)}
          {page == "History" &&
            (report ? (
              <>
                <button className="link" onClick={() => B(null)}>
                  <ArrowLeft />
                  History
                </button>
                {results(report)}
              </>
            ) : (
              <>
                <h1>Run history</h1>
                <p>Latest 100 load tests. Single trials stay out of history.</p>
                {history.map((x, i) => (
                  <section key={i} className="row">
                    <strong className="grow">{x.name}</strong>
                    <small>{new Date(x.start).toLocaleString()}</small>
                    {x.sent} requests ·{" "}
                    {x.pass ? "Passed" : x.reason || "Failed"}
                    <button onClick={() => B(x)}>
                      Report
                      <ChevronRight />
                    </button>
                  </section>
                ))}
              </>
            ))}
          {page == "Environments" && (
            <>
              <div className="title">
                <h1>Environments</h1>
                <button
                  onClick={() => {
                    d.envs.push(env("New environment", ""));
                    change(d, "ei", d.envs.length - 1);
                  }}
                >
                  <Plus />
                  New environment
                </button>
              </div>
              <section>
                {input(e, "name", "Selected environment")}
                {input(
                  e,
                  "hosts",
                  "Approved origins · comma-separated",
                  "https://api.example.com",
                )}
                <p>
                  Use the selector above to switch environments. Secret values
                  last only in this tab. Use placeholders instead of entering
                  secrets directly in requests.
                </p>
                {e.env.map((x, i) => (
                  <div key={i} className="row line">
                    {input(x, "name", "", "Variable")}
                    {input(
                      x,
                      "value",
                      "",
                      "Value",
                      x.secret ? "password" : "text",
                    )}
                    {check(x, "secret", "Secret")}
                    {i > 0 && del(e.env, i)}
                  </div>
                ))}
                {add(e.env, { name: "", value: "" }, "variable")}
              </section>
            </>
          )}
          {page == "Dataset" && (
            <>
              <h1>Dataset</h1>
              <p>
                {f.name} · Map columns using the CSV value source. Data is saved
                locally in the draft. Use synthetic data.
              </p>
              <section>
                <button
                  onClick={async () => {
                    try {
                      const csv = await desktop.ImportCSV();
                      if (csv) change(f, "csv", csv);
                    } catch (reason) {
                      M(String(reason));
                    }
                  }}
                >
                  Choose CSV file…
                </button>
                <textarea
                  value={f.csv || ""}
                  placeholder={"email,name\nsam@example.test,Sam"}
                  onChange={(a) => change(f, "csv", a.target.value)}
                />
                <div className="row">
                  {list(
                    f,
                    "allocation",
                    ["User", "Journey"],
                    "Assign a row per",
                  )}
                  {check(f, "shuffle", "Shuffle rows")}
                  {check(f, "reuse", "Reuse when exhausted")}
                </div>
                <p>
                  {Math.max(0, csv.length - 1)} rows ·{" "}
                  {f.reuse ? "Cycle rows" : "Stop at exhaustion"}
                </p>
                <div className="scroll">
                  <table>
                    <tbody>
                      {csv.slice(0, 6).map((a, i) => (
                        <tr key={i}>
                          {a.map((b, j) => (
                            <td key={j}>{b}</td>
                          ))}
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              </section>
            </>
          )}
        </article>
      </main>
      {dialog && (
        <div
          className="overlay"
          onMouseDown={(a) => {
            if (a.target == a.currentTarget) close();
          }}
        >
          <section className="modal">
            <div className="row between">
              <h2>{dialog}</h2>
              <button className="icon" onClick={close}>
                <X />
              </button>
            </div>
            {dialog == "Workflow settings" && input(f, "name", "Workflow name")}
            {dialog == "Add step" &&
              ["API request", "Wait"].map((a, i) => (
                <button
                  key={a}
                  className="dash"
                  onClick={() => {
                    f.steps.push(
                      i ? { ...step("Think time", "WAIT"), wait: 1 } : step(),
                    );
                    pick(f.steps.length - 1);
                    refresh();
                    close();
                  }}
                >
                  <Plus />
                  {a}
                </button>
              ))}
            {dialog == "Step options" && (
              <>
                <div className="row">
                  <button
                    onClick={() => {
                      let a = clone(st);
                      a.id = uid();
                      a.name += " copy";
                      f.steps.splice(si + 1, 0, a);
                      pick(si + 1);
                      refresh();
                      close();
                    }}
                  >
                    <Copy />
                    Duplicate
                  </button>
                  <button
                    onClick={() => {
                      change(st, "disabled", !st.disabled);
                      close();
                    }}
                  >
                    {st.disabled ? "Enable" : "Disable"}
                  </button>
                  <button
                    disabled={f.steps.length < 2}
                    onClick={() => {
                      f.steps.splice(si, 1);
                      pick(0);
                      refresh();
                      close();
                    }}
                  >
                    <Trash2 />
                    Delete
                  </button>
                </div>
              </>
            )}
            {dialog == "Value settings" && (
              <>
                {list(
                  gen,
                  "scope",
                  ["Request", "Journey", "User", "Run"],
                  "Generate once per",
                )}
                {gen.source == "JavaScript" ? (
                  <>
                    <p>
                      Return JSON-compatible data. Choose one input variable.
                      Use random.int(min, max) or Math.random().
                    </p>
                    {list(gen, "input", ["", ...vars], "Input variable")}
                    {input(gen, "example", "Sample input")}
                    <textarea
                      value={gen.value}
                      onChange={(a) => change(gen, "value", a.target.value)}
                    />
                    <div className="row">
                      <button
                        onClick={() =>
                          change(gen, "value", "return random.int(1, 100);")
                        }
                      >
                        Random integer
                      </button>
                      <button
                        onClick={() =>
                          change(
                            gen,
                            "value",
                            "return String(input).toUpperCase();",
                          )
                        }
                      >
                        Uppercase
                      </button>
                      <button
                        onClick={() =>
                          api("generate", {
                            code: gen.value,
                            input: gen.example,
                          })
                            .then((x) => S(JSON.stringify(x.value)))
                            .catch(error)
                        }
                      >
                        Test code
                      </button>
                    </div>
                    <pre>{sample}</pre>
                  </>
                ) : (
                  <p>
                    Use Preview to inspect generated values. Choice accepts
                    comma-separated options with optional weights, like Red:70,
                    Blue:30. String takes a length.
                  </p>
                )}
              </>
            )}
            {dialog == "Offline preview" && (
              <>
                <p>
                  No requests sent. Variables from earlier responses become
                  available during a live trial.
                </p>
                <pre>{mask(preview)}</pre>
              </>
            )}
            {dialog == "Traffic settings" && (
              <>
                {graph}
                <div className="grid">
                  {list(
                    f,
                    "profile",
                    [
                      "Constant",
                      "Ramp",
                      "Steps",
                      "Spike",
                      "Wave",
                      "Soak",
                      "Custom",
                    ],
                    "Pattern",
                    (x) => {
                      f.ramp = f.down = x == "Ramp" ? 10 : 0;
                      if (x == "Soak") f.duration = 3600;
                    },
                  )}
                  {list(f, "mode", ["Fixed", "Arrival"], "User model")}
                  {f.profile == "Custom" &&
                    input(f, "schedule", "Seconds : load %")}
                  {number(f, "users", "Max virtual users")}
                  {number(f, "duration", "Duration (s)")}
                  {f.mode == "Arrival" && (
                    <>
                      {number(f, "arrival", "New journeys")}
                      {list(f, "unit", ["second", "minute"], "Per")}
                    </>
                  )}
                  {number(f, "ramp", "Ramp up (s)")}
                  {number(f, "down", "Ramp down (s)")}
                  {number(
                    f,
                    "iterations",
                    f.mode == "Fixed"
                      ? "Visits per user · 0 unlimited"
                      : "Total journeys · 0 unlimited",
                  )}
                  {number(f, "gap", "Between visits (s)")}
                  {number(f, "warm", "Warm-up excluded (s)")}
                  {number(f, "limit", "Maximum requests")}
                  {number(f, "seed", "Random seed")}
                </div>
                <h3>Success thresholds</h3>
                <div className="grid">
                  {number(f, "p95", "Max P95 (ms)")}
                  {number(f, "errors", "Max errors (%)")}
                  {number(f, "journeyErrors", "Max failed journeys (%)")}
                  {number(f, "minRate", "Min requests / second")}
                  {number(f, "abort", "Stop at error % · 0 off")}
                </div>
                <p>
                  Auto-stop checks cumulative errors for three consecutive
                  seconds after 10 calls.
                </p>
              </>
            )}
            {["Try once", "Test step", "Review load test"].includes(dialog) ? (
              <>
                <h3>
                  {e.name} · {f.name}
                </h3>
                <p>Approved origins: {e.hosts}</p>
                {dialog == "Review load test" ? (
                  <>
                    {graph}
                    <p>
                      {expected.toFixed(1)} expected requests per complete
                      journey before retries, branch conditions and limits.{" "}
                      {journeys > 0
                        ? "Up to " + journeys + " journeys."
                        : "Journeys repeat until time or request limit."}
                    </p>
                    <p>
                      {f.users} users maximum · {f.duration} seconds · up to{" "}
                      {f.limit.toLocaleString()} requests · stop at{" "}
                      {f.abort || "disabled"}% errors
                    </p>
                  </>
                ) : (
                  <p>
                    One call per eligible step, ignoring probabilities and
                    retries. A single step requires its inputs to be available.
                  </p>
                )}
                <p>
                  Real requests can modify data. Use only authorized targets.
                </p>
                <button
                  className="primary"
                  disabled={busy}
                  onClick={() =>
                    start(dialog != "Review load test", dialog == "Test step")
                  }
                >
                  <Play />
                  Start
                </button>
              </>
            ) : (
              <button className="primary done" onClick={close}>
                Done
              </button>
            )}
          </section>
        </div>
      )}
      {msg && (
        <button className="toast" onClick={() => M("")}>
          {msg}
          <X />
        </button>
      )}
    </div>
  );
}
api("load")
  .then((x) =>
    createRoot(document.getElementById("root")).render(
      <App data={x.flows ? x : initial} />,
    ),
  )
  .catch((x) => (document.getElementById("root").textContent = x.message));
