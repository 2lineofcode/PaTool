// Use the same module URL as index.html so we share its connected RFB instance.
const script = [...document.scripts].find(script => script.textContent.includes('import UI from'))
const modulePath = script?.textContent.match(/import UI from ["']([^"']+)["']/)?.[1]
if (!modulePath) throw new Error('Browser clipboard bridge unavailable')
const { default: UI } = await import(new URL(modulePath, document.baseURI).href)
const control = down => UI.rfb.sendKey(0xffe3, 'ControlLeft', down)
function paste(text, navigate = false) {
    if (!UI.connected || !UI.rfb) throw new Error('Browser belum terhubung. Coba lagi.')
    if (!text || text.length > 1024 * 1024) throw new Error('Teks kosong atau terlalu panjang.')
    UI.rfb.clipboardPasteFrom(text)
    // Clipboard transport must reach the remote desktop before the paste keystroke.
    setTimeout(() => {
        UI.rfb.sendKey(0xffeb, 'MetaLeft', false)
        UI.rfb.sendKey(0xffec, 'MetaRight', false)
        control(true)
        if (navigate) UI.rfb.sendKey(0x6c, 'KeyL')
        UI.rfb.sendKey(0x76, 'KeyV')
        control(false)
        if (navigate) UI.rfb.sendKey(0xff0d, 'Enter')
        UI.rfb.focus()
    }, 150)
}
// Leave the browser's default paste enabled so clipboardData works over HTTP.
for (const type of ['keydown', 'keyup']) document.addEventListener(type, event => {
    if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'v' && event.target.tagName !== 'TEXTAREA' && event.target.tagName !== 'INPUT') event.stopImmediatePropagation()
}, true)
document.addEventListener('paste', event => {
    if (event.target.tagName === 'TEXTAREA' || event.target.tagName === 'INPUT') return
    const text = event.clipboardData?.getData('text/plain')
    if (text && UI.connected) { event.preventDefault(); paste(text) }
}, true)
window.addEventListener('message', event => {
    if (event.origin !== location.origin || event.source !== parent || event.data?.type !== 'patool-browser-open') return
    try {
        const url = new URL(event.data.url)
        if (!['http:', 'https:'].includes(url.protocol) || url.username || url.password) throw new Error('Gunakan URL HTTP/HTTPS.')
        paste(url.href, true)
        parent.postMessage({ type: 'patool-browser-result', error: '' }, location.origin)
    } catch (error) { parent.postMessage({ type: 'patool-browser-result', error: error.message }, location.origin) }
})
