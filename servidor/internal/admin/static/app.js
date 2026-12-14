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
    return async function () {
      try { await fn(); } catch (e) { handleError(e, true); }
    };
  }

  // Polling: falha só vira status transitório e nunca apaga avisos.
  async function poll() {
    try {
      await loadApprovals();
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

  async function loadDevices() {
    const list = await api("GET", "/api/devices");
    const ul = $("devices");
    ul.replaceChildren();
    for (const d of list) {
      if (d.revoked) continue;
      const li = el("li");
      li.appendChild(el("span", d.name + " (pareado em " + new Date(d.createdAt).toLocaleString("pt-BR") + ")", "info"));
      li.appendChild(button("Revogar", "danger", guard(async () => {
        if (!window.confirm("Revogar " + d.name + "?")) return;
        await api("DELETE", "/api/devices/" + encodeURIComponent(d.id));
        await loadDevices();
      })));
      ul.appendChild(li);
    }
    if (!ul.firstChild) ul.appendChild(el("li", "Nenhum aparelho pareado."));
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
    $("pending").classList.toggle("attention", d.pending.length > 0);
    for (const a of d.pending) {
      const li = el("li");
      li.appendChild(el("span", approvalText(a), "info"));
      li.appendChild(decideButton(a, "approve", "Aprovar", "ok"));
      li.appendChild(decideButton(a, "reject", "Rejeitar", "danger"));
      ul.appendChild(li);
    }
    if (!ul.firstChild) ul.appendChild(el("li", "Nada pendente."));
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

  async function init() {
    $("newqr").addEventListener("click", guard(loadQR));
    $("apk").addEventListener("click", guard(startAPK));
    $("free").addEventListener("change", guard(toggleFree));
    $("iface").addEventListener("change", guard(async () => {
      await api("POST", "/api/interface", { ip: $("iface").value });
      await loadQR();
    }));
    await loadInterfaces();
    await Promise.all([loadQR(), loadDevices(), loadApprovals()]);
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
