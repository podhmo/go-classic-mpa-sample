import inertia from '@inertiajs/vite';
import react from '@vitejs/plugin-react';
import laravel from 'laravel-vite-plugin';
import type { ServerResponse } from 'node:http';
import type { Plugin } from 'vite';
import { defineConfig, lazyPlugins } from 'vite-plus';

function writeInertiaFixturePage(
    res: ServerResponse,
    errors: Record<string, string> = {},
    options: { preserveFragment?: boolean } = {},
) {
    res.statusCode = 200;
    res.setHeader('content-type', 'application/json');
    res.setHeader('x-inertia', 'true');
    res.end(
        JSON.stringify({
            component: 'Fixtures',
            props: {
                errors,
                messages: {
                    JSWrite: 'Write',
                    JSWriteFor: 'Write %[1]s',
                    JSPreview: 'Preview',
                    JSPreviewFor: 'Preview %[1]s',
                    JSPreviewEmpty: 'Nothing to preview.',
                },
            },
            flash: {},
            rememberedState: {},
            rescuedProps: [],
            url: '/fixtures.html',
            version: 'fixture',
            ...(options.preserveFragment ? { preserveFragment: true } : {}),
        }),
    );
}

type InertiaFixtureResult = {
    errors: Record<string, string>;
};

const inertiaFixtureResults = new Map<string, InertiaFixtureResult>();
let nextInertiaFixtureResultID = 1;

function rememberInertiaFixtureResult(errors: Record<string, string>) {
    const id = String(nextInertiaFixtureResultID++);
    inertiaFixtureResults.set(id, { errors });
    if (inertiaFixtureResults.size > 32) {
        const oldest = inertiaFixtureResults.keys().next();
        if (!oldest.done) inertiaFixtureResults.delete(oldest.value);
    }
    return id;
}

function inertiaFixtureServer(): Plugin {
    return {
        name: 'inertia-fixture-server',
        apply: 'serve',
        configureServer(server) {
            server.middlewares.use((req, res, next) => {
                if (!req.url) {
                    next();
                    return;
                }
                const url = new URL(req.url, 'http://localhost');
                if (
                    req.method === 'GET' &&
                    url.pathname === '/fixtures.html' &&
                    url.searchParams.has('fixture-result')
                ) {
                    if (req.headers['x-inertia'] !== 'true') {
                        next();
                        return;
                    }
                    const id = url.searchParams.get('fixture-result') ?? '';
                    const result = inertiaFixtureResults.get(id);
                    if (!result) {
                        res.statusCode = 404;
                        res.end('fixture result expired');
                        return;
                    }
                    inertiaFixtureResults.delete(id);
                    writeInertiaFixturePage(res, result.errors);
                    return;
                }
                if (req.method !== 'POST') {
                    next();
                    return;
                }
                if (url.pathname === '/fixtures.html' && url.searchParams.has('fixture-delete')) {
                    writeInertiaFixturePage(res, {}, { preserveFragment: true });
                    return;
                }
                if (url.pathname !== '/fixtures-inertia') {
                    next();
                    return;
                }
                const outcome = url.searchParams.get('outcome') ?? 'success';
                const delayParam = url.searchParams.get('delay');
                const parsedDelay = delayParam === null ? 900 : Number(delayParam);
                const delay = Number.isFinite(parsedDelay) ? Math.min(Math.max(parsedDelay, 0), 5_000) : 900;
                setTimeout(() => {
                    if (outcome === 'network-error') {
                        req.socket.destroy();
                        return;
                    }
                    if (outcome === 'http-exception') {
                        res.statusCode = 500;
                        res.setHeader('content-type', 'text/plain');
                        res.end('fixture failure');
                        return;
                    }
                    const errors: Record<string, string> = outcome === 'error' ? { body: 'Body is required.' } : {};
                    const id = rememberInertiaFixtureResult(errors);
                    res.statusCode = 303;
                    res.setHeader('location', `/fixtures.html?fixture-result=${id}`);
                    res.end();
                }, delay);
            });
        },
    };
}

export default defineConfig({
    lint: {
        ignorePatterns: [
            'public/**',
            'node_modules/**',
            'internal/web/templates/**',
            'resources/static/**',
            'resources/views/**',
        ],
        options: { denyWarnings: true, typeAware: true, typeCheck: true },
    },
    fmt: {
        printWidth: 120,
        tabWidth: 4,
        singleQuote: true,
        ignorePatterns: [
            '**/*.md',
            'resources/views/**',
            'public/**',
            'internal/web/templates/**',
            'resources/static/**',
        ],
    },
    plugins: lazyPlugins(() => [
        laravel({
            input: ['resources/js/app.tsx'],
            refresh: false,
            detectTls: false,
        }),
        inertia(),
        react(),
        inertiaFixtureServer(),
    ]),
    server: {
        host: 'localhost',
    },
});
