// Yalıtılmış dünyada çalışır: sayfanın betikleri bunları göremez ve değiştiremez.
globalThis.hub ??= (() => {
  const refs = new Map()
  let next = 1
  const clean = (s) => (s ?? '').replace(/\s+/g, ' ').trim()
  const shown = (e) => {
    const s = getComputedStyle(e)
    return s.display !== 'none' && s.visibility !== 'hidden' && !e.hidden && e.getAttribute('aria-hidden') !== 'true'
  }
  const nameOf = (e) => clean(e.getAttribute('aria-label') || e.labels?.[0]?.innerText || (/^(INPUT|SELECT|TEXTAREA)$/.test(e.tagName) ? '' : e.innerText) || (/^(submit|button|reset|image)$/.test(e.type) ? e.value || e.alt : '') || e.placeholder || e.title || e.querySelector?.('img[alt]')?.alt || e.name).slice(0, 80)
  const kindOf = (e) => {
    if (e.tagName === 'A') return e.hasAttribute('href') ? 'bağlantı' : null
    if (e.tagName === 'SELECT') return 'seçim'
    if (e.tagName === 'TEXTAREA' || e.isContentEditable && !e.parentElement?.isContentEditable) return 'alan'
    if (e.tagName === 'INPUT') return e.type === 'hidden' ? null : /^(submit|button|reset|image)$/.test(e.type) ? 'düğme' : /^(checkbox|radio)$/.test(e.type) ? 'kutu' : 'alan'
    if (e.tagName === 'BUTTON' || e.tagName === 'SUMMARY' || /^(button|link|tab|menuitem|option|checkbox|radio|switch)$/.test(e.getAttribute('role') ?? '')) return 'düğme'
    return null
  }
  const mark = (e, kind) => {
    const id = 'e' + next++
    refs.set(id, e)
    let extra = ''
    if (kind === 'alan' && e.type !== 'password' && e.value) extra = ` = "${clean(e.value).slice(0, 60)}"`
    if (kind === 'kutu') extra = e.checked ? ' (işaretli)' : ' (boş)'
    if (kind === 'seçim') extra = ` = "${clean(e.selectedOptions[0]?.text)}" (${[...e.options].slice(0, 12).map((o) => clean(o.text)).join(' / ')})`
    return `[${id} ${kind}: ${nameOf(e)}${extra}]`
  }
  const block = /^(P|DIV|LI|TR|H[1-6]|SECTION|ARTICLE|HEADER|FOOTER|NAV|MAIN|UL|OL|TABLE|FORM|PRE|BLOCKQUOTE|DL|DT|DD|FIGURE|ASIDE)$/
  let later = null // önce okunan asıl içerik
  const walk = (node, out) => {
    for (const n of (node.shadowRoot ?? node).childNodes) {
      if (n.nodeType === 3) { const s = n.data.replace(/\s+/g, ' '); if (s) out.push(s); continue }
      if (n.nodeType !== 1 || n === later || /^(SCRIPT|STYLE|NOSCRIPT|TEMPLATE|SVG|svg)$/.test(n.tagName) || !shown(n)) continue
      const kind = kindOf(n)
      if (kind === 'bağlantı' && !nameOf(n)) continue
      if (kind) { out.push(' ' + mark(n, kind) + ' '); continue }
      if (/^I?FRAME$/.test(n.tagName)) { out.push(' (gömülü sayfa okunmadı) '); continue }
      if (n.tagName === 'BR') { out.push('\n'); continue }
      if (n.tagName === 'TD' || n.tagName === 'TH') { walk(n, out); out.push(' | '); continue }
      const b = block.test(n.tagName)
      if (b) out.push('\n')
      if (/^H[1-6]$/.test(n.tagName)) out.push('# ')
      walk(n, out)
      if (b) out.push('\n')
    }
  }
  // Kullanıcıya bırakılan adımlar. Boş dönerse öğe kullanılabilir.
  const word = (list) => new RegExp(`(?<!\\p{L})(${list})(?!\\p{L})`, 'u')
  // Büyük I ve İ iki dilde ayrı küçülür; ikisine de bakılır.
  const says = (pattern, s) => pattern.test(s.toLowerCase()) || pattern.test(s.toLocaleLowerCase('tr'))
  const secret = /pass|parola|şifre|sifre|cvv|cvc|card.?n|kart|iban|otp|one-time|verification|doğrulama.?kodu|tckn|kimlik.?no/u
  const act = word('giriş|giriş yap|oturum aç|kaydol|kayıt ol|üye ol|hesap aç|hesap oluştur|öde|ödeme yap|ödemeye geç|satın al|hemen al|sipariş ver|siparişi (ver|tamamla|onayla)|onayla|onaylıyorum|gönder|gönderin|yayınla|paylaş|abone ol|rezervasyon yap|rezerve et|sil|kaldır|sepete ekle|teklif ver|başvur|imzala|bağış yap|kaydet|log ?in|sign ?(in|up|on)|register|create account|pay|pay now|buy|buy now|purchase|check ?out|place order|order now|confirm|submit|send|post|publish|share|subscribe|book|book now|reserve|delete|remove|add to (cart|bag|basket)|apply|donate|save')
  const reason = (e, typing) => {
    const near = [e.type, e.autocomplete, e.name, e.id, nameOf(e), e.placeholder].join(' ')
    const form = e.form ?? e.closest('form')
    if (e.type === 'password' || /cc-|one-time-code|password/.test(e.autocomplete ?? '') || typing && says(secret, near)) return 'giriş ya da ödeme bilgisi'
    if (form?.querySelector('input[type=password]')) return 'giriş'
    if (form && /cc-|one-time-code/.test([...form.elements].map((x) => x.autocomplete).join(' '))) return 'ödeme'
    if (e.type === 'file') return 'dosya gönderme'
    if (typing) return ''
    if (form && (e.type === 'submit' || e.type === 'image')) return 'form gönderme'
    if (!(e.tagName === 'A' && /^https?:/.test(e.href)) && says(act, nameOf(e))) return `"${nameOf(e)}" düğmesi`
    return ''
  }
  // Kullanıcı izni öğenin adına bakarak verir; ad tutmuyorsa adım yapılmaz.
  const find = (id, name) => {
    const e = refs.get(id)
    if (!e?.isConnected) return { fault: { missing: true } }
    const real = nameOf(e), said = clean(name)
    if (real && (!said || !real.toLowerCase().includes(said.toLowerCase()))) return { fault: { wrong: `${id} numaralı öğenin adı "${real}"; name alanına bunu yaz.` } }
    e.scrollIntoView({ block: 'center' })
    return { e }
  }
  return {
    read() {
      refs.clear()
      const out = []
      later = null
      const main = document.querySelector('main, [role=main], article')
      if (main && shown(main) && main.innerText.trim().length > 200) {
        walk(main, out)
        out.push('\n(Sayfanın geri kalanı)\n')
        later = main
      }
      if (document.body) walk(document.body, out)
      return { title: document.title, url: location.href, text: out.join('').replace(/[ \t]+/g, ' ').replace(/ ?\n[ \n]*/g, '\n').trim() }
    },
    click(id, name) {
      const { e, fault } = find(id, name)
      if (fault) return fault
      const stop = reason(e, false)
      if (stop) return { stop }
      if (e.target) e.target = '_self'
      e.click()
      return {}
    },
    type(id, name, text) {
      const { e, fault } = find(id, name)
      if (fault) return fault
      const stop = reason(e, true)
      if (stop) return { stop }
      if (e.tagName === 'SELECT') {
        const o = [...e.options].find((o) => clean(o.text).toLocaleLowerCase('tr') === clean(text).toLocaleLowerCase('tr'))
        if (!o) return { wrong: 'Seçenekler arasında bu yok.' }
        e.value = o.value
      } else if (e.isContentEditable) {
        e.textContent = text
      } else if (e.tagName === 'TEXTAREA' || e.tagName === 'INPUT' && !/^(checkbox|radio|submit|button|reset|image)$/.test(e.type)) {
        // Sayfanın çatısı değişikliği ancak özgün ayarlayıcıyla fark eder.
        Object.getOwnPropertyDescriptor(Object.getPrototypeOf(e), 'value').set.call(e, text)
      } else return { wrong: 'Bu öğeye yazılamaz.' }
      e.dispatchEvent(new Event('input', { bubbles: true }))
      e.dispatchEvent(new Event('change', { bubbles: true }))
      return {}
    },
  }
})()
