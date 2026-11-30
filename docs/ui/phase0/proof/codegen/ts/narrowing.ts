import type * as Draft from "./generated/draft";
import type * as Phone from "./generated/phone";
import type * as Wire from "./generated/wire";
import { isPhoneField, type RegisteredField } from "./decoder";

type IsAny<T> = 0 extends (1 & T) ? true : false;
type IsNever<T> = [T] extends [never] ? true : false;
type Equal<A, B> = (<T>() => T extends A ? 1 : 2) extends (<T>() => T extends B ? 1 : 2) ? true : false;
type Expect<T extends true> = T;
type ExpectFalse<T extends false> = T;

// Failure here makes a fallback to any or never visible; the proof cannot pass
// merely because an imported type was silently weakened by the generator.
type PhoneOptionIsTyped = ExpectFalse<IsAny<Wire.PhoneField["options"]["phone"]>>;
type PhoneOptionIsPresent = ExpectFalse<IsNever<Wire.PhoneField["options"]["phone"]>>;
type RegionIsString = Expect<Equal<Phone.PhoneOptions["defaultRegion"], string>>;
// The raw generic gate is preserved separately as an expected failure. For the
// concrete adapter, retain every generated source field and substitute only D.
type SourceResponseFields = {
  [K in keyof Draft.DataResponse<never>]: K extends "data" ? Draft.MemberListData : Draft.DataResponse<never>[K]
};
type ConcreteResponseIsTyped = ExpectFalse<IsAny<Wire.MemberResponse>>;
type ConcreteResponseDataIsTyped = ExpectFalse<IsAny<Wire.MemberResponse["data"]>>;
type ConcreteResponseIsExact = Expect<Equal<Wire.MemberResponse, SourceResponseFields>>;

const good: Phone.PhoneOptions = { defaultRegion: "CM" };
// @ts-expect-error Numeric regions must not pass generated option typing.
const numericRegion: Phone.PhoneOptions = { defaultRegion: 3 };
// @ts-expect-error Style options are not part of the phone contract.
const styleOption: Phone.PhoneOptions = { defaultRegion: "CM", style: { color: "red" } };
// @ts-expect-error Unknown class options are not part of the phone contract.
const classOption: Phone.PhoneOptions = { defaultRegion: "CM", className: "text-red-600" };

export function renderedValue(field: RegisteredField): string {
  if (isPhoneField(field)) {
    const region: string = field.options.phone.defaultRegion;
    return region.toUpperCase();
  }
  return field.options.text.purpose;
}

export function rejectUnnarrowed(field: RegisteredField): void {
  // @ts-expect-error A text field has no phone option arm.
  field.options.phone.defaultRegion;
}

void good; void numericRegion; void styleOption; void classOption;
