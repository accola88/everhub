import { $, $$, esc, ui } from '../core.js';
import { t } from '../i18n.js';
import { api } from '../api.js';
import { store } from '../app.js';
import { fxIcon } from '../fxicons.js';

export const isStudioView = () => store.layout?.viewStyle === 'studio';

export const viewSwitchHtml = () => ui.seg([
  ['compact', t('view.compact')], ['studio', t('view.studio')]
], isStudioView() ? 'studio' : 'compact', t('view.label'), 'data-kview');

export function bindViewSwitch(again) {
  const control = $('[data-kview]');
  control?.addEventListener('segchange', async (event) => {
    if ((event.detail === 'studio') === isStudioView()) return;
    const route = location.hash;
    const hadFocus = control.contains(document.activeElement);
    control.inert = true;
    (store.layout ||= {}).viewStyle = event.detail;
    await api.setUiLayout('viewStyle', event.detail).catch(() => {});
    try {
      if (control.isConnected && location.hash === route) {
        await again();
        if (hadFocus && location.hash === route) $('[data-kview] [aria-pressed="true"]')?.focus({ preventScroll: true });
      }
    } finally {
      control.inert = false;
    }
  });
}

// Both pickers feed the same change handler, including pages that keep a draft until Save.
export function viewPicker(options, value, label, attrs, { hint = '', icon = fxIcon } = {}) {
  return `<div class="view-picker" data-view-picker>
    ${ui.set(esc(label), ui.select(options, value, label, attrs), hint)}
    <div class="view-catalog">
      <h2 class="section-title">${esc(label)}</h2>
      <div class="ks-grid" role="group" aria-label="${esc(label)}">${options.filter(([id]) => id !== '').map(([id, name]) =>
        `<button type="button" class="ks-tile" data-view-option="${esc(id)}" aria-pressed="${String(id) === String(value)}" title="${esc(name)}">
          ${icon ? `<span class="ks-ic">${icon(id, name)}</span>` : ''}<span class="ks-tl">${esc(name)}</span>
        </button>`).join('')}</div>
      ${hint ? `<p class="hint">${hint}</p>` : ''}
    </div>
  </div>`;
}

export function bindViewPickers(root) {
  $$('[data-view-picker]', root).forEach((picker) => {
    const select = $('select', picker);
    const options = $$('[data-view-option]', picker);
    select.addEventListener('change', () => options.forEach((b) => b.setAttribute('aria-pressed', b.dataset.viewOption === select.value)));
    options.forEach((button) => button.addEventListener('click', () => {
      if (select.matches(':disabled') || select.value === button.dataset.viewOption) return;
      select.value = button.dataset.viewOption;
      select.dispatchEvent(new Event('change', { bubbles: true }));
    }));
  });
}

export const viewDetails = (label, body, open = false) => `<details class="adv view-details" data-view-details${open ? ' open' : ''}>
  <summary>${esc(label)}</summary><div>${body}</div>
</details>`;

const compactDetails = new Map();
// compactOnly: a page without the studio look (cooling devices: hubs, fans, AIOs); it stays compact whatever was chosen elsewhere
export function bindRgbViewSwitch(onArrange = null, { compactOnly = false } = {}) {
  const page = $('#main .page');
  bindViewPickers(page);
  const route = location.hash;
  const keyOf = (el) => `${route}:${el.querySelector('summary').textContent}`;
  const arrange = () => {
    const studio = !compactOnly && isStudioView();
    const wasStudio = page.classList.contains('rgb-studio');
    page.classList.toggle('rgb-studio', studio);
    $$('[data-view-details]', page).forEach((el) => {
      const key = keyOf(el);
      if (!wasStudio && !compactDetails.has(key)) compactDetails.set(key, el.open);
      el.open = studio || Boolean(compactDetails.get(key));
    });
    onArrange?.();
  };
  page.addEventListener('toggle', ({ target }) => {
    if (target.matches('details[data-view-details]') && (compactOnly || !isStudioView())) compactDetails.set(keyOf(target), target.open);
  }, true);
  arrange();
  if (!compactOnly) bindViewSwitch(arrange);
}
