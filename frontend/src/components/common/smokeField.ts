const symbols = '.,:;~+*ox%#@'
const inks = {
  dark: ['#6594c6', '#70acdf', '#85c7ea', '#9fdcec'],
  light: ['#476a99', '#345b8d', '#294f80', '#224671'],
}

type Puff = { left: number; top: number; radius: number; spin: number; drift: number; lift: number }

export function createSmokeField(width: number, height: number) {
  const unit = Math.max(width < 600 ? 7 : 7.8, Math.sqrt(width * height / 27500 / 1.46))
  const pitch = unit * 1.46
  const columns = Math.ceil(width / unit) + 2
  const rows = Math.ceil(height / pitch) + 3
  const size = columns * rows
  const scale = Math.min(1, width / 700 + 0.34, height / 720 + 0.24)
  const eddies: Puff[] = []
  const wind = new Float32Array(rows)
  const counterWind = new Float32Array(rows)
  const shear = new Float32Array(rows)
  const curl = new Float32Array(rows)
  const lift = new Float32Array(columns)
  const roll = new Float32Array(columns)
  const twist = new Float32Array(columns)
  const grain = new Float32Array(size)
  const mask = new Float32Array(columns)
  let dye = new Float32Array(size)
  let next = new Float32Array(size)
  let seconds = 0

  for (let index = 0; index < size; index++) {
    grain[index] = (((index * 1103515245) ^ (index * 5212769)) >>> 0) / 4294967296 - 0.5
  }
  for (let column = 0; column < columns; column++) {
    const side = Math.abs(2 * column / (columns - 1) - 1)
    mask[column] = 0.56 + 0.44 * Math.min(1, side * side * 1.8)
  }

  function add(left: number, top: number, radius: number, strength: number) {
    const minRow = Math.max(1, Math.floor((top - radius) / pitch) + 1)
    const maxRow = Math.min(rows - 1, Math.ceil((top + radius) / pitch) + 1)
    const minColumn = Math.max(1, Math.floor((left - radius) / unit) + 1)
    const maxColumn = Math.min(columns - 2, Math.ceil((left + radius) / unit) + 1)
    for (let row = minRow; row <= maxRow; row++) {
      const vertical = ((row - 1) * pitch - top) / radius
      for (let column = minColumn; column <= maxColumn; column++) {
        const horizontal = ((column - 1) * unit - left) / radius
        const weight = 1 - horizontal * horizontal - vertical * vertical
        if (weight <= 0) continue
        const index = row * columns + column
        dye[index] = Math.min(1.2, dye[index] + strength * weight * weight)
      }
    }
  }

  function stir(left: number, top: number, across: number, down: number, burst: boolean) {
    const length = Math.hypot(across, down)
    const radius = (burst ? 128 : 94 + Math.min(22, length * 0.48)) * scale
    const strength = burst ? 1.12 : 0.19
    const portions = Math.min(10, 1 + Math.floor(length / (radius * 0.4)))
    for (let part = 0; part < portions; part++) {
      add(left - across * part / portions, top - down * part / portions, radius, strength)
    }
    const direction = Math.atan2(down, across)
    const speed = Math.min(72 * scale, length * 1.65)
    for (const sign of [-1, 1]) {
      eddies.push({
        left: left - Math.sin(direction) * radius * 0.45 * sign,
        top: top + Math.cos(direction) * radius * 0.45 * sign,
        radius: radius * 1.46, spin: sign * (burst ? 300 : 112) * scale,
        drift: Math.cos(direction) * speed, lift: Math.sin(direction) * speed - (burst ? 58 : 0),
      })
    }
    if (eddies.length > 8) eddies.splice(0, 2)
  }

  function advance(delta: number) {
    seconds += delta
    const fade = Math.exp(-delta * 0.22)
    const altitude = seconds * 52 * scale
    const spread = Math.min(160, width * 0.145)
    for (const sign of [-1, 1]) {
      const origin = sign < 0 ? 0 : width
      const phase = seconds * (0.83 + 0.13 * sign) + sign * 2.45
      const offset = spread * (0.86 + 0.25 * Math.sin(phase) + 0.08 * Math.sin(phase * 2.7))
      const radius = Math.max(2.7 * unit, scale * (37 + 6 * Math.sin(phase * 1.4)))
      add(origin - sign * offset, height + 0.5 * pitch, radius, delta * (1.1 + 0.28 * Math.cos(phase * 2)))
    }
    for (let column = 1; column < columns - 1; column++) {
      const across = column * unit / scale
      lift[column] = Math.sin(across / 42 + seconds * 0.65)
      roll[column] = Math.cos(across / 34 - seconds * 0.54)
      twist[column] = Math.sin(across / 34 - seconds * 0.54)
    }
    for (let row = 1; row < rows - 1; row++) {
      const up = (row * pitch + altitude) / scale
      wind[row] = 26 * Math.sin(up / 63 - seconds * 0.41) + 13 * Math.cos(up / 32 + seconds * 0.84)
      counterWind[row] = 29 * Math.cos(up / 72 + seconds * 0.36) - 14 * Math.sin(up / 39 - seconds * 0.42)
      shear[row] = Math.sin(up / 34 + seconds * 0.32)
      curl[row] = Math.cos(up / 34 + seconds * 0.32)
    }
    for (let row = 1; row < rows - 1; row++) {
      const top = (row - 1) * pitch
      for (let column = 1; column < columns - 1; column++) {
        const index = row * columns + column
        const draft = wind[row] + (counterWind[row] - wind[row]) * column / columns
        let across = (draft + 47 * roll[column] * shear[row]) * scale
        let down = (-55 - 18 * lift[column] - 13 * dye[index] - 47 * twist[column] * curl[row]) * scale
        for (const eddy of eddies) {
          const vertical = (top - eddy.top) / eddy.radius
          if (Math.abs(vertical) >= 1) continue
          const horizontal = ((column - 1) * unit - eddy.left) / eddy.radius
          const weight = 1 - horizontal * horizontal - vertical * vertical
          if (weight <= 0) continue
          across += weight * (eddy.drift - vertical * eddy.spin)
          down += weight * (eddy.lift + horizontal * eddy.spin)
        }
        const sourceCol = Math.min(columns - 1.01, Math.max(0, column - delta * across / unit))
        const sourceRow = Math.min(rows - 1.01, Math.max(0, row - delta * down / pitch))
        const left = Math.floor(sourceCol)
        const upper = Math.floor(sourceRow)
        const start = upper * columns + left
        const horizontal = sourceCol - left
        const vertical = sourceRow - upper
        const above = dye[start] + horizontal * (dye[start + 1] - dye[start])
        const below = dye[start + columns] + horizontal * (dye[start + columns + 1] - dye[start + columns])
        next[index] = (above + vertical * (below - above)) * fade
      }
    }
    const previous = dye
    dye = next
    next = previous
    const friction = Math.exp(-delta * 2.4)
    for (let index = eddies.length - 1; index >= 0; index--) {
      const eddy = eddies[index]
      eddy.left += eddy.drift * delta * 0.5
      eddy.top += (eddy.lift * 0.55 - 47 * scale) * delta
      eddy.radius += delta * 20
      eddy.spin *= friction
      eddy.lift *= friction
      eddy.drift *= friction
      if (Math.abs(eddy.spin) < 3) eddies.splice(index, 1)
    }
  }

  function draw(context: CanvasRenderingContext2D, dark: boolean) {
    const colors = dark ? inks.dark : inks.light
    context.clearRect(0, 0, width, height)
    context.font = `${Math.min(15, unit * 1.55)}px ui-monospace, SFMono-Regular, Consolas, monospace`
    context.textBaseline = 'middle'
    context.textAlign = 'center'
    for (let row = 1; row < rows - 1; row++) {
      const top = (row - 1) * pitch
      const veil = Math.min(1, (top + 8) / 76)
      for (let column = 1; column < columns - 1; column++) {
        const density = dye[row * columns + column]
        if (density < 0.029) continue
        const amount = Math.min(1, Math.sqrt(density) * 1.03)
        const tier = Math.min(3, Math.floor(amount * 4))
        context.fillStyle = colors[tier]
        context.globalAlpha = (0.53 + 0.47 * amount) * mask[column] * veil
        const level = Math.floor((amount - 0.16) * 13 + grain[row * columns + column] * 1.6)
        context.fillText(symbols[Math.min(symbols.length - 1, Math.max(0, level))], (column - 1) * unit, top)
      }
    }
    context.globalAlpha = 1
  }

  for (let step = 0; step < 60; step++) advance(0.16)
  return { advance, draw, stir }
}
