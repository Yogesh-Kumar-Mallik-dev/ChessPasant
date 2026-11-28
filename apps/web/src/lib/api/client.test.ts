// @vitest-environment happy-dom
import { describe, it, expect, beforeEach, vi } from 'vitest';
import { get } from 'svelte/store';
import { api } from './client';
import { authStore } from '../stores/auth';

describe('Web API Client & AuthStore Integration Coverage', () => {
	beforeEach(() => {
		localStorage.clear();
		vi.restoreAllMocks();
	});

	it('covers all api.* endpoints, uploadAvatar, getPgn, 401 token refresh, and errors', async () => {
		localStorage.setItem('access_token', 'tok_init');
		localStorage.setItem('refresh_token', 'ref_init');

		let return401Once = true;
		const fetchMock = vi.fn(async (url: RequestInfo | URL, init?: RequestInit) => {
			const u = String(url);
			if (u.endsWith('/users/me') && return401Once) {
				return401Once = false;
				return new Response(JSON.stringify({ error: { message: 'expired' } }), { status: 401 });
			}
			if (u.endsWith('/auth/refresh')) {
				return new Response(JSON.stringify({ accessToken: 'tok_new', refreshToken: 'ref_new' }), { status: 200 });
			}
			if (u.endsWith('/games/g1/pgn')) {
				return new Response('1. e4 e5 *', { status: 200 });
			}
			if (u.endsWith('/games/bad/pgn')) {
				return new Response('not found', { status: 404 });
			}
			if (u.endsWith('/fail-endpoint')) {
				return new Response(JSON.stringify({ error: { message: 'boom' } }), { status: 400 });
			}
			return new Response(JSON.stringify({ ok: true, url: u, method: init?.method || 'GET' }), { status: 200 });
		});
		vi.stubGlobal('fetch', fetchMock);

		// auth
		await api.auth.sendRegisterOtp({ username: 'a', email: 'a@b.com', password: 'pw' });
		await api.auth.verifyRegisterOtp({ email: 'a@b.com', otp: '123456' });
		await api.auth.resendRegisterOtp({ email: 'a@b.com' });
		await api.auth.register({ username: 'a', email: 'a@b.com', password: 'pw' });
		await api.auth.login({ username: 'a', password: 'pw' });
		await api.auth.refresh('ref_init');
		await api.auth.getWSTicket();

		// 401 -> refresh -> retry on users.getMe
		await api.users.getMe();
		expect(localStorage.getItem('access_token')).toBe('tok_new');

		// users
		await api.users.getUser('alice');
		await api.users.search('ali');
		await api.users.updateProfile({ bio: 'hi', country: 'IN' });
		await api.users.uploadAvatar(new File(['png'], 'a.png', { type: 'image/png' }));
		await api.users.linkAccounts({ chessComUsername: 'cc', lichessUsername: 'li' });
		await api.users.getExternalStats('alice');
		await api.users.getExternalGames('alice', 'lichess', 10);

		// friends & challenges
		await api.friends.list();
		await api.friends.sendRequest('bob');
		await api.friends.respondRequest('req1', true);
		await api.friends.remove('u2');
		await api.challenges.list();
		await api.challenges.create({ challengedId: 'u2', initial: 300, increment: 0, rated: false, colorPref: 'white' });
		await api.challenges.respond('c1', true);
		await api.challenges.cancel('c1');

		// games
		await api.games.list({ userId: 'u1', limit: 5 });
		await api.games.create({ initial: 300, increment: 0 });
		await api.games.get('g1');
		await api.games.getActive();
		await api.games.makeMove('g1', { from: 'e2', to: 'e4' });
		await api.games.resign('g1');
		await api.games.offerDraw('g1');
		await api.games.acceptDraw('g1');
		await api.games.declineDraw('g1');
		await api.games.join('g1');
		await api.games.review('g1');
		expect(await api.games.getPgn('g1')).toBe('1. e4 e5 *');
		await expect(api.games.getPgn('bad')).rejects.toThrow('Failed to fetch game PGN');

		// chess & analysis
		await api.chess.legalMoves(undefined, 'e2');
		await api.chess.move('fen', 'e2', 'e4');
		await api.chess.botMove('fen', 2);
		await api.analysis.evaluate('fen', 8);
		await api.analysis.review('1. e4 e5');
		await api.analysis.review([{ from: 'e2', to: 'e4', san: 'e4' }]);
		await api.analysis.review({ pgn: '1. d4' });

		// matchmaking, leaderboard, puzzles
		await api.matchmaking.join({ initial: 300, increment: 0 });
		await api.matchmaking.status();
		await api.matchmaking.leave();
		await api.leaderboard.get('blitz');
		await api.puzzles.getRandom({ category: 'mate', tier: 1, minRating: 800, maxRating: 1200 });
		await api.puzzles.getDaily();
		await api.puzzles.getWeekly();
		await api.puzzles.getById('p1');
		await api.puzzles.getHint('p1', 0);
		await api.puzzles.getSolution('p1');
		await api.puzzles.solve('p1', true);
		await api.puzzles.solve('p1', { move: 'e2e4', plyIndex: 0 });

		// logout clears tokens
		await api.auth.logout();
		expect(localStorage.getItem('access_token')).toBeNull();
	});

	it('covers authStore.init() success, refresh recovery, failure cleanup, and logout', async () => {
		localStorage.setItem('access_token', 'tok_ok');
		vi.stubGlobal(
			'fetch',
			vi.fn(async () =>
				new Response(JSON.stringify({ user: { id: 'u1', username: 'alice', email: 'a@b.com' }, ratings: { blitz: 1200 } }), {
					status: 200
				})
			)
		);
		await authStore.init();
		expect(get(authStore).user?.username).toBe('alice');

		// logout clears store & tokens
		authStore.logout();
		expect(get(authStore).user).toBeNull();

		// init() failure clears invalid tokens
		localStorage.setItem('refresh_token', 'bad_ref');
		vi.stubGlobal(
			'fetch',
			vi.fn(async () => new Response(JSON.stringify({ error: { message: 'invalid' } }), { status: 401 }))
		);
		await authStore.init();
		expect(get(authStore).user).toBeNull();
		expect(localStorage.getItem('refresh_token')).toBeNull();
	});
});
