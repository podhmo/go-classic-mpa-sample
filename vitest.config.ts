import { playwright } from '@vitest/browser-playwright';
import react from '@vitejs/plugin-react';
import { defineConfig } from 'vitest/config';

export default defineConfig({
    plugins: [react()],
    optimizeDeps: {
        include: [
            '@tanstack/markdown/extensions/autolinks',
            '@tanstack/markdown/extensions/callouts',
            '@tanstack/markdown/react',
        ],
    },
    test: {
        browser: {
            enabled: true,
            provider: playwright({ launchOptions: { channel: 'chrome' } }),
            instances: [{ browser: 'chromium' }],
        },
    },
});
