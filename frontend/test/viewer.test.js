import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest';
import mermaid from 'mermaid';
import {Quit} from '../bindings/katdown/app';
import {renderDiagrams} from '../src/diagrams';
import {initKeys} from '../src/keys';
import * as viewer from '../src/viewer';
import {key} from './helpers';

vi.mock('mermaid', () => ({default: {
    initialize: vi.fn(),
    render: vi.fn(async (id, src) => {
        if (src.includes('bad')) throw new Error('parse error');
        return {svg: `<svg id="${id}" viewBox="0 0 400 200" style="max-width: 400px"><a href="https://x.org"><text>${src}</text></a></svg>`};
    }),
}}));

const A = {openFile: vi.fn(), reload: vi.fn(), edit: vi.fn(), back: vi.fn(), forward: vi.fn()};
initKeys(A);

const content = document.getElementById('content');
const overlay = document.getElementById('katdown-viewer');
const stage = overlay.querySelector('.stage');
Object.defineProperty(stage, 'clientWidth', {value: 1000});
Object.defineProperty(stage, 'clientHeight', {value: 800});

const pres = () => content.querySelectorAll('pre.mermaid');
const shown = () => stage.querySelector('svg');
const box = () => Object.fromEntries(['width', 'left', 'top'].map((p) => [p, parseFloat(shown().style[p])]));
const fire = (el, type, opts = {}) => {
    const e = new MouseEvent(type, {bubbles: true, cancelable: true, ...opts});
    el.dispatchEvent(e);
    return e;
};
async function draw(...sources) {
    content.innerHTML = sources.map((s) => `<pre class="mermaid">${s}</pre>`).join('');
    await renderDiagrams(content);
}

let scrollBy;
beforeEach(async () => {
    scrollBy = vi.spyOn(window, 'scrollBy').mockImplementation(() => {});
    await draw('one', 'two', 'bad');
});
afterEach(() => {
    viewer.close();
    scrollBy.mockRestore();
});

describe('view arithmetic', () => {
    const size = {w: 400, h: 200};
    const win = {w: 1000, h: 800};

    it('fits and centers, enlarging small diagrams at most 3x', () => {
        const v = viewer.fitView(size, win);
        expect(v.scale).toBeCloseTo(888 / 400);
        expect(v.x).toBeCloseTo(56);
        expect(viewer.fitView({w: 10, h: 10}, win).scale).toBe(3);
        expect(viewer.fitView({w: 8000, h: 100}, win).scale).toBeCloseTo(888 / 8000);
    });

    it('zooms around the given point, within limits', () => {
        const v = {scale: 1, x: 100, y: 100};
        expect(viewer.zoomView(v, 2, 300, 200, size, win)).toEqual({scale: 2, x: -100, y: 0});
        expect(viewer.zoomView(v, 100, 300, 200, size, win).scale).toBe(8);
        expect(viewer.zoomView(v, 0.001, 300, 200, size, win).scale).toBeCloseTo(888 / 400 / 2);
    });

    it('keeps part of the diagram in view', () => {
        expect(viewer.clampView({scale: 1, x: 5000, y: -5000}, size, win)).toEqual({scale: 1, x: 920, y: -120});
    });
});

describe('opening and closing', () => {
    it('opens with the button and goes back with the Back button', () => {
        const b = pres()[1].querySelector('.katdown-expand');
        fire(b, 'click');
        expect(viewer.isOpen()).toBe(true);
        expect(shown().textContent).toBe('two');
        expect(content.hasAttribute('inert')).toBe(true);
        fire(overlay.querySelector('.back'), 'click');
        expect(viewer.isOpen()).toBe(false);
        expect(content.hasAttribute('inert')).toBe(false);
    });

    it('opens on double-click, except on a diagram that failed', () => {
        fire(pres()[2], 'dblclick');
        expect(viewer.isOpen()).toBe(false);
        expect(pres()[2].querySelector('.katdown-expand')).toBeNull();
        fire(pres()[0].querySelector('text'), 'dblclick');
        expect(viewer.isOpen()).toBe(true);
    });

    it('adds no searchable text to the page', () => {
        expect(pres()[0].textContent).toBe('one');
    });

    it('ignores links in the diagram', () => {
        viewer.open(pres()[0]);
        expect(fire(shown().querySelector('text'), 'click').defaultPrevented).toBe(true);
    });
});

describe('keys', () => {
    beforeEach(() => viewer.open(pres()[0]));

    it('zoom, with or without Ctrl, and refit', () => {
        const {width} = box();
        key('+');
        expect(box().width).toBeCloseTo(width * 1.25);
        key('-', {ctrlKey: true});
        key('-');
        expect(box().width).toBeCloseTo(width / 1.25);
        key('0');
        expect(box().width).toBeCloseTo(width);
    });

    it('pan the diagram, not the page', () => {
        const {left, top} = box();
        key('l');
        key('ArrowDown');
        expect(box()).toMatchObject({left: left - 80, top: top - 80});
        expect(scrollBy).not.toHaveBeenCalled();
    });

    it.each(['Escape', 'q'])('%s closes without quitting', (k) => {
        key(k);
        expect(viewer.isOpen()).toBe(false);
        expect(Quit).not.toHaveBeenCalled();
    });

    it('other keys do nothing', () => {
        key('e');
        key('r', {ctrlKey: true});
        expect(A.edit).not.toHaveBeenCalled();
        expect(A.reload).not.toHaveBeenCalled();
        expect(viewer.isOpen()).toBe(true);
    });
});

describe('redrawing while open', () => {
    it('shows the new version at the same zoom and position', async () => {
        viewer.open(pres()[1]);
        key('+');
        key('l');
        const before = box();
        await draw('one', 'two changed');
        expect(shown().textContent).toBe('two changed');
        expect(box()).toEqual(before);
    });

    it.each([['is gone', ['one']], ['no longer renders', ['one', 'bad']], ['was the last', []]])('closes when the diagram %s', async (_, sources) => {
        viewer.open(pres()[1]);
        await draw(...sources);
        expect(viewer.isOpen()).toBe(false);
    });
});
