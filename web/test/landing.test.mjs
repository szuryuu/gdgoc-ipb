import assert from "node:assert/strict";
import { readFileSync, statSync } from "node:fs";
import test from "node:test";

const read = (path) => readFileSync(new URL(`../${path}`, import.meta.url), "utf8");

test("nama produk web dan Go sama", () => {
  const webName = read("js/brand.js").match(/PRODUCT_NAME\s*=\s*['"]([^'"]+)['"]/)?.[1];
  const goName = read("../internal/brand/brand.go").match(/const ProductName = "([^"]+)"/)?.[1];
  assert.ok(webName);
  assert.ok(goName);
  assert.equal(webName, goName);
});

test("landing tidak memakai klaim otomatis atau nama produk literal", () => {
  const landing = read("js/views/landing.js");
  assert.doesNotMatch(landing, /otomatis/i);
  assert.doesNotMatch(landing, /SaksiRetur/);
});

test("CSS landing memakai token warna", () => {
  assert.doesNotMatch(read("css/landing.css"), /#[0-9a-f]{3,8}\b/i);
});

test("ilustrasi hero ada dan ukurannya dibatasi", () => {
  const size = statSync(new URL("../assets/landing/hero.webp", import.meta.url)).size;
  assert.ok(size > 0);
  assert.ok(size <= 150 * 1024, `hero.webp terlalu besar: ${size} bytes`);
});
