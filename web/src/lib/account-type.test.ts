import { describe, expect, it } from "vitest";
import { isExCustomer, isStrategicAccount } from "./account-type";

describe("isExCustomer", () => {
  it.each([
    ["Ex-Customer", true],
    ["ex-customer", true],
    ["EX-CUSTOMER", true],
    ["Customer", false],
    ["Prospect", false],
    ["", false],
    [null, false],
    [undefined, false],
  ])("isExCustomer(%p) === %p", (input, expected) => {
    expect(isExCustomer(input)).toBe(expected);
  });
});

describe("isStrategicAccount", () => {
  it.each<[Record<string, unknown> | null | undefined, boolean]>([
    [{ g_t_m__strategic__account: true }, true],
    [{ g_t_m__strategic__account: "true" }, true],
    [{ g_t_m__strategic__account: "TRUE" }, true],
    [{ g_t_m__strategic__account: false }, false],
    [{ g_t_m__strategic__account: "false" }, false],
    [{ g_t_m__strategic__account: null }, false],
    [{ other_field: true }, false],
    [{}, false],
    [null, false],
    [undefined, false],
  ])("isStrategicAccount(%p) === %p", (input, expected) => {
    expect(isStrategicAccount(input)).toBe(expected);
  });
});
