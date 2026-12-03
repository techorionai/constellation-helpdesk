import type { SolverInput } from './solve';

/** Solve a challenge in a Web Worker, so that the main thread stays responsive (D2). */
export function runSolver(input: SolverInput, signal?: AbortSignal): Promise<number> {
  return new Promise<number>((resolve, reject) => {
    if (signal?.aborted) {
      reject(new Error('The solver stopped.'));
      return;
    }
    // A module worker file of the same origin. Not an inline `blob:` worker, because the CSP
    // refuses it.
    const worker = new Worker(new URL('./solveChallenge.ts', import.meta.url), { type: 'module' });
    const done = () => {
      signal?.removeEventListener('abort', onAbort);
      worker.terminate();
    };
    // A stop request ends the worker at once (R5): the page unmounts, or a new challenge replaces
    // this one.
    const onAbort = () => {
      done();
      reject(new Error('The solver stopped.'));
    };
    signal?.addEventListener('abort', onAbort, { once: true });
    worker.onmessage = (event: MessageEvent<{ number: number } | { error: true }>) => {
      done();
      if ('number' in event.data) resolve(event.data.number);
      else reject(new Error('The solver found no number.'));
    };
    worker.onerror = () => {
      done();
      reject(new Error('The solver failed.'));
    };
    worker.postMessage(input);
  });
}
