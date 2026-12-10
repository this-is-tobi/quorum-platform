/**
 * What a page holds that could act, read in the page: an element that fetches, frames or runs, and every link
 * whose address is not the app's own. It runs in the browser, so it holds everything it needs and imports
 * nothing. One rule for the whole document: an `svg` passes only when it is the app's own, and any other counts,
 * inside `main` or outside it.
 *
 * An svg is the app's own when it is `aria-hidden`, or sits in an element that is (a bar drawn in a hidden wrapper),
 * the outermost one carries a class of the icon set's, the plot's or the chart patterns', and it is not inside a
 * ShownText element (it carries
 * `data-shown-text`, whatever class a caller adds, and only ever holds text). Every link, HTML or SVG, is read through its attribute, never through
 * `anchor.href`, which an SVG `<a>` answers with an object and not an address.
 */
export function reachable() {
  const ownClasses = ['lucide', 'qp-chart-svg', 'qp-skeleton', 'qp-patterns']
  const outermost = (svg: Element) => {
    let top = svg
    for (let up = top.parentElement?.closest('svg'); up; up = top.parentElement?.closest('svg')) {
      top = up
    }
    return top
  }
  const isOwn = (svg: Element) => {
    const top = outermost(svg)
    return top.closest('[aria-hidden="true"]') !== null && ownClasses.some(name => top.classList.contains(name)) && svg.closest('[data-shown-text]') === null
  }
  const addressOf = (anchor: Element) => anchor.getAttribute('href') ?? anchor.getAttribute('xlink:href') ?? ''
  return {
    fetching: Array.from(document.querySelectorAll('img, iframe, svg, object, embed, video, audio, picture, source, base, form[action]'))
      .filter(element => element.localName !== 'svg' || !isOwn(element))
      .map(element => element.localName),
    // The one inline script is the display choices' own, at the head of index.html: it is the one that carries the nonce
    // (the property, since a browser hides the attribute once the page runs), which no script a page's text could add has.
    scripts: Array.from(document.scripts, script => script.src === '' ? (script.nonce === '' ? 'inline' : 'the display choices') : new URL(script.src).pathname.replace(/[^/]+$/, '')),
    links: Array.from(document.querySelectorAll('a'), anchor => new URL(addressOf(anchor), location.href)).filter(url => url.origin !== location.origin).map(url => url.href),
    handlers: Array.from(document.querySelectorAll('*'), element => element.getAttributeNames().filter(attribute => attribute.startsWith('on')).map(attribute => `${element.localName}[${attribute}]`)).flat(),
  }
}
