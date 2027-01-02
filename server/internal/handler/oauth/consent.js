// Turns the list of assets into a box to search in. The checkboxes stay in the form and are what
// it sends; without this script they are shown as they are.
(() => {
  'use strict'
  const list = document.getElementById('asset-list')
  if (!list) return
  const boxes = [...list.querySelectorAll('input')]
  const make = (tag, className, attributes) => {
    const e = document.createElement(tag)
    e.className = className
    for (const [k, v] of Object.entries(attributes || {})) e.setAttribute(k, v)
    return e
  }
  const combo = make('div', 'combo')
  const field = make('div', 'field')
  const search = make('input', '', {
    type: 'text', role: 'combobox', 'aria-label': 'Search assets', 'aria-controls': 'asset-options', 'aria-expanded': 'false',
    'aria-autocomplete': 'list', placeholder: 'Search assets', autocomplete: 'off', autocapitalize: 'none', spellcheck: 'false',
  })
  const options = make('ul', 'options', { id: 'asset-options', role: 'listbox', 'aria-label': 'Assets', 'aria-multiselectable': 'true' })
  const none = make('p', 'options sub')
  none.textContent = 'No match'
  let shown = [] // the checkboxes that match, in order
  let active = -1 // the one the arrow keys are on
  let open = false

  let drawn = '' // the choice the chips show
  // Only when the choice changes: leaving the box for a chip's button must not replace that button.
  const drawChips = () => {
    const chosen = boxes.filter((b) => b.checked)
    const now = chosen.map((b) => b.value).join('\n')
    if (now === drawn) return
    drawn = now
    field.querySelectorAll('.chip').forEach((chip) => chip.remove())
    for (const box of chosen) {
      const chip = make('span', 'chip')
      const remove = make('button', '', { type: 'button', 'aria-label': 'Remove ' + box.value })
      remove.textContent = '×'
      remove.addEventListener('click', () => {
        box.checked = false
        draw()
        search.focus()
      })
      chip.append(box.value, remove)
      field.insertBefore(chip, search)
    }
  }
  const draw = () => {
    drawChips()
    const word = search.value.trim().toLowerCase()
    shown = boxes.filter((b) => b.value.toLowerCase().includes(word))
    active = Math.min(active, shown.length - 1)
    options.replaceChildren(...shown.map((box, i) => {
      const option = make('li', i === active ? 'active' : '', { id: 'asset-option-' + i, role: 'option', 'aria-selected': String(box.checked) })
      option.textContent = box.value
      option.addEventListener('click', () => toggle(i))
      return option
    }))
    options.hidden = !open || shown.length === 0
    none.hidden = !open || shown.length > 0
    search.setAttribute('aria-expanded', String(!options.hidden))
    if (open && active >= 0) {
      search.setAttribute('aria-activedescendant', 'asset-option-' + active)
      options.children[active].scrollIntoView({ block: 'nearest' })
    } else search.removeAttribute('aria-activedescendant')
  }
  const show = (on) => {
    open = on
    if (!on) active = -1
    draw()
  }
  const toggle = (i) => {
    shown[i].checked = !shown[i].checked
    active = i
    if (search.value) {
      const box = shown[i]
      search.value = ''
      active = boxes.indexOf(box)
    }
    draw()
  }

  search.addEventListener('input', () => {
    active = search.value.trim() ? 0 : -1
    show(true)
  })
  search.addEventListener('click', () => show(true))
  search.addEventListener('blur', () => show(false))
  search.addEventListener('keydown', (e) => {
    if (e.isComposing) return
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      const step = e.key === 'ArrowDown' ? 1 : -1
      const last = shown.length - 1
      if (!open) active = step > 0 ? 0 : last
      else active = active < 0 && step < 0 ? last : Math.max(0, Math.min(last, active + step))
      show(true)
    } else if (e.key === 'Enter') {
      e.preventDefault() // never sends the form from here
      if (open && shown[active]) toggle(active)
    } else if (e.key === 'Escape' && open) {
      e.preventDefault()
      show(false)
    }
  })
  // Choosing with the mouse leaves the focus in the box.
  for (const e of [options, none]) e.addEventListener('mousedown', (event) => event.preventDefault())
  addEventListener('pageshow', draw) // the browser may have put earlier choices back

  field.append(search)
  combo.append(field, options, none)
  list.after(combo)
  list.hidden = true
  draw()
})()
