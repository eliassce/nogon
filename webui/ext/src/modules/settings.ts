import { get, writable } from 'svelte/store';
import { fetchProfile, type Profile } from './network';

const DEFAULT_SERVER_URL = 'http://127.0.0.1:4433/';
export const DEFAULT_DEVICE_NAME = 'Browser';
export const MAX_DEVICE_ID_LENGTH = 128;
export const MAX_DEVICE_NAME_LENGTH = 128;

export type DeviceIdentity = { id: string; name: string };
type DeviceSettings = { nogonDeviceID?: string; nogonDeviceName?: string };

let pendingDeviceIdentity: Promise<DeviceIdentity> | undefined;
export const profileMessages = {
  rejected: 'Authentication required',
  unreachable: 'Server unreachable',
  unavailable: 'Could not verify the server profile',
};

type Connection = {
  histerURL?: string;
  histerToken?: string;
  histerCustomHeaders?: { name: string; value: string }[];
};
type SavedSettings = Connection & { histerProfileUserID?: number; submitPublicDocuments?: boolean };
const connectionKeys: (keyof Connection)[] = ['histerURL', 'histerToken', 'histerCustomHeaders'];

function sameConnection(a: Connection, b: Connection) {
  return (
    a.histerURL === b.histerURL &&
    a.histerToken === b.histerToken &&
    JSON.stringify(a.histerCustomHeaders) === JSON.stringify(b.histerCustomHeaders)
  );
}

function readSettings() {
  return chrome.storage.local.get<SavedSettings>([
    ...connectionKeys,
    'histerProfileUserID',
    'submitPublicDocuments',
  ]);
}

async function ensureDefaultServerURL(): Promise<string> {
  const data = await chrome.storage.local.get<Connection>('histerURL');
  if (data['histerURL']) {
    return data['histerURL'];
  }
  await chrome.storage.local.set({ histerURL: DEFAULT_SERVER_URL });
  return DEFAULT_SERVER_URL;
}

export { DEFAULT_SERVER_URL, ensureDefaultServerURL };

export async function saveConnection(
  url: string,
  token: string,
  customHeaders: { name: string; value: string }[],
) {
  const stored = await chrome.storage.local.get<Connection>('histerURL');
  const changedServer =
    (stored.histerURL || DEFAULT_SERVER_URL).replace(/\/$/, '') !== url.replace(/\/$/, '');
  await chrome.storage.local.set({
    histerURL: url,
    histerToken: token,
    histerCustomHeaders: customHeaders,
    ...(changedServer && { histerProfileUserID: 0, submitPublicDocuments: false }),
  });
}

function normalizedDeviceName(value: unknown): string {
  const name = typeof value === 'string' ? value.trim() : '';
  return name || DEFAULT_DEVICE_NAME;
}

async function readDeviceIdentity(): Promise<DeviceIdentity> {
  const stored = await chrome.storage.local.get<DeviceSettings>([
    'nogonDeviceID',
    'nogonDeviceName',
  ]);
  let id = stored.nogonDeviceID?.trim() || '';
  if (!id || Array.from(id).length > MAX_DEVICE_ID_LENGTH) {
    id = crypto.randomUUID();
    await chrome.storage.local.set({ nogonDeviceID: id });
  }
  return { id, name: normalizedDeviceName(stored.nogonDeviceName) };
}

export function getDeviceIdentity(): Promise<DeviceIdentity> {
  if (!pendingDeviceIdentity) {
    pendingDeviceIdentity = readDeviceIdentity().finally(() => {
      pendingDeviceIdentity = undefined;
    });
  }
  return pendingDeviceIdentity;
}

export async function getDeviceSubmissionFields(): Promise<Record<string, string>> {
  const identity = await getDeviceIdentity();
  return { device_id: identity.id, device: identity.name };
}

export async function saveDeviceName(value: string): Promise<string> {
  const name = normalizedDeviceName(value);
  if (Array.from(name).length > MAX_DEVICE_NAME_LENGTH) {
    throw new Error(`Device name must not exceed ${MAX_DEVICE_NAME_LENGTH} characters.`);
  }
  await chrome.storage.local.set({ nogonDeviceName: name });
  return name;
}

export function createProfileSettings() {
  const state = writable<(Profile & { submitPublicDocuments: boolean }) | null>(null);
  let latest = 0;
  let checkedConnection: Connection | undefined;
  async function check(): Promise<Profile['status'] | undefined> {
    const request = ++latest;
    state.set(null);
    const connection = await chrome.storage.local.get<Connection>(connectionKeys);
    const profile = await fetchProfile(
      connection.histerURL || DEFAULT_SERVER_URL,
      connection.histerCustomHeaders || [],
      connection.histerToken || '',
    );
    const stored = await readSettings();
    if (request !== latest) return;
    if (!sameConnection(stored, connection)) {
      return check();
    }
    let enabled = stored.submitPublicDocuments === true;
    if (profile.status === 'connected' || profile.status === 'rejected') {
      const userID = profile.status === 'connected' ? profile.userID : 0;
      const clearPreference = enabled && (userID === 0 || userID !== stored.histerProfileUserID);
      if (clearPreference) enabled = false;
      await chrome.storage.local.set({
        histerProfileUserID: userID,
        ...(clearPreference && { submitPublicDocuments: false }),
      });
    }
    if (request !== latest) return;
    checkedConnection = connection;
    state.set({ ...profile, submitPublicDocuments: enabled });
    return profile.status;
  }
  async function setPublicDocuments(enabled: boolean) {
    const profile = get(state);
    if (profile?.status !== 'connected' || !profile.userID || !checkedConnection) return;
    const request = ++latest;
    const stored = await readSettings();
    if (request !== latest) return;
    if (
      !sameConnection(stored, checkedConnection) ||
      stored.histerProfileUserID !== profile.userID
    ) {
      await check();
      return;
    }
    state.set({ ...profile, submitPublicDocuments: enabled });
    return chrome.storage.local.set({ submitPublicDocuments: enabled });
  }
  return { subscribe: state.subscribe, check, setPublicDocuments };
}
