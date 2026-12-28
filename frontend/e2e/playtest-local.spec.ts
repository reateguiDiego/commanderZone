import { expect, test, type Locator, type Page } from '@playwright/test';
import { authStorageState, createRealUserSession } from './support/auth';
import { drawMine } from './support/game-table';

const API_BASE_URL = process.env['E2E_API_BASE_URL'] ?? 'http://127.0.0.1:8000';

test('playtest uses the deck locally without gameplay requests', async ({ browser, request, baseURL }) => {
  test.setTimeout(180_000);
  if (!baseURL) throw new Error('Playtest requires a base URL.');
  const user = await createRealUserSession(request, 'playtest-local');
  const search = async (name: string): Promise<string> => {
    const response = await request.get(API_BASE_URL + '/cards/search', { params: { q: name, limit: 5 } });
    expect(response.ok()).toBeTruthy();
    const body = await response.json() as { data: { scryfallId: string }[] };
    const id = body.data[0]?.scryfallId;
    if (!id) throw new Error('Missing test card: ' + name);
    return id;
  };
  const [commander, land] = await Promise.all([search("Atraxa, Praetors' Voice"), search('Forest')]);
  const built = await request.post(API_BASE_URL + '/decks/quick-build', {
    headers: { Authorization: 'Bearer ' + user.token },
    data: { name: 'Local playtest', cards: [
      { scryfallId: commander, quantity: 1, section: 'commander' },
      { scryfallId: land, quantity: 11, section: 'main' },
    ] },
  });
  expect(built.ok()).toBeTruthy();
  const deck = await built.json() as { deck: { id: string; slug?: string | null } };
  const context = await browser.newContext({
    baseURL, storageState: authStorageState(baseURL, user.user, user.refreshToken),
  });
  try {
    const page = await context.newPage();
    await page.goto('/decks/' + (deck.deck.slug ?? deck.deck.id));
    await expect(page.locator('.deck-catalog-panel')).toBeVisible();
    const launch = page.getByRole('button', { name: 'Playtest' }).first();
    await expect(launch).toBeVisible();

    const apiOrigin = new URL(API_BASE_URL).origin;
    const requests: string[] = [];
    const sockets: string[] = [];
    page.on('request', req => {
      const url = new URL(req.url());
      if (url.origin === apiOrigin) requests.push(req.url());
    });
    page.on('websocket', socket => {
      if (!socket.url().includes('127.0.0.1:4200')) sockets.push(socket.url());
    });

    await launch.click();
    const setup = page.locator('app-playtest-setup-modal app-modal .modal-panel');
    await expect(setup).toBeVisible();
    const description = setup.locator('.mulligan-description');
    await expect(description).toBeVisible();
    const londonDescription = await description.textContent();
    await setup.locator('.format-select-trigger').click();
    await setup.getByRole('option', { name: /Vancouver/i }).click();
    await expect(description).not.toHaveText(londonDescription ?? '');
    await setup.getByRole('switch').click();
    await expect(setup.getByRole('switch')).toHaveAttribute('aria-checked', 'false');
    await setup.locator('.format-select-trigger').click();
    await setup.getByRole('option', { name: /London/i }).click();
    await setup.getByRole('switch').click();
    await setup.locator('footer .cz-button--primary').click();
    await expect(page).toHaveURL(/\/playtest\/[a-z0-9-]+$/);
    const playtestUrl = page.url();
    await expect(page.getByTestId('mulligan-overlay')).toBeVisible();
    await expect(page.getByTestId('chat-open')).toHaveCount(0);
    await expect(page.getByTestId('mulligan-close')).toHaveClass(/cz-button--tone-danger/);
    expect(await page.getByTestId('mulligan-take').evaluate(button => parseFloat(getComputedStyle(button).minHeight)))
      .toBeGreaterThan(30);
    await expect(page.locator('.playtest-exit-button')).toHaveClass(/cz-button--tone-danger/);
    await expect(page.locator('.game-table-opponents')).toHaveCount(0);
    await expect(page.getByTestId('follow-active-turn-player')).toHaveCount(0);
    await expect(page.getByTestId('game-table-grid')).toHaveCount(0);
    await page.getByTestId('mulligan-take').click();
    await expect(page.getByTestId('mulligan-keep')).toBeEnabled();
    await page.getByTestId('mulligan-keep').click();
    await expect(page.getByTestId('mulligan-overlay')).toHaveCount(0);
    await page.locator('.header-reveal-trigger').hover();
    await page.locator('.playtest-exit-button').click();
    const exitModal = page.locator('app-modal .modal-panel');
    await expect(exitModal).toBeVisible();
    const cancelExit = exitModal.locator('footer .cz-button--secondary');
    expect(await cancelExit.evaluate(button => parseFloat(getComputedStyle(button).minHeight))).toBeGreaterThan(30);
    await cancelExit.click();
    await expect(exitModal).toHaveCount(0);
    const libraryCount = page.locator('[data-testid="zone-count"][data-zone="library"]').first();
    await expect(libraryCount).toHaveText('4');
    await drawMine(page);
    await expect(libraryCount).toHaveText('3');
    await page.locator('[data-testid="zone-pile"][data-zone="library"]').click({ button: 'right' });
    await page.getByTestId('library-view').locator('.submenu-trigger').click();
    await page.getByTestId('library-view').getByRole('menuitem').first().click();
    await expect(page.getByTestId('zone-modal')).toBeVisible();
    await page.getByTestId('zone-modal-close').click();
    await page.getByTestId('battlefield-zone').click({ button: 'right', position: { x: 80, y: 80 } });
    await page.getByTestId('create-token').click();
    await page.locator('input[name="gameplayCardSearch"]').fill('Goblin');
    await page.locator('.local-create-button').click();
    const goblin = page.locator('[data-testid="game-card"][data-card-name="Goblin"][data-zone="battlefield"]');
    await expect(goblin).toBeVisible();
    const originalWidth = (await goblin.boundingBox())?.width;
    if (!originalWidth) throw new Error('Missing token bounds.');
    await page.getByTestId('battlefield-zoom-controls').getByRole('button').first().click();
    const zoom = page.getByTestId('battlefield-zoom-slider');
    await expect(zoom).toBeVisible();
    await zoom.press('End');
    await expect.poll(async () => (await goblin.boundingBox())?.width ?? 0).toBeGreaterThan(originalWidth);
    await page.getByTestId('battlefield-zoom-popover').locator('.reset-button').click();
    await page.getByTestId('battlefield-zone').click({ position: { x: 80, y: 80 } });
    const handCard = page.locator('[data-testid="game-card"][data-zone="hand"]').last();
    const battlefield = page.getByTestId('battlefield-zone');
    await dragCard(page, handCard, battlefield);
    const forest = battlefield.locator('[data-testid="game-card"][data-card-name="Forest"]');
    await expect(forest).toHaveCount(1);
    const forestId = await forest.getAttribute('data-card-instance-id');
    if (!forestId) throw new Error('Missing battlefield card ID.');
    const originalPosition = await savedCardPosition(page, forestId);
    await dragFromCenter(page, forest, battlefield, 0.3, 0.3);
    await expect.poll(() => savedCardPosition(page, forestId)).not.toEqual(originalPosition);
    const movedPosition = await savedCardPosition(page, forestId);
    if (!movedPosition) throw new Error('Missing moved card bounds.');
    const libraryPile = page.locator('[data-testid="zone-pile"][data-zone="library"]');
    await dragFromCenter(page, libraryPile, battlefield, 0.75, 0.35);
    await expect(libraryCount).toHaveText('2');
    const libraryDrop = forest.locator(`:scope:not([data-card-instance-id="${forestId}"])`);
    await expect(libraryDrop).toHaveCount(1);
    const libraryDropId = await libraryDrop.getAttribute('data-card-instance-id');
    if (!libraryDropId) throw new Error('Missing library drop ID.');
    const libraryPosition = await savedCardPosition(page, libraryDropId) as { x: number; y: number; unit?: string } | null;
    expect(libraryPosition?.unit).toBe('ratio');
    expect(libraryPosition?.x).toBeGreaterThan(0.5);
    expect(libraryPosition?.y).toBeGreaterThan(0);
    await expect(page.getByTestId('game-screen')).toBeVisible();
    expect(requests).toEqual([]);
    expect(sockets).toEqual([]);
    await page.reload();
    await expect(page.getByTestId('game-screen')).toBeVisible();
    await expect(page.getByTestId('mulligan-overlay')).toHaveCount(0);
    await expect(battlefield.locator('[data-testid="game-card"][data-card-name="Forest"]')).toHaveCount(2);
    await expect(battlefield.locator('[data-testid="game-card"][data-card-name="Goblin"]')).toHaveCount(1);
    expect(await savedCardPosition(page, forestId)).toEqual(movedPosition);
    expect(await savedCardPosition(page, libraryDropId)).toEqual(libraryPosition);
    await expect(libraryCount).toHaveText('2');
    expect(requests).toEqual([]);
    expect(sockets).toEqual([]);
    await page.goto('/playtest/missing-session-1234');
    await expect(page).toHaveURL(/\/404$/);
    await expect(page.locator('app-not-found-page')).toBeVisible();
    await page.goto(playtestUrl);
    await expect(page.getByTestId('game-screen')).toBeVisible();
    await expect(forest).toHaveCount(2);

    await page.close();
    const reopened = await context.newPage();
    const reopenedRequests: string[] = [];
    reopened.on('request', req => {
      if (new URL(req.url()).origin === apiOrigin) reopenedRequests.push(req.url());
    });
    await reopened.goto(playtestUrl);
    await expect(reopened.getByTestId('game-screen')).toBeVisible();
    await expect(reopened.getByTestId('mulligan-overlay')).toHaveCount(0);
    await expect(reopened.locator('[data-testid="game-card"][data-zone="battlefield"][data-card-name="Forest"]')).toHaveCount(2);
    expect(reopenedRequests).toEqual([]);

    await reopened.locator('.header-reveal-trigger').hover();
    await reopened.locator('.playtest-exit-button').click();
    await reopened.locator('app-modal .modal-panel footer .cz-button--primary').click();
    await expect(reopened).not.toHaveURL(playtestUrl);
    await reopened.goto(playtestUrl);
    await expect(reopened).toHaveURL(/\/404$/);

    await reopened.goto('/decks/' + (deck.deck.slug ?? deck.deck.id));
    await reopened.getByRole('button', { name: 'Playtest' }).first().click();
    await reopened.locator('app-playtest-setup-modal footer .cz-button--primary').click();
    await expect(reopened).toHaveURL(/\/playtest\/[a-z0-9-]+$/);
    const concededUrl = reopened.url();
    await expect(reopened.getByTestId('mulligan-overlay')).toBeVisible();
    await reopened.getByTestId('mulligan-take').click();
    await reopened.getByTestId('mulligan-keep').click();
    await reopened.getByTestId('game-screen').evaluate(element => {
      const rect = element.getBoundingClientRect();
      element.dispatchEvent(new MouseEvent('contextmenu', {
        bubbles: true, cancelable: true, button: 2, buttons: 2,
        clientX: rect.left + 24, clientY: rect.top + 24,
      }));
    });
    await reopened.getByTestId('game-menu-concede').click();
    await reopened.locator('app-modal .modal-panel footer .cz-button--primary').click();
    await expect(reopened).not.toHaveURL(concededUrl);
    await reopened.goto(concededUrl);
    await expect(reopened).toHaveURL(/\/404$/);
  } finally {
    await context.close();
  }
});

async function dragCard(page: Page, source: Locator, target: Locator): Promise<void> {
  const hand = page.getByTestId('hand-area');
  await hand.locator('.hand-hover-strip').hover();
  await expect(hand).toHaveClass(/hand-revealed/);
  await dragFromCenter(page, source, target, 0.6, 0.45);
}

async function dragFromCenter(page: Page, source: Locator, target: Locator, x: number, y: number): Promise<void> {
  await source.hover();
  const [from, to] = await Promise.all([source.boundingBox(), target.boundingBox()]);
  if (!from || !to) throw new Error('Missing drag bounds.');
  const start = { x: from.x + from.width / 2, y: from.y + from.height / 2 };
  const end = { x: to.x + to.width * x, y: to.y + to.height * y };
  await page.mouse.move(start.x, start.y);
  await page.mouse.down();
  await page.mouse.move(start.x + 12, start.y - 24, { steps: 4 });
  await page.mouse.move(end.x, end.y, { steps: 12 });
  await page.mouse.up();
}

async function savedCardPosition(page: Page, id: string): Promise<unknown> {
  return page.evaluate(instanceId => {
    const key = Object.keys(localStorage).find(key => key.startsWith('commanderzone.playtest.session.'));
    const raw = key ? localStorage.getItem(key) : null;
    if (!raw) return null;
    const session = JSON.parse(raw) as {
      snapshot: { players: Record<string, { zones: { battlefield: { instanceId: string; position?: unknown }[] } }> };
    };
    return Object.values(session.snapshot.players).flatMap(player => player.zones.battlefield)
      .find(card => card.instanceId === instanceId)?.position ?? null;
  }, id);
}
