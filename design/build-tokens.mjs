// Генератор дизайн-токенов из design/tokens.json.
// Запуск: node design/build-tokens.mjs →
//   web/src/shared/ui/tokens.css (веб),
//   design/generated/UniTrackTokens.kt (Android Jetpack Compose),
//   design/generated/UniTrackTokens.swift (iOS SwiftUI).

import { readFileSync, writeFileSync, mkdirSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const HEADER = '/* Сгенерировано из design/tokens.json командой `task gen`. Не править руками. */';

/**
 * Рекурсивно превращает вложенный объект токенов в список пар [имя, значение].
 * Имя переменной — путь по ключам через дефис: color.green.600 → --color-green-600.
 * @param {Record<string, unknown>} node
 * @param {string[]} path
 * @returns {Array<[string, string]>}
 */
function flatten(node, path = []) {
  const out = [];
  for (const [key, value] of Object.entries(node)) {
    const next = [...path, key];
    if (value !== null && typeof value === 'object') {
      out.push(...flatten(/** @type {Record<string, unknown>} */ (value), next));
    } else {
      out.push([`--${next.join('-')}`, String(value)]);
    }
  }
  return out;
}

/**
 * @param {Record<string, unknown>} tokens
 * @returns {string} содержимое tokens.css
 */
export function tokensToCss(tokens) {
  const vars = flatten(tokens).sort(([a], [b]) => a.localeCompare(b, 'en'));
  const body = vars.map(([name, value]) => `  ${name}: ${value};`).join('\n');
  return `${HEADER}\n:root {\n${body}\n}\n`;
}

function toCamelCase(parts) {
  return parts
    .map((part, idx) => {
      const clean = part.replace(/[^a-zA-Z0-9]/g, '');
      if (!clean) return '';
      if (idx === 0) return clean.charAt(0).toLowerCase() + clean.slice(1);
      return clean.charAt(0).toUpperCase() + clean.slice(1);
    })
    .join('');
}

function parseColor(raw) {
  const value = String(raw).trim();
  const hex6 = value.match(/^#([0-9a-fA-F]{6})$/);
  if (hex6) {
    const n = parseInt(hex6[1], 16);
    return { a: 255, r: (n >> 16) & 255, g: (n >> 8) & 255, b: n & 255 };
  }
  const hex8 = value.match(/^#([0-9a-fA-F]{8})$/);
  if (hex8) {
    const n = parseInt(hex8[1], 16);
    return { r: (n >>> 24) & 255, g: (n >>> 16) & 255, b: (n >>> 8) & 255, a: n & 255 };
  }
  const rgbModern = value.match(/^rgb\(\s*(\d+)\s+(\d+)\s+(\d+)(?:\s*\/\s*([\d.]+)(%?))?\s*\)$/i);
  if (rgbModern) {
    const alphaRaw = rgbModern[4] ? Number(rgbModern[4]) : 1;
    const alpha = rgbModern[5] === '%' ? alphaRaw / 100 : alphaRaw;
    return {
      r: Number(rgbModern[1]),
      g: Number(rgbModern[2]),
      b: Number(rgbModern[3]),
      a: Math.round(Math.min(1, Math.max(0, alpha)) * 255),
    };
  }
  const rgbLegacy = value.match(/^rgba?\(\s*(\d+)\s*,\s*(\d+)\s*,\s*(\d+)(?:\s*,\s*([\d.]+))?\s*\)$/i);
  if (rgbLegacy) {
    const alpha = rgbLegacy[4] !== undefined ? Number(rgbLegacy[4]) : 1;
    return {
      r: Number(rgbLegacy[1]),
      g: Number(rgbLegacy[2]),
      b: Number(rgbLegacy[3]),
      a: Math.round(Math.min(1, Math.max(0, alpha)) * 255),
    };
  }
  return null;
}

function parsePx(raw) {
  const match = String(raw).trim().match(/^(-?\d+(?:\.\d+)?)px$/);
  return match ? Number(match[1]) : null;
}

function splitMobileTokens(tokens) {
  const vars = flatten(tokens).sort(([a], [b]) => a.localeCompare(b, 'en'));
  const colors = [];
  const dimens = [];
  const fontSizes = [];
  for (const [cssVar, value] of vars) {
    const parts = cssVar.replace(/^--/, '').split('-');
    const kind = parts[0];
    if (kind === 'color') {
      const rgba = parseColor(value);
      if (rgba) colors.push({ name: toCamelCase(parts.slice(1)), rgba });
    } else if (kind === 'radius' || kind === 'space') {
      const px = parsePx(value);
      if (px !== null) dimens.push({ name: toCamelCase(parts), px });
    } else if (kind === 'font' && parts[1] === 'size') {
      const px = parsePx(value);
      if (px !== null) fontSizes.push({ name: toCamelCase(['font', ...parts.slice(2)]), px });
    }
  }
  return { colors, dimens, fontSizes };
}

function formatHexByte(n) {
  return n.toString(16).toUpperCase().padStart(2, '0');
}

function formatUnit(n) {
  return Number.isInteger(n) ? `${n}.0` : `${n}`;
}

export function tokensToKotlin(tokens) {
  const { colors, dimens, fontSizes } = splitMobileTokens(tokens);
  const colorLines = colors
    .map(({ name, rgba }) => {
      const argb = `${formatHexByte(rgba.a)}${formatHexByte(rgba.r)}${formatHexByte(rgba.g)}${formatHexByte(rgba.b)}`;
      return `    val ${name} = Color(0x${argb})`;
    })
    .join('\n');
  const dimenLines = [...dimens, ...fontSizes]
    .map(({ name, px }) => {
      const unit = name.startsWith('font') ? 'sp' : 'dp';
      return `    val ${name} = ${px}.${unit}`;
    })
    .join('\n');

  return [
    '// Сгенерировано из design/tokens.json командой `node design/build-tokens.mjs`. Не править руками.',
    'package unitrack.design.tokens',
    '',
    'import androidx.compose.ui.graphics.Color',
    'import androidx.compose.ui.unit.dp',
    'import androidx.compose.ui.unit.sp',
    '',
    'object UniTrackColors {',
    colorLines,
    '}',
    '',
    'object UniTrackDimens {',
    dimenLines,
    '}',
    '',
  ].join('\n');
}

export function tokensToSwift(tokens) {
  const { colors, dimens, fontSizes } = splitMobileTokens(tokens);
  const colorLines = colors
    .map(({ name, rgba }) => {
      const r = (rgba.r / 255).toFixed(4);
      const g = (rgba.g / 255).toFixed(4);
      const b = (rgba.b / 255).toFixed(4);
      const a = (rgba.a / 255).toFixed(4);
      return `    public static let ${name} = Color(.sRGB, red: ${r}, green: ${g}, blue: ${b}, opacity: ${a})`;
    })
    .join('\n');
  const dimenLines = [...dimens, ...fontSizes]
    .map(({ name, px }) => `    public static let ${name}: CGFloat = ${formatUnit(px)}`)
    .join('\n');

  return [
    '// Сгенерировано из design/tokens.json командой `node design/build-tokens.mjs`. Не править руками.',
    'import SwiftUI',
    '',
    'public enum UniTrackColors {',
    colorLines,
    '}',
    '',
    'public enum UniTrackDimens {',
    dimenLines,
    '}',
    '',
  ].join('\n');
}

const isMain = process.argv[1] && import.meta.url === pathToFileURL(resolve(process.argv[1])).href;

if (isMain) {
  const here = dirname(fileURLToPath(import.meta.url));
  const source = resolve(here, 'tokens.json');
  const cssTarget = resolve(here, '..', 'web', 'src', 'shared', 'ui', 'tokens.css');
  const ktTarget = resolve(here, 'generated', 'UniTrackTokens.kt');
  const swiftTarget = resolve(here, 'generated', 'UniTrackTokens.swift');
  const tokens = JSON.parse(readFileSync(source, 'utf8'));

  mkdirSync(dirname(cssTarget), { recursive: true });
  writeFileSync(cssTarget, tokensToCss(tokens));
  mkdirSync(dirname(ktTarget), { recursive: true });
  writeFileSync(ktTarget, tokensToKotlin(tokens));
  writeFileSync(swiftTarget, tokensToSwift(tokens));

  console.log(`tokens.css: записано ${flatten(tokens).length} переменных → ${cssTarget}`);
  console.log(`UniTrackTokens.kt → ${ktTarget}`);
  console.log(`UniTrackTokens.swift → ${swiftTarget}`);
}
