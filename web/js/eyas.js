// eyas frontend: navigation, key list, form submission and output rendering.
// Plain JavaScript without dependencies.
"use strict";

(() => {
  const VIEWS = ["single", "yaml", "csv", "output", "documentation", "about"];
  const ACTIVE = "lcars-periwinkle-bg";
  const INACTIVE = "lcars-indigo-bg";
  const DISABLED = "lcars-eggplant-bg";
  let hasOutput = false;

  const byId = (id) => document.getElementById(id);

  // lcars_audio.js is optional and browsers may refuse to play sounds.
  function sound(name) {
    try {
      if (window.lcarsAudio && lcarsAudio.audioType) lcarsAudio[name]();
    } catch (e) {
      /* ignore */
    }
  }

  function showMessage(text) {
    const msg = byId("message");
    msg.textContent = text;
    msg.hidden = !text;
  }

  function show(view) {
    if (!VIEWS.includes(view)) view = "about";
    if (view === "output" && !hasOutput) {
      sound("TactileInputNegativeAcknowledge");
      return;
    }
    for (const v of VIEWS) byId("view-" + v).hidden = v !== view;
    for (const a of document.querySelectorAll("#left-menu a[data-view]")) {
      const box = a.firstElementChild;
      box.classList.remove(ACTIVE, INACTIVE, DISABLED);
      if (a.dataset.view === view) box.classList.add(ACTIVE);
      else if (a.dataset.view === "output" && !hasOutput) box.classList.add(DISABLED);
      else box.classList.add(INACTIVE);
    }
    if (location.hash !== "#" + view) history.replaceState(null, "", "#" + view);
  }

  async function api(url, options) {
    let response;
    try {
      response = await fetch(url, options);
    } catch (e) {
      throw new Error("Server not reachable: " + e.message);
    }
    let body = null;
    try {
      body = await response.json();
    } catch (e) {
      /* not JSON */
    }
    if (!response.ok || !body || body.error) {
      const err = body && body.error;
      let text = err ? err.message : "Request failed: " + response.status + " " + response.statusText;
      if (err && err.error) text += ": " + err.error;
      throw new Error(text);
    }
    return body.data;
  }

  async function loadKeys() {
    try {
      const keys = await api("api/keys");
      if (!keys.length) showMessage("No PKCS7 keys found on the server.");
      for (const select of document.querySelectorAll("select.key-select")) {
        select.replaceChildren();
        keys.forEach((key, i) => select.add(new Option(key, key, i === 0, i === 0)));
      }
    } catch (e) {
      showMessage("Could not load PKCS7 keys: " + e.message);
    }
  }

  async function loadVersion() {
    try {
      const info = await api("api/version");
      byId("about-version").textContent = info.version;
    } catch (e) {
      /* keep "unknown" */
    }
  }

  function download(name, text) {
    const url = URL.createObjectURL(new Blob([text], { type: "application/yaml" }));
    const a = document.createElement("a");
    a.href = url;
    a.download = name;
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  }

  async function copy(textarea) {
    try {
      await navigator.clipboard.writeText(textarea.value);
    } catch (e) {
      // Clipboard API needs a secure context; fall back to selecting the text.
      textarea.select();
      document.execCommand("copy");
    }
    sound("TactileInputAlternateAcknowledge");
  }

  function renderOutput(data) {
    const view = byId("view-output");
    const template = byId("template-output");
    view.replaceChildren();
    for (const key of Object.keys(data).sort()) {
      const block = template.content.cloneNode(true);
      const textarea = block.querySelector("textarea");
      block.querySelector(".output-title").textContent = key;
      textarea.value = data[key];
      textarea.setAttribute("aria-label", "Output for " + key);
      block.querySelector(".output-copy").addEventListener("click", () => copy(textarea));
      block.querySelector(".output-download").addEventListener("click", () => download(key + ".eyaml", textarea.value));
      view.appendChild(block);
    }
    hasOutput = true;
  }

  async function submit(event) {
    event.preventDefault();
    const form = event.currentTarget;
    showMessage("");
    if (form.id === "form-single" && byId("single_password1").value !== byId("single_password2").value) {
      sound("TactileInputNegativeAcknowledge");
      showMessage("The passwords do not match.");
      return;
    }
    const button = form.querySelector("input[type=submit]");
    button.disabled = true;
    button.value = "Encrypting...";
    try {
      const data = await api(form.getAttribute("action"), {
        method: "POST",
        body: new URLSearchParams(new FormData(form)),
      });
      renderOutput(data);
      if (form.id === "form-single") {
        byId("single_password1").value = "";
        byId("single_password2").value = "";
      }
      show("output");
      sound("TactileInputAcknowledge");
    } catch (e) {
      sound("TactileInputNegativeAcknowledge");
      showMessage(e.message);
    } finally {
      button.disabled = false;
      button.value = "Encrypt";
    }
  }

  document.addEventListener("DOMContentLoaded", () => {
    for (const a of document.querySelectorAll("#left-menu a[data-view]")) {
      a.addEventListener("click", (event) => {
        event.preventDefault();
        show(a.dataset.view);
      });
    }
    for (const form of document.querySelectorAll("form")) form.addEventListener("submit", submit);
    show(location.hash.slice(1) || "about");
    loadKeys();
    loadVersion();
    sound("Ready");
  });
})();
