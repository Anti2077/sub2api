import { describe, expect, it } from 'vitest'

describe('HTML parser malformed Unicode regression', () => {
  it.each(['\uDC00\uDC00', '\uDC00\uDFFF', '\uDFFF\uDFFF'])('parses consecutive low surrogates without throwing', (text) => {
    const template = document.createElement('template')
    expect(() => { template.innerHTML = `<p>${text}</p>` }).not.toThrow()
    expect(template.content.textContent).toBe(text)
    const parsed = new DOMParser().parseFromString(`<p>${text}</p>`, 'text/html')
    expect(parsed.body.textContent).toBe(text)
  })
})
