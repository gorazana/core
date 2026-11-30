"use strict";

const assert = require("node:assert/strict");
const fs = require("node:fs");
const { decodeRegisteredField, isPhoneField } = require("./build/decoder.js");
const { renderedValue } = require("./build/narrowing.js");

// A generated fallback must not quietly reintroduce untyped option objects.
for (const path of ["ts/generated/phone.ts", "ts/generated/wire.ts"]) {
  const source = fs.readFileSync(path, "utf8").replace(/\/\*[\s\S]*?\*\//g, "").replace(/\/\/[^\n]*/g, "");
  assert.equal(/\bany\b/.test(source), false, `${path} contains an any escape`);
}

const original = JSON.parse(fs.readFileSync("proof.json", "utf8"));
const phone = decodeRegisteredField(original.phone);
const text = decodeRegisteredField(original.text);
assert.equal(isPhoneField(phone), true);
assert.equal(isPhoneField(text), false);
assert.equal(renderedValue(phone), "CM");
assert.equal(renderedValue(text), "plain");
assert.deepEqual(phone, original.phone);
assert.deepEqual(text, original.text);
assert.deepEqual(original.schema.ref, original.response.schemaRef);

// Resolve actual draft models and record keys as a renderer would, without
// inventing a second JSON contract or assuming an id/key field name.
const rowModel = original.schema.page.list.rows;
const rowSlot = original.schema.modelSlots.find(entry => entry.model === rowModel);
assert.equal(rowSlot.cardinality, "many");
const rows = original.response.data[rowSlot.slot];
assert.ok(Array.isArray(rows));
for (const column of original.schema.page.list.columns) {
  assert.equal(column.value.model, rowModel);
  for (const row of rows) assert.ok(Object.hasOwn(row, column.value.property));
}
const keyBinding = original.schema.page.recordKey;
assert.equal(keyBinding.model, rowModel);
const keys = new Set(rows.map(row => row[keyBinding.property]));
for (const control of original.response.controls.records) assert.ok(keys.has(control.key));

const mutations = [
  value => { value.type.id = "module.unregistered"; },
  value => { value.type.version = 2; },
  value => { value.options.phone.defaultRegion = 42; },
  value => { value.options.phone.defaultRegion = "cm"; },
  value => { value.options.phone.className = "text-red-600"; },
  value => { value.options.phone.style = { color: "red" }; },
  value => { value.options.text = { purpose: "plain" }; },
  value => { value.options = { text: { purpose: "plain" } }; },
  value => { value.html = "<b>untrusted</b>"; },
  value => { value.input.expression = "data.rows[0]"; },
  value => { delete value.label; },
];
for (const mutate of mutations) {
  const malformed = structuredClone(original.phone);
  mutate(malformed);
  assert.throws(() => decodeRegisteredField(malformed));
}

fs.writeFileSync("proof.roundtrip.json", JSON.stringify({ ...original, phone, text }, null, 2) + "\n");
console.log(`TypeScript narrowing/runtime proof passed; ${mutations.length} malformed plugin cases rejected`);
