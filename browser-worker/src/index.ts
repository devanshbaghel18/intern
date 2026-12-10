import { BrowserManager } from './browserManager.js';
import { loadConfig } from './config.js';
import { createWorkerServer } from './server.js';
import { TaskRunner } from './taskRunner.js';

async function main(): Promise<void> {
  const config = loadConfig();
  if (!config.authSecret) {
    console.error('FATAL: BROWSER_WORKER_AUTH_SECRET must be set');
    process.exit(1);
  }

  const browserManager = new BrowserManager(config);
  const taskRunner = new TaskRunner(config, browserManager);
  const server = createWorkerServer(config, browserManager, taskRunner);

  await new Promise<void>((resolve) => {
    server.listen(config.port, config.host, () => {
      console.log(
        JSON.stringify({
          ts: new Date().toISOString(),
          level: 'info',
          step: 'startup',
          message: `browser-worker listening on ${config.host}:${config.port}`,
        })
      );
      resolve();
    });
  });

  const shutdown = async (signal: string): Promise<void> => {
    console.log(
      JSON.stringify({
        ts: new Date().toISOString(),
        level: 'info',
        step: 'shutdown',
        message: `Received ${signal}, shutting down`,
      })
    );
    await new Promise<void>((resolve) => server.close(() => resolve()));
    await browserManager.close();
    process.exit(0);
  };

  process.on('SIGTERM', () => void shutdown('SIGTERM'));
  process.on('SIGINT', () => void shutdown('SIGINT'));
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
