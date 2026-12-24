import { describe, expect, it } from 'vitest'
import { renderMarkdown } from './markdown'

function parse(html: string): HTMLElement {
  const div = document.createElement('div')
  div.innerHTML = html
  return div
}

describe('renderMarkdown', () => {
  it('merender markdown dasar dan code block monospace', () => {
    const html = renderMarkdown('**tebal** dan `kode`\n\n```ts\nconst x = 1\n```')
    expect(html).toContain('<strong>tebal</strong>')
    expect(html).toContain('<code>kode</code>')
    expect(html).toContain('<pre><code class="language-ts">')
    expect(html).toContain('const x = 1')
  })

  it('tidak merender HTML mentah dan menetralkan script', () => {
    const html = renderMarkdown('<script>alert(1)</script>')
    expect(html).not.toContain('<script')
    expect(html).toContain('&lt;script&gt;')
    expect(parse(html).querySelector('script')).toBeNull()
  })

  it('tidak menghasilkan elemen img/atribut event dari HTML mentah', () => {
    const html = renderMarkdown('<img src=x onerror="alert(1)">')
    const dom = parse(html)
    expect(dom.querySelector('img')).toBeNull()
    expect(dom.querySelector('[onerror]')).toBeNull()
  })

  it('tidak menghasilkan tautan berbahaya dari input markdown', () => {
    const html = renderMarkdown('[klik](javascript:alert(1))')
    const dom = parse(html)
    expect(dom.querySelector('a')).toBeNull()
    expect(html.toLowerCase()).not.toContain('href="javascript')
  })

  it('string kosong menghasilkan string kosong', () => {
    expect(renderMarkdown('')).toBe('')
  })
})
