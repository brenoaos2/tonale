"use strict";
// Regra: todo texto vindo do servidor entra na página só via textContent.
(function () {
  const $ = (id) => document.getElementById(id);
  const gb = (b) => (b / 1073741824).toFixed(1).replace(".", ",") + " GB";
  const num = (v, d) => v.toFixed(d).replace(".", ",");
  const history = [];

  function el(tag, text, cls) {
    const e = document.createElement(tag);
    if (text !== undefined) e.textContent = text;
    if (cls) e.className = cls;
    return e;
  }

  function status(msg, isErr) {
    $("status").textContent = msg;
    $("status").className = isErr ? "err" : "";
  }

  // Amarelo a partir de 80%, vermelho a partir de 92%.
  function level(f) {
    if (f >= 0.92) return "bad";
    return f >= 0.8 ? "warn" : "";
  }

  function card(title, alert, ...children) {
    const s = el("section", undefined, "card " + (alert || ""));
    s.append(el("h2", title), ...children);
    return s;
  }

  function row(name, value) {
    const r = el("div", undefined, "row");
    r.append(el("span", name), el("span", value || ""));
    return r;
  }

  function bar(f) {
    const b = el("div", undefined, "bar");
    const i = el("i");
    i.style.width = Math.min(100, f * 100) + "%";
    b.appendChild(i);
    return b;
  }

  function bars(values) {
    const box = el("div", undefined, "cores");
    for (const v of values) {
      const i = el("i");
      i.style.height = Math.max(4, Math.min(100, v)) + "%";
      box.appendChild(i);
    }
    return box;
  }

  function percentCard(title, pct, extra) {
    const f = pct / 100;
    return card(title, level(f), el("div", num(pct, 0) + "%", "big"), bar(f), row(extra || ""));
  }

  function ramCard(ram) {
    const f = ram.totalB ? ram.usedB / ram.totalB : 0;
    return card("Memória RAM", level(f), el("div", gb(ram.usedB), "big"), bar(f), row("de " + gb(ram.totalB)));
  }

  function proc(p) {
    return p.count > 1 ? p.name + " (" + p.count + ")" : p.name;
  }

  function topCard(top) {
    const rows = top.map((p) => row(proc(p), num(p.cpu, 0) + "% · " + gb(p.mem)));
    return card("Processos mais pesados", "", ...rows);
  }

  function wslCard(w) {
    if (w.state === "stopped") return card("WSL", "", row("Parado"));
    if (w.state !== "running") return card("WSL", "bad", row("Travado: não responde"));
    const mem = w.memTotal ? w.memUsed / w.memTotal : 0;
    const swap = w.swapTotal ? w.swapUsed / w.swapTotal : 0;
    return card("WSL", level(Math.max(mem, swap)),
      row("Memória", gb(w.memUsed || 0) + " / " + gb(w.memTotal || 0)),
      row("Swap", gb(w.swapUsed || 0) + " / " + gb(w.swapTotal || 0)),
      row("Disco livre", gb(w.diskFree || 0)),
      ...(w.top || []).map((p) => row("· " + proc(p), gb(p.mem))));
  }

  function powerCard(p) {
    const rows = [row(p.ac ? "Na tomada" : "Na bateria")];
    if (p.battery !== undefined) rows.push(row("Bateria", p.battery + "%"));
    if (p.watts !== undefined) rows.push(row(p.watts < 0 ? "Consumo" : "Carregando", num(Math.abs(p.watts), 1) + " W"));
    return card("Energia", p.ac ? "" : "warn", ...rows);
  }

  function ioCard(title, down, up) {
    return card(title, "", row("↓", num(down / 1e6, 1) + " MB/s"), row("↑", num(up / 1e6, 1) + " MB/s"));
  }

  function temp(v) {
    return v === null || v === undefined ? "—" : num(v, 0) + " °C";
  }

  function cards(m) {
    history.push(m.cpu.usage);
    if (history.length > 60) history.shift();
    const list = [percentCard("CPU", m.cpu.usage)];
    if (m.gpu) list.push(percentCard("GPU", m.gpu.usage, "VRAM " + gb(m.gpu.vramUsedB)));
    list.push(ramCard(m.ram),
      card("Temperatura", "", row("CPU", temp(m.cpu.tempC)), row("GPU", temp(m.gpu && m.gpu.tempC))),
      card("CPU · último minuto", "", bars(history)),
      card("Núcleos", "", bars(m.cpu.perCore)));
    if (m.top) list.push(topCard(m.top));
    if (m.wsl) list.push(wslCard(m.wsl));
    list.push(ioCard("Disco", m.disk.readBps, m.disk.writeBps), ioCard("Rede", m.net.rxBps, m.net.txBps));
    if (m.power) list.push(powerCard(m.power));
    return list;
  }

  let source = null;

  function openStream() {
    source = new EventSource("/api/metrics");
    source.onmessage = (e) => {
      status("");
      $("cards").replaceChildren(...cards(JSON.parse(e.data)));
    };
    source.onerror = () => status("Sem resposta do servidor. Abra com o ícone da bandeja ou painel-pc open.", true);
  }

  function closeStream() {
    if (source) source.close();
    source = null;
  }

  async function api(path, body) {
    const opt = { credentials: "same-origin" };
    if (body) Object.assign(opt, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
    const r = await fetch(path, opt);
    const data = await r.json().catch(() => ({}));
    if (r.status === 401) throw new Error("Sessão ausente: abra com o ícone da bandeja ou painel-pc open.");
    if (!r.ok) throw new Error(data.error || "erro " + r.status);
    return data;
  }

  async function press(k) {
    if (k.kind === "power" && !window.confirm("Executar \"" + k.label + "\"? O que não estiver salvo pode se perder.")) return;
    const r = await api("/api/deck/run", { id: k.id });
    status(r.ok ? k.label + ": feito" : k.label + ": " + (r.msg || r.code), !r.ok);
  }

  const kinds = {
    app: "Aplicativo", url: "Endereço", hotkey: "Atalho", volume: "Volume", mute: "Volume",
    media: "Mídia", appvolume: "Volume do app", mic: "Microfone", micmute: "Microfone",
    a11y: "Acessibilidade", power: "Energia", exec: "Comando",
  };

  function key(k) {
    const b = el("button");
    b.type = "button";
    b.append(el("small", kinds[k.kind] || k.kind), document.createTextNode(k.label));
    b.addEventListener("click", () => press(k).catch((e) => status(e.message, true)));
    return b;
  }

  async function loadDeck() {
    const list = await api("/api/deck");
    const keys = list.map(key);
    if (!keys.length) keys.push(el("p", "Nenhum botão ainda. Crie os botões no celular; os aprovados aparecem aqui."));
    $("keys").replaceChildren(...keys);
  }

  function show() {
    const deck = location.hash === "#deck";
    $("cards").hidden = deck;
    $("keys").hidden = !deck;
    $("tab-panel").setAttribute("aria-current", deck ? "false" : "page");
    $("tab-deck").setAttribute("aria-current", deck ? "page" : "false");
    status("");
    closeStream();
    if (deck) loadDeck().catch((e) => status(e.message, true));
    else openStream();
  }

  window.addEventListener("hashchange", show);
  show();
})();
