const $ = (s) => document.querySelector(s)
const root = document.documentElement
const ua = navigator.userAgent
const hostOS = /Windows/.test(ua) ? 'windows' : /Mac|iPhone|iPad/.test(ua) ? 'macos' : 'linux'
const osName = { macos: 'macOS', linux: 'Linux', windows: 'Windows' }

/* Denominations: the choice of instruction set is the theme. */
let sect = root.dataset.sect || 'x86'
function join(s, chosen) {
  sect = s
  root.dataset.sect = s
  for (const b of document.querySelectorAll('.sects button')) b.setAttribute('aria-pressed', b.dataset.sect === s)
  if (!chosen) return
  $('.hero')?.style.setProperty('--split', s === 'arm' ? '24%' : '76%')
  try { localStorage.schismSect = s } catch {}
}
join(sect, false)
for (const b of document.querySelectorAll('button[data-sect]')) b.onclick = () => {
  join(b.dataset.sect, true)
  if ($('#tgt')) setTarget($('#tgt').value.split('-')[0] + '-' + (sect === 'arm' ? 'arm64' : 'x64'))
}

if ($('#altar')) {
  /* The Peak */
  const sayings = [
    'You are sober. A sensible person would use an existing engine.',
    'One. You open the manual, and close it again.',
    'Two. You could write this in C. You begin to wonder why you would.',
    'Three. The Voice speaks: \u201cmov is a suggestion. lea is the truth.\u201d',
    'Four. You have opened a pull request against the laws of physics.',
    'Five. You are explaining monads to a coat stand. Have some water.',
  ]
  let poured = 0
  const shelf = $('.glasses')
  for (let i = 1; i <= 5; i++) {
    const b = document.createElement('button')
    b.setAttribute('aria-label', `${i} bourbon${i > 1 ? 's' : ''}`)
    b.innerHTML = '<svg viewBox="0 0 40 48" aria-hidden="true"><path class="liquor" d="M6.5 22h27l-2 20h-23z"/><path d="M4 6h32l-4 37H8z" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linejoin="round"/></svg>'
    b.onclick = () => {
      poured = poured === i ? i - 1 : i
      ;[...shelf.children].forEach((g, k) => { g.classList.toggle('full', k < poured); g.setAttribute('aria-pressed', k < poured) })
      $('#said').textContent = sayings[poured]
    }
    b.setAttribute('aria-pressed', 'false')
    shelf.append(b)
  }

  /* Installation */
  const here = new URL('.', location.href).href.replace(/\/$/, '')
  // the installers know the real address; any other copy has to say where it is
  const home = here === 'https://schismengine.com'
  const cmds = {
    macos: `curl -fsSL ${here}/install.sh | sh${home ? '' : ` -s -- ${here}`}`,
    linux: `curl -fsSL ${here}/install.sh | sh${home ? '' : ` -s -- ${here}`}`,
    windows: `& ([scriptblock]::Create((irm ${here}/install.ps1)))${home ? '' : ` ${here}`}`,
  }
  const notes = {
    macos: 'Runs in Terminal and installs to ~/.schism. If you download the archive with a browser instead, macOS will quarantine it: clear that with xattr -d com.apple.quarantine schism.',
    linux: 'Installs to ~/.schism. The binary is static, so any distribution from the last decade will do.',
    windows: 'Run this in PowerShell. It installs to %LOCALAPPDATA%\\Schism and adds itself to your PATH.',
  }
  const pickOS = (os) => {
    for (const t of document.querySelectorAll('.tabs button')) { t.setAttribute('aria-selected', t.dataset.os === os); t.tabIndex = t.dataset.os === os ? 0 : -1 }
    $('#cmdbox').setAttribute('aria-labelledby', 'tab-' + os)
    $('#cmd').textContent = cmds[os]
    $('#osnote').textContent = notes[os]
    $('#files').replaceChildren(...['x64', 'arm64'].map((a) => {
      const li = document.createElement('li'), l = document.createElement('a')
      l.href = `dist/schism-${os}-${a}.${os === 'windows' ? 'zip' : 'tar.gz'}`
      l.textContent = `Download for ${osName[os]}, ${a === 'x64' ? 'x86-64' : 'ARM64'}`
      li.append(l)
      return li
    }))
  }
  const tabs = [...document.querySelectorAll('.tabs button')]
  tabs.forEach((t, i) => {
    t.onclick = () => pickOS(t.dataset.os)
    t.onkeydown = (e) => {
      const d = { ArrowRight: 1, ArrowLeft: -1 }[e.key]
      if (d) { const n = tabs[(i + d + tabs.length) % tabs.length]; pickOS(n.dataset.os); n.focus() }
    }
  })
  pickOS(hostOS)
  $('#get').textContent = `Install for ${osName[hostOS]}`
  // play the game film only while it is on screen, and only if motion is welcome
  const film = $('.game video')
  if (!matchMedia('(prefers-reduced-motion: reduce)').matches) new IntersectionObserver(([e]) => {
    e.isIntersecting ? film.play().catch(() => {}) : film.pause()
  }, { threshold: .4 }).observe(film)
  $('#copy').onclick = async (e) => {
    try { await navigator.clipboard.writeText($('#cmd').textContent); e.target.textContent = 'Copied' } catch {
      getSelection().selectAllChildren($('#cmd')); e.target.textContent = 'Selected'
    }
    setTimeout(() => { e.target.textContent = 'Copy' }, 1600)
  }

  /* The altar */
  const src = $('#src'), out = $('#out'), status = $('#status'), save = $('#save')
  let pristine = '', binary = null, timer = 0, ready = false
  const arch = () => $('#tgt').value.split('-')[1]
  const load = () => { pristine = schismExample(`${$('#ex').value}.${arch()}.asm`); src.value = pristine; src.scrollTop = 0 }
  let lastArch = ''
  function retarget() {
    const moved = arch() !== lastArch
    lastArch = arch()
    if (!ready) return
    // Unedited samples follow the architecture; your own words are left alone.
    if (moved && src.value === pristine) load()
    assemble()
  }
  function setTarget(t) { $('#tgt').value = t; retarget() }
  window.setTarget = setTarget
  const el = (tag, text, cls) => { const n = document.createElement(tag); n.textContent = text; if (cls) n.className = cls; return n }

  function assemble() {
    const t0 = performance.now()
    const r = schismAssemble(src.value, $('#tgt').value)
    const ms = performance.now() - t0
    const j = JSON.parse(r.json)
    const frag = document.createDocumentFragment()
    binary = j.ok ? r.binary : null
    save.disabled = !j.ok
    if (!j.ok) {
      status.textContent = j.errors.length === 1 ? '1 heresy' : `${j.errors.length} heresies`
      for (const e of j.errors) {
        const row = el('div', '', 'heresy'), b = el('button', `line ${e.line}`)
        b.onclick = () => gotoLine(e.line)
        row.append(b, `  ${e.msg}`)
        frag.append(row)
      }
    } else {
      status.textContent = `${j.size.toLocaleString('en-US')} bytes in ${ms < 1 ? 'under 1' : Math.round(ms)} ms`
      for (const l of j.listing) {
        if (!l.hex) continue
        const hex = l.hex.length > 32 ? l.hex.slice(0, 30) + '..' : l.hex
        frag.append(el('span', l.addr.toString(16).padStart(9, '0') + '  '), el('b', hex.padEnd(34)), l.text.replace(/;.*$/, '').trim().replace(/\s+/g, ' ') + '\n')
      }
    }
    out.replaceChildren(frag)
    const os = $('#tgt').value.split('-')[0]
    $('#after').textContent = os === 'windows' ? 'Save it, then run it from a terminal so the window stays open.'
      : os === 'macos' ? 'Browsers strip the blessing from downloads. Restore it: chmod +x game && xattr -d com.apple.quarantine game && ./game'
      : 'Browsers strip the blessing from downloads. Restore it: chmod +x game && ./game'
  }
  function gotoLine(n) {
    const lines = src.value.split('\n'), at = lines.slice(0, n - 1).join('\n').length + (n > 1 ? 1 : 0)
    src.focus()
    src.setSelectionRange(at, at + (lines[n - 1] || '').length)
    src.scrollTop = Math.max(0, (n - 6) * parseFloat(getComputedStyle(src).lineHeight))
  }

  $('#tgt').value = `${hostOS}-${sect === 'arm' ? 'arm64' : 'x64'}`
  lastArch = arch()
  $('#tgt').onchange = retarget
  $('#ex').onchange = () => { if (ready) { load(); assemble() } }
  src.oninput = () => { clearTimeout(timer); timer = setTimeout(() => ready && assemble(), 200) }
  save.onclick = () => {
    const a = document.createElement('a'), win = $('#tgt').value.startsWith('windows')
    a.href = URL.createObjectURL(new Blob([binary], { type: 'application/octet-stream' }))
    a.download = win ? 'game.exe' : 'game'
    a.click()
    setTimeout(() => URL.revokeObjectURL(a.href), 1e4)
  }

  // The assembler is about four megabytes, so fetch it only when it is near.
  const wake = async () => {
    try {
      const go = new Go()
      const resp = await fetch('schism.wasm', { cache: 'no-cache' })
      if (!resp.ok) throw new Error(`the server answered ${resp.status}`)
      const { instance } = await WebAssembly.instantiate(await resp.arrayBuffer(), go.importObject)
      document.addEventListener('schism-ready', () => { ready = true; load(); assemble() }, { once: true })
      go.run(instance)
    } catch (e) {
      status.textContent = 'The assembler did not wake'
      out.textContent = `${e.message || e}\nReload to try again, or install it below.`
    }
  }
  const near = new IntersectionObserver((es) => { if (es.some((e) => e.isIntersecting)) { near.disconnect(); wake() } }, { rootMargin: '1200px' })
  near.observe($('#altar'))
}
