// The window has a list of servers on the left and one server's page on the right.
// Text from servers is only ever added as text, never as HTML.

const [token, startName] = location.hash.slice(1).split("/");
const installCommand = "curl -fsSL https://github.com/potato-lulw/servwatch/releases/latest/download/install.sh | sudo sh -s server";

const levelLabels = { ok: "All good", warning: "Needs a look", critical: "Problem", checking: "Checking" };
const worstFirst = ["critical", "warning", "checking", "ok"];

let state = { servers: [], suggested_hosts: [] };
let selectedName = decodeURIComponent(startName || "");
let shownState = "";

// ---------- Helpers ----------

function byId(id) {
  return document.getElementById(id);
}

function element(tag, className, ...content) {
  const created = document.createElement(tag);
  if (className) created.className = className;
  created.append(...content);
  return created;
}

function svgElement(tag, attributes) {
  const created = document.createElementNS("http://www.w3.org/2000/svg", tag);
  for (const [name, value] of Object.entries(attributes)) {
    created.setAttribute(name, value);
  }
  return created;
}

async function callApp(method, path, body) {
  const response = await fetch(path, {
    method,
    headers: { "X-Servwatch-Token": token },
    body: body ? JSON.stringify(body) : undefined,
  });
  if (!response.ok) {
    const message = await response.text();
    throw new Error(message.trim());
  }
  return response;
}

function plural(count, noun) {
  return `${count} ${noun}${count === 1 ? "" : "s"}`;
}

function timeAgo(moment) {
  const seconds = (Date.now() - new Date(moment)) / 1000;
  const units = [["day", 86400], ["hour", 3600], ["minute", 60]];

  for (const [name, length] of units) {
    const count = Math.floor(seconds / length);
    if (count >= 1) return `${plural(count, name)} ago`;
  }
  return "just now";
}

function clockTime(moment) {
  return new Date(moment).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
}

// ---------- Sidebar ----------

function shortStatus(server) {
  if (server.needs_install) return "Not installed yet";
  if (server.error) return "Can't reach it";
  if (!server.report) return "Checking…";

  const problems = server.report.problems;
  if (problems.length === 0) return "All good";
  if (problems.length === 1) return problems[0].message;
  return `${problems.length} problems`;
}

function serverButton(server) {
  const button = element("button", `server ${server.level}`,
    element("span", "light"),
    element("span", "", server.name),
    element("span", "status", shortStatus(server)),
  );
  if (server.name === selectedName) button.setAttribute("aria-current", "page");

  button.addEventListener("click", () => select(server.name));
  return button;
}

function select(name) {
  selectedName = name;
  draw();
}

// ---------- Server page ----------

function numberLine(value, unit) {
  return element("div", "number", String(value), element("small", "", unit));
}

// A line of the last hour. The scale is always 0 to 100%, so servers can be compared.
function chart(samples, valueOf, note) {
  const width = 100;
  const height = 44;
  const xOf = (index) => (index / (samples.length - 1)) * width;
  const yOf = (sample) => height - (valueOf(sample) / 100) * height;

  const points = samples.map((sample, index) => `${xOf(index)},${yOf(sample)}`);
  const cursor = svgElement("line", { class: "cursor", y1: 0, y2: height, visibility: "hidden" });
  const picture = svgElement("svg", { class: "chart", viewBox: `0 0 ${width} ${height}`, preserveAspectRatio: "none" });
  picture.append(
    svgElement("line", { class: "base", x1: 0, x2: width, y1: height, y2: height }),
    svgElement("polygon", { class: "area", points: `0,${height} ${points.join(" ")} ${width},${height}` }),
    svgElement("polyline", { class: "curve", points: points.join(" ") }),
    cursor,
  );

  const usualNote = note.textContent;
  picture.addEventListener("pointermove", (event) => {
    const box = picture.getBoundingClientRect();
    const position = (event.clientX - box.left) / box.width;
    const nearest = Math.round(position * (samples.length - 1));
    const index = Math.min(Math.max(nearest, 0), samples.length - 1);

    cursor.setAttribute("x1", xOf(index));
    cursor.setAttribute("x2", xOf(index));
    cursor.setAttribute("visibility", "visible");
    note.textContent = `${Math.round(valueOf(samples[index]))}% at ${clockTime(samples[index].at)}`;
  });
  picture.addEventListener("pointerleave", () => {
    cursor.setAttribute("visibility", "hidden");
    note.textContent = usualNote;
  });
  return picture;
}

function chartTile(title, percent, samples, valueOf) {
  const tile = element("section", "panel", element("h3", "", title), numberLine(Math.round(percent), "%"));

  if (samples.length < 2) {
    tile.append(element("p", "note", "The chart starts after a few checks."));
    return tile;
  }

  const note = element("p", "note", `Since ${clockTime(samples[0].at)}`);
  tile.append(chart(samples, valueOf, note), note);
  return tile;
}

function diskTile(percent) {
  let level = "";
  if (percent >= 90) level = "warning";
  if (percent >= 95) level = "critical";

  const fill = element("div");
  fill.style.width = `${Math.min(percent, 100)}%`;
  return element("section", "panel",
    element("h3", "", "Disk"),
    numberLine(Math.round(percent), "% full"),
    element("div", `bar ${level}`, fill),
    element("p", "note", `${Math.round(100 - percent)}% free`),
  );
}

function workerBars(workers) {
  const bars = element("div", "workers");
  const total = Math.min(Math.max(workers.running, workers.expected), 24);

  for (let index = 0; index < total; index++) {
    const isRunning = index < workers.running;
    bars.append(element("span", isRunning ? "worker" : "worker missing"));
  }
  return bars;
}

function appPanel(app) {
  const panel = element("section", "panel", element("h3", "", `${app.name} background workers`));
  const { workers, jobs } = app;

  if (workers.error) {
    panel.append(element("p", "", `Can't count them: ${workers.error}`));
  } else {
    panel.append(element("div", "row",
      element("span", "", `${workers.running} of ${workers.expected} running`),
      workerBars(workers),
    ));
  }

  if (jobs && jobs.error) {
    panel.append(element("p", "note", `Can't count failed jobs: ${jobs.error}`));
  } else if (jobs) {
    panel.append(element("div", "row",
      element("span", "", `${plural(jobs.failed, "failed job")}, ${jobs.failed_last_hour} in the last hour`),
      element("span", "muted", `${jobs.waiting} waiting`),
    ));
  }
  return panel;
}

function logPanel(log) {
  const panel = element("section", "panel", element("h3", "", `${log.name} log, last hour`));

  if (log.error) {
    panel.append(element("p", "", log.error));
    return panel;
  }
  if (log.errors_last_hour === 0) {
    panel.append(element("p", "", "No errors"));
    return panel;
  }

  panel.append(element("p", "", plural(log.errors_last_hour, "error")));
  const list = element("ul", "errors");
  for (const group of log.top_errors) {
    list.append(element("li", "", element("span", "count", `${group.count}×`), element("span", "", group.message)));
  }
  panel.append(list);
  return panel;
}

// Ports without a program name tell you little, so they are left out.
function portPanel(ports) {
  const namedPorts = ports.filter((port) => port.process);
  if (namedPorts.length === 0) return "";

  const chips = element("div", "chips");
  for (const port of namedPorts) {
    chips.append(element("span", "chip", `${port.app || port.process} `, element("span", "muted", port.number)));
  }
  return element("section", "panel", element("h3", "", "Running on ports"), chips);
}

function problemBanner(problems) {
  const list = element("ul");
  for (const problem of problems) {
    list.append(element("li", "", problem.message));
  }
  return element("section", "banner", list);
}

function commandLine(command) {
  const copy = element("button", "", "Copy");
  copy.addEventListener("click", async () => {
    await navigator.clipboard.writeText(command);
    copy.textContent = "Copied";
  });
  return element("div", "command", element("code", "", command), copy);
}

function installPanel(server) {
  return element("section", "panel",
    element("h2", "", "One step left"),
    element("p", "muted", "The login works, but servwatch is not on this server yet. Run these on the server:"),
    commandLine(installCommand),
    commandLine("sudo servwatch setup"),
    element("p", "note", "This page updates by itself once the service is running."),
  );
}

function pageTop(server) {
  const label = server.needs_install ? "Not installed" : levelLabels[server.level];
  const pill = element("span", "pill", element("span", "light"), label);
  const title = element("h1", "", server.name, pill);

  const facts = [];
  if (server.report) facts.push(`Restarted ${timeAgo(server.report.booted_at)}`);
  if (server.host && server.host !== server.name) facts.push(server.host);

  const subtitle = element("p", "muted", facts.join("  ·  "));
  if (server.report) subtitle.title = new Date(server.report.booted_at).toLocaleString();

  const remove = element("button", "quiet", "Stop watching");
  remove.addEventListener("click", () => askToRemove(server.name));
  return element("div", "top", element("div", "", title, subtitle), remove);
}

function serverPage(server) {
  const page = element("div", `page ${server.level}`, pageTop(server));

  if (server.needs_install) {
    page.append(installPanel(server));
    return page;
  }
  if (server.error) {
    page.append(element("section", "banner", server.error));
    return page;
  }

  const report = server.report;
  if (!report) {
    page.append(element("p", "muted", "Asking the server for its first report…"));
    return page;
  }

  if (report.problems.length > 0) page.append(problemBanner(report.problems));

  const samples = server.history || [];
  page.append(
    element("div", "tiles",
      chartTile("CPU", report.health.cpu_percent, samples, (sample) => sample.cpu),
      chartTile("Memory", report.health.memory_percent, samples, (sample) => sample.memory),
      diskTile(report.health.disk_percent),
    ),
    ...report.apps.map(appPanel),
    ...report.logs.map(logPanel),
    portPanel(report.ports),
  );
  return page;
}

function welcomePage() {
  const logo = element("img");
  logo.src = "icon.svg";
  logo.alt = "";

  const add = element("button", "primary", "Add your first server");
  add.addEventListener("click", openAddDialog);
  return element("div", "welcome",
    logo,
    element("h1", "", "Watch your servers from here"),
    element("p", "muted", "servwatch reads each server over your own SSH login."),
    add,
  );
}

// ---------- Dialogs ----------

const addDialog = byId("add-dialog");
const addForm = byId("add-form");
const removeDialog = byId("remove-dialog");

function openAddDialog() {
  addForm.reset();
  byId("add-error").textContent = "";

  const chips = state.suggested_hosts.map((host) => {
    const chip = element("button", "chip", host);
    chip.type = "button";
    chip.addEventListener("click", () => {
      addForm.elements.host.value = host;
    });
    return chip;
  });
  byId("suggested-hosts").replaceChildren(...chips);
  addDialog.showModal();
}

addForm.addEventListener("submit", async (event) => {
  event.preventDefault();
  const host = addForm.elements.host.value.trim();
  const name = addForm.elements.name.value.trim() || host;

  try {
    await callApp("POST", "/api/servers", { name, host });
    addDialog.close();
    selectedName = name;
    refresh();
  } catch (error) {
    byId("add-error").textContent = error.message;
  }
});

function askToRemove(name) {
  byId("remove-name").textContent = name;
  removeDialog.showModal();
}

byId("confirm-remove").addEventListener("click", async () => {
  const name = byId("remove-name").textContent;
  await callApp("DELETE", `/api/servers?name=${encodeURIComponent(name)}`);
  removeDialog.close();
  refresh();
});

for (const button of document.querySelectorAll("dialog .close")) {
  button.addEventListener("click", () => button.closest("dialog").close());
}

// ---------- Keeping the window up to date ----------

function draw() {
  const servers = state.servers;
  let selected = servers.find((server) => server.name === selectedName);

  // Start with the server that needs you most.
  if (!selected && servers.length > 0) {
    const byUrgency = [...servers].sort((first, second) =>
      worstFirst.indexOf(first.level) - worstFirst.indexOf(second.level));
    selected = byUrgency[0];
    if (selected.level !== "checking") selectedName = selected.name;
  }

  byId("server-list").replaceChildren(...servers.map(serverButton));
  byId("server-page").replaceChildren(selected ? serverPage(selected) : welcomePage());
}

function showProgress() {
  const button = byId("check-now");
  button.disabled = state.checking;
  button.textContent = state.checking ? "Checking…" : "Check now";
  byId("checked").textContent = state.checked_at ? `Checked ${timeAgo(state.checked_at)}` : "";
}

async function refresh() {
  try {
    const response = await callApp("GET", "/api/state");
    state = await response.json();
  } catch {
    byId("checked").textContent = "App closed. Reopen it from the top bar.";
    return;
  }
  showProgress();

  // Drawing again only when something changed keeps the page still while you read.
  const newState = JSON.stringify(state.servers);
  if (newState !== shownState) {
    shownState = newState;
    draw();
  }
}

byId("add-server").addEventListener("click", openAddDialog);

byId("check-now").addEventListener("click", async () => {
  await callApp("POST", "/api/check");
  state.checking = true;
  showProgress();
});

refresh();
setInterval(refresh, 2000);
