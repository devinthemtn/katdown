import {afterEach, beforeAll, beforeEach, describe, expect, it, vi} from 'vitest';
import {CancelUpdate, CheckUpdate, InstallUpdate, OpenExternal, Quit} from '../bindings/katdown/app';
import {Events} from '@wailsio/runtime';
import * as command from '../src/command';
import * as help from '../src/help';
import {initKeys} from '../src/keys';
import * as update from '../src/update';
import {flush, key} from './helpers';

const progress = Events.On.mock.calls.find(([name]) => name === 'wails:updater:download-progress')[1];
const A = {openFile: vi.fn(), reload: vi.fn(), edit: vi.fn(), back: vi.fn(), forward: vi.fn()};
const overlay = document.getElementById('katdown-update');
const title = () => overlay.querySelector('h2').textContent;
const text = () => overlay.querySelector('.text').textContent;
const labels = () => [...overlay.querySelectorAll('.buttons button')].map((b) => b.textContent);
const press = async (label) => {
    [...overlay.querySelectorAll('button')].find((b) => b.textContent === label).click();
    await flush();
};
const info = {current: '1.0.0', latest: '2.0.0', notes: '<p>New <a href="https://x.org/n">things</a></p>', url: 'https://x.org/r', blocked: ''};

beforeAll(() => {
    initKeys(A);
    command.initCommands({options: () => ({})});
});
beforeEach(() => {
    CheckUpdate.mockImplementation(async () => info);
    InstallUpdate.mockImplementation(async () => {});
});
afterEach(async () => {
    update.close();
});

describe(':update', () => {
    it('says so when there is nothing newer', async () => {
        CheckUpdate.mockImplementation(async () => ({current: '1.0.0', latest: ''}));
        command.open('update');
        key('Enter', {}, document.querySelector('#katdown-command input'));
        await flush();
        expect(title()).toBe('Up to date');
        expect(text()).toContain('1.0.0');
        key('Escape');
        expect(update.isOpen()).toBe(false);
    });

    it('opens from the button in the help', async () => {
        help.open();
        document.querySelector('#katdown-help .version button').click();
        await flush();
        expect(help.isOpen()).toBe(false);
        expect(title()).toBe('katdown 2.0.0 is available');
    });

    it('shows a failed check', async () => {
        CheckUpdate.mockImplementation(async () => { throw new Error('offline'); });
        await update.open();
        expect(text()).toBe('offline');
        expect(labels()).toEqual(['Close']);
    });

    it('drops the answer if the window was closed meanwhile', async () => {
        const opened = update.open();
        update.close();
        await opened;
        expect(update.isOpen()).toBe(false);
        expect(title()).toBe('Checking for updates…');
    });

    it('says why it cannot install, and offers the release page', async () => {
        CheckUpdate.mockImplementation(async () => ({...info, blocked: 'no write access'}));
        await update.open();
        expect(text()).toContain('no write access');
        expect(labels()).toEqual(['Release page', 'Close']);
        await press('Release page');
        expect(OpenExternal).toHaveBeenCalledWith('https://x.org/r');
    });

    it('offers to try again after a failure', async () => {
        InstallUpdate.mockImplementation(async () => { throw new Error('digest mismatch'); });
        await update.open();
        await press('Update and restart');
        expect(title()).toBe('Not updated');
        expect(text()).toBe('digest mismatch. You still have 1.0.0.');
        expect(labels()[0]).toBe('Try again');
        key('q');
        expect(update.isOpen()).toBe(false);
        expect(Quit).not.toHaveBeenCalled();
    });

    it('opens links in the notes in the browser', async () => {
        await update.open();
        const e = new MouseEvent('click', {bubbles: true, cancelable: true});
        overlay.querySelector('.notes a').dispatchEvent(e);
        expect(e.defaultPrevented).toBe(true);
        expect(OpenExternal).toHaveBeenCalledWith('https://x.org/n');
    });

    // Last, as nothing leaves the restarting state but the restart.
    it('installs only when asked, showing progress', async () => {
        await update.open();
        expect(labels()).toEqual(['Update and restart', 'Release page', 'Not now']);
        expect(InstallUpdate).not.toHaveBeenCalled();

        let finish;
        InstallUpdate.mockImplementation(() => new Promise((r) => { finish = r; }));
        await press('Update and restart');
        progress({data: {written: 5e6, total: 20e6}});
        expect(text()).toBe('5.0 of 20.0 MB');
        expect(overlay.querySelector('progress').value).toBe(5e6);
        key('Escape'); // a download is cancelled with its button, not by accident
        expect(update.isOpen()).toBe(true);
        await press('Cancel');
        expect(CancelUpdate).toHaveBeenCalled();
        finish();
        await flush();
        expect(title()).toBe('Restarting…');
    });
});
