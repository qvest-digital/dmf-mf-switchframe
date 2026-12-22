import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import { vitePreprocess } from '@sveltejs/vite-plugin-svelte';
import { svelteTesting } from '@testing-library/svelte/vite';
import license from 'rollup-plugin-license';
import { defineConfig, type Plugin } from 'vitest/config';

/**
 * Writes the license texts of the npm packages bundled into the client build.
 * The file goes to the client output, which the static adapter copies to build/.
 */
function thirdPartyLicenses(): Plugin {
	return {
		// Typed against Rollup, whose hook types differ from Vite's Rolldown ones.
		...(license({
			thirdParty: {
				output: '.svelte-kit/output/client/THIRD_PARTY_LICENSES.txt',
			},
		}) as Plugin),
		apply: (config, env) => env.command === 'build' && !config.build?.ssr,
	};
}

/** Vite plugin that enables cross-origin isolation for SharedArrayBuffer. */
function crossOriginIsolation(): Plugin {
	return {
		name: 'cross-origin-isolation',
		configureServer(server) {
			server.middlewares.use((_req, res, next) => {
				res.setHeader('Cross-Origin-Opener-Policy', 'same-origin');
				res.setHeader('Cross-Origin-Embedder-Policy', 'credentialless');
				next();
			});
		},
	};
}

export default defineConfig({
	plugins: [
		crossOriginIsolation(),
		sveltekit({
			compilerOptions: {
				warningFilter: (warning) => !warning.code.startsWith('a11y'),
			},
			preprocess: vitePreprocess(),
			adapter: adapter({
				pages: 'build',
				assets: 'build',
				fallback: 'index.html', // SPA mode
			}),
			alias: { $lib: 'src/lib' },
			// Multi-region resilience: bundle everything into one chunk so lazy-loaded
			// modules don't fail when the serving engine dies. This is a pure SPA
			// (ssr=false, prerender=false) so single-output mode is safe. Adding
			// SSR or additional routes would require removing this setting.
			output: { bundleStrategy: 'single' },
		}),
		svelteTesting(),
		thirdPartyLicenses(),
	],
	test: {
		include: ['src/**/*.test.ts'],
		environment: 'jsdom',
		setupFiles: ['src/test-setup.ts'],
	},
	server: {
		proxy: {
			'/auth': {
				target: 'http://localhost:8081',
			},
			'/api': {
				target: 'http://localhost:8081',
			},
		},
	},
});
