import {execFileSync} from 'node:child_process';
import {defineConfig} from 'vite';
import wails from '@wailsio/runtime/plugins/vite';

// KaTeX lists each font as woff2, woff and ttf. Every webview katdown runs in
// takes the woff2, so the others would only make the binary bigger.
const woff2Only = {
    name: 'katdown-woff2-only',
    enforce: 'pre',
    transform(code, id) {
        if (!/katex(\.min)?\.css$/.test(id)) return null;
        return {code: code.replace(/,\s*url\([^)]*\)\s*format\("(woff|truetype)"\)/g, ''), map: null};
    },
};

// Zips dist into dist.zip, which is what the Go binary embeds.
const pack = {
    name: 'katdown-pack',
    apply: 'build',
    closeBundle() {
        // Runs on this machine, even when katdown is being built for another.
        const env = {...process.env, GOOS: '', GOARCH: '', GOFLAGS: ''};
        execFileSync('go', ['run', '../build/pack'], {cwd: import.meta.dirname, env, stdio: 'inherit'});
    },
};

export default defineConfig({
    server: {
        host: '127.0.0.1',
        port: Number(process.env.WAILS_VITE_PORT) || 9245,
        strictPort: true,
    },
    plugins: [wails('./bindings'), woff2Only, pack],
    test: {
        environment: 'happy-dom',
        setupFiles: ['./test/setup.js'],
        include: ['test/**/*.test.js'],
    },
});
