// Runs the script webnav.go injects after each page load.
import {readFileSync} from 'node:fs';
import {resolve} from 'node:path';
import {afterEach, describe, expect, it} from 'vitest';

const go = readFileSync(resolve(process.cwd(), '../webnav.go'), 'utf8');
const js = go.match(/const webNavJS = `([\s\S]*?)`/)[1].replace('HOME', '"http://wails.localhost/"');

// Whether the script adds its buttons on a page at url.
function buttonsAt(url) {
    const before = document.documentElement.children.length;
    const win = {addEventListener() {}};
    new Function('location', 'window', js)(new URL(url), win);
    return document.documentElement.children.length > before;
}

afterEach(() => document.documentElement.lastElementChild.shadowRoot === null
    && document.documentElement.lastElementChild.tagName === 'DIV'
    && document.documentElement.lastElementChild.remove());

describe('back buttons', () => {
    it('stay off the document itself', () => {
        expect(buttonsAt('http://wails.localhost/')).toBe(false);
        expect(buttonsAt('http://wails.localhost/#intro')).toBe(false);
    });

    it('appear on webpages and on local files at the same address', () => {
        expect(buttonsAt('https://example.com/')).toBe(true);
        expect(buttonsAt('http://wails.localhost/LICENSE')).toBe(true);
    });
});
