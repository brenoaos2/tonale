"use strict";
// Regra: todo texto vindo do servidor entra na página só via textContent/value/src.
(function () {
  const $ = (id) => document.getElementById(id);

  function status(msg, isErr) {
    const el = $("status");
    el.textContent = msg || "";
    el.className = isErr ? "err" : "";
  }

  async function api(method, path, body) {
    const opt = { method: method, credentials: "same-origin" };
    if (method !== "GET") {
      opt.headers = { "Content-Type": "application/json" };
      opt.body = JSON.stringify(body || {});
    }
    const r = await fetch(path, opt);
    const data = await r.json().catch(() => ({}));
    if (!r.ok) {
      const e = new Error(data.error || "erro " + r.status);
      e.status = r.status;
      throw e;
    }
    return data;
  }

  function el(tag, text, cls) {
    const e = document.createElement(tag);
    if (text !== undefined) e.textContent = text;
    if (cls) e.className = cls;
    return e;
  }

  function button(label, cls, onClick) {
    const b = el("button", label, cls);
    b.type = "button";
    b.addEventListener("click", onClick);
    return b;
  }

  let pollTimer = null;

  function toLogin() {
    if (pollTimer) { clearInterval(pollTimer); pollTimer = null; }
    $("app").hidden = true;
    $("login").hidden = false;
  }

  // Erros de ações ficam na área de avisos até serem dispensados.
  function addAlert(msg) {
    const li = el("li", undefined, "err");
    li.appendChild(el("span", msg, "info"));
    li.appendChild(button("Dispensar", "", () => li.remove()));
    $("alerts").appendChild(li);
  }

  function handleError(e, persistent) {
    if (e.status === 401) { toLogin(); return; }
    if (persistent) addAlert(e.message);
    else status(e.message, true);
  }

  // Ação do usuário: falha vira aviso persistente.
  function guard(fn) {
    return async function (...args) {
      try { await fn(...args); } catch (e) { handleError(e, true); }
    };
  }

  // Polling: falha só vira status transitório e nunca apaga avisos.
  async function poll() {
    try {
      await Promise.all([loadApprovals(), loadDevices(), loadSummary()]);
      status("");
    } catch (e) { handleError(e, false); }
  }

  async function loadQR() {
    const d = await api("POST", "/api/qr");
    $("qr").src = d.png;
    $("qrinfo").textContent = "Endereço " + d.host + ":" + d.port + " (vale " + Math.round(d.expiresInSeconds / 60) + " min)";
  }

  async function loadInterfaces() {
    const d = await api("GET", "/api/interfaces");
    const sel = $("iface");
    sel.replaceChildren();
    for (const i of d.interfaces || []) {
      const o = el("option", i.ip + " - " + i.name + (i.virtual ? " (virtual/VPN)" : ""));
      o.value = i.ip;
      o.selected = i.ip === d.selected;
      sel.appendChild(o);
    }
  }

  function deviceRow(d) {
    const li = el("li");
    const info = el("span", undefined, "info");
    const when = new Date(d.createdAt).toLocaleString("pt-BR", { dateStyle: "short", timeStyle: "short" });
    const state = el("small");
    state.append(el("span", undefined, d.connected ? "dot on" : "dot"),
      " " + (d.connected ? "Conectado" : "Desconectado") + " · pareado em " + when);
    const name = d.alias || d.name;
    info.append(el("b", name), state);
    const rename = button("Renomear", "ghost", guard(async () => {
      const next = window.prompt("Nome deste celular (vazio volta ao original):", name);
      if (next === null) return;
      await api("POST", "/api/devices/" + encodeURIComponent(d.id) + "/name", { name: next });
      await loadDevices();
    }));
    li.append(el("span", undefined, "phone"), info, rename, button("Revogar", "danger", guard(async () => {
      if (!window.confirm("Revogar " + name + "?")) return;
      await api("DELETE", "/api/devices/" + encodeURIComponent(d.id));
      await loadDevices();
    })));
    return li;
  }

  async function loadDevices() {
    const list = (await api("GET", "/api/devices")).filter((d) => !d.revoked);
    for (const ul of document.querySelectorAll(".devices")) {
      const rows = list.map(deviceRow);
      if (!rows.length) rows.push(el("li", "Nenhum aparelho pareado."));
      ul.replaceChildren(...rows);
    }
    $("count").textContent = list.length || "";
    $("t-online").textContent = list.filter((d) => d.connected).length;
    $("t-buttons").textContent = list.reduce((n, d) => n + d.buttons, 0);
  }

  async function loadSummary() {
    const d = await api("GET", "/api/summary");
    $("ip").textContent = d.ip || "sem rede";
    $("t-apk").textContent = d.apk ? "Disponível" : "Sem APK";
  }

  function approvalText(a) {
    const who = (a.deviceName || a.device) + " pede: " + (a.label || a.kind + " " + a.item);
    if (a.description) return who + " - comando: " + a.description;
    const ps = Object.keys(a.params || {}).map((k) => k + "=" + a.params[k]);
    return ps.length ? who + " (" + ps.join(", ") + ")" : who;
  }

  function decideButton(a, verb, label, cls) {
    return button(label, cls, guard(async () => {
      await api("POST", "/api/approvals/" + encodeURIComponent(a.id) + "/" + verb);
      await loadApprovals();
    }));
  }

  async function loadApprovals() {
    const d = await api("GET", "/api/approvals");
    $("free").checked = !!d.allowFree;
    const ul = $("approvals");
    ul.replaceChildren();
    for (const a of d.pending) {
      const li = el("li");
      li.appendChild(el("span", approvalText(a), "info"));
      li.appendChild(decideButton(a, "approve", "Aprovar", "ok"));
      li.appendChild(decideButton(a, "reject", "Rejeitar", "danger"));
      ul.appendChild(li);
    }
  }

  async function toggleFree() {
    const box = $("free");
    const want = box.checked;
    let confirmed = false;
    if (want) {
      confirmed = window.confirm("Ligar o comando livre permite executar comandos no PC após sua aprovação. Continuar?");
      if (!confirmed) { box.checked = false; return; }
    }
    try {
      await api("POST", "/api/free-command", { enabled: want, confirm: confirmed });
    } catch (e) {
      box.checked = !want;
      throw e;
    }
  }

  async function startAPK() {
    const d = await api("POST", "/api/apk");
    $("apkinfo").textContent = "Abra no celular (mesma rede Wi-Fi): " + d.url + " - fecha após o primeiro download ou 10 min.";
    const img = $("apkqr");
    img.src = d.png;
    img.hidden = false;
  }

  const presetKinds = {
    hotkey: ["Teclas", "Ex.: ctrl+shift+esc"],
    exec: ["Comando", "Um item por linha: na primeira o programa (ex.: notepad.exe), nas seguintes os argumentos. Não use aspas."],
    url: ["Endereço", "Ex.: https://exemplo.com"],
  };

  function presetHint() {
    const [label, hint] = presetKinds[$("p-kind").value];
    $("p-label").textContent = label;
    $("p-hint").textContent = hint;
  }

  function presetRow(p) {
    const li = el("li");
    const info = el("span", undefined, "info");
    const value = p.kind === "exec" ? JSON.parse(p.value).join(" · ") : p.value;
    info.append(el("b", p.name), el("small", presetKinds[p.kind][0] + ": " + value));
    li.append(info, button("Excluir", "danger", guard(async () => {
      if (!window.confirm("Excluir " + p.name + "? Os botões criados com ele deixam de funcionar.")) return;
      await api("DELETE", "/api/presets/" + encodeURIComponent(p.id));
      await loadPresets();
    })));
    return li;
  }

  async function loadPresets() {
    const list = await api("GET", "/api/presets");
    const rows = list.map(presetRow);
    if (!rows.length) rows.push(el("li", "Nenhum atalho salvo."));
    $("presets").replaceChildren(...rows);
  }

  async function savePreset(event) {
    event.preventDefault();
    await api("POST", "/api/presets", { name: $("p-name").value, kind: $("p-kind").value, text: $("p-text").value });
    $("preset").reset();
    presetHint();
    await loadPresets();
  }

  function showExtension(e) {
    $("ext-state").textContent = e.connected ? "Ligada ao navegador." : e.installed ? "Gravada. Falta carregar no navegador." : "Não instalada.";
    $("ext-install").textContent = e.installed ? "Gravar de novo" : "Gravar no computador";
    $("ext-steps").hidden = !e.installed || e.connected > 0;
    $("ext-dir").textContent = e.dir;
  }

  async function loadExtension() {
    showExtension(await api("GET", "/api/extension"));
  }

  const views = ["inicio", "aparelhos", "parear", "atalhos", "ajustes"];

  function currentView() {
    const name = location.hash.slice(1);
    return views.includes(name) ? name : "inicio";
  }

  // O QR só é gerado ao abrir "Parear": cada novo código invalida o anterior.
  async function show() {
    const cur = currentView();
    for (const name of views) $("v-" + name).hidden = name !== cur;
    for (const a of document.querySelectorAll("aside nav a[href^='#']")) {
      a.setAttribute("aria-current", a.hash === "#" + cur ? "page" : "false");
    }
    if (cur === "atalhos") await loadPresets();
    if (cur === "ajustes") await loadExtension();
    if (cur !== "parear") return;
    await loadInterfaces();
    await loadQR();
  }

  async function init() {
    $("newqr").addEventListener("click", guard(loadQR));
    $("apk").addEventListener("click", guard(startAPK));
    $("free").addEventListener("change", guard(toggleFree));
    $("iface").addEventListener("change", guard(async () => {
      await api("POST", "/api/interface", { ip: $("iface").value });
      await loadQR();
    }));
    window.addEventListener("hashchange", guard(show));
    $("p-kind").addEventListener("change", presetHint);
    $("preset").addEventListener("submit", guard(savePreset));
    presetHint();
    $("ext-install").addEventListener("click", guard(async () => showExtension(await api("POST", "/api/extension", {}))));
    $("ext-copy").addEventListener("click", guard(() => navigator.clipboard.writeText($("ext-dir").textContent)));
    // O estado muda quando o usuário carrega a extensão no navegador.
    setInterval(() => { if (currentView() === "ajustes") loadExtension().catch(() => {}); }, 3000);
    await Promise.all([show(), loadDevices(), loadApprovals(), loadSummary()]);
    pollTimer = setInterval(poll, 3000);
  }

  // O código de uso único vem no fragmento (#c=...), que o navegador nunca envia ao servidor.
  async function loginFromHash() {
    const m = /(?:^#|&)c=([0-9a-f]+)/.exec(location.hash);
    if (!m) return false;
    history.replaceState(null, "", location.pathname);
    await api("POST", "/login", { code: m[1] });
    return true;
  }

  async function main() {
    try {
      await loginFromHash();
      await api("GET", "/api/devices");
    } catch (e) {
      $("login").hidden = false;
      return;
    }
    $("app").hidden = false;
    try { await init(); } catch (e) { handleError(e, true); }
  }
  main();
})();
