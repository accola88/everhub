// Regression checks without a browser or running hardware service.
// Run: node docs/modern-ui/devtools/pw/curve-geometry.cjs
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const source = fs.readFileSync(path.resolve(__dirname, '../../../../static/ui/js/pages/curves.js'), 'utf8')
  .replace(/^import .*;\n/gm, '').replace(/^export /gm, '');
const ctx = vm.createContext({ units: { celsius: true }, t: (key) => key, esc: (s) => s, heat: () => 'red' });
vm.runInContext(source, ctx);
vm.runInContext(`
  profs = { Test: { points: { 1: [{x:0,y:30},{x:40,y:40},{x:90,y:80},{x:200,y:100}] } } };
  globalThis.points = ptsOf('Test', 1);
  globalThis.cropped = visiblePoints(points, 20, 90);
  globalThis.svg = chartSvg({size:'big', pts:points, sensor:2, editable:true, sel:0, protect:57});
  globalThis.mini = miniCurve('Test', false);
`, ctx);
assert.equal(ctx.cropped[0].x, 20);
assert.equal(ctx.cropped[0].y, 35);
assert.equal(ctx.cropped.at(-1).x, 90);
assert.equal(ctx.cropped.at(-1).y, 80);
assert.equal(ctx.points[0].x, 0);
assert.equal(ctx.points.at(-1).x, 200);
assert.match(ctx.svg, /data-lo="0"/);
assert.match(ctx.svg, />0°</);
assert.match(ctx.svg, /data-pt="0"><circle class="hit" cx="42"/); // 0 °C point is visible and draggable
assert.doesNotMatch(ctx.svg, /data-pt="3"/); // the 200 °C tail is still cropped
assert.match(ctx.svg, /data-pt="1"/);
assert.match(ctx.svg, /data-pt="2"/);
assert.match(ctx.svg, /stroke="var\(--hot\)" stroke-width="3"/);
assert.match(ctx.mini, /M0 14/); // 35 % in the miniature, too
assert.equal(vm.runInContext('visiblePoints([], 20, 90).length', ctx), 0);
assert.equal(vm.runInContext('visiblePoints([{x:0,y:30},{x:200,y:50}],20,90)[1].y', ctx), 39);
assert.equal(vm.runInContext('visiblePoints([{x:40,y:55}],20,90)[0].y', ctx), 55);
assert.equal(vm.runInContext('visiblePoints([{x:40,y:55}],20,90).at(-1).y', ctx), 55);
assert.equal(vm.runInContext("chartSvg({pts:points,sensor:2,cur:10,val:30}).includes('stroke-dasharray=\"2 3\"')", ctx), false);
const steps = vm.runInContext('chartSvg({steps:[{min:0,max:20,v:30},{min:20,max:40,v:35},{min:40,max:200,v:80},{min:200,max:300,v:100}],sensor:2})', ctx);
assert.match(steps, /d="M30\.0 118\.5 L160\.0 118\.5 L160\.0 42\.0 L290\.0 42\.0"/);
ctx.store = { data: { hub: { IsCritical: true } } };
vm.runInContext("ed = {serial:'hub',base:'fixed',fixedV:40}; globalThis.live = editorLiveText({rpm:1000}, null, null)", ctx);
assert.match(ctx.live, /curve.protect/);
assert.doesNotMatch(ctx.live, /40 %/);
ctx.units.celsius = false;
assert.match(vm.runInContext('chartSvg({pts:points,sensor:2})', ctx), />68°</);
assert.equal(vm.runInContext('visiblePoints(points,20,90)[0].y', ctx), 35);
console.log('Fan curve geometry: all regression checks passed.');
