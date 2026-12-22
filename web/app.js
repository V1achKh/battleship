const $ = selector => document.querySelector(selector)
const messages = {
  room_not_found: 'Комната не найдена',
  room_full: 'В комнате уже два игрока',
  unauthorized: 'Сессия истекла',
  stale_version: 'Поле изменилось, обновляем',
  invalid_code: 'Проверьте код комнаты',
  not_your_turn: 'Сейчас ход соперника',
  already_shot: 'Вы уже стреляли в эту клетку'
}
let socket, state, retry, noticeTimer
let pending = false

function notify(text) {
  clearTimeout(noticeTimer)
  $('#notice').textContent = text
  if (text) noticeTimer = setTimeout(() => notify(''), 4000)
}

function drawBoard(id, rows, active) {
  const board = $(id)
  board.replaceChildren()
  const letters = 'АБВГДЕЖЗИК'
  const symbols = { '.': '', S: '', X: '×', '#': '■', o: '•' }
  const styles = { S: 'ship', X: 'hit', '#': 'sunk' }
  for (const title of ' ' + letters) {
    const label = document.createElement('label')
    label.textContent = title
    board.append(label)
  }
  rows.forEach((row, y) => {
    const label = document.createElement('label')
    label.textContent = y + 1
    board.append(label)
    Array.from(row).forEach((value, x) => {
      const cell = document.createElement('button')
      cell.className = 'cell ' + (styles[value] || '')
      cell.textContent = symbols[value]
      cell.disabled = !active || value !== '.'
      cell.setAttribute('aria-label', letters[x] + (y + 1))
      cell.onclick = () => {
        if (pending || socket.readyState !== WebSocket.OPEN) return
        pending = true
        socket.send(JSON.stringify({ type: 'shot', x, y, version: state.version }))
        render()
      }
      board.append(cell)
    })
  })
}

function render() {
  $('#lobby').hidden = !!state
  $('#game').hidden = !state
  if (!state) return
  const { own, enemy, status, code, turn, winner, you } = state
  const active = status === 'playing' && turn === you && !pending
  $('#copy').textContent = 'Код ' + code + '  ⧉'
  let title = turn === you ? 'Ваш ход' : 'Ход соперника'
  if (status === 'waiting') title = 'Ждём соперника. Отправьте другу код комнаты'
  if (status === 'finished') title = winner === you ? 'Вы победили!' : 'Победил соперник'
  $('#status').textContent = title
  $('#ours').textContent = (own.join('').match(/S/g) || []).length + ' / 20 палуб'
  $('#theirs').textContent = (20 - (enemy.join('').match(/[X#]/g) || []).length) + ' / 20 палуб'
  drawBoard('#own', own, false)
  drawBoard('#enemy', enemy, active)
}

function reset() {
  clearTimeout(retry)
  socket?.close()
  socket = null
  state = null
  sessionStorage.removeItem('fleet')
  render()
}

function connect(command) {
  clearTimeout(retry)
  socket?.close()
  const ws = new WebSocket((location.protocol === 'https:' ? 'wss://' : 'ws://') + location.host + '/ws')
  socket = ws
  ws.onopen = () => {
    if (socket === ws) ws.send(JSON.stringify(command))
  }
  ws.onmessage = event => {
    if (socket !== ws) return
    const data = JSON.parse(event.data)
    pending = false
    if (data.type === 'error') {
      notify(messages[data.error] || data.message || 'Команда отклонена. Попробуйте ещё раз')
      if (['unauthorized', 'room_not_found'].includes(data.error)) return reset()
      if (sessionStorage.fleet && data.error === 'game_unavailable') {
        pending = true
        retry = setTimeout(() => connect(JSON.parse(sessionStorage.fleet)), 2500)
      }
      render()
      return
    }
    notify('')
    state = data.state
    if (data.token) {
      sessionStorage.fleet = JSON.stringify({ type: 'resume', code: state.code, token: data.token })
    }
    render()
  }
  ws.onclose = () => {
    if (socket !== ws) return
    if (!sessionStorage.fleet) return notify('Нет связи с сервером')
    pending = true
    render()
    notify('Восстанавливаем соединение…')
    retry = setTimeout(() => connect(JSON.parse(sessionStorage.fleet)), 1500)
  }
}

$('#rules').onclick = () => $('dialog').showModal()
$('#create').onclick = () => connect({ type: 'create' })
$('#join').onsubmit = event => {
  event.preventDefault()
  connect({ type: 'join', code: $('input').value.trim().toUpperCase() })
}
$('#leave').onclick = reset
$('#copy').onclick = async () => {
  try {
    await navigator.clipboard.writeText(state.code)
    notify('Код скопирован')
  } catch {
    notify('Код комнаты ' + state.code)
  }
}
if (sessionStorage.fleet) connect(JSON.parse(sessionStorage.fleet))

// Radar grid and fleet silhouettes on the lobby chart.
function radar() {
  const ctx = $('canvas').getContext('2d')
  ctx.translate(560, 560)
  const circle = radius => {
    ctx.beginPath()
    ctx.arc(0, 0, radius, 0, Math.PI * 2)
  }
  ctx.strokeStyle = '#34545a'
  ctx.lineWidth = 2
  for (let r = 100; r <= 500; r += 100) {
    circle(r)
    ctx.stroke()
  }
  for (let i = 0; i < 180; i++) {
    ctx.beginPath()
    ctx.moveTo(522, 0)
    ctx.lineTo(i % 15 === 0 ? 0 : i % 5 === 0 ? 496 : 512, 0)
    ctx.stroke()
    ctx.rotate(Math.PI / 90)
  }
  const sweep = ctx.createConicGradient(-.62, 0, 0)
  sweep.addColorStop(0, '#bbff7000')
  sweep.addColorStop(.72, '#bbff7000')
  sweep.addColorStop(1, '#bbff7066')
  ctx.fillStyle = sweep
  circle(500)
  ctx.fill()
  ctx.rotate(-.62)
  ctx.fillStyle = '#c1fc69'
  ctx.fillRect(0, -2, 500, 4)
  for (const [x,y,size] of [[-255,-72,.58],[75,-120,1],[190,150,.7]]) {
    ctx.save()
    ctx.translate(x,y)
    ctx.rotate(.27)
    ctx.scale(size,size)
    ctx.fillStyle = '#85d0c8'
    ctx.strokeStyle = '#143139'
    ctx.lineWidth = 6
    const hull = new Path2D('M0 -216 Q53 -159 50 -30 L45 166 Q0 200 -45 166 L-50 -30 Q-53 -159 0 -216')
    ctx.fill(hull)
    ctx.stroke(hull)
    ctx.fillStyle = '#245157'
    ctx.fillRect(-32,-64,64,137)
    ctx.fillStyle = '#aff1da'
    ctx.fillRect(-23,-53,46,41)
    ctx.fillRect(-17,5,34,52)
    for (const pos of [-106,115]) {
      ctx.save()
      ctx.translate(0,pos)
      if (pos > 0) ctx.rotate(Math.PI)
      circle(23)
      ctx.fill()
      ctx.stroke()
      ctx.fillStyle = '#163438'
      ctx.fillRect(-10,-61,6,54)
      ctx.fillRect(4,-61,6,54)
      ctx.restore()
    }
    ctx.restore()
  }
  for (const [x,y] of [[326,-50],[-320,173],[67,-355]]) {
    ctx.save()
    ctx.translate(x,y)
    ctx.strokeStyle = ctx.fillStyle = '#c1fc69'
    circle(10)
    ctx.fill()
    circle(24)
    ctx.stroke()
    ctx.restore()
  }
}
radar()
