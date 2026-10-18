import assert from 'node:assert/strict';
import { ESLint } from 'eslint';

const eslint = new ESLint();
const forbidden = [
	"import 'node:child_process';",
	"import '$env/static/private';",
	"import '#lib/server/auth';",
	"import '../../backend/internal/foo';",
	"export * from '#lib/server/auth';",
	"void import('$env/dynamic/private');",
	"void import('#lib/server/auth');",
	"void import('node:fs');",
	"void import('fs');",
	"import 'ssh2';"
];
for (const source of forbidden) {
	const [result] = await eslint.lintText(source, { filePath: 'src/lib/boundary-probe.ts' });
	assert(
		result.messages.some((message) => message.ruleId === 'boundary/browser-only'),
		source
	);
}
const [allowed] = await eslint.lintText("import '#lib/api/client.ts';", {
	filePath: 'src/lib/boundary-probe.ts'
});
assert(!allowed.messages.some((message) => message.ruleId === 'boundary/browser-only'));
console.log('Browser import boundary checks passed.');
