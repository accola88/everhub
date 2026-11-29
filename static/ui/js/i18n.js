// Translations for the modern UI. One JSON file per language in /static/ui/lang/.
// The language follows the OpenLinkHub dashboard setting (e.g. de_DE -> de); missing
// strings fall back to English, then to the key itself.

const SUPPORTED = ['de', 'en', 'fr', 'pt-BR', 'hr', 'ru', 'sv', 'es', 'it', 'nl', 'pl', 'tr', 'cs', 'uk', 'zh-CN', 'ja', 'ko'];
let strings = {};
let fallback = {};
export let lang = 'en';
export let locale = 'en-US';

// languages of the modern UI with their own names (settings language menu)
export const LANGS = [['de', 'Deutsch'], ['en', 'English'], ['es', 'Español'], ['fr', 'Français'], ['hr', 'Hrvatski'], ['it', 'Italiano'],
  ['nl', 'Nederlands'], ['pl', 'Polski'], ['pt-BR', 'Português (Brasil)'], ['sv', 'Svenska'], ['tr', 'Türkçe'], ['cs', 'Čeština'],
  ['ru', 'Русский'], ['uk', 'Українська'], ['zh-CN', '简体中文'], ['ja', '日本語'], ['ko', '한국어']];
export const langOf = (code) => pick(code);

function pick(code) {
  if (!code) return 'en';
  const norm = code.replace('_', '-');
  if (SUPPORTED.includes(norm)) return norm;
  const base = norm.split('-')[0].toLowerCase();
  if (base === 'se') return 'sv'; // OpenLinkHub uses se_SV for Swedish
  return SUPPORTED.find((s) => s.split('-')[0] === base) || 'en';
}

async function load(code) {
  try { const r = await fetch(`/static/ui/lang/${code}.json`, { cache: 'no-cache' }); return r.ok ? r.json() : {}; } catch { return {}; }
}

export async function initI18n(dashboardCode) {
  lang = pick(dashboardCode);
  locale = (dashboardCode || 'en_US').replace('_', '-');
  if (lang === 'sv') locale = 'sv-SE';
  [strings, fallback] = await Promise.all([load(lang), lang === 'en' ? Promise.resolve({}) : load('en')]);
  document.documentElement.lang = lang;
}

// t('fans.count', {n: 3}) -> "3 Lüfter"
export function t(key, vars) {
  let s = strings[key] ?? fallback[key] ?? key;
  if (vars) for (const [k, v] of Object.entries(vars)) s = s.replaceAll(`{${k}}`, v);
  return s;
}

// effect names come from the backend as ids (rainbow, colorpulse ...). Unknown ids are shown as they are,
// so effects added upstream later still appear.
export function fxName(id) {
  const k = `fx.${id}`;
  const s = strings[k] ?? fallback[k];
  return s || id;
}

// effect lists alphabetically by the name shown in the current language (display only; the backend keeps its order)
export function sortFx(opts) {
  return [...opts].sort((a, b) => String(a[1]).localeCompare(String(b[1]), locale, { sensitivity: 'base' }));
}

// names the backend sends in English (dial functions, game-mode options, assignment types ...):
// tName('dial', 'Volume Control') looks up "dial.volume-control"; unknown names are shown as they are
export function tName(prefix, name) {
  const k = `${prefix}.${String(name).trim().toLowerCase().replace(/[\s_]+/g, '-')}`;
  return strings[k] ?? fallback[k] ?? name;
}

// keyboard layouts in their own language, like an operating system's layout picker
const LAYOUTS = {
  DE: 'Deutsch (QWERTZ)', US: 'English (US)', UK: 'English (UK)', FR: 'Français (AZERTY)', BE: 'Belge (AZERTY)',
  SE: 'Svenska', SV: 'Svenska', NO: 'Norsk', DK: 'Dansk', FI: 'Suomi', ES: 'Español', IT: 'Italiano', PT: 'Português',
  NL: 'Nederlands', PL: 'Polski', CH: 'Schweiz (QWERTZ)', JP: '日本語', KR: '한국어', RU: 'Русский', TR: 'Türkçe', CZ: 'Čeština'
};
export const layoutName = (code) => LAYOUTS[String(code).toUpperCase()] || code;
