import type { PageLoad } from './$types';

export const load: PageLoad = ({ url }) => {
	const requested = Number(url.searchParams.get('lines'));
	return { initialLines: [100, 200, 500, 1000].includes(requested) ? requested : 200 };
};
