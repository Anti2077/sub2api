type Paint = CanvasRenderingContext2D
type Frame = (seconds: number) => void
type SkyPoint = { left: number; top: number }
type SaturnCell = SkyPoint & {
  ring: boolean
  along: number
  across: number
  angle: number
  depth: number
  light: number
}
type Star = SkyPoint & { phase: number }
const turn = Math.PI * 2
const clamp = (value: number) => Math.max(0, Math.min(1, value))

function noise(index: number) {
  const value = Math.sin(index * 78.233 + 17.44) * 15731.743
  return value - Math.floor(value)
}

export function saturn(context: Paint, width: number, height: number): Frame {
  const narrow = width <= 704
  const radius = narrow ? Math.min(width * .242, height * .39) : Math.min(width * .159, height * .31)
  const centerX = width * (narrow ? .5 : .752)
  const centerY = height * (narrow ? .5 : .514)
  const pitch = Math.max(3.2, radius / 30, width / 214, height / 162)
  const palette = ['#703606', '#a45110', '#d57819', '#f29b31', '#ffb64e', '#ffcd77', '#ffda8c', '#ffe6a8', '#fff0c6', '#fff5dc']
  const bands: number[][] = palette.map(() => [])
  const cells: SaturnCell[] = []
  const stars: Star[] = []
  const tilt = .198
  const cosine = Math.cos(tilt)
  const sine = Math.sin(tilt)
  const spread = .402
  for (let top = pitch / 2; top < height; top += pitch) {
    for (let left = pitch / 2; left < width; left += pitch) {
      const horizontal = (left - centerX) / radius
      const vertical = (top - centerY) / radius
      const along = horizontal * cosine + vertical * sine
      const across = vertical * cosine - horizontal * sine
      const globe = along ** 2 + (across / .936) ** 2
      const orbit = Math.hypot(along, across / spread)
      const dust = noise(left * 17 + top * 31)
      const onRing = orbit > 1.27 && orbit < 2.34 && (across > 0 || globe > 1)
      if (onRing) {
        const angle = Math.atan2(across / spread, along)
        const gap = orbit > 1.84 && orbit < 1.94 || orbit > 2.17 && orbit < 2.21
        const grain = .68 + .18 * Math.cos(orbit * 67) + .14 * Math.cos(orbit * 124) + .24 * dust
        cells.push({ left, top, ring: true, along, across, angle, depth: orbit, light: gap ? .09 : grain })
      } else if (globe <= 1) {
        const depth = Math.sqrt(1 - globe)
        const latitude = across - .38 * depth
        const angle = Math.atan2(along, depth)
        cells.push({ left, top, ring: false, along, across: latitude, angle, depth, light: .93 + .07 * dust })
      } else if (dust > .997) {
        stars.push({ left, top, phase: dust * 2700 })
      }
    }
  }
  function dot(left: number, top: number, size: number) {
    context.moveTo(left + size, top)
    context.arc(left, top, size, 0, turn)
  }
  return seconds => {
    context.clearRect(0, 0, width, height)
    const phase = seconds * .52
    const sun = .48 + .39 * Math.sin(phase - .55)
    const shadow = .37 * Math.sin(phase) - .11
    for (const band of bands) band.length = 0
    for (const cell of cells) {
      const { along, across, angle, depth } = cell
      let value: number
      if (cell.ring) {
        const drift = angle - seconds * .63 / depth ** 1.5
        const streams = .84 + .24 * Math.sin(9 * drift + depth * 13) + .15 * Math.sin(21 * drift - depth * 4)
        const eclipse = along < 0 ? clamp((Math.abs(across / spread - shadow * along) - .54) * 5) : 1
        value = cell.light * streams * (.16 + .94 * eclipse)
      } else {
        const longitude = angle - seconds * .56
        const belt = across + .035 * Math.sin(4 * longitude + across * 8) + .012 * Math.cos(9 * longitude)
        const clouds = .84 + .23 * Math.sin(19 * belt) + .13 * Math.cos(43 * belt) + .08 * Math.cos(81 * belt)
        const daylight = clamp(.72 * along + sun * depth - .26 * across + .09)
        const stripe = Math.abs(across + .2 - .11 * Math.cos(phase))
        const shade = stripe < .12 && stripe > .035 ? .52 : 1
        value = cell.light * (.055 + daylight * 1.22 * clouds * shade)
      }
      bands[Math.round(clamp(value) * 9)].push(cell.left, cell.top)
    }
    bands.forEach((points, index) => {
      const size = pitch * (.071 + .415 * index / 9)
      context.fillStyle = palette[index]
      context.beginPath()
      for (let offset = 0; offset < points.length; offset += 2) dot(points[offset], points[offset + 1], size)
      context.fill()
    })
    context.fillStyle = '#c3d9ff'
    context.beginPath()
    for (const star of stars) dot(star.left, star.top, pitch * (.14 + .06 * Math.sin(star.phase + seconds * 1.7)))
    context.fill()
    const orbitPhase = seconds * .53 + .68
    const moonX = centerX + radius * 1.59 * Math.sin(orbitPhase)
    const moonY = centerY - radius * (1.24 * Math.cos(orbitPhase) + .18 * Math.sin(orbitPhase))
    context.fillStyle = '#ebf4ff'
    context.beginPath()
    for (let row = -3; row <= 3; row++) {
      for (let column = -3; column <= 3; column++) {
        const distance = Math.hypot(column, row)
        if (distance < 3) dot(moonX + column * pitch, moonY + row * pitch, pitch * (.47 - .029 * distance ** 2 + .055 * column))
      }
    }
    context.fill()
  }
}

export function tunnel(context: Paint, width: number, height: number): Frame {
  const size = Math.min(width, height)
  const point = (depth: number, angle: number) => {
    const scale = .074 * Math.exp(2.69 * depth)
    const bend = .26 * Math.sin(depth * Math.PI)
    return [width * (.57 - depth * .16) + size * scale * Math.cos(angle + bend),
      height * (.47 + depth * depth * .18) + size * scale * .72 * Math.sin(angle + bend)] as const
  }
  return seconds => {
    context.clearRect(0, 0, width, height)
    context.lineWidth = .8
    context.strokeStyle = '#548fe460'
    context.beginPath()
    for (let spoke = 0; spoke < 46; spoke++) {
      const angle = turn * spoke / 46
      context.moveTo(...point(0, angle))
      for (let step = 1; step <= 20; step++) context.lineTo(...point(step / 20, angle))
    }
    context.stroke()
    for (let ring = 0; ring < 25; ring++) {
      const depth = (ring + seconds * .76) % 25 / 25
      const scale = size * .074 * Math.exp(2.69 * depth)
      context.globalAlpha = clamp(depth * 7) * (1 - depth ** 3)
      context.strokeStyle = ring % 5 === 0 ? '#90caff' : '#437ac3'
      context.beginPath()
      context.ellipse(width * (.57 - depth * .16), height * (.47 + depth * depth * .18), scale, scale * .72, 0, 0, turn)
      context.stroke()
    }
    for (let index = 0; index < 86; index++) {
      const depth = (noise(index) + seconds * (.025 + .05 * noise(index + 90))) % 1
      const angle = turn * (index % 46) / 46
      context.globalAlpha = clamp(depth * 8) * clamp((1 - depth) * 5)
      context.strokeStyle = index % 6 === 0 ? '#ffc879' : '#d9f5ff'
      context.lineWidth = 1 + depth
      context.beginPath()
      context.moveTo(...point(depth, angle))
      context.lineTo(...point(depth + .013, angle))
      context.stroke()
    }
    context.globalAlpha = 1
  }
}
