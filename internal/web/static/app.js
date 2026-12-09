"use strict";

const DAY_START_HOUR = 5;
const $ = (sel) => document.querySelector(sel);

const state = { spots: [], current: null, forecast: null, day: 0, seq: 0 };

// ── formatting (port of surf_tui/formatting.py) ─────────────────────────

const fmt = {
  ratingLabel: (key) =>
    key ? key.toLowerCase().split("_").map((w) => w[0].toUpperCase() + w.slice(1)).join(" ") : "—",
  ratingClass: (key) => "rating r-" + (key || "NONE"),
  hourLabel: (h) => `${h % 12 || 12}${h < 12 ? "am" : "pm"}`,
  num: (v) => (typeof v === "number" ? v : null),
  localTime(ts, offset) {
    if (typeof ts !== "number") return "—";
    const d = new Date((ts + (offset || 0) * 3600) * 1000);
    const h = d.getUTCHours();
    return `${h % 12 || 12}:${String(d.getUTCMinutes()).padStart(2, "0")}${h < 12 ? "am" : "pm"}`;
  },
  surfRange(lo, hi) {
    if (lo == null && hi == null) return "—";
    const n = (v) => (v == null ? "?" : String(Number(v.toFixed(2))));
    return `${n(lo)}-${n(hi)}ft`;
  },
  swellText(s) {
    if (!s) return "—";
    const h = fmt.num(s.height_ft), p = fmt.num(s.period_s), deg = fmt.num(s.direction_deg);
    return `${h != null ? h.toFixed(1) + "ft" : "?"} @ ${p != null ? p.toFixed(0) + "s" : "?"} ${s.cardinal || "?"}` +
      (deg != null ? ` ${deg.toFixed(0)}°` : "");
  },
  windText(w) {
    if (!w || w.speed_kts == null) return "—";
    const gust = fmt.num(w.gust_kts);
    return `${w.speed_kts.toFixed(0)}kt ${w.cardinal || ""}${gust != null ? ` (g${gust.toFixed(0)})` : ""}`.replace("  ", " ");
  },
  weatherText(w) {
    if (!w) return "—";
    const parts = [];
    if (fmt.num(w.temperature_f) != null) parts.push(`${w.temperature_f.toFixed(0)}°F`);
    if (w.condition) parts.push(fmt.ratingLabel(w.condition));
    return parts.join(" ") || "—";
  },
  tideByHour(rows) {
    const out = new Map();
    for (const t of rows || []) {
      const hour = new Date((t.timestamp + (t.utc_offset || 0) * 3600) * 1000).getUTCHours();
      if (!out.has(hour)) out.set(hour, t.height_ft);
    }
    return out;
  },
  dayLabel(dateStr) {
    const d = new Date(dateStr + "T00:00:00Z");
    if (isNaN(d)) return dateStr;
    const wd = d.toLocaleDateString("en-US", { weekday: "short", timeZone: "UTC" });
    return `${wd} ${d.getUTCMonth() + 1}/${d.getUTCDate()}`;
  },
  bestRating(hourly) {
    let best = null, bestVal = -1;
    for (const h of hourly || []) {
      const hr = h.local_hour || 0;
      const v = h.rating && h.rating.value;
      if (hr >= 5 && hr <= 19 && typeof v === "number" && v > bestVal) { best = h.rating.key; bestVal = v; }
    }
    return best;
  },
};

// Spot-local "now" so the highlighted hour matches the spot, not the viewer's timezone.
function spotNow(offset) {
  const d = new Date(Date.now() + (offset || 0) * 3600 * 1000);
  return { day: d.toISOString().slice(0, 10), hour: d.getUTCHours() };
}

// ── tiny DOM helper ─────────────────────────────────────────────────────

function h(tag, attrs, ...children) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v == null || v === false) continue;
    if (k === "class") el.className = v;
    else if (k.startsWith("on")) el.addEventListener(k.slice(2), v);
    else el.setAttribute(k, v === true ? "" : v);
  }
  for (const c of children.flat()) if (c != null && c !== false) el.append(c instanceof Node ? c : String(c));
  return el;
}

const SVG_NS = "http://www.w3.org/2000/svg";
function s(tag, attrs, text) {
  const el = document.createElementNS(SVG_NS, tag);
  for (const [k, v] of Object.entries(attrs || {})) el.setAttribute(k, v);
  if (text != null) el.textContent = text;
  return el;
}

// ── API ────────────────────────────────────────────────────────────────

async function api(path, opts = {}) {
  const res = await fetch(path, { headers: { "Content-Type": "application/json" }, ...opts });
  if (res.status === 204) return null;
  const body = await res.json().catch(() => ({}));
  if (!res.ok) {
    const err = new Error(body.error || `HTTP ${res.status}`);
    err.status = res.status;
    throw err;
  }
  return body;
}

function toast(msg, kind = "info") {
  const el = h("div", { class: `toast toast-${kind}`, role: "status" }, msg);
  $("#toasts").append(el);
  setTimeout(() => el.remove(), 3500);
}

// ── spots ──────────────────────────────────────────────────────────────

async function loadSpots() {
  state.spots = await api("/api/spots");
  renderSpots();
}

function renderSpots() {
  const list = $("#spot-list");
  list.replaceChildren(...state.spots.map((sp, i) =>
    h("li", { class: state.current && sp.id === state.current.id ? "active" : null },
      h("button", { type: "button", class: "spot", onclick: () => selectSpot(i) },
        h("span", { class: "spot-key" }, i < 9 ? String(i + 1) : " "),
        h("span", { class: "spot-name" }, sp.name),
        sp.region ? h("small", { class: "spot-region" }, sp.region) : null),
      sp.default ? null : h("button", {
        type: "button", class: "spot-remove", title: `Remove ${sp.name}`, "aria-label": `Remove ${sp.name}`,
        onclick: () => removeSpot(sp),
      }, "×"))));
}

function selectSpot(index) {
  if (index >= 0 && index < state.spots.length) showSpot(state.spots[index]);
}

function showSpot(spot, force = false) {
  if (!force && state.current && state.current.id === spot.id && state.forecast) return;
  state.current = spot;
  state.forecast = null;
  $("#spot-name").textContent = spot.name;
  $("#spot-region").textContent = spot.region || "";
  document.title = `${spot.name} — Swell View`;
  if (!force) clearDay();
  renderSpots();
  loadForecast(spot, force);
}

async function removeSpot(spot) {
  if (!spot) return;
  if (spot.default) { toast("Default spots can't be removed.", "warn"); return; }
  try {
    await api(`/api/spots/${spot.id}`, { method: "DELETE" });
    toast(`Removed ${spot.name}`);
    const wasCurrent = state.current && state.current.id === spot.id;
    await loadSpots();
    if (wasCurrent) { state.current = null; selectSpot(0); }
  } catch (e) {
    toast(e.message, "error");
  }
}

// ── forecast ───────────────────────────────────────────────────────────

async function loadForecast(spot, force) {
  const seq = ++state.seq;
  $("#main").classList.add("loading");
  setSummary(h("p", { class: "loading-msg" }, h("span", { class: "spinner", "aria-hidden": "true" }), " Loading forecast…"));
  try {
    const data = await api(`/api/forecast/${spot.id}${force ? "?refresh=1" : ""}`);
    if (seq !== state.seq) return;
    state.forecast = data;
    state.day = 0;
    renderDays();
  } catch (e) {
    if (seq !== state.seq) return;
    clearDay();
    setSummary(h("p", { class: "error" }, `Could not load forecast: ${e.message}`));
    toast(e.message, "error");
  } finally {
    if (seq === state.seq) $("#main").classList.remove("loading");
  }
}

function setSummary(...nodes) { $("#summary").replaceChildren(...nodes); }

function clearDay() {
  $("#days").replaceChildren();
  $("#tides").textContent = "—";
  $("#sun").textContent = "—";
  $("#hourly tbody").replaceChildren();
  $("#chart").replaceChildren();
}

function renderDays() {
  const days = (state.forecast && state.forecast.daily) || [];
  if (!days.length) { clearDay(); setSummary(h("p", {}, "No forecast data returned.")); return; }
  $("#days").replaceChildren(...days.map((d, i) =>
    h("button", {
      type: "button", role: "tab", class: "day-tab", "aria-selected": String(i === state.day),
      onclick: () => setDay(i),
    },
      d.day_to_watch ? h("span", { class: "star", title: "Day to watch" }, "★ ") : null,
      fmt.dayLabel(d.date),
      d.day_to_watch ? h("span", { class: "hot rad-only" }, "HOT!") : null)));
  renderDay();
}

function setDay(i) {
  const days = (state.forecast && state.forecast.daily) || [];
  if (i < 0 || i >= days.length) return;
  state.day = i;
  document.querySelectorAll(".day-tab").forEach((t, j) => t.setAttribute("aria-selected", String(j === i)));
  renderDay();
}

function renderDay() {
  const day = state.forecast.daily[state.day];
  renderSummary(day);
  renderConditions(day);
  const hours = (day.hourly || []).filter((hr) => (hr.local_hour || 0) >= DAY_START_HOUR);
  const offset = hours.length ? hours[0].utc_offset : 0;
  const now = spotNow(offset);
  const nowHour = hours.length && hours[0].local_day === now.day ? now.hour : null;
  renderTable(day, hours, nowHour);
  renderChart(hours, nowHour);
}

function renderSummary(day) {
  const best = fmt.bestRating(day.hourly);
  let updated = "";
  if (state.forecast.fetched_at_utc) {
    const d = new Date(state.forecast.fetched_at_utc);
    if (!isNaN(d)) updated = "updated " + d.toLocaleTimeString("en-US", { hour: "numeric", minute: "2-digit" }).replace(" ", "").toLowerCase();
  }
  setSummary(
    h("p", { class: "best" }, h("b", {}, "Best: "), h("span", { class: fmt.ratingClass(best) }, fmt.ratingLabel(best)),
      h("span", { class: "updated" }, updated)),
    day.headline ? h("div", { class: "headline" }, h("span", { class: "headline-text" }, day.headline)) : null,
    day.observation ? h("p", { class: "observation" }, day.observation) : null,
  );
}

function renderConditions(day) {
  const ext = day.tide_extrema || [];
  $("#tides").replaceChildren(...(ext.length ? ext.map((t) =>
    h("span", { class: `tide tide-${(t.type || "").toLowerCase()}` },
      h("span", { class: "arrow" }, t.type === "HIGH" ? "▲" : "▼"), " ",
      fmt.localTime(t.timestamp, t.utc_offset), " ",
      typeof t.height_ft === "number" ? t.height_ft.toFixed(1) + "ft" : "?")) : ["—"]));
  const sun = day.sunlight;
  $("#sun").replaceChildren(...(sun ? [
    ["First light", sun.dawn_ts], ["Sunrise", sun.sunrise_ts], ["Sunset", sun.sunset_ts], ["Last light", sun.dusk_ts],
  ].map(([label, ts]) => h("span", { class: "sun" }, h("span", { class: "muted" }, label + " "), fmt.localTime(ts, sun.utc_offset))) : ["—"]));
}

function renderTable(day, hours, nowHour) {
  const tides = fmt.tideByHour(day.tide_hourly);
  $("#hourly tbody").replaceChildren(...hours.map((hr) => {
    const swells = hr.swells || [];
    const key = hr.rating && hr.rating.key;
    const tide = tides.get(hr.local_hour);
    const isNow = hr.local_hour === nowHour;
    return h("tr", { class: isNow ? "now" : null },
      h("td", { class: "time" }, isNow ? "▶ " : "", fmt.hourLabel(hr.local_hour)),
      h("td", {}, h("span", { class: fmt.ratingClass(key) }, fmt.ratingLabel(key))),
      h("td", { class: "num" }, typeof tide === "number" ? tide.toFixed(1) + "ft" : "—"),
      h("td", { class: "num surf" }, fmt.surfRange(hr.surf_min_ft, hr.surf_max_ft)),
      h("td", {}, fmt.swellText(swells[0])),
      h("td", {}, fmt.swellText(swells[1])),
      h("td", {}, fmt.windText(hr.wind)),
      h("td", {}, fmt.weatherText(hr.weather)));
  }));
}

// ── chart (port of surf_tui/chart.py) ─────────────────────────────────

function barValues(hr) {
  const total = fmt.num(hr.surf_max_ft) ?? 0;
  const sw = hr.swells || [];
  const sec = sw.length > 1 ? fmt.num(sw[1].height_ft) ?? 0 : 0;
  return { total, sec: Math.min(sec, total) };
}

function renderChart(hours, nowHour) {
  const box = $("#chart");
  if (!hours.length) { box.replaceChildren(); return; }
  const width = Math.max(320, box.clientWidth || 800);
  const height = 240;
  const pad = { l: 34, r: 8, t: 22, b: 26 };
  const step = width < 560 ? 3 : 2;
  const bars = hours.filter((_, i) => i % step === 0);
  const vals = bars.map(barValues);
  const maxFt = Math.max(1, ...vals.map((v) => v.total));
  const tickStep = maxFt > 12 ? 4 : maxFt > 6 ? 2 : 1;
  const top = Math.ceil(maxFt / tickStep) * tickStep;
  const plotW = width - pad.l - pad.r, plotH = height - pad.t - pad.b;
  const y = (ft) => pad.t + plotH - (ft / top) * plotH;
  const slot = plotW / bars.length;
  const barW = Math.min(slot * 0.7, 56);

  const svg = s("svg", { viewBox: `0 0 ${width} ${height}`, width, height, role: "img",
    "aria-label": "Surf height by hour" });
  for (let t = 0; t <= top; t += tickStep) {
    svg.append(s("line", { class: "grid", x1: pad.l, x2: width - pad.r, y1: y(t), y2: y(t) }));
    svg.append(s("text", { class: "tick", x: pad.l - 6, y: y(t) + 4, "text-anchor": "end" }, String(t)));
  }
  bars.forEach((hr, i) => {
    const { total, sec } = vals[i];
    const x = pad.l + i * slot + (slot - barW) / 2;
    const cx = x + barW / 2;
    if (total > 0) {
      svg.append(s("rect", { class: "bar-primary", x, y: y(total), width: barW, height: y(0) - y(total) }));
      if (sec > 0) svg.append(s("rect", { class: "bar-secondary", x, y: y(sec), width: barW, height: y(0) - y(sec) }));
      svg.append(s("text", { class: "bar-label", x: cx, y: y(total) - 6, "text-anchor": "middle" }, `${total.toFixed(1)}'`));
    }
    const isNow = hr.local_hour === nowHour;
    svg.append(s("text", { class: "x-label" + (isNow ? " now" : ""), x: cx, y: height - 8, "text-anchor": "middle" },
      isNow ? "Now" : fmt.hourLabel(hr.local_hour)));
  });
  svg.append(s("line", { class: "axis", x1: pad.l, x2: width - pad.r, y1: y(0), y2: y(0) }));
  box.replaceChildren(svg);
}

// ── search dialog ──────────────────────────────────────────────────────

function openSearch() {
  const dlg = $("#search-dialog");
  $("#search-status").textContent = "";
  $("#search-results").replaceChildren();
  if (!dlg.open) dlg.showModal();
  $("#search-input").select();
}

async function runSearch(q) {
  $("#search-status").textContent = "Searching…";
  $("#search-results").replaceChildren();
  try {
    const results = await api(`/api/search?q=${encodeURIComponent(q)}`);
    if (!results.length) { $("#search-status").textContent = "No spots found."; return; }
    $("#search-status").textContent = `${results.length} result(s) — pick one to add`;
    $("#search-results").replaceChildren(...results.map((sp) =>
      h("li", {}, h("button", { type: "button", class: "result", onclick: () => addSpot(sp) },
        h("span", { class: "spot-name" }, sp.name), " ", h("small", { class: "spot-region" }, sp.region || "")))));
    $("#search-results button").focus();
  } catch (e) {
    $("#search-status").textContent = `Search failed: ${e.message}`;
  }
}

async function addSpot(sp) {
  try {
    await api("/api/spots", { method: "POST", body: JSON.stringify({ id: sp.id, name: sp.name, region: sp.region }) });
    toast(`Added ${sp.name}`);
  } catch (e) {
    if (e.status !== 409) { $("#search-status").textContent = e.message; return; }
  }
  $("#search-dialog").close();
  await loadSpots();
  const spot = state.spots.find((x) => x.id === sp.id);
  if (spot) showSpot(spot);
}

// ── theme, sidebar, rad extras ─────────────────────────────────────────

function toggleTheme() {
  const next = document.documentElement.dataset.theme === "rad" ? "clean" : "rad";
  document.documentElement.dataset.theme = next;
  localStorage.setItem("swell-theme", next);
  if (state.forecast) renderDay();
}

function toggleSpots() {
  const sb = $("#sidebar");
  sb.hidden = !sb.hidden;
}

function stepSpot(delta) {
  const i = state.spots.findIndex((x) => state.current && x.id === state.current.id);
  const n = state.spots.length;
  if (n) selectSpot(((i < 0 ? 0 : i) + delta + n) % n);
}

function bumpHitCounter() {
  const hits = Number(localStorage.getItem("swell-hits") || 0) + 1;
  localStorage.setItem("swell-hits", String(hits));
  $("#hits").textContent = String(1337 + hits).padStart(6, "0");
}

const actions = {
  "toggle-spots": toggleSpots,
  search: openSearch,
  refresh: () => state.current && showSpot(state.current, true),
  theme: toggleTheme,
  "close-search": () => $("#search-dialog").close(),
  "prev-spot": () => stepSpot(-1),
  "next-spot": () => stepSpot(1),
};

document.addEventListener("click", (e) => {
  const el = e.target.closest("[data-action]");
  if (!el) return;
  e.preventDefault();
  actions[el.dataset.action]();
});

document.addEventListener("keydown", (e) => {
  if (e.metaKey || e.ctrlKey || e.altKey) return;
  if ($("#search-dialog").open || e.target.closest("input, textarea, select")) return;
  const k = e.key;
  if (/^[1-9]$/.test(k)) selectSpot(Number(k) - 1);
  else if (k === "s") toggleSpots();
  else if (k === "/") { e.preventDefault(); openSearch(); }
  else if (k === "r") actions.refresh();
  else if (k === "[" || k === "h") setDay(state.day - 1);
  else if (k === "]" || k === "l") setDay(state.day + 1);
  else if (k === "x" || k === "Delete") removeSpot(state.current);
  else if (k === "t") toggleTheme();
  else return;
  e.preventDefault();
});

$("#search-form").addEventListener("submit", (e) => {
  e.preventDefault();
  const q = $("#search-input").value.trim();
  if (q) runSearch(q);
});

let resizeTimer;
window.addEventListener("resize", () => {
  clearTimeout(resizeTimer);
  resizeTimer = setTimeout(() => state.forecast && renderDay(), 150);
});

(async function init() {
  bumpHitCounter();
  try {
    await loadSpots();
    selectSpot(0);
  } catch (e) {
    setSummary(h("p", { class: "error" }, `Could not load spots: ${e.message}`));
  }
})();
