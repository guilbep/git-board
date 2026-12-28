// A person without an SSH key: a passkey made on the page, listed in the
// repository, signs a decision there, and no comment asks for it. Chrome's own
// virtual device stands for their computer.
import { expect, test } from '@playwright/test';
import { execFileSync } from 'node:child_process';
import { rmSync } from 'node:fs';
import { join } from 'node:path';
import { identity, issue } from './board';

const dir = () => join(process.env.E2E_DIR ?? '', 'repo');
const git = (...args: string[]) => execFileSync('git', ['-c', 'user.name=E2E', '-c', 'user.email=e2e@example.com', '-c', 'commit.gpgsign=false', ...args], { cwd: dir(), encoding: 'utf8' }).trim();

let start = '';
test.beforeEach(() => {
  start = git('rev-parse', 'HEAD');
});
test.afterEach(() => {
  git('reset', '-q', '--soft', start);
  git('reset', '-q', '--', '.allowed_signers');
  rmSync(join(dir(), '.allowed_signers'), { force: true });
});

test('A passkey signs a decision, and nothing is written without it', async ({ page, request, baseURL }) => {
  await identity(request);
  const made = await issue(request, 'Signed with a passkey', ['status=ready']);
  const cdp = await page.context().newCDPSession(page);
  await cdp.send('WebAuthn.enable');
  const { authenticatorId } = await cdp.send('WebAuthn.addVirtualAuthenticator', {
    options: { protocol: 'ctap2', transport: 'internal', hasResidentKey: true, hasUserVerification: true, isUserVerified: true, automaticPresenceSimulation: true },
  });

  const home = baseURL!.replace('127.0.0.1', 'localhost'); // a passkey belongs to a name
  await page.goto(`${home}/#/settings/keys`);
  await page.getByRole('button', { name: 'Make a passkey' }).click();
  await expect(page.getByTestId('your-passkey')).toContainText('not on main yet');
  git('add', '.allowed_signers');
  git('commit', '-q', '-m', 'who signs', '--', '.allowed_signers');

  await page.goto(`${home}/#/issues/${made.id}`);
  const panel = page.getByRole('region', { name: 'The cycle' });
  const accept = panel.getByRole('button', { name: 'Accept without criteria' });
  // the person says no: nothing is written, and the page says so
  await cdp.send('WebAuthn.setUserVerified', { authenticatorId, isUserVerified: false });
  await accept.click();
  await expect(page.getByText(/Not signed, so nothing was written/).first()).toBeVisible({ timeout: 15_000 });
  await expect(page.getByText('Accepted without acceptance criteria')).toHaveCount(0);
  await cdp.send('WebAuthn.setUserVerified', { authenticatorId, isUserVerified: true });
  await accept.click();
  await expect(page.getByText('Accepted without acceptance criteria')).toBeVisible();
  await expect(page.locator('.gb-comment', { hasText: 'Accepted without' }).locator('[data-seal="good"]')).toHaveText(/signed/);
  await panel.getByRole('radio', { name: 'Low' }).check();
  await panel.getByRole('button', { name: 'Set the risk: low' }).click();
  await expect(page.locator('.gb-event', { hasText: 'Risk' }).locator('[data-seal="good"]')).toHaveText(/signed/);
});
