/**
 * Localization key parity check: every locale must define every key listed in I18N_KEYS.
 */
import { describe, expect, it } from "vitest";
import { I18N_KEYS, LOCALES, missingI18nKeys } from "./index.ts";

describe("i18n", () => {
  it(`defines all ${I18N_KEYS.length} keys in every locale`, () => {
    const missing = missingI18nKeys();
    const detail = missing.map((m) => `  ${m.locale}: ${m.keys.join(", ")}`).join("\n");
    expect(detail).toBe("");
    expect(LOCALES.length).toBeGreaterThanOrEqual(5);
  });
});
