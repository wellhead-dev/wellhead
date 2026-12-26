import { defineConfig, devices } from '@playwright/test';
import serve from './serve.cjs';

export default defineConfig({
  testDir: '.',
  outputDir: '../../dist/browsers',
  timeout: 60_000,
  forbidOnly: Boolean(process.env.CI),
  reporter: [['list']],
  use: { baseURL: serve.url, trace: 'retain-on-failure', screenshot: 'only-on-failure' },
  webServer: serve.local ? { command: serve.command, url: serve.url, timeout: 180_000, reuseExistingServer: !process.env.CI } : undefined,
  projects: [
    { name: 'chromium', use: { ...devices['Desktop Chrome'], viewport: { width: 1440, height: 900 } } },
    { name: 'firefox', use: { ...devices['Desktop Firefox'], viewport: { width: 1440, height: 900 } } },
    { name: 'webkit', use: { ...devices['Desktop Safari'], viewport: { width: 1440, height: 900 } } },
    { name: 'iphone', use: { ...devices['iPhone 15'] } },
    { name: 'android', use: { ...devices['Pixel 7'] } },
  ],
});
