"use strict";
const element = id => document.getElementById(id);
let displayed = null;
let events;
let epoch = 0;

function show(state) {
  const pdf = state.pdf;
  const messages = {
    idle: "No build has been recorded.",
    requested: "A new build was requested.",
    running: "Build in progress (last recorded status).",
    prepared: "Preparation completed; this operation did not publish a PDF.",
    published: "PDF published successfully.",
    failed: "The latest build failed.",
    cancelled: "The latest build was cancelled.",
    timed_out: "The latest build timed out.",
    interrupted: "The latest build was interrupted.",
    unpublished: "Rendering completed without a published PDF.",
    unavailable: "Build status is unavailable."
  };
  let message = messages[state.status] || "Build status changed.";
  if (pdf && !state.pdf_matches_latest && state.status !== "unavailable") {
    message += " Showing the previous successful PDF.";
  } else if (pdf && state.status === "unavailable") {
    message += " The displayed PDF is the last observed result.";
  } else if (!pdf) {
    message += " No published PDF is available.";
  }
  element("status").textContent = message;
  element("status").dataset.state = state.status;
  element("provenance").textContent = pdf ? "Showing PDF " + pdf.id : "";
  const details = element("details");
  details.replaceChildren();
  for (const [label, value] of [
    ["Latest request", state.request], ["Operation", state.command],
    ["Phase", state.phase], ["Prepared input", state.prepared],
    ["PDF request", pdf && pdf.request], ["PDF prepared input", pdf && pdf.prepared]
  ]) {
    if (!value) continue;
    const dt = document.createElement("dt"), dd = document.createElement("dd");
    dt.textContent = label; dd.textContent = value; details.append(dt, dd);
  }
  // Only a new eligible publication navigates the iframe. Failure, reconnect,
  // status refresh and repeated events preserve the viewer and its position.
  if (pdf && state.status !== "unavailable" && pdf.id !== displayed) {
    displayed = pdf.id;
    element("pdf").src = pdf.url;
    element("pdf").hidden = false;
    element("empty").hidden = true;
    element("direct").href = pdf.url;
    element("direct").hidden = false;
    element("fallback").hidden = navigator.pdfViewerEnabled !== false;
  }
}

function connect() {
  if (events) events.close();
  const current = ++epoch;
  element("connection").textContent = "Connecting…";
  events = new EventSource("/events");
  events.addEventListener("open", () => {
    if (current === epoch) element("connection").textContent = "Connected";
  });
  events.addEventListener("state", event => {
    if (current !== epoch) return;
    try { show(JSON.parse(event.data)); }
    catch { element("connection").textContent = "Unable to read status"; }
  });
  events.addEventListener("error", () => {
    if (current === epoch) element("connection").textContent = "Disconnected · reconnecting; status may be out of date";
  });
}
element("refresh").addEventListener("click", connect);
window.addEventListener("pagehide", () => { if (events) events.close(); });
window.addEventListener("pageshow", connect);
