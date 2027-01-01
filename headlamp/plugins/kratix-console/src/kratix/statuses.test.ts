import { readFileSync } from 'fs';
import { resolve } from 'path';
import { describe, expect, it } from 'vitest';
import { LAST_STATUS_ANNOTATION, STATUS } from './statuses';

// The Go side is the source of the words (Slack posts them). This test reads
// the Go files so a changed or added word on either side fails here.
const notify = resolve(process.cwd(), '../../../promises/shared/notify');
const goStatus = readFileSync(resolve(notify, 'status.go'), 'utf8');
const goHub = readFileSync(resolve(notify, 'hub.go'), 'utf8');

describe('status words match the Go constants', () => {
  const goWords = [...goStatus.matchAll(/^\s*status\w+\s*=\s*"([^"]+)"/gm)].map(m => m[1]);

  it('finds the Go constants', () => {
    expect(goWords.length).toBeGreaterThanOrEqual(7);
  });

  it('has exactly the same words, in the same order', () => {
    expect(Object.values(STATUS)).toEqual(goWords);
  });

  it('reads the annotation the hub-watcher writes', () => {
    const prefix = goHub.match(/annotationPrefix\s*=\s*"([^"]+)"/)?.[1];
    const suffix = goHub.match(/lastStatusAnnotation\s*=\s*annotationPrefix \+ "([^"]+)"/)?.[1];
    expect(`${prefix}${suffix}`).toBe(LAST_STATUS_ANNOTATION);
  });
});
