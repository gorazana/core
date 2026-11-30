import type * as Wire from "./generated/wire";

export type RegisteredField = Wire.PhoneField | Wire.TextField;

type JSONObject = Record<string, unknown>;

function object(value: unknown, label: string): JSONObject {
  if (value === null || typeof value !== "object" || Array.isArray(value) || Object.getPrototypeOf(value) !== Object.prototype) {
    throw new Error(`${label}: expected a plain JSON object`);
  }
  return value as JSONObject;
}

function exact(value: JSONObject, required: readonly string[], optional: readonly string[] = []): void {
  const allowed = new Set([...required, ...optional]);
  for (const key of Object.keys(value)) if (!allowed.has(key)) throw new Error(`unknown key: ${key}`);
  for (const key of required) if (!Object.prototype.hasOwnProperty.call(value, key)) throw new Error(`missing key: ${key}`);
}

function string(value: unknown, label: string): string {
  if (typeof value !== "string") throw new Error(`${label}: expected string`);
  return value;
}

function common(value: unknown) {
  const raw = object(value, "field");
  exact(raw, ["id", "type", "label", "input", "required", "options"]);
  const type = object(raw.type, "type"); exact(type, ["id", "version"]);
  const label = object(raw.label, "label"); exact(label, ["key"]);
  const input = object(raw.input, "input"); exact(input, ["model", "property"]);
  if (typeof raw.required !== "boolean") throw new Error("required: expected boolean");
  return {
    raw, type,
    id: string(raw.id, "id"),
    label: { key: string(label.key, "label.key") },
    input: { model: string(input.model, "input.model"), property: string(input.property, "input.property") },
    required: raw.required,
  };
}

export function decodePhoneField(value: unknown): Wire.PhoneField {
  const base = common(value);
  if (base.type.id !== "kit.regional.phone" || base.type.version !== 1) throw new Error("unknown phone type/version");
  const options = object(base.raw.options, "options"); exact(options, ["phone"]);
  const phone = object(options.phone, "phone"); exact(phone, ["defaultRegion"]);
  const defaultRegion = string(phone.defaultRegion, "defaultRegion");
  if (!/^[A-Z]{2}$/.test(defaultRegion)) throw new Error("invalid defaultRegion");
  // Construct only declared properties. No unchecked assertion or any-valued
  // option object crosses the runtime decoder boundary.
  return {
    id: base.id, type: { id: "kit.regional.phone", version: 1 },
    label: base.label, input: base.input, required: base.required,
    options: { phone: { defaultRegion } },
  };
}

export function decodeTextField(value: unknown): Wire.TextField {
  const base = common(value);
  if (base.type.id !== "kit.field.text" || base.type.version !== 1) throw new Error("unknown text type/version");
  const options = object(base.raw.options, "options"); exact(options, ["text"]);
  const text = object(options.text, "text"); exact(text, ["purpose"], ["maxLength"]);
  if (text.purpose !== "plain" && text.purpose !== "email" && text.purpose !== "recovery_code") throw new Error("invalid text purpose");
  const typed: Wire.TextField["options"]["text"] = { purpose: text.purpose };
  if (Object.prototype.hasOwnProperty.call(text, "maxLength")) {
    if (typeof text.maxLength !== "number" || !Number.isInteger(text.maxLength) || text.maxLength < 0 || text.maxLength > 0xffffffff) throw new Error("invalid maxLength");
    typed.maxLength = text.maxLength;
  }
  return {
    id: base.id, type: { id: "kit.field.text", version: 1 },
    label: base.label, input: base.input, required: base.required, options: { text: typed },
  };
}

export function decodeRegisteredField(value: unknown): RegisteredField {
  const raw = object(value, "field");
  const type = object(raw.type, "type");
  if (type.id === "kit.regional.phone") return decodePhoneField(value);
  if (type.id === "kit.field.text") return decodeTextField(value);
  throw new Error("unregistered field type");
}

export function isPhoneField(value: RegisteredField): value is Wire.PhoneField {
  return value.type.id === "kit.regional.phone";
}
