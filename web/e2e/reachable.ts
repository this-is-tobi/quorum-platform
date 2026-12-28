/**
 * What a page holds that could act, read in the page: an element that fetches, frames or runs, and every address
 * of an element that is not the app's own. It runs in the browser, so it holds everything it needs and imports
 * nothing.
 *
 * One rule for the whole document: an `svg` passes only when it is the app's own, and any other counts, inside
 * `main` or outside it. An svg is the app's own when it is `aria-hidden`, or sits in an element that is (a bar drawn
 * in a hidden wrapper, at any depth), when its outermost svg carries a class of the icon set's, the marks', the
 * plot's or the chart patterns', and when it is not inside a ShownText element (that carries `data-shown-text`,
 * whatever class a caller adds, and only ever holds text). What an own svg holds is read all the same: an `image`,
 * a `feImage` and a `use` load an address wherever they are, and the app's own svgs hold none, so each counts.
 *
 * Every address is read through its attribute, `src`, `href`, `xlink:href`, `action` or `formaction`, of any
 * element, never through `anchor.href`, which an SVG `<a>` answers with an object and not an address. A link off
 * the origin is no request until it is clicked, which is why it is read here and not in the requests a page made.
 */
export function reachable() {
  const ownClasses = ['lucide', 'qp-glyph', 'qp-chart-svg', 'qp-skeleton', 'qp-patterns']
  const addressing = ['src', 'href', 'xlink:href', 'action', 'formaction']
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
  const addressesOf = (element: Element) => addressing.flatMap(name => element.getAttribute(name) ?? [])
  return {
    fetching: Array.from(document.querySelectorAll('img, iframe, svg, object, embed, video, audio, picture, source, base, form[action], image, feImage, use'))
      .filter(element => element.localName !== 'svg' || !isOwn(element))
      .map(element => element.localName),
    // The one inline script is the display choices' own, at the head of index.html: it is the one that carries the nonce
    // (the property, since a browser hides the attribute once the page runs), which no script a page's text could add has.
    scripts: Array.from(document.scripts, script => script.src === '' ? (script.nonce === '' ? 'inline' : 'the display choices') : new URL(script.src).pathname.replace(/[^/]+$/, '')),
    links: Array.from(document.querySelectorAll('*')).flatMap(addressesOf).map(address => new URL(address, location.href)).filter(url => url.origin !== location.origin).map(url => url.href),
    handlers: Array.from(document.querySelectorAll('*'), element => element.getAttributeNames().filter(attribute => attribute.startsWith('on')).map(attribute => `${element.localName}[${attribute}]`)).flat(),
  }
}
