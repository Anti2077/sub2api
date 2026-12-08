// Local fixture helper. Inspect computed CSS, including translucent ancestor
// backgrounds. Report gradients/opacity rather than treating them as passes.
type Color = [number, number, number, number]
function parseColor(value: string): Color {
  const numbers = value.match(/[\d.]+/g)?.map(Number) || []
  return [numbers[0] || 0, numbers[1] || 0, numbers[2] || 0, numbers[3] ?? 1]
}
function blend(front: Color, back: Color): Color {
  return [0, 1, 2].map(i => front[i] * front[3] + back[i] * (1 - front[3])).concat(1) as Color
}
function luminance(color: Color) {
  const channels = color.slice(0, 3).map(c => c / 255).map(c => c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4)
  return channels[0] * 0.2126 + channels[1] * 0.7152 + channels[2] * 0.0722
}
function ratio(a: Color, b: Color) {
  const x = luminance(a), y = luminance(b)
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05)
}
export function auditRenderedContrast(doc: Document) {
  const view = doc.defaultView!
  const checks: Array<Record<string, unknown>> = [], unsupported: string[] = []
  function background(el: Element | null): Color {
    if (!el) return [255, 255, 255, 1]
    return blend(parseColor(view.getComputedStyle(el).backgroundColor), background(el.parentElement))
  }
  function supported(el: Element) {
    for (let node: Element | null = el; node; node = node.parentElement) {
      const css = view.getComputedStyle(node)
      if (css.backgroundImage !== 'none' || Number(css.opacity) !== 1) return false
    }
    return true
  }
  function add(el: Element, name: string, foreground: string, minimum: number) {
    const bg = background(el)
    const contrast = ratio(blend(parseColor(foreground), bg), bg)
    checks.push({ name, text: el.textContent?.trim().slice(0, 48), foreground, background: bg.slice(0, 3), ratio: Number(contrast.toFixed(3)), minimum, pass: contrast >= minimum })
  }
  for (const el of doc.body.querySelectorAll<HTMLElement>('*')) {
    const css = view.getComputedStyle(el), rect = el.getBoundingClientRect()
    if (!rect.width || !rect.height || css.visibility !== 'visible' || el.closest('[disabled], [aria-disabled="true"]')) continue
    if (!supported(el)) {
      if (el.childNodes.length && [...el.childNodes].some(n => n.nodeType === 3 && n.textContent?.trim())) unsupported.push(el.textContent?.trim().slice(0, 48) || el.tagName)
      continue
    }
    const size = parseFloat(css.fontSize), bold = parseInt(css.fontWeight) >= 700
    if ([...el.childNodes].some(n => n.nodeType === 3 && n.textContent?.trim()) || el.matches('input:not([type=checkbox]):not([type=radio]), textarea')) {
      add(el, el.tagName.toLowerCase() + (el.id ? `#${el.id}` : ''), css.color, size >= 24 || (size >= 18.66 && bold) ? 3 : 4.5)
    }
    if (el.matches('input[placeholder], textarea[placeholder]') && !(el as HTMLInputElement).value) {
      add(el, 'placeholder', view.getComputedStyle(el, '::placeholder').color, 4.5)
    }
    if (el.matches('.input, .select-trigger, .date-picker-trigger, .date-picker-input')) {
      add(el, 'control-border', css.borderTopColor, 3)
    }
    if (el.matches(':focus-visible')) {
      add(el, 'keyboard-focus', css.outlineColor, 3)
      if (css.outlineStyle === 'none' || parseFloat(css.outlineWidth) < 2) {
        checks.push({ name: 'keyboard-focus-width', text: el.textContent?.trim(), outline: css.outline, classes: el.className, matchedRule: el.matches('.dark :is(a, button, input, select, textarea, [tabindex]):focus-visible'), pass: false })
      }
    }
  }
  return { timestamp: new Date().toISOString(), mode: doc.documentElement.classList.contains('dark') ? 'dark' : 'light', viewport: { width: view.innerWidth, height: view.innerHeight }, checked: checks.length, failures: checks.filter(c => !c.pass), unsupported, checks }
}
