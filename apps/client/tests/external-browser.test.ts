import { createBrowserHandoff } from '../src/lib/external-browser';
import { expect, test } from 'bun:test';

const original = 'https://auth.example.test/login?state=original';
const retry = 'https://auth.example.test/login?state=retry';

function browser() {
  const opened: string[] = [];
  const handoff = createBrowserHandoff(async () => async (url) => {
    opened.push(url);
  });
  return { handoff, opened };
}

test('a late provider URL after cancellation does not open the browser', async () => {
  const { handoff, opened } = browser();
  const callback = handoff.start();
  handoff.cancel();
  await callback(original);
  expect(opened).toEqual([]);
});

test('retrying sign-in opens only the new provider URL even if the cancelled callback arrives first', async () => {
  const { handoff, opened } = browser();
  const first = handoff.start();
  handoff.cancel();
  const second = handoff.start();
  await first(original);
  await second(retry);
  expect(opened).toEqual([retry]);
});

test('cancelling while the desktop browser runtime loads prevents the pending launch', async () => {
  const { handoff, opened } = browser();
  const launch = handoff.start()(original);
  handoff.cancel();
  await launch;
  expect(opened).toEqual([]);
});
