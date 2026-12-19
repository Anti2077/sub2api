import { readFileSync } from 'node:fs'
import tailwindConfig from '../tailwind.config.js'
import { darkTheme } from '../src/styles/dark-theme.mjs'

const colors = {
  white: '#ffffff',
  gray50: '#f9fafb',
  gray100: '#f3f4f6',
  gray500: '#6b7280',
  gray600: '#4b5563',
  gray700: '#374151',
  gray800: '#1f2937',
  gray900: '#111827',
  gray950: '#030712',
  ...Object.fromEntries(Object.entries(tailwindConfig.theme.extend.colors.dark).map(([step, hex]) => [`dark${step}`, hex])),
  primary50: '#f4f8fa',
  primary100: '#e8f1f5',
  primary300: '#b1d0dd',
  primary400: '#66a3bf',
  primary700: '#2d5b8b',
  primary800: '#284d74',
  primary900: '#23384f',
  emerald100: '#d1fae5',
  emerald300: '#6ee7b7',
  emerald400: '#34d399',
  emerald700: '#047857',
  emerald800: '#065f46',
  emerald900: '#064e3b',
  amber100: '#fef3c7',
  amber300: '#fcd34d',
  amber400: '#fbbf24',
  amber700: '#b45309',
  amber800: '#92400e',
  amber900: '#78350f',
  red100: '#fee2e2',
  red400: '#f87171',
  red300: '#fca5a5',
  red600: '#dc2626',
  red700: '#b91c1c',
  red800: '#991b1b',
  red900: '#7f1d1d',
  cyan400: '#22d3ee',
  cyan700: '#0e7490',
  purple300: '#d8b4fe',
  purple700: '#7e22ce',
  orange300: '#fdba74',
  orange700: '#c2410c',
  blue100: '#dbeafe',
  cyan100: '#cffafe',
  purple100: '#f3e8ff',
  orange100: '#ffedd5',
  stripe: '#635bff',
  stripeHover: '#5851ea',
  airwallexLight: '#14171a',
  airwallexLightHover: '#20252a',
  airwallexDark: '#7af0c4',
  airwallexDarkHover: '#62d9ad',
  alipay: '#00aeef',
  alipayHover: '#009dd6',
  alipayActive: '#008cbe',
  wxpay: '#2bb741',
  wxpayHover: '#24a038',
  wxpayActive: '#1d8a2f'
}

function parseHex(hex) {
  const normalized = hex.replace('#', '')
  const value = normalized.length === 3
    ? normalized.split('').map((part) => `${part}${part}`).join('')
    : normalized

  if (!/^[0-9a-f]{6}$/i.test(value)) {
    throw new Error(`Invalid hex color: ${hex}`)
  }

  return [0, 2, 4].map((offset) => Number.parseInt(value.slice(offset, offset + 2), 16) / 255)
}

function relativeLuminance(hex) {
  const [red, green, blue] = parseHex(hex).map((channel) => (
    channel <= 0.03928
      ? channel / 12.92
      : ((channel + 0.055) / 1.055) ** 2.4
  ))

  return 0.2126 * red + 0.7152 * green + 0.0722 * blue
}

function contrastRatio(foreground, background) {
  const foregroundLuminance = relativeLuminance(foreground)
  const backgroundLuminance = relativeLuminance(background)
  const lighter = Math.max(foregroundLuminance, backgroundLuminance)
  const darker = Math.min(foregroundLuminance, backgroundLuminance)

  return (lighter + 0.05) / (darker + 0.05)
}

function blend(foreground, background, opacity) {
  const foregroundChannels = parseHex(foreground)
  const backgroundChannels = parseHex(background)
  const channels = foregroundChannels.map((channel, index) => (
    Math.round((channel * opacity + backgroundChannels[index] * (1 - opacity)) * 255)
  ))

  return `#${channels.map((channel) => channel.toString(16).padStart(2, '0')).join('')}`
}

const checks = [
  ['body.light', 'gray800', 'gray50'],
  ['body.dark', 'dark100', 'dark950'],
  ['input.text.light', 'gray800', 'white'],
  ['input.text.dark', 'dark100', 'dark800'],
  ['input.placeholder.light', 'gray500', 'white'],
  ['input.placeholder.dark', darkTheme.content.muted, 'dark800'],
  ['group-actions.rest.light', 'gray700', 'white'],
  ['group-actions.rest.dark', 'dark200', 'gray900'],
  ['group-actions.edit-hover.light', 'primary700', 'gray100'],
  ['group-actions.edit-hover.dark', 'primary100', 'dark700'],
  ['group-actions.composite-routes-hover.light', 'cyan700', 'gray100'],
  ['group-actions.composite-routes-hover.dark', 'cyan100', 'dark700'],
  ['group-actions.rate-multiplier-hover.light', 'purple700', 'gray100'],
  ['group-actions.rate-multiplier-hover.dark', 'purple100', 'dark700'],
  ['group-actions.rpm-override-hover.light', 'orange700', 'gray100'],
  ['group-actions.rpm-override-hover.dark', 'orange100', 'dark700'],
  ['group-actions.delete-hover.light', 'red700', '#fef2f2'],
  ['group-actions.delete-hover.dark', 'red300', blend(colors.red900, colors.gray800, 0.2)],
  ['legacy-gray-500.dark', darkTheme.content.muted, 'dark900'],
  ['legacy-gray-400.dark', darkTheme.content.secondary, 'dark800'],
  ['text.sidebar-section.light', 'gray500', 'white'],
  ['text.sidebar-section.dark', darkTheme.content.muted, 'dark900'],
  ['text.error.light', 'red700', 'white'],
  ['text.code.light', 'primary800', 'gray100'],
  ['text.code.dark', 'primary100', 'dark800'],
  ['badge.primary.light', 'primary700', 'primary100'],
  ['badge.success.light', 'emerald700', 'emerald100'],
  ['badge.warning.light', 'amber700', 'amber100'],
  ['badge.danger.light', 'red700', 'red100'],
  ['table.header.dark', darkTheme.content.secondary, 'dark800'],
  ['table.cell.dark', 'dark100', 'dark900'],
  ['account-actions.rest.dark', 'dark100', 'dark900'],
  ['account-actions.hover.dark', 'primary100', 'dark700'],
  ['stat-icon.primary.dark', 'primary300', blend(colors.primary900, colors.dark800, 0.3)],
  ['stat-icon.success.dark', 'emerald300', blend(colors.emerald900, colors.dark800, 0.3)],
  ['stat-icon.warning.dark', 'amber300', blend(colors.amber900, colors.dark800, 0.3)],
  ['stat-icon.danger.dark', 'red300', blend(colors.red900, colors.dark800, 0.3)],
  ['button.primary.start', 'white', 'primary700'],
  ['button.primary.end', 'white', 'primary800'],
  ['button.primary.hover-end', 'white', 'primary900'],
  ['button.danger.start', 'white', 'red600'],
  ['button.danger.end', 'white', 'red700'],
  ['button.success.start', 'white', 'emerald700'],
  ['button.success.end', 'white', 'emerald800'],
  ['button.warning.start', 'white', 'amber700'],
  ['button.warning.end', 'white', 'amber800'],
  ['button.stripe', 'white', 'stripe'],
  ['button.stripe.hover', 'white', 'stripeHover'],
  ['button.airwallex.light', 'white', 'airwallexLight'],
  ['button.airwallex.light-hover', 'white', 'airwallexLightHover'],
  ['button.airwallex.dark', 'gray950', 'airwallexDark'],
  ['button.airwallex.dark-hover', 'gray950', 'airwallexDarkHover'],
  ['button.alipay', 'gray950', 'alipay'],
  ['button.alipay.hover', 'gray950', 'alipayHover'],
  ['button.alipay.active', 'gray950', 'alipayActive'],
  ['button.wxpay', 'gray950', 'wxpay'],
  ['button.wxpay.hover', 'gray950', 'wxpayHover'],
  ['button.wxpay.active', 'gray950', 'wxpayActive'],
  ['badge.primary.dark', 'primary100', blend(colors.primary900, colors.dark800, 0.3)],
  ['badge.success.dark', 'emerald100', blend(colors.emerald900, colors.dark800, 0.3)],
  ['badge.warning.dark', 'amber100', blend(colors.amber900, colors.dark800, 0.3)],
  ['badge.danger.dark', 'red100', blend(colors.red900, colors.dark800, 0.3)],
  ['semantic.primary-fallback.dark', 'primary100', 'dark700'],
  ['semantic.success-fallback.dark', 'emerald100', 'dark700'],
  ['semantic.warning-fallback.dark', 'amber100', 'dark700'],
  ['semantic.danger-fallback.dark', 'red100', 'dark700'],
  ['semantic.info-fallback.dark', 'blue100', 'dark700'],
  ['semantic.cyan-fallback.dark', 'cyan100', 'dark700'],
  ['semantic.purple-fallback.dark', 'purple100', 'dark700'],
  ['semantic.orange-fallback.dark', 'orange100', 'dark700']
]

for (const [role, foreground] of Object.entries(darkTheme.content)) {
  for (const [surface, background] of Object.entries(darkTheme.surface)) {
    checks.push([`role.${role}.${surface}.dark`, foreground, background])
  }
}
for (const state of ['success', 'warning', 'danger', 'info']) {
  checks.push([`status.${state}.dark`, darkTheme.status[state], darkTheme.status[`${state}-bg`]])
}
checks.push(
  ['button.primary.dark', 'white', darkTheme.control.action],
  ['button.primary.hover.dark', 'white', darkTheme.control['action-hover']],
  ['button.stripe.dark', 'white', colors.stripe],
  ['button.stripe.hover.dark', 'white', colors.stripeHover],
  ['legacy.dark400.hover', 'dark400', darkTheme.surface.hover],
  ['legacy.dark500.hover', 'dark500', darkTheme.surface.hover],
  ['legacy.primary400.hover', tailwindConfig.theme.extend.colors.primary[400], darkTheme.surface.hover]
)

const tideSheet = readFileSync(new URL('../src/styles/tide.css', import.meta.url), 'utf8')
function sheetColors(selector) {
  const block = tideSheet.split(`${selector} {`)[1].split('}')[0]
  return Object.fromEntries(Array.from(block.matchAll(/--([\w-]+):\s*(#[\da-f]{6});/gi), match => [match[1], match[2]]))
}
const lightRoles = sheetColors(':root')
const darkRoles = sheetColors('html.dark')
for (const [theme, roles, surface] of [['light', lightRoles, lightRoles.well], ['dark', darkRoles, darkTheme.surface.raised]]) {
  checks.push(
    [`solar.icon.${theme}`, roles['solar-ink'], roles['solar-wash'], 3],
    [`solar.label.${theme}`, roles['solar-ink'], surface],
    [`usage.accountCost.${theme}`, roles['solar-ink'], theme === 'dark' ? darkTheme.surface.card : lightRoles.panel],
    [`solar.meter.${theme}`, roles['solar-ink'], theme === 'dark' ? darkTheme.control.divider : lightRoles.line, 3]
  )
}
for (const stop of ['solar', 'solar-light']) checks.push([`launch.${stop}`, lightRoles.midnight, lightRoles[stop]])
for (const stop of ['action-start', 'action-end']) {
  checks.push([`access.text.${stop}`, 'white', lightRoles[stop]], [`access.icon.${stop}`, lightRoles['solar-light'], lightRoles[stop], 3])
}
for (const surface of ['paper', 'panel', 'well']) {
  for (const role of ['ink', 'muted', 'link', 'focus']) {
    checks.push([`tide.${role}.${surface}`, lightRoles[role], lightRoles[surface], role === 'focus' ? 3 : 4.5])
  }
}
checks.push(
  ['tide.ocean.light', 'white', tailwindConfig.theme.extend.colors.primary[600]],
  ['tide.field-line.light', lightRoles['field-line'], 'white', 3]
)

const boundaryChecks = Object.entries(darkTheme.surface).flatMap(([surface, background]) => [
  [`boundary.control.${surface}.dark`, darkTheme.control.border, background, 3],
  [`boundary.focus.${surface}.dark`, darkTheme.control.focus, background, 3]
])

const minimumRatio = 4.5
const failures = []

for (const [name, foregroundToken, backgroundToken, threshold = minimumRatio] of [...checks, ...boundaryChecks]) {
  const foreground = colors[foregroundToken] ?? foregroundToken
  const background = colors[backgroundToken] ?? backgroundToken
  const ratio = contrastRatio(foreground, background)
  const passes = ratio >= threshold

  console.log(`${passes ? 'PASS' : 'FAIL'} ${ratio.toFixed(2).padStart(5)}:1 ${name} (${foreground} on ${background})`)

  if (!passes) {
    failures.push({ name, ratio })
  }
}

if (failures.length > 0) {
  console.error(`\n${failures.length} contrast check(s) failed. Target for normal text: ${minimumRatio}:1.`)
  process.exitCode = 1
} else {
  console.log(`\nAll ${checks.length + boundaryChecks.length} contrast checks passed (text >= ${minimumRatio}:1; control/focus boundaries >= 3:1).`)
}
