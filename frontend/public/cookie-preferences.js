// Copyright (c) 2026 Forke Inc. (https://www.forke.space/)
// Source-Available License (Non-Commercial / Fair Source).
// Open for inspection, learning, and non-commercial development.
// Commercial use, hosting, or resale without authorization is strictly prohibited.

(() => {
  const preference = 'forke_analytics_consent'
  const legacy = 'forke_cookie_consent'
  const shared = location.hostname === 'forke.space' || location.hostname.endsWith('.forke.space')
  const scope = shared ? '; Domain=forke.space; Secure' : ''
  const settings = '; Path=/; SameSite=Lax'

  function read(name) {
    return document.cookie.split('; ').find((part) => part.startsWith(name + '='))?.slice(name.length + 1)
  }

  function choice() {
    return read(preference) ?? read(legacy)
  }

  function save(value) {
    document.cookie = preference + '=' + value + settings + '; Max-Age=31536000' + scope
    if (value === 'declined') {
      for (const name of ['forke_attribution', 'forke_session', 'forke_device_id']) {
        document.cookie = name + '=' + settings + '; Max-Age=0'
        if (shared) document.cookie = name + '=' + settings + '; Max-Age=0' + scope
      }
    }
    sync()
    window.dispatchEvent(new Event('forke-analytics-preference'))
  }

  function button(text, action, primary = false) {
    const element = document.createElement('button')
    element.type = 'button'
    element.textContent = text
    element.className = primary ? 'forke-cookie-primary' : ''
    element.addEventListener('click', action)
    return element
  }

  const panel = document.createElement('section')
  panel.className = 'forke-cookie-panel'
  panel.id = 'forke-cookie-preferences'
  panel.hidden = true
  panel.setAttribute('aria-labelledby', 'forke-cookie-title')
  const heading = document.createElement('h2')
  heading.id = 'forke-cookie-title'
  heading.textContent = 'Cookie preferences'
  const copy = document.createElement('p')
  copy.textContent = 'Essential cookies keep Forke working. Optional analytics helps us understand how people use Forke. Your choice applies across Forke.'
  const privacy = document.createElement('a')
  privacy.href = 'https://www.forke.space/privacy#cookies'
  privacy.textContent = 'Privacy policy'
  const actions = document.createElement('div')
  actions.className = 'forke-cookie-actions'
  const decline = button('Decline analytics', () => save('declined'))
  const accept = button('Allow analytics', () => save('accepted'), true)
  actions.append(decline, accept)
  panel.append(heading, copy, privacy, actions)
  document.body.append(panel)

  function sync() {
    const value = choice()
    panel.hidden = value === 'accepted' || value === 'declined'
  }

  window.addEventListener('focus', sync)
  window.addEventListener('pageshow', sync)
  window.addEventListener('forke-analytics-preference', sync)
  sync()
})()
