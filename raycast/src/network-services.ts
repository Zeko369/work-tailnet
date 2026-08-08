import { execFile as execFileCallback } from "node:child_process";
import { constants } from "node:fs";
import { access, readFile } from "node:fs/promises";
import { homedir } from "node:os";
import { join } from "node:path";
import { promisify } from "node:util";

const execFile = promisify(execFileCallback);

export const PAC_URL = "http://127.0.0.1:1057/proxy.pac";
export const CLI_PATH = join(homedir(), ".local/bin/tswork-pac");
export const CONFIG_PATH = join(homedir(), ".config/work-tailnet/config.json");
export const README_URL = "https://github.com/Zeko369/work-tailnet#readme";

const NETWORKSETUP = "/usr/sbin/networksetup";
const ROUTE = "/sbin/route";
const BACKUP_PATH = join(homedir(), ".config/tailscale-work/macos-proxy-backup.tsv");

export type PacCommand = "enable" | "restore" | "disable" | "restore-all";

export interface WorkSite {
  title: string;
  url: string;
}

export interface NetworkService {
  name: string;
  device?: string;
  serviceDisabled: boolean;
  active: boolean;
  personalTailscale: boolean;
  proxyEnabled: boolean;
  proxyUrl?: string;
  workPacEnabled: boolean;
  otherPacEnabled: boolean;
  hasSavedState: boolean;
}

interface CommandError extends Error {
  stderr?: string;
  stdout?: string;
}

export async function getWorkSites(): Promise<WorkSite[]> {
  const raw = JSON.parse(await readFile(CONFIG_PATH, "utf8")) as { sites?: unknown };
  if (!Array.isArray(raw.sites)) return [];

  return raw.sites.filter((site): site is WorkSite => {
    if (!site || typeof site !== "object") return false;
    const candidate = site as Record<string, unknown>;
    return typeof candidate.title === "string" && typeof candidate.url === "string";
  });
}

async function run(file: string, args: string[]): Promise<string> {
  const { stdout } = await execFile(file, args, { encoding: "utf8", maxBuffer: 1024 * 1024 });
  return stdout;
}

function parseDeviceMap(output: string): Map<string, string | undefined> {
  const devices = new Map<string, string | undefined>();
  let currentService: string | undefined;

  for (const line of output.split(/\r?\n/)) {
    const serviceMatch = line.match(/^\(\d+\)\s+(.+)$/);
    if (serviceMatch) {
      currentService = serviceMatch[1];
      continue;
    }
    if (!currentService) continue;
    const deviceMatch = line.match(/Device:\s*([^)]*)\)/);
    if (deviceMatch) {
      devices.set(currentService, deviceMatch[1].trim() || undefined);
      currentService = undefined;
    }
  }
  return devices;
}

async function getDefaultDevice(): Promise<string | undefined> {
  try {
    const output = await run(ROUTE, ["-n", "get", "default"]);
    return output.match(/^\s*interface:\s*(\S+)/m)?.[1];
  } catch {
    return undefined;
  }
}

async function getSavedServices(): Promise<Set<string>> {
  try {
    const backup = await readFile(BACKUP_PATH, "utf8");
    return new Set(
      backup
        .split(/\r?\n/)
        .filter(Boolean)
        .map((line) => line.split("\t", 1)[0]),
    );
  } catch {
    return new Set();
  }
}

async function getProxyState(service: string): Promise<Pick<NetworkService, "proxyEnabled" | "proxyUrl">> {
  const output = await run(NETWORKSETUP, ["-getautoproxyurl", service]);
  const proxyUrl = output.match(/^URL:\s*(.*)$/m)?.[1];
  const enabled = output.match(/^Enabled:\s*(.*)$/m)?.[1] === "Yes";
  return { proxyEnabled: enabled, proxyUrl: proxyUrl === "(null)" ? undefined : proxyUrl };
}

export async function getNetworkServices(): Promise<NetworkService[]> {
  const [servicesOutput, orderOutput, defaultDevice, savedServices] = await Promise.all([
    run(NETWORKSETUP, ["-listallnetworkservices"]),
    run(NETWORKSETUP, ["-listnetworkserviceorder"]),
    getDefaultDevice(),
    getSavedServices(),
  ]);

  const devices = parseDeviceMap(orderOutput);
  const serviceRows = servicesOutput
    .split(/\r?\n/)
    .slice(1)
    .filter(Boolean)
    .map((line) => ({ name: line.replace(/^\*/, ""), serviceDisabled: line.startsWith("*") }));

  const services = await Promise.all(
    serviceRows.map(async ({ name, serviceDisabled }): Promise<NetworkService> => {
      const device = devices.get(name);
      const { proxyEnabled, proxyUrl } = await getProxyState(name);
      return {
        name,
        device,
        serviceDisabled,
        active: Boolean(device && device === defaultDevice),
        personalTailscale: name === "Tailscale",
        proxyEnabled,
        proxyUrl,
        workPacEnabled: proxyEnabled && proxyUrl === PAC_URL,
        otherPacEnabled: proxyEnabled && Boolean(proxyUrl && proxyUrl !== PAC_URL),
        hasSavedState: savedServices.has(name),
      };
    }),
  );

  return services;
}

export async function runPacCommand(command: PacCommand, service?: string): Promise<string> {
  await access(CLI_PATH, constants.X_OK);
  const args = service ? [command, service] : [command];
  return run(CLI_PATH, args);
}

export function errorMessage(error: unknown): string {
  const commandError = error as CommandError;
  return commandError.stderr?.trim() || commandError.stdout?.trim() || commandError.message || String(error);
}
