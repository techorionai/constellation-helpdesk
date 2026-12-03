import { afterEach, describe, expect, it, vi } from 'vitest';
import { runSolver } from './runSolver';

const input = { salt: 's', challenge: 'c', maxnumber: 1 };

class FakeWorker {
  static last: FakeWorker | null = null;
  onmessage: ((event: MessageEvent) => void) | null = null;
  onerror: (() => void) | null = null;
  terminated = false;
  constructor() {
    FakeWorker.last = this;
  }
  postMessage() {}
  terminate() {
    this.terminated = true;
  }
}

afterEach(() => {
  vi.unstubAllGlobals();
  FakeWorker.last = null;
});

describe('runSolver', () => {
  // R5
  it('R5 ends the worker and rejects when the signal aborts', async () => {
    vi.stubGlobal('Worker', FakeWorker);
    const controller = new AbortController();
    const result = runSolver(input, controller.signal);
    controller.abort();
    await expect(result).rejects.toThrow('The solver stopped.');
    expect(FakeWorker.last?.terminated).toBe(true);
  });

  // R5
  it('R5 starts no worker if the signal is aborted already', async () => {
    vi.stubGlobal('Worker', FakeWorker);
    const controller = new AbortController();
    controller.abort();
    await expect(runSolver(input, controller.signal)).rejects.toThrow('The solver stopped.');
    expect(FakeWorker.last).toBeNull();
  });
});
