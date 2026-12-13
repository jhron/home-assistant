import { describe, expect, it, vi } from "vitest";
import { HruService } from "../../src/features/hru/hru.service.js";
import type { HruRepository } from "../../src/features/hru/hru.repository.js";
import type { SettingsRepository } from "../../src/features/settings/settings.repository.js";
import type { HruSettings } from "../../src/types/index.js";
import type { Logger } from "pino";

const noopLogger = {
  info: () => {},
  warn: () => {},
  error: () => {},
  debug: () => {},
} as unknown as Logger;

const settings: HruSettings = {
  unit: "viessmann-hri-vr",
  host: "192.0.2.1",
  port: 502,
  unitId: 1,
};

function createService() {
  const executeScript = vi.fn(async () => ({}));
  const settingsRepo = { getHruSettings: () => settings } as unknown as SettingsRepository;
  const service = new HruService(
    { executeScript } as unknown as HruRepository,
    settingsRepo,
    noopLogger,
  );
  return { service, executeScript };
}

function writtenVariables(executeScript: ReturnType<typeof vi.fn>): Record<string, number> {
  expect(executeScript).toHaveBeenCalledOnce();
  return executeScript.mock.calls[0][2] as Record<string, number>;
}

describe("Viessmann HRI/VR write defaults", () => {
  it("fills variables missing from the payload instead of writing 0 to the unit", async () => {
    const { service, executeScript } = createService();

    await service.writeValues({ power: 200 });

    expect(writtenVariables(executeScript)).toEqual({
      $power: 200,
      $extractFlow: 110,
      $renewal: 0,
      $automaticMode: 0,
      $humidityTarget: 60,
    });
  });

  it("keeps power, extract flow and humidity target within the unit's range when only a flag is set", async () => {
    const { service, executeScript } = createService();

    await service.writeValues({ renewal: true });

    expect(writtenVariables(executeScript)).toEqual({
      $power: 150,
      $extractFlow: 110,
      $renewal: 1,
      $automaticMode: 0,
      $humidityTarget: 60,
    });
  });
});
