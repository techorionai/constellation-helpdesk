// The Web Worker file of the web form (D2). The page starts it from the same origin, so the CSP
// `script-src 'self'` allows it. It has no other import than the solver.
import { solve, type SolverInput } from './solve';

/** The part of the worker scope that this file uses. The DOM library has no worker scope. */
interface WorkerScope {
  onmessage: ((event: MessageEvent<SolverInput>) => void) | null;
  postMessage(message: { number: number } | { error: true }): void;
}

const scope = self as unknown as WorkerScope;

scope.onmessage = (event) => {
  solve(event.data).then(
    (number) => scope.postMessage({ number }),
    () => scope.postMessage({ error: true }),
  );
};
