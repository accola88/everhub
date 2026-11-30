// Optional artwork for the shared device page, indexed by driver template.
// Dedicated interactive drawings are registered with their own page instead.
import { $, esc, ICON } from '../core.js';
import { t } from '../i18n.js';

const DRAWINGS = {
  'gc553g2.html': '/static/ui/img/gc553g2.svg',
};

export function deviceArt(dev) {
  const drawing = DRAWINGS[dev.template];
  return `<figure class="device-art" data-device-art>
    <span data-device-icon aria-hidden="true">${ICON[dev.category] || ICON.generic}</span>
    ${drawing ? `<img src="${esc(drawing)}" alt="${esc(dev.product)}" hidden>` : ''}
    <figcaption>${t('dev.artPlaceholder')}</figcaption>
  </figure>`;
}

export function bindDeviceArt() {
  const root = $('#main [data-device-art]'), img = root?.querySelector('img');
  if (!img) return;
  const sync = () => {
    const loaded = img.complete && img.naturalWidth > 0;
    img.hidden = !loaded;
    root.querySelector('[data-device-icon]').hidden = loaded;
    root.querySelector('figcaption').hidden = loaded;
  };
  img.addEventListener('load', sync);
  img.addEventListener('error', sync);
  sync();
}
