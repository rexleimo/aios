import { workerData } from 'node:worker_threads';
try {
  await import('./worker.mjs');
} catch (error) {
  workerData.port.postMessage({ kind: 'transport-error', message: String(error?.message || error) });
  const signal = new Int32Array(workerData.signal);
  Atomics.add(signal, 0, 1); Atomics.notify(signal, 0);
  workerData.port.close();
}
