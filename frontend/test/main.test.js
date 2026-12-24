import {beforeAll, beforeEach, describe, expect, it, vi} from 'vitest';
import * as app from '../bindings/katdown/app';
import {Events} from '@wailsio/runtime';
import * as command from '../src/command';
import {renderDiagrams} from '../src/diagrams';
import * as search from '../src/search';
import * as viewer from '../src/viewer';
import {flush, key} from './helpers';

vi.mock('../src/diagrams', () => ({renderDiagrams: vi.fn(), redrawDiagrams: vi.fn()}));
vi.mock('../src/math', () => ({renderMath: vi.fn()}));

// A fake backend: OpenPath switches files and fires doc:changed like the Go side.
const files = {
    '/d/a.md': '<h2 id="top">A</h2><a href="b.md#sec">b</a> <a href="#end">end</a> <a href="https://x.org">x</a> <a href="pic.png">pic</a><h2 id="end">End</h2>',
    '/d/b.md': '<h2 id="sec">Sec</h2><a href="a.md">a</a>',
    '/d/c.md': '<p>c</p>',
};
let current = '/d/a.md';
let docExtra = {};
let changed;

const content = document.getElementById('content');
const html = () => content.innerHTML;
const click = (sel) => content.querySelector(sel).dispatchEvent(new MouseEvent('click', {bubbles: true, cancelable: true}));
const cmdMsg = () => document.querySelector('#katdown-command .msg').textContent;

async function settle() {
    for (let i = 0; i < 5; i++) await flush();
}

async function runCommand(text) {
    command.open();
    const input = document.querySelector('#katdown-command input');
    input.value = text;
    key('Enter', {}, input);
    await settle();
}

beforeAll(async () => {
    vi.spyOn(window, 'scrollTo').mockImplementation(() => {});
    app.GetDocument.mockImplementation(async () => ({
        path: current, name: current.split('/').pop(), html: files[current] ?? '',
        css: 'body{}', theme: 'dark', toc: 'overlay', codeCss: {dark: 'DARK', light: 'LIGHT'},
        error: '', configError: '', ...docExtra,
    }));
    app.ResolveRelative.mockImplementation(async (href) => {
        const p = '/d/' + href.split('#')[0].replace(/^\.\//, '');
        if (!(p in files)) throw new Error(`no such file: ${p}`);
        return p;
    });
    app.ResolvePath.mockImplementation(async (typed) => {
        const p = typed.startsWith('/') ? typed : '/d/' + typed;
        if (!(p in files)) throw new Error(`no such file: ${p}`);
        return p;
    });
    app.OpenPath.mockImplementation(async (p) => {
        if (!(p in files)) throw new Error(`no such file: ${p}`);
        current = p;
        changed();
    });
    await import('../src/main');
    changed = Events.On.mock.calls.find(([name]) => name === 'doc:changed')[1];
    await settle();
});

beforeEach(async () => {
    docExtra = {};
    current = '/d/a.md';
    changed();
    await settle();
});

describe('loading', () => {
    it('shows the document with its styles and theme', () => {
        expect(html()).toBe(files['/d/a.md']);
        expect(document.getElementById('doc-style').textContent).toBe('body{}');
        expect(document.getElementById('code-style').textContent).toBe('DARK');
        expect(document.documentElement.dataset.theme).toBe('dark');
    });

    // happy-dom doesn't run scripts, so check that each one is swapped for a
    // freshly created copy, which a real webview runs.
    it('recreates <script> tags only with -scripts', async () => {
        files['/d/c.md'] = '<p>c</p><script type="module" data-x="1">window.x = 1</script>';
        current = '/d/c.md';
        const create = vi.spyOn(document, 'createElement');
        const made = () => create.mock.results.filter((_, i) => create.mock.calls[i][0] === 'script').map((r) => r.value);
        try {
            changed();
            await settle();
            expect(made()).toHaveLength(0);

            docExtra = {scripts: true};
            changed();
            await settle();
            const s = content.querySelector('script');
            expect(made()).toEqual([s]);
            expect(s.getAttribute('type')).toBe('module');
            expect(s.dataset.x).toBe('1');
            expect(s.textContent).toBe('window.x = 1');
        } finally {
            create.mockRestore();
            files['/d/c.md'] = '<p>c</p>';
        }
    });

    it('re-renders on doc:changed', async () => {
        files['/d/a.md'] += '<p>new</p>';
        changed();
        await settle();
        expect(html()).toContain('<p>new</p>');
    });

    it('keeps the diagram viewer open on reload but closes it for another file', async () => {
        const pre = document.createElement('pre');
        pre.className = 'mermaid';
        pre.innerHTML = '<svg viewBox="0 0 10 10"></svg>';
        content.append(pre);
        viewer.open(pre);
        changed();
        await settle();
        expect(viewer.isOpen()).toBe(true);
        current = '/d/b.md';
        changed();
        await settle();
        expect(viewer.isOpen()).toBe(false);
    });

    it('shows file and config errors as banners', async () => {
        docExtra = {error: 'permission denied', configError: 'config.toml: bad theme'};
        changed();
        await settle();
        const banners = [...content.querySelectorAll('.katdown-error')].map((p) => p.textContent);
        expect(banners).toEqual(['config.toml: bad theme', 'Could not open /d/a.md: permission denied']);
    });

    it('points local images and media at the media route', async () => {
        files['/d/c.md'] = '<img src="../assets/a b.png"><img src="https://x.org/w.png"><img src="data:image/png;base64,AA==">'
            + '<img src="file:///p/f.png"><img src="C:\\p\\w.png"><video poster="p.jpg"><source src="v.mp4"></video>';
        current = '/d/c.md';
        changed();
        await settle();
        const media = (src) => `/_katdown/media?src=${encodeURIComponent(src)}`;
        expect([...content.querySelectorAll('img')].map((i) => i.getAttribute('src'))).toEqual([
            media('../assets/a b.png'), 'https://x.org/w.png', 'data:image/png;base64,AA==',
            media('file:///p/f.png'), media('C:\\p\\w.png'),
        ]);
        expect(content.querySelector('video').getAttribute('poster')).toBe(media('p.jpg'));
        expect(content.querySelector('source').getAttribute('src')).toBe(media('v.mp4'));
    });

    it('points local srcset images at the media route, keeping descriptors', async () => {
        files['/d/c.md'] = '<picture><source srcset="../dark.png"><img srcset="a.png 1x, https://x.org/w,1.png 2x,data:image/png;base64,AA== 3x, b.png, c.png 4x"></picture>';
        current = '/d/c.md';
        changed();
        await settle();
        const media = (src) => `/_katdown/media?src=${encodeURIComponent(src)}`;
        expect(content.querySelector('source').getAttribute('srcset')).toBe(media('../dark.png'));
        expect(content.querySelector('img').getAttribute('srcset')).toBe(
            `${media('a.png')} 1x, https://x.org/w,1.png 2x, data:image/png;base64,AA== 3x, ${media('b.png')}, ${media('c.png')} 4x`);
        files['/d/c.md'] = '<p>c</p>';
    });
});

describe('loading in quick succession', () => {
    it('drops a load overtaken by a newer one', async () => {
        let release;
        const slow = new Promise((r) => { release = r; });
        app.GetDocument.mockImplementationOnce(async () => {
            await slow;
            return {path: '/d/a.md', name: 'a.md', html: '<p>stale</p>', css: '', theme: 'dark', toc: 'overlay',
                codeCss: {dark: '', light: ''}, error: '', configError: ''};
        });
        changed(); // slow, older
        changed(); // newer, answers first
        await settle();
        release();
        await settle();
        expect(html()).toBe(files['/d/a.md']);
    });

    // Holds up drawing the diagrams of the next load, as Mermaid does the first time.
    function slowDiagrams() {
        let release;
        const slow = new Promise((r) => { release = r; });
        renderDiagrams.mockImplementationOnce(() => slow);
        return release;
    }

    it('still goes to the linked heading if the file is saved while it loads', async () => {
        const jumps = [];
        const spy = vi.spyOn(Element.prototype, 'scrollIntoView').mockImplementation(function () { jumps.push(this.id); });
        const release = slowDiagrams();
        click('a[href="b.md#sec"]');
        await settle();
        expect(jumps).toEqual([]);
        changed();
        await settle();
        release();
        await settle();
        spy.mockRestore();
        expect(jumps).toEqual(['sec']);
    });

    it('does not carry a search into another file saved while it loads', async () => {
        search.open();
        const input = document.querySelector('#katdown-cmdline input');
        input.value = 'e';
        key('Enter', {}, input);
        const release = slowDiagrams();
        click('a[href="b.md#sec"]');
        await settle();
        changed();
        await settle();
        release();
        await settle();
        expect(content.querySelector('mark')).toBeNull();
    });

    it('shows a failed load on the page', async () => {
        app.GetDocument.mockImplementationOnce(async () => { throw new Error('boom'); });
        changed();
        await settle();
        expect(content.querySelector('.katdown-error').textContent).toContain('boom');
    });
});

describe('links', () => {
    it('opens web links in the browser', () => {
        click('a[href^="https"]');
        expect(app.OpenExternal).toHaveBeenCalledWith('https://x.org');
    });

    it('scrolls to #anchors in place', () => {
        const end = document.getElementById('end');
        const spy = vi.spyOn(end, 'scrollIntoView');
        click('a[href="#end"]');
        expect(spy).toHaveBeenCalled();
        expect(app.OpenPath).not.toHaveBeenCalled();
    });

    it('opens relative markdown links in katdown at their anchor', async () => {
        click('a[href="b.md#sec"]');
        await settle();
        expect(app.OpenPath).toHaveBeenCalledWith('/d/b.md');
        expect(html()).toBe(files['/d/b.md']);
    });

    it('copes with a stray % in an #anchor', () => {
        const errors = [];
        const onError = (e) => errors.push(e.error ?? e.message);
        window.addEventListener('error', onError);
        const a = document.createElement('a');
        a.href = '#100%';
        content.append(a);
        expect(() => a.dispatchEvent(new MouseEvent('click', {bubbles: true, cancelable: true}))).not.toThrow();
        window.removeEventListener('error', onError);
        expect(errors).toEqual([]);
    });

    it('finds headings whose ids katdown uses itself, and old <a name> anchors', async () => {
        files['/d/c.md'] = '<a href="#code-style">s</a><a href="#content">c</a><a href="#old">o</a>'
            + '<h2 id="code-style">Code Style</h2><h2 id="content">Content</h2><a name="old"></a>';
        current = '/d/c.md';
        changed();
        await settle();
        const jumps = [];
        const spy = vi.spyOn(Element.prototype, 'scrollIntoView').mockImplementation(function () { jumps.push(this); });
        for (const a of content.querySelectorAll('a[href]')) a.dispatchEvent(new MouseEvent('click', {bubbles: true, cancelable: true}));
        spy.mockRestore();
        expect(jumps).toEqual([...content.querySelectorAll('h2'), content.querySelector('a[name]')]);
        files['/d/c.md'] = '<p>c</p>';
    });

    it('opens links in Mermaid diagrams (xlink:href) in the browser', () => {
        content.insertAdjacentHTML('beforeend', '<pre class="mermaid"><svg><a xlink:href="https://m.org"><text>n</text></a></svg></pre>');
        const e = new MouseEvent('click', {bubbles: true, cancelable: true});
        content.querySelector('svg text').dispatchEvent(e);
        expect(e.defaultPrevented).toBe(true);
        expect(app.OpenExternal).toHaveBeenCalledWith('https://m.org');
    });

    it('treats a middle click like a click, but not a right click', () => {
        const press = (button) => {
            const e = new MouseEvent('auxclick', {bubbles: true, cancelable: true, button});
            content.querySelector('a[href^="https"]').dispatchEvent(e);
            return e.defaultPrevented;
        };
        expect(press(2)).toBe(false);
        expect(app.OpenExternal).not.toHaveBeenCalled();
        expect(press(1)).toBe(true);
        expect(app.OpenExternal).toHaveBeenCalledWith('https://x.org');
    });

    it('ignores links to other files', async () => {
        click('a[href="pic.png"]');
        await settle();
        expect(app.OpenPath).not.toHaveBeenCalled();
        expect(app.OpenExternal).not.toHaveBeenCalled();
    });
});

describe('H / L history', () => {
    it('goes back and forward between files', async () => {
        click('a[href="b.md#sec"]');
        await settle();
        key('H');
        await settle();
        expect(current).toBe('/d/a.md');
        key('L');
        await settle();
        expect(current).toBe('/d/b.md');
        key('L'); // nothing further forward
        await settle();
        expect(current).toBe('/d/b.md');
    });

    it('ignores a second H while the first is still loading', async () => {
        await runCommand('e b.md');
        await runCommand('e c.md');
        key('H');
        key('H');
        await settle();
        expect(current).toBe('/d/b.md');
        key('L');
        await settle();
        expect(current).toBe('/d/c.md');
        key('H');
        await settle();
        key('H');
        await settle();
        expect(current).toBe('/d/a.md');
        key('L');
        await settle();
        expect(current).toBe('/d/b.md');
    });

    it('H works again after a move that failed', async () => {
        await runCommand('e b.md');
        app.OpenPath.mockImplementationOnce(async () => { throw new Error('gone'); });
        key('H');
        await settle();
        expect(current).toBe('/d/b.md');
        await runCommand('e c.md');
        key('H');
        await settle();
        expect(current).toBe('/d/b.md');
    });

    it('keeps the history in sessionStorage so it survives a page reload', async () => {
        click('a[href="b.md#sec"]');
        await settle();
        window.dispatchEvent(new Event('pagehide'));
        const saved = JSON.parse(sessionStorage.getItem('katdown-history'));
        expect(saved.current.path).toBe('/d/b.md');
        expect(saved.back.at(-1).path).toBe('/d/a.md');
        expect(saved.forward).toEqual([]);
    });

    it(':e records the file it leaves, so H returns', async () => {
        await runCommand('e c.md');
        expect(current).toBe('/d/c.md');
        await runCommand('back');
        expect(current).toBe('/d/a.md');
    });

    it(':e takes # and % in a path literally', async () => {
        files['/d/C#/100%.md'] = '<p>odd</p>';
        await runCommand('e C#/100%.md');
        expect(current).toBe('/d/C#/100%.md');
        expect(html()).toBe('<p>odd</p>');
        delete files['/d/C#/100%.md'];
    });

    it(':e shows an error for a missing file', async () => {
        await runCommand('e gone.md');
        expect(cmdMsg()).toBe('no such file: /d/gone.md');
        expect(current).toBe('/d/a.md');
        command.close();
    });
});

describe(':set', () => {
    it('theme switches the colors', async () => {
        await runCommand('set theme=light');
        expect(document.documentElement.dataset.theme).toBe('light');
        expect(document.getElementById('code-style').textContent).toBe('LIGHT');
        await runCommand('set theme=dark');
        expect(document.documentElement.dataset.theme).toBe('dark');
    });

    it('rejects values that are not allowed', async () => {
        await runCommand('set theme=blue');
        expect(cmdMsg()).toBe('theme must be one of: dark, light, system');
        await runCommand('set nope=1');
        expect(cmdMsg()).toBe('Unknown option: nope');
        command.close();
    });

    it('width sets --content-width and survives a reload', async () => {
        await runCommand('set width=60rem');
        expect(document.documentElement.style.getPropertyValue('--content-width')).toBe('60rem');
        changed();
        await settle();
        expect(document.documentElement.style.getPropertyValue('--content-width')).toBe('60rem');
    });

    it('toc=sidebar shows the sidebar', async () => {
        await runCommand('set toc=sidebar');
        const toc = document.getElementById('katdown-toc');
        expect(toc.classList.contains('sidebar')).toBe(true);
        expect(toc.hidden).toBe(false);
        // Switching while it is shown keeps it shown, now as the overlay.
        await runCommand('set toc=overlay');
        expect(toc.classList.contains('sidebar')).toBe(false);
        expect(document.body.classList.contains('katdown-toc-sidebar')).toBe(false);
        key('Escape');
        expect(toc.hidden).toBe(true);
    });
});
