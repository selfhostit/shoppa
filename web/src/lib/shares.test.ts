import { describe, expect, it } from 'vitest';
import { accessOf, shareUrl, sharedToken, type Share } from './shares';

describe('shares', () => {
  it('make and read a guest address', () => {
    const url = shareUrl({ token: 'abc' } as Share, 'https://shoppa.example');
    expect(url).toBe('https://shoppa.example/shared/abc');
    expect(sharedToken('/shared/abc')).toBe('abc');
    expect(sharedToken('/')).toBe('');
  });

  it('tell what a link lets its guest do', () => {
    expect(accessOf({ can_tick: false, can_edit: false })).toBe('view');
    expect(accessOf({ can_tick: true, can_edit: false })).toBe('tick');
    expect(accessOf({ can_tick: true, can_edit: true })).toBe('edit');
  });
});
