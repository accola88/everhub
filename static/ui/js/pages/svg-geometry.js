// A copied SVG shape keeps its authored local coordinates. Collect the original group transforms
// without involving the viewport or page CSS, which differ between browsers during page transitions.
export function svgTransformIn(shape, root) {
  const transforms = [];
  for (let element = shape; element && element !== root; element = element.parentElement) {
    const transform = element.getAttribute('transform');
    if (transform) transforms.unshift(transform);
  }
  return transforms.join(' ');
}
