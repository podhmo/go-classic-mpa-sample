import inertia from '@inertiajs/vite';
import react from '@vitejs/plugin-react';
import laravel from 'laravel-vite-plugin';
import type { Plugin } from 'vite';
import { defineConfig, lazyPlugins } from 'vite-plus';

function inertiaFixtureServer(): Plugin {
    return {
        name: 'inertia-fixture-server',
        apply: 'serve',
        configureServer(server) {
            server.middlewares.use((req, res, next) => {
                if (!req.url?.startsWith('/fixtures-inertia') || req.method !== 'POST') {
                    next();
                    return;
                }
                const outcome = new URL(req.url, 'http://localhost').searchParams.get('outcome') ?? 'success';
                setTimeout(() => {
                    const errors = outcome === 'error' ? { body: 'Body is required.' } : {};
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
                        }),
                    );
                }, 900);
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
