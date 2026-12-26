const state = {
  snapshot: null,
  statuses: {},
  poll: null,
};

const $ = (id) => document.getElementById(id);

async function api(path, options) {
  const res = await fetch(path, options);
  const text = await res.text();
  let data = null;
  try { data = text ? JSON.parse(text) : null; } catch { data = { error: text }; }
  if (!res.ok) {
    throw new Error((data && (data.error || data.message)) || text || res.statusText);
  }
  return data;
}

function toast(msg) {
  const el = $("toast");
  el.hidden = false;
  el.textContent = msg;
  clearTimeout(toast._t);
  toast._t = setTimeout(() => { el.hidden = true; }, 2800);
}

function applyState(data) {
  if (!data || data.cancelled) return;
  state.snapshot = data;
  state.statuses = {};
  (data.statuses || []).forEach((s) => { state.statuses[s.id] = s; });
  render();
}

function render() {
  const s = state.snapshot;
  if (!s) return;
  renderInstalls(s);
  renderQueue(s);
  renderProgress(s);
  $("overwrite-toggle").checked = !!s.overwriteExisting;
  $("dup-hint").textContent = s.overwriteExisting ? "Overwrite existing packs" : "Skip duplicates";
  $("btn-import").disabled = !!s.importing || !(s.queue && s.queue.length) || !s.targetDir;
  $("btn-add").disabled = !!s.importing;
  $("btn-add-folder").disabled = !!s.importing;
  $("btn-clear").disabled = !!s.importing;
  $("btn-refresh").disabled = !!s.importing;
  $("btn-browse").disabled = !!s.importing;
  $("overwrite-toggle").disabled = !!s.importing;
  $("log").textContent = (s.log || []).join("\n");
  $("import-tip").hidden = !s.restartHint;
}

function renderInstalls(s) {
  const pills = $("install-pills");
  pills.innerHTML = "";
  (s.installs || []).forEach((inst) => {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "pill" + (inst.id === s.selectedId ? " active" : "");
    b.textContent = inst.label;
    b.onclick = () => selectInstall(inst.id);
    pills.appendChild(b);
  });
  if (!(s.installs || []).length) {
    const span = document.createElement("span");
    span.className = "hint";
    span.textContent = "No install detected — browse to a com.mojang folder";
    pills.appendChild(span);
  }
  $("resource-path").textContent = s.resourcePacks || s.targetDir || "No folder selected";
  $("pack-count").textContent = (s.packCount || 0) + " installed";
}

function renderQueue(s) {
  const list = $("queue-list");
  const queue = s.queue || [];
  const news = queue.filter((p) => !p.alreadyInstalled && !p.error).length;
  const dups = queue.filter((p) => p.alreadyInstalled).length;
  $("queue-summary").textContent = queue.length
    ? `${queue.length} pack${queue.length === 1 ? "" : "s"} · ${news} new · ${dups} already installed`
    : "No packs queued";
  list.innerHTML = "";
  if (!queue.length) {
    const empty = document.createElement("div");
    empty.className = "empty";
    empty.textContent = "Add .mcpack, .mcaddon, or .zip files to build a batch.";
    list.appendChild(empty);
    return;
  }
  queue.forEach((p) => list.appendChild(packRow(p)));
}

function packRow(p) {
  const row = document.createElement("div");
  row.className = "pack";
  const icon = document.createElement(p.iconDataUrl ? "img" : "div");
  if (p.iconDataUrl) {
    icon.src = p.iconDataUrl;
    icon.alt = "";
  } else {
    icon.className = "ph";
    icon.textContent = (p.packName || "?").slice(0, 1).toUpperCase();
  }
  const info = document.createElement("div");
  const title = document.createElement("h3");
  title.textContent = p.packName || p.sourceName || "Unknown pack";
  const meta = document.createElement("div");
  meta.className = "meta";
  const bits = [];
  if (p.version) bits.push("v" + p.version);
  if (p.packTypeFolder) bits.push(p.packTypeFolder.replace("_", " "));
  if (p.sourceName) bits.push(p.sourceName);
  if (p.error) bits.push(p.error);
  meta.textContent = bits.join(" · ");
  info.appendChild(title);
  info.appendChild(meta);

  const badges = document.createElement("div");
  badges.className = "badges";
  const dup = document.createElement("span");
  dup.className = "badge " + (p.alreadyInstalled ? "dup" : "new");
  dup.textContent = p.alreadyInstalled ? "Already Installed" : "New";
  badges.appendChild(dup);
  const st = state.statuses[p.id];
  const status = document.createElement("span");
  const label = (st && st.status) || "Queued";
  status.className = "badge st" + (label === "Imported" ? " ok" : label === "Failed" ? " fail" : "");
  status.textContent = label;
  badges.appendChild(status);

  const remove = document.createElement("button");
  remove.className = "icon-btn";
  remove.type = "button";
  remove.title = "Remove";
  remove.textContent = "✕";
  remove.disabled = !!(state.snapshot && state.snapshot.importing);
  remove.onclick = () => removePack(p.id);

  row.appendChild(icon);
  row.appendChild(info);
  row.appendChild(badges);
  row.appendChild(remove);
  return row;
}

function renderProgress(s) {
  const p = s.progress || {};
  const total = p.total || 0;
  const current = p.current || 0;
  $("progress-label").textContent = p.label || (s.importing ? "Importing…" : "Idle");
  $("progress-counts").textContent = `${p.imported || 0} imported · ${p.skipped || 0} skipped · ${p.failed || 0} failed`;
  $("bar-fill").style.width = total ? Math.round((current / total) * 100) + "%" : "0%";
}

async function refresh() {
  applyState(await api("/api/state"));
}

async function selectInstall(id) {
  applyState(await api("/api/select-install", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ id }),
  }));
}

async function post(path) {
  try {
    applyState(await api(path, { method: "POST" }));
  } catch (err) {
    toast(err.message);
  }
}

async function removePack(id) {
  applyState(await api("/api/remove", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ id }),
  }));
}

async function setOverwrite(v) {
  applyState(await api("/api/overwrite", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ overwrite: v }),
  }));
}

async function startImport() {
  try {
    applyState(await api("/api/import", { method: "POST" }));
    startPolling();
  } catch (err) {
    toast(err.message);
  }
}

function startPolling() {
  stopPolling();
  state.poll = setInterval(async () => {
    try {
      const data = await api("/api/state");
      applyState(data);
      if (!data.importing) stopPolling();
    } catch (err) {
      toast(err.message);
    }
  }, 180);
}

function stopPolling() {
  if (state.poll) {
    clearInterval(state.poll);
    state.poll = null;
  }
}

async function uploadFiles(fileList) {
  if (state.snapshot && state.snapshot.importing) {
    toast("Wait for the current import to finish");
    return;
  }
  const files = Array.from(fileList || []).filter((f) => /\.(mcpack|mcaddon|zip)$/i.test(f.name));
  if (!files.length) {
    toast("Drop .mcpack, .mcaddon, or .zip files");
    return;
  }
  const fd = new FormData();
  files.forEach((f) => fd.append("files", f, f.name));
  try {
    applyState(await api("/api/drop", { method: "POST", body: fd }));
  } catch (err) {
    toast(err.message);
  }
}

async function readEntry(entry, files) {
  if (!entry) return;
  if (entry.isFile) {
    const file = await new Promise((resolve, reject) => entry.file(resolve, reject));
    files.push(file);
    return;
  }
  if (entry.isDirectory) {
    const reader = entry.createReader();
    const readBatch = () => new Promise((resolve, reject) => reader.readEntries(resolve, reject));
    let batch = await readBatch();
    while (batch.length) {
      for (const child of batch) await readEntry(child, files);
      batch = await readBatch();
    }
  }
}

async function handleDrop(event) {
  event.preventDefault();
  $("dropzone").classList.remove("drag");
  const items = event.dataTransfer && event.dataTransfer.items;
  if (items && items.length && items[0].webkitGetAsEntry) {
    const files = [];
    for (const item of items) {
      const entry = item.webkitGetAsEntry();
      if (entry) await readEntry(entry, files);
      else if (item.getAsFile()) files.push(item.getAsFile());
    }
    await uploadFiles(files);
    return;
  }
  await uploadFiles(event.dataTransfer.files);
}

function bindDrop() {
  const zone = $("dropzone");
  ["dragenter", "dragover"].forEach((ev) => {
    window.addEventListener(ev, (e) => {
      e.preventDefault();
      zone.classList.add("drag");
    });
  });
  window.addEventListener("dragleave", (e) => {
    if (e.target === document.documentElement || e.target === document.body) {
      zone.classList.remove("drag");
    }
  });
  window.addEventListener("drop", handleDrop);
}

window.addEventListener("DOMContentLoaded", async () => {
  $("btn-refresh").onclick = () => post("/api/detect");
  $("btn-browse").onclick = () => post("/api/browse-target");
  $("btn-open").onclick = async () => {
    try {
      applyState(await api("/api/open-folder", { method: "POST" }));
    } catch (err) {
      toast(err.message);
    }
  };
  $("btn-add").onclick = () => post("/api/add-packs");
  $("btn-add-folder").onclick = () => post("/api/add-folder");
  $("btn-clear").onclick = () => post("/api/clear");
  $("btn-import").onclick = startImport;
  $("overwrite-toggle").onchange = (e) => setOverwrite(e.target.checked);
  bindDrop();
  try {
    await refresh();
  } catch (err) {
    toast(err.message);
  }
});
