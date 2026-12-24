import MarkdownIt from 'markdown-it'
import DOMPurify from 'dompurify'

/**
 * Renderer Markdown tersanitasi (PRD §4.4, coding standards):
 * markdown-it dengan `html: false` (HTML mentah di-escape) lalu DOMPurify
 * sebagai lapisan pertahanan kedua sebelum hasilnya dipasang via v-html.
 */
const md = new MarkdownIt({
  html: false,
  linkify: true,
  breaks: true,
})

export function renderMarkdown(source: string): string {
  const html = md.render(source ?? '')
  return DOMPurify.sanitize(html)
}
