import { test } from 'node:test';
import assert from 'node:assert/strict';
import { tokensToCss, tokensToKotlin, tokensToSwift } from './build-tokens.mjs';

test('вложенные ключи становятся переменными через дефис', () => {
  const css = tokensToCss({ color: { green: { 600: '#16A964' } }, radius: { sm: '6px' } });
  assert.match(css, /--color-green-600: #16A964;/);
  assert.match(css, /--radius-sm: 6px;/);
});

test('результат обёрнут в :root и начинается с предупреждения о генерации', () => {
  const css = tokensToCss({ radius: { sm: '6px' } });
  assert.ok(css.startsWith('/* Сгенерировано из design/tokens.json'));
  assert.match(css, /:root \{[\s\S]*\}/);
});

test('ключи шрифта с несколькими словами не теряют части имени', () => {
  const css = tokensToCss({ font: { family: { base: 'Inter' }, size: { '2xl': '22px' } } });
  assert.match(css, /--font-family-base: Inter;/);
  assert.match(css, /--font-size-2xl: 22px;/);
});

test('генерирует Kotlin Compose токены из цветов и размеров', () => {
  const kt = tokensToKotlin({
    color: { brand: { primary: '#16A964' }, overlay: { default: 'rgb(11 31 23 / 40%)' } },
    radius: { md: '10px' },
    font: { size: { md: '13.5px' } },
  });
  assert.match(kt, /object UniTrackColors/);
  assert.match(kt, /val brandPrimary = Color\(0xFF16A964\)/);
  assert.match(kt, /val overlayDefault = Color\(0x660B1F17\)/);
  assert.match(kt, /val radiusMd = 10\.dp/);
  assert.match(kt, /val fontMd = 13\.5\.sp/);
});

test('генерирует SwiftUI токены из цветов и размеров', () => {
  const swift = tokensToSwift({
    color: { brand: { primary: '#16A964' } },
    space: { 2: '8px' },
  });
  assert.match(swift, /public enum UniTrackColors/);
  assert.match(swift, /public static let brandPrimary = Color\(/);
  assert.match(swift, /public static let space2: CGFloat = 8\.0/);
});
