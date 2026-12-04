// Settings › Release, Discover from the repository: the form takes what
// the repository's files say and saves nothing by itself. The test
// answers the route; what it reads is proved in tools/ship (TestDiscover).
import { expect, test } from '@playwright/test';

test('Discover fills the release form and says what is still to fill in', async ({ page }) => {
  const errs: Error[] = [];
  page.on('pageerror', (e) => errs.push(e));
  await page.route('**/api/releases/discover', (r) =>
    r.fulfill({
      json: {
        environments: ['dev', 'prod'],
        checks: 'make ci',
        prepare: 'bash scripts/fetch-data.sh',
        images: [{ name: 'backend', context: './backend' }],
        chart_path: '',
        deploy: [{ repo: 'git@github.com:acme/config.git', path: 'acme/app/overlays/{env}', registry: 'ghcr.io/acme/app' }],
        binaries: null,
        notes: ['Images: one for each Dockerfile.'],
        missing: ["The chart's OCI registry."],
      },
    }),
  );
  await page.goto('/#/settings/release');
  await page.getByRole('button', { name: 'Discover from the repository' }).click();
  await expect(page.getByLabel('Environment 1')).toHaveValue('dev');
  await expect(page.getByLabel('The checks command')).toHaveValue('make ci');
  await expect(page.getByLabel('The command run before the images are built')).toHaveValue('bash scripts/fetch-data.sh');
  await expect(page.getByLabel("The image's name")).toHaveValue('backend');
  await expect(page.getByLabel('The config repository')).toHaveValue('git@github.com:acme/config.git');
  await expect(page.getByLabel('The registry of the images')).toHaveValue('ghcr.io/acme/app');
  await expect(page.getByRole('status').filter({ hasText: 'Still yours to fill in' })).toContainText("The chart's OCI registry.");
  await expect(page.getByRole('button', { name: 'Save', exact: true })).toBeEnabled();
  expect(errs).toEqual([]);
});
