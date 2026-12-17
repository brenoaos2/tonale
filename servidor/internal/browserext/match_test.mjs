// Confere a regra de endereço da extensão: node internal/browserext/match_test.mjs
import assert from "node:assert";
import { readFileSync } from "node:fs";

const source = readFileSync(new URL("./extension/background.js", import.meta.url), "utf8");
const block = source.slice(source.indexOf("function normalize"), source.indexOf("async function focusTab"));
const matches = new Function(block + "return matches;")();

const yes = [
  ["https://www.github.com/alguem", "github.com"],
  ["https://mail.google.com/mail/u/0/#inbox", "https://mail.google.com"],
  ["http://exemplo.com/a/b?x=1", "https://exemplo.com/a"],
  ["https://exemplo.com/", "https://exemplo.com"],
];
const no = [
  ["https://exemplo.com.br/", "https://exemplo.com"],
  ["https://exemplo.com/abc", "https://exemplo.com/a"],
  ["https://exemplo.com/?v=12", "https://exemplo.com/?v=1"],
  ["chrome://newtab/", "https://exemplo.com"],
  ["", "https://exemplo.com"],
];
for (const [tab, want] of yes) {
  const full = want.includes("://") ? want : "https://" + want;
  assert.ok(matches(tab, full), tab + " ~ " + want);
}
for (const [tab, want] of no) assert.ok(!matches(tab, want), tab + " !~ " + want);
console.log("ok");
