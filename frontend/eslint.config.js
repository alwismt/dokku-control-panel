import prettier from 'eslint-config-prettier';
import path from 'node:path';
import js from '@eslint/js';
import svelte from 'eslint-plugin-svelte';
import { defineConfig, includeIgnoreFile } from 'eslint/config';
import globals from 'globals';
import ts from 'typescript-eslint';
import { builtinModules } from 'node:module';

const gitignorePath = path.resolve(import.meta.dirname, '../.gitignore');
// The same rule covers static imports, re-exports, and dynamic imports.
// Gitignore-style patterns would treat an unescaped #lib as a comment.
const browserBoundary = {
	meta: {
		type: 'problem',
		schema: [],
		messages: { server: 'Server access belongs in the Go backend.' }
	},
	create(context) {
		const check = (node) => {
			const source = node.source?.value;
			if (typeof source !== 'string') return;
			if (
				source.startsWith('node:') ||
				builtinModules.includes(source) ||
				/^[$#]lib\/server(?:\/|$)/.test(source) ||
				/^\$env\/(?:static|dynamic)\/private(?:\/|$|\?)/.test(source) ||
				/(?:^|\/)(?:backend|legacy-server|executor)(?:\/|$)/.test(source) ||
				/^(?:better-auth|better-sqlite3|drizzle-orm|ssh2)(?:\/|$)/.test(source)
			)
				context.report({ node, messageId: 'server' });
		};
		return {
			ImportDeclaration: check,
			ExportNamedDeclaration: check,
			ExportAllDeclaration: check,
			ImportExpression: check
		};
	}
};

export default defineConfig(
	includeIgnoreFile(gitignorePath),
	{ ignores: ['build/**', '.svelte-kit/**', 'test-results/**', 'playwright-report/**'] },
	js.configs.recommended,
	ts.configs.recommended,
	svelte.configs.recommended,
	prettier,
	svelte.configs.prettier,
	{
		languageOptions: { globals: { ...globals.browser, ...globals.node } },
		rules: {
			// typescript-eslint strongly recommend that you do not use the no-undef lint rule on TypeScript projects.
			// see: https://typescript-eslint.io/troubleshooting/faqs/eslint/#i-get-errors-from-the-no-undef-rule-about-global-variables-not-being-defined-even-though-there-are-no-typescript-errors
			'no-undef': 'off',
			// This SPA is deployed at / beside absolute /api routes; configurable base paths are unsupported.
			'svelte/no-navigation-without-resolve': 'off'
		}
	},
	{
		files: ['**/*.svelte', '**/*.svelte.ts', '**/*.svelte.js'],
		languageOptions: {
			parserOptions: {
				projectService: true,
				extraFileExtensions: ['.svelte'],
				parser: ts.parser
			}
		}
	},
	{
		files: ['src/**/*.{ts,js,svelte}'],
		plugins: { boundary: { rules: { 'browser-only': browserBoundary } } },
		rules: { 'boundary/browser-only': 'error' }
	}
);
