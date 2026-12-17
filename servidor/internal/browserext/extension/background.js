// Fala só com o Tonale neste computador (config.json é gravado por ele).
let socket = null;

// Endereço comparável: sem esquema, "www.", "#..." e barra final.
function normalize(url) {
  try {
    const u = new URL(url);
    const host = u.host.replace(/^www\./, "");
    return host + u.pathname.replace(/\/+$/, "") + u.search;
  } catch {
    return "";
  }
}

// A aba serve se o endereço dela começa com o do botão, em limite de trecho.
function matches(tabUrl, wanted) {
  const tab = normalize(tabUrl);
  const want = normalize(wanted);
  if (!want || !tab.startsWith(want)) return false;
  return tab.length === want.length || "/?&".includes(tab[want.length]);
}

async function focusTab(wanted) {
  const tabs = (await chrome.tabs.query({})).filter((t) => matches(t.url || "", wanted));
  if (!tabs.length) return { ok: false };
  tabs.sort((a, b) => (b.lastAccessed || 0) - (a.lastAccessed || 0));
  const tab = tabs[0];
  await chrome.tabs.update(tab.id, { active: true });
  const win = await chrome.windows.get(tab.windowId);
  const patch = { focused: true };
  if (win.state === "minimized") patch.state = "normal";
  await chrome.windows.update(tab.windowId, patch);
  return { ok: true, title: tab.title || "" };
}

async function connect() {
  if (socket && socket.readyState <= WebSocket.OPEN) return;
  const config = await (await fetch(chrome.runtime.getURL("config.json"))).json();
  const ws = new WebSocket(config.url);
  socket = ws;
  ws.onopen = () => ws.send(JSON.stringify({ token: config.token }));
  ws.onmessage = async (event) => {
    const msg = JSON.parse(event.data);
    if (!msg.url) return; // só mantém o service worker acordado
    const result = await focusTab(msg.url).catch(() => ({ ok: false }));
    ws.send(JSON.stringify({ id: msg.id, ...result }));
  };
}

// O Chrome encerra o service worker parado; o alarme reconecta.
chrome.alarms.create("tonale", { periodInMinutes: 0.5 });
chrome.alarms.onAlarm.addListener(() => connect().catch(() => {}));
chrome.runtime.onStartup.addListener(() => connect().catch(() => {}));
chrome.runtime.onInstalled.addListener(() => connect().catch(() => {}));
connect().catch(() => {});
