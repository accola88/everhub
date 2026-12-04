// REST access for the modern UI. Uses only the existing OpenLinkHub API plus the small
// /api/ui/* helpers (src/server/modernui*.go). Every response: {code, status, message, data|device|devices}.

// product names as the drivers give them, with their typos corrected for the display (the driver files stay as upstream ships them)
const PRODUCT_FIX = { 'SABRE V3 PEO': 'SABRE V3 PRO' };
export const productName = (name) => PRODUCT_FIX[name] || name;

async function request(method, url, body) {
  const res = await fetch(url, {
    method,
    cache: 'no-store',
    credentials: 'same-origin',
    headers: body !== undefined ? { 'Content-Type': 'application/json' } : undefined,
    body: body !== undefined ? JSON.stringify(body) : undefined
  });
  if (res.redirected && res.url.includes('/login')) { window.location.href = '/login'; throw new Error('login'); }
  if (!res.ok) throw new Error(`${res.status} ${res.statusText}`);
  return res.json();
}

export const get = (url) => request('GET', url);
export const post = (url, body) => request('POST', url, body);
export const put = (url, body) => request('PUT', url, body);
export const del = (url, body) => request('DELETE', url, body);
// a few classic endpoints read form fields (r.ParseForm), e.g. PUT /api/temperatures/update
export async function putForm(url, fields) {
  const res = await fetch(url, { method: 'PUT', cache: 'no-store', credentials: 'same-origin',
    headers: { 'Content-Type': 'application/x-www-form-urlencoded' }, body: new URLSearchParams(fields) });
  if (!res.ok) throw new Error(`${res.status} ${res.statusText}`);
  return res.json();
}

const enc = encodeURIComponent;

export const api = {
  // devices
  batteryStats: () => get('/api/batteryStats').then((r) => r.data || {}),
  uiDevices: () => get('/api/ui/devices').then((r) => (r.data || []).map((d) => ({ ...d, product: productName(d.product) }))),
  device: (serial) => get(`/api/devices/${enc(serial)}`).then((r) => r.device),
  // system
  dashboard: () => get('/api/dashboard').then((r) => r.dashboard),
  language: () => get('/api/language').then((r) => r.data),
  systemInfo: () => get('/api/systemInfo').then((r) => r.data),
  cpuTemp: () => get('/api/cpuTemp/clean').then((r) => r.data),
  gpuTemp: () => get('/api/gpuTemp/clean').then((r) => r.data),
  temperatureReading: (kind) => get(`/api/${kind}Temp/clean?limits=1`),
  cpuLoad: () => get('/api/cpuLoad').then((r) => r.data),
  gpuLoad: () => get('/api/gpuLoad').then((r) => r.data),
  storageTemps: () => get('/api/storageTemp').then((r) => r.data),
  // profiles / options
  speedProfiles: () => get('/api/temperatures/').then((r) => r.data || {}),
  rgbProfiles: (serial) => get(`/api/color/${enc(serial)}`).then((r) => (r.status === 1 ? r.data : {}) || {}),
  // ui helpers
  uiLayout: () => get('/api/ui/layout').then((r) => r.data || {}),
  setUiLayout: (key, value) => post('/api/ui/layout/update', { key, value }),
  // actions (all return {status, message})
  setSpeed: (deviceId, channelId, profile, channelIds) => post('/api/speed', { deviceId, channelId, profile, channelIds }),
  setColor: (deviceId, channelId, profile, channelIds) => post('/api/color', { deviceId, channelId, profile, channelIds }),
  putColorProfile: (body) => put('/api/color/change', body),
  setBrightness: (deviceId, brightness) => post('/api/brightness/gradual', { deviceId, brightness }),
  setLabel: (deviceId, channelId, label, deviceType = 0) => post('/api/label', { deviceId, channelId, label, deviceType }),
  getLedData: (deviceId, channelId, subDeviceId = 0) => post('/api/color/getLedData', { deviceId, channelId, subDeviceId }).then((r) => r.data || {}),
  setLedData: (deviceId, channelId, colorZones, subDeviceId = 0) => post('/api/color/setLedData', { deviceId, channelId, subDeviceId, colorZones, save: true }),
  keyboardColor: (deviceId, keyId, keyOption, keys, color) => post('/api/keyboard/color', { deviceId, keyId, keyOption, keys, color }),
  userProfileChange: (deviceId, userProfileName) => post('/api/userProfile/change', { deviceId, userProfileName }),
  userProfileSave: (deviceId, userProfileName) => put('/api/userProfile', { deviceId, userProfileName }),
  userProfileDelete: (deviceId, userProfileName) => del('/api/userProfile/delete', { deviceId, userProfileName })
};

// "#rrggbb" <-> {red, green, blue}
export const hexToRgb = (h) => ({ red: parseInt(h.slice(1, 3), 16), green: parseInt(h.slice(3, 5), 16), blue: parseInt(h.slice(5, 7), 16) });
export const rgbToHex = (c) => (c ? '#' + [c.red, c.green, c.blue].map((v) => Math.max(0, Math.min(255, v | 0)).toString(16).padStart(2, '0')).join('') : '#000000');
