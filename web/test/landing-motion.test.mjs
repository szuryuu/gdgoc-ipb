import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { coverProgress, enterProgress, panelTop } from "../js/landing-motion.js";

const read = (path) => readFileSync(new URL(`../${path}`, import.meta.url), "utf8");

test("panel yang lebih tinggi dari layar berhenti di bagian bawahnya", () => {
  assert.equal(panelTop(900, 900), 0);
  assert.equal(panelTop(900, 600), 0);
  assert.equal(panelTop(900, 1300), -400);
});

test("kemajuan panel dibatasi 0 sampai 1", () => {
  assert.equal(enterProgress(900, 900, 900), 0);
  assert.equal(enterProgress(900, 0, 900), 1);
  assert.equal(enterProgress(900, 400, 500), 1);
  assert.equal(coverProgress(900, 1200), 0);
  assert.equal(coverProgress(900, 450), 0.5);
  assert.equal(coverProgress(900, -100), 1);
});

test("gaya efek gulir terpisah, terpasang, dan memakai token warna", () => {
  assert.match(read("index.html"), /href="\/css\/landing-motion\.css"/);
  assert.doesNotMatch(read("css/landing-motion.css"), /#[0-9a-f]{3,8}\b/i);
});
