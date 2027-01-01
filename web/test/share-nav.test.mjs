import assert from "node:assert/strict";
import { existsSync, readFileSync, statSync } from "node:fs";
import test from "node:test";

const read = (p) => readFileSync(new URL(`../${p}`, import.meta.url), "utf8");

test("pratinjau link memakai alamat lengkap dan gambarnya ada", () => {
  const html = read("index.html");
  const image = html.match(/property="og:image" content="https:\/\/[^/"]+\/([^"]+)"/);
  assert.ok(image, "og:image harus berupa alamat https lengkap");
  const file = new URL(`../${image[1]}`, import.meta.url);
  assert.ok(existsSync(file));
  assert.ok(statSync(file).size < 300 * 1024, "WhatsApp bisa mengabaikan gambar besar");
  assert.match(html, /property="og:title" content="[^"]+"/);
  assert.match(html, /property="og:description" content="[^"]+"/);
});

test("navigasi bawah HP punya ikon untuk ketiga menu", () => {
  assert.equal(read("js/header.js").match(/class="nav-ic"/g)?.length, 3);
});
