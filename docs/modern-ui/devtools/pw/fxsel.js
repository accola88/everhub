// Effect choice in tests: the keyboard dock uses its own menu ([data-kfxmenu] + [data-kfx="<id>"]),
// other pages a <select>. sel = the select of other pages.
async function onMenu(p, sel) { return sel === '[data-kfx]' && !!(await p.$('[data-kfxmenu]')); }
async function pickFx(p, id, sel = '[data-kfx]') {
  if (await onMenu(p, sel)) {
    if (await p.$eval('[data-kfxmenu]', (b) => b.getAttribute('aria-expanded') !== 'true')) await p.click('[data-kfxmenu]');
    await p.click(`[data-kfx="${id}"]`);
    return;
  }
  await p.locator(sel).selectOption(id);
}
async function fxIds(p, sel = '[data-kfx]') {
  if (await onMenu(p, sel)) return p.$$eval('[data-kfx]', (b) => b.map((x) => x.dataset.kfx));
  return p.locator(sel + ' option').evaluateAll((o) => o.map((x) => x.value));
}
async function fxNames(p) { return p.$$eval('[data-kfx]', (b) => b.map((x) => x.textContent.trim())); }
async function curFx(p) { return p.$eval('[data-kfx].active', (b) => b.dataset.kfx); }
module.exports = { pickFx, fxIds, fxNames, curFx };
