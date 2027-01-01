// Shows what the app knows about each server, and asks again every few seconds.
// Text from servers is only ever added as text, never as HTML.

const token = location.hash.slice(1);
const openSections = new Set();
let shownState = "";

const worstFirst = { critical: 0, warning: 1, checking: 2, ok: 3 };
const levelLabels = { ok: "All good", warning: "Needs a look", critical: "Problem", checking: "Checking…" };

function element(tag, className, text) {
  const created = document.createElement(tag);
  if (className) created.className = className;
  if (text !== undefined) created.textContent = text;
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

function timeAgo(moment) {
  const seconds = (Date.now() - new Date(moment)) / 1000;
  const units = [["day", 86400], ["hour", 3600], ["minute", 60]];

  for (const [name, length] of units) {
    const count = Math.floor(seconds / length);
    if (count >= 1) return `${count} ${name}${count === 1 ? "" : "s"} ago`;
  }
  return "just now";
}

function meter(label, percent, warningAt, criticalAt) {
  const row = element("div", "meter");
  const track = element("div", "track");
  const fill = element("div", "fill");

  fill.style.width = `${Math.min(percent, 100)}%`;
  if (percent >= warningAt) fill.classList.add("warning");
  if (percent >= criticalAt) fill.classList.add("critical");
  track.append(fill);

  row.append(element("span", "", label), track, element("span", "value", `${Math.round(percent)}%`));
  return row;
}

function healthSection(health) {
  const section = element("section");
  section.append(
    element("h3", "", "Server health"),
    meter("CPU", health.cpu_percent, 90, 101),
    meter("Memory", health.memory_percent, 90, 101),
    meter("Disk", health.disk_percent, 90, 95),
  );
  return section;
}

function workerDots(workers) {
  const dots = element("span", "dots");
  const total = Math.min(Math.max(workers.running, workers.expected), 24);

  for (let index = 0; index < total; index++) {
    const isRunning = index < workers.running;
    dots.append(element("span", isRunning ? "dot" : "dot missing"));
  }
  return dots;
}

function appSection(app) {
  const section = element("section");
  section.append(element("h3", "", `${app.name} background workers`));

  const line = element("p");
  if (app.workers.error) {
    line.textContent = `Can't tell: ${app.workers.error}`;
  } else {
    line.append(workerDots(app.workers), `${app.workers.running} of ${app.workers.expected} running`);
  }
  section.append(line);

  if (app.jobs && app.jobs.error) {
    section.append(element("p", "muted", `Can't count failed jobs: ${app.jobs.error}`));
  } else if (app.jobs) {
    const text = `${app.jobs.failed} failed jobs (${app.jobs.failed_last_hour} in the last hour), ${app.jobs.waiting} waiting`;
    section.append(element("p", "", text));
  }
  return section;
}

// An opened list stays open when the page is drawn again.
function errorList(key, log) {
  const details = element("details");
  details.open = openSections.has(key);
  details.addEventListener("toggle", () => {
    if (details.open) openSections.add(key);
    else openSections.delete(key);
  });

  const noun = log.errors_last_hour === 1 ? "error" : "errors";
  details.append(element("summary", "", `${log.name}: ${log.errors_last_hour} ${noun}`));

  const list = element("ul", "errors");
  for (const group of log.top_errors) {
    list.append(element("li", "", `${group.count}× ${group.message}`));
  }
  details.append(list);
  return details;
}

function logSection(serverName, logs) {
  const section = element("section");
  section.append(element("h3", "", "Errors in the last hour"));

  if (logs.length === 0) {
    section.append(element("p", "muted", "No logs are being watched."));
  }
  for (const log of logs) {
    if (log.error) {
      section.append(element("p", "", `${log.name}: ${log.error}`));
    } else if (log.errors_last_hour === 0) {
      section.append(element("p", "", `${log.name}: no errors`));
    } else {
      section.append(errorList(`${serverName}/${log.path}`, log));
    }
  }
  return section;
}

// Ports without a program name tell you little, so they are left out.
function portSection(ports) {
  const namedPorts = ports.filter((port) => port.process);
  if (namedPorts.length === 0) return "";

  const chips = element("div", "chips");
  for (const port of namedPorts) {
    chips.append(element("span", "chip", `${port.app || port.process} :${port.number}`));
  }

  const section = element("section");
  section.append(element("h3", "", "Running on ports"), chips);
  return section;
}

function removeButton(name) {
  const button = element("button", "link", "Remove");
  button.addEventListener("click", async () => {
    const confirmed = confirm(`Stop watching ${name}? Nothing changes on the server.`);
    if (!confirmed) return;

    await callApp("DELETE", `/api/servers?name=${encodeURIComponent(name)}`);
    refresh();
  });
  return button;
}

function serverCard(server) {
  const card = element("article", `card ${server.level}`);
  const title = element("div", "title");
  title.append(element("h2", "", server.name), element("span", "pill", levelLabels[server.level]));
  card.append(title);

  if (server.error) {
    card.append(element("p", "error", server.error));
  }

  const report = server.report;
  if (report) {
    if (report.problems.length > 0) {
      const problems = element("ul", "problems");
      for (const problem of report.problems) {
        problems.append(element("li", "", problem.message));
      }
      card.append(problems);
    }

    for (const app of report.apps) {
      card.append(appSection(app));
    }
    card.append(healthSection(report.health), logSection(server.name, report.logs), portSection(report.ports));
  }

  const footer = element("div", "footer muted");
  const restarted = element("span", "", report ? `Restarted ${timeAgo(report.booted_at)}` : "");
  if (report) restarted.title = new Date(report.booted_at).toLocaleString();
  footer.append(restarted, removeButton(server.name));
  card.append(footer);
  return card;
}

function headline(servers) {
  if (servers.length === 0) return "Welcome to servwatch";

  const troubled = servers.filter((server) => server.level === "warning" || server.level === "critical");
  if (troubled.length === 1) return `${troubled[0].name} needs attention`;
  if (troubled.length > 1) return `${troubled.length} servers need attention`;

  const stillChecking = servers.some((server) => server.level === "checking");
  if (stillChecking) return "Checking your servers…";
  return servers.length === 1 ? "Your server is fine" : `All ${servers.length} servers are fine`;
}

function draw(state) {
  document.getElementById("headline").textContent = headline(state.servers);

  const suggestions = state.suggested_hosts.map((host) => new Option(host, host));
  document.getElementById("ssh-hosts").replaceChildren(...suggestions);

  const servers = [...state.servers].sort((first, second) => worstFirst[first.level] - worstFirst[second.level]);
  const cards = servers.map(serverCard);
  if (cards.length === 0) {
    cards.push(element("p", "empty muted", "No servers yet. Press “Add server” to watch your first one."));
  }
  document.getElementById("servers").replaceChildren(...cards);
}

async function refresh() {
  const checked = document.getElementById("checked");
  try {
    const response = await callApp("GET", "/api/state");
    const state = await response.json();

    checked.textContent = state.checked_at ? `Checked ${timeAgo(state.checked_at)}` : "";

    // Drawing again only when something changed keeps the page still while you read.
    const newState = JSON.stringify(state.servers);
    if (newState !== shownState) {
      shownState = newState;
      draw(state);
    }
  } catch {
    checked.textContent = "The servwatch app is not running. Open the dashboard from the top bar again.";
    shownState = "";
  }
}

const addDialog = document.getElementById("add-dialog");
const addForm = document.getElementById("add-form");

document.getElementById("add-server").addEventListener("click", () => {
  addForm.reset();
  document.getElementById("add-error").textContent = "";
  addDialog.showModal();
});

document.getElementById("cancel-add").addEventListener("click", () => addDialog.close());

addForm.addEventListener("submit", async (event) => {
  event.preventDefault();
  const host = addForm.elements.host.value.trim();
  const name = addForm.elements.name.value.trim() || host;

  try {
    await callApp("POST", "/api/servers", { name, host });
    addDialog.close();
    refresh();
  } catch (error) {
    document.getElementById("add-error").textContent = error.message;
  }
});

document.getElementById("check-now").addEventListener("click", async (event) => {
  const button = event.target;
  button.textContent = "Checking…";
  await callApp("POST", "/api/check");

  setTimeout(() => {
    button.textContent = "Check now";
    refresh();
  }, 3000);
});

refresh();
setInterval(refresh, 5000);
