import { describe, expect, it } from 'vitest';
import { createLineSplitter } from './logs.ts';
import {
	cleanErrorText,
	parseConfigKeys,
	parseKeyValues,
	parseLetsEncryptList,
	parseNameList,
	parsePluginList,
	parseReport,
	parseScale,
	parseVersion
} from './parse.ts';

describe('dokku output parsers', () => {
	it('parses apps:list', () => {
		expect(parseNameList('=====> My Apps\nalpha\nbeta\n')).toEqual(['alpha', 'beta']);
		expect(parseNameList(" !     You haven't deployed any applications yet\n")).toEqual([]);
		expect(parseNameList('=====> Postgres services\nthere are no postgres services\n')).toEqual([]);
	});

	it('parses multi-app reports', () => {
		const text = [
			'=====> alpha ps information',
			'       Deployed:                      true',
			'       Ps restart policy:             on-failure:10',
			'=====> beta ps information',
			'       Deployed:                      false',
			'       Ps procfile path:'
		].join('\n');
		const reports = parseReport(text);
		expect([...reports.keys()]).toEqual(['alpha', 'beta']);
		expect(reports.get('alpha')).toMatchObject({
			deployed: 'true',
			'ps restart policy': 'on-failure:10'
		});
		expect(reports.get('beta')?.['ps procfile path']).toBe('');
	});

	it('parses ps:scale tables', () => {
		const text =
			'-----> Scaling for app\n-----> proctype           qty\n-----> --------           ---\n-----> web                2\n-----> worker             0\n';
		expect(parseScale(text)).toEqual([
			{ type: 'web', quantity: 2 },
			{ type: 'worker', quantity: 0 }
		]);
	});

	it('extracts only variable names from config:show', () => {
		const text =
			'=====> app env vars\nDATABASE_URL:  postgres://u:p@h/db\nFOO:           bar baz\nMULTI:         line1\nnot a key line\n';
		expect(parseConfigKeys(text)).toEqual(['DATABASE_URL', 'FOO', 'MULTI']);
	});

	it('parses plugin:list and version', () => {
		const plugins = parsePluginList(
			"  letsencrypt   0.9.4  enabled    Automated let's encrypt\n  postgres  1.0.0 disabled   pg\n"
		);
		expect(plugins).toEqual([
			{
				name: 'letsencrypt',
				version: '0.9.4',
				enabled: true,
				description: "Automated let's encrypt"
			},
			{ name: 'postgres', version: '1.0.0', enabled: false, description: 'pg' }
		]);
		expect(parseVersion('dokku version 0.38.31\n')).toBe('0.38.31');
		expect(parseVersion('garbage')).toBeNull();
	});

	it('parses letsencrypt:list and service info', () => {
		const rows = parseLetsEncryptList(
			'-----> App name           Certificate Expiry        Time before expiry        Time before renewal\nmy-app                    2027-01-01 00:00:00       89d, 1h                   59d\n'
		);
		expect(rows).toEqual([
			{
				app: 'my-app',
				expiresAt: '2027-01-01 00:00:00',
				timeBeforeExpiry: '89d, 1h',
				timeBeforeRenewal: '59d'
			}
		]);
		expect(parseKeyValues('       Status:     running\n       Links:      a b\n')).toEqual({
			status: 'running',
			links: 'a b'
		});
	});

	it('cleans dokku error text', () => {
		expect(cleanErrorText(' !     App foo does not exist\n')).toBe('App foo does not exist');
	});
});

describe('log line splitter', () => {
	it('reassembles chunked lines per stream and flushes the tail', () => {
		const out: string[] = [];
		const s = createLineSplitter((l) => out.push(`${l.stream}:${l.text}`));
		s.push('stdout', 'hel');
		s.push('stderr', 'err1\n');
		s.push('stdout', 'lo\nwor');
		s.push('stdout', 'ld');
		s.flush();
		expect(out).toEqual(['stderr:err1', 'stdout:hello', 'stdout:world']);
	});

	it('strips ANSI codes and caps line length', () => {
		const out: string[] = [];
		const s = createLineSplitter((l) => out.push(l.text), 10);
		s.push('stdout', '\u001b[31mred\u001b[0m\n');
		s.push('stdout', 'x'.repeat(25) + '\n');
		expect(out[0]).toBe('red');
		expect(out.slice(1).map((l) => l.length)).toEqual([10, 10, 5]);
	});
});
