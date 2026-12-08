// Starts PostgreSQL, Valkey, identity, events, the email service, Mailpit, and the helpdesk image
// with testcontainers.
// The pattern follows tests/integration/identity.mjs of constellation-ui-kit.
// See docs/development.md.
import { execFile } from 'node:child_process';
import { createPrivateKey, generateKeyPairSync, randomBytes, randomUUID, sign } from 'node:crypto';
import { readFileSync } from 'node:fs';
import { createServer } from 'node:net';
import { fileURLToPath } from 'node:url';
import { promisify } from 'node:util';
import { GenericContainer, Network, Wait } from 'testcontainers';

const execFileAsync = promisify(execFile);

export const repoRoot = fileURLToPath(new URL('../../..', import.meta.url));

const PG_PASSWORD = 'pgpass';
const VK_PASSWORD = 'vkpass';
export const UI_CLIENT_ID = 'helpdesk-ui';
export const REDIRECT_URI = 'http://127.0.0.1/auth/callback';
export const POST_LOGOUT_URI = 'http://127.0.0.1/';
/** The sender address of the helpdesk in the tests. The email service needs a sender rule for it. */
export const HELPDESK_FROM = 'support@example.test';

/** Read the image tags from the Go test environment, so that both tests use the same versions. */
export function imageTags() {
  const read = (file) => readFileSync(`${repoRoot}/resources/test/testserver/${file}`, 'utf8');
  const sources = { 'env.go': read('env.go'), 'mail.go': read('mail.go') };
  const tag = (name, file = 'env.go') => {
    const source = sources[file];
    const match = new RegExp(`${name}\\s*=\\s*"([^"]+)"`).exec(source);
    if (!match) throw new Error(`env.go has no ${name}`);
    return match[1];
  };
  return {
    postgres: tag('PostgresImage'),
    valkey: tag('ValkeyImage'),
    identity: tag('IdentityImage'),
    events: tag('EventsImage'),
    email: tag('EmailImage', 'mail.go'),
    mailpit: tag('MailpitImage', 'mail.go'),
  };
}

function freePort() {
  return new Promise((resolve, reject) => {
    const probe = createServer();
    probe.once('error', reject);
    probe.listen(0, '127.0.0.1', () => {
      const { port } = probe.address();
      probe.close(() => resolve(port));
    });
  });
}

function makeClientKey(id) {
  const { privateKey, publicKey } = generateKeyPairSync('ec', { namedCurve: 'prime256v1' });
  const jwk = publicKey.export({ format: 'jwk' });
  return {
    id,
    keyId: `${id}-key`,
    pem: privateKey.export({ format: 'pem', type: 'pkcs8' }),
    x: jwk.x,
    y: jwk.y,
  };
}

function clientsFile(serviceClients) {
  const lines = ['clients:'];
  for (const c of serviceClients) {
    lines.push(
      `  - id: ${c.id}`,
      `    app: ${c.app}`,
      `    name: ${c.id}`,
      '    keys:',
      `      - kid: ${c.keyId}`,
      `        jwk: { kty: EC, crv: P-256, x: "${c.x}", y: "${c.y}" }`,
    );
    if (c.roles.length > 0) {
      lines.push('    roles:', ...c.roles.map((role) => `      - ${role}`));
    }
  }
  lines.push(
    `  - id: ${UI_CLIENT_ID}`,
    '    app: helpdesk',
    '    type: public',
    '    name: Helpdesk UI',
    '    redirect_uris:',
    `      - ${REDIRECT_URI}`,
    '    post_logout_redirect_uris:',
    `      - ${POST_LOGOUT_URI}`,
  );
  return `${lines.join('\n')}\n`;
}

/** Sign a client assertion (RFC 7523) and get a client credentials token. */
export async function clientToken(issuer, client, audience, scopes) {
  const now = Math.floor(Date.now() / 1000);
  const b64 = (value) => Buffer.from(JSON.stringify(value)).toString('base64url');
  const head = b64({ alg: 'ES256', typ: 'JWT', kid: client.keyId });
  const claims = b64({
    iss: client.id,
    sub: client.id,
    aud: issuer,
    iat: now,
    exp: now + 120,
    jti: randomUUID(),
  });
  const signature = sign('sha256', Buffer.from(`${head}.${claims}`), {
    key: createPrivateKey(client.pem),
    dsaEncoding: 'ieee-p1363',
  });
  const response = await fetch(`${issuer}/oauth/token`, {
    method: 'POST',
    headers: { 'content-type': 'application/x-www-form-urlencoded' },
    body: new URLSearchParams({
      grant_type: 'client_credentials',
      client_assertion_type: 'urn:ietf:params:oauth:client-assertion-type:jwt-bearer',
      client_assertion: `${head}.${claims}.${signature.toString('base64url')}`,
      audience,
      scope: scopes.join(' '),
    }),
  });
  const body = await response.json();
  if (!response.ok) throw new Error(`token of ${client.id}: ${JSON.stringify(body)}`);
  return body.access_token;
}

/** Build the helpdesk image from the Dockerfile with the docker CLI (BuildKit sets BUILDPLATFORM). */
export async function buildHelpdeskImage() {
  const tag = `helpdesk-ui-test:${randomBytes(6).toString('hex')}`;
  await execFileAsync('docker', ['build', '-t', tag, repoRoot], { maxBuffer: 64 * 1024 * 1024 });
  return tag;
}

async function sql(postgres, statement) {
  const result = await postgres.exec([
    'psql',
    '-U',
    'postgres',
    '-v',
    'ON_ERROR_STOP=1',
    '-c',
    statement,
  ]);
  if (result.exitCode !== 0) throw new Error(`psql failed for ${statement}: ${result.output}`);
}

function healthcheck(command) {
  return { test: command, interval: 2_000, timeout: 3_000, retries: 30, startPeriod: 1_000 };
}

/**
 * Start one complete set. It returns the issuer, the origin of the helpdesk, the clients,
 * and a stop function.
 */
export async function startStack(helpdeskImage) {
  const tags = imageTags();
  const network = await new Network().start();
  const started = [];
  const stop = async () => {
    for (const container of started.reverse()) {
      await container.stop({ timeout: 5_000 }).catch(() => {});
    }
    await network.stop().catch(() => {});
  };
  try {
    const clients = [
      { ...makeClientKey('events'), app: 'events', roles: [] },
      { ...makeClientKey('email'), app: 'email', roles: ['events:producer'] },
      { ...makeClientKey('admin-svc'), app: 'admin', roles: ['email:admin'] },
      // The role email:sender lets the helpdesk send replies through the email service.
      {
        ...makeClientKey('helpdesk'),
        app: 'helpdesk',
        roles: ['events:producer', 'email:sender'],
      },
      { ...makeClientKey('ui-test'), app: 'uitest', roles: ['identity:admin'] },
      { ...makeClientKey('agent-svc'), app: 'agent', roles: ['helpdesk:support_agent'] },
    ];
    const byId = Object.fromEntries(clients.map((c) => [c.id, c]));

    const postgres = await new GenericContainer(tags.postgres)
      .withNetwork(network)
      .withNetworkAliases('pg')
      .withEnvironment({ POSTGRES_PASSWORD: PG_PASSWORD, POSTGRES_DB: 'postgres' })
      .withHealthCheck(healthcheck(['CMD-SHELL', 'pg_isready -U postgres']))
      .withWaitStrategy(Wait.forHealthCheck())
      .start();
    started.push(postgres);
    for (const statement of [
      "CREATE ROLE identity LOGIN PASSWORD 'idpass'",
      'CREATE DATABASE identity OWNER identity',
      "CREATE ROLE events LOGIN PASSWORD 'evpass'",
      'CREATE DATABASE events OWNER events',
      "CREATE ROLE email LOGIN PASSWORD 'empass'",
      'CREATE DATABASE email OWNER email',
      "CREATE ROLE helpdesk LOGIN PASSWORD 'hdpass'",
      'CREATE DATABASE helpdesk OWNER helpdesk',
    ]) {
      await sql(postgres, statement);
    }

    const valkey = await new GenericContainer(tags.valkey)
      .withNetwork(network)
      .withNetworkAliases('vk')
      .withCommand(['valkey-server', '--requirepass', VK_PASSWORD])
      .withHealthCheck(
        healthcheck(['CMD-SHELL', `valkey-cli -a ${VK_PASSWORD} ping | grep -q PONG`]),
      )
      .withWaitStrategy(Wait.forHealthCheck())
      .start();
    started.push(valkey);

    // The issuer must be known before the start, so the host port is fixed.
    const identityPort = await freePort();
    const issuer = `http://localhost:${identityPort}`;
    const identity = await new GenericContainer(tags.identity)
      .withNetwork(network)
      .withNetworkAliases('identity')
      .withEnvironment({
        IDENTITY_ISSUER: issuer,
        IDENTITY_CLIENTS_FILE: '/etc/identity/clients.yaml',
        IDENTITY_SECRETS__MASTER_KEY: randomBytes(32).toString('base64'),
        IDENTITY_SECRETS__MASTER_KEY_ID: 'test',
        IDENTITY_DATABASE__URL: 'postgres://identity:idpass@pg:5432/identity?sslmode=disable',
        IDENTITY_DATABASE__NAME: 'identity',
        IDENTITY_VALKEY__ADDRESS: 'vk:6379',
        IDENTITY_VALKEY__PASSWORD: VK_PASSWORD,
        IDENTITY_VALKEY__KEY_PREFIX: 'identity',
        IDENTITY_MFA__REQUIRE_FOR_ADMINS: 'false',
        // The tests make many logins from one address. The rate limits are not under test.
        IDENTITY_RATE_LIMIT__ENABLED: 'false',
      })
      .withCopyContentToContainer([
        { content: clientsFile(clients), target: '/etc/identity/clients.yaml' },
      ])
      .withExposedPorts({ container: 8080, host: identityPort })
      .withHealthCheck(healthcheck(['CMD', '/identity', 'healthcheck']))
      .withWaitStrategy(Wait.forHealthCheck())
      .withStartupTimeout(180_000)
      .start();
    started.push(identity);

    const clientEnv = (prefix, client) => ({
      [`${prefix}_CLIENT__ID`]: client.id,
      [`${prefix}_CLIENT__KEY_ID`]: client.keyId,
      [`${prefix}_CLIENT__PRIVATE_KEY`]: client.pem,
      [`${prefix}_CLIENT__ISSUER`]: issuer,
      [`${prefix}_CLIENT__TOKEN_URL`]: 'http://identity:8080/oauth/token',
      [`${prefix}_CLIENT__ALLOW_INSECURE_HTTP`]: 'true',
      [`${prefix}_AUTH__ISSUER`]: issuer,
      [`${prefix}_AUTH__JWKS_URL`]: 'http://identity:8080/.well-known/jwks.json',
      [`${prefix}_AUTH__ALLOW_INSECURE_HTTP`]: 'true',
      [`${prefix}_IDENTITY__URL`]: 'http://identity:8080',
      [`${prefix}_IDENTITY__ALLOW_INSECURE_HTTP`]: 'true',
      [`${prefix}_VALKEY__ADDRESS`]: 'vk:6379',
      [`${prefix}_VALKEY__PASSWORD`]: VK_PASSWORD,
    });

    const events = await new GenericContainer(tags.events)
      .withNetwork(network)
      .withNetworkAliases('events')
      .withEnvironment({
        ...clientEnv('EVENTS', byId.events),
        EVENTS_DATABASE__URL: 'postgres://events:evpass@pg:5432/events?sslmode=disable',
        EVENTS_DATABASE__NAME: 'events',
        EVENTS_VALKEY__KEY_PREFIX: 'events',
      })
      .withExposedPorts(8080, 9090)
      .withWaitStrategy(Wait.forHttp('/readyz', 9090).forStatusCode(200))
      .withStartupTimeout(180_000)
      .start();
    started.push(events);

    const mailpit = await new GenericContainer(tags.mailpit)
      .withNetwork(network)
      .withNetworkAliases('mailpit')
      .withExposedPorts(1025, 8025)
      .withWaitStrategy(Wait.forHttp('/livez', 8025).forStatusCode(200))
      .withStartupTimeout(180_000)
      .start();
    started.push(mailpit);

    const email = await new GenericContainer(tags.email)
      .withNetwork(network)
      .withNetworkAliases('email')
      .withEnvironment({
        ...clientEnv('EMAIL', byId.email),
        EMAIL_DATABASE__URL: 'postgres://email:empass@pg:5432/email?sslmode=disable',
        EMAIL_DATABASE__NAME: 'email',
        EMAIL_DATABASE__MAX_CONNS: '14',
        EMAIL_VALKEY__KEY_PREFIX: 'email',
        EMAIL_EVENTS__URL: 'http://events:8080',
        EMAIL_EVENTS__ALLOW_INSECURE_HTTP: 'true',
        EMAIL_AUTH__INTROSPECT__ISSUER: issuer,
        EMAIL_AUTH__INTROSPECT__URL: 'http://identity:8080/oauth/introspect',
        EMAIL_AUTH__INTROSPECT__ALLOW_INSECURE_HTTP: 'true',
        EMAIL_PROVIDER: 'smtp',
        EMAIL_SMTP__HOST: 'mailpit',
        EMAIL_SMTP__PORT: '1025',
        EMAIL_SMTP__TLS: 'none',
        EMAIL_SMTP__ALLOW_INSECURE: 'true',
        EMAIL_SECRETS__MASTER_KEY: Buffer.from('0123456789abcdef0123456789abcdef').toString(
          'base64',
        ),
        EMAIL_SECRETS__MASTER_KEY_ID: 'test',
      })
      .withExposedPorts(8080, 9090)
      .withWaitStrategy(Wait.forHttp('/readyz', 9090).forStatusCode(200))
      .withStartupTimeout(180_000)
      .start();
    started.push(email);

    // One helpdesk container has the web form on (plan 015, D8). A second container uses the same
    // database and Valkey with the web form off, so that a test sees the off state with no mock.
    const startHelpdesk = async (alias, webForm) => {
      const port = await freePort();
      const container = await new GenericContainer(helpdeskImage)
        .withNetwork(network)
        .withNetworkAliases(alias)
        .withEnvironment({
          ...clientEnv('HELPDESK', byId.helpdesk),
          HELPDESK_DATABASE__URL: 'postgres://helpdesk:hdpass@pg:5432/helpdesk?sslmode=disable',
          HELPDESK_DATABASE__NAME: 'helpdesk',
          HELPDESK_VALKEY__KEY_PREFIX: 'helpdesk',
          HELPDESK_AUTH__INTROSPECT__URL: 'http://identity:8080/oauth/introspect',
          HELPDESK_AUTH__INTROSPECT__ALLOW_INSECURE_HTTP: 'true',
          HELPDESK_EVENTS__URL: 'http://events:8080',
          HELPDESK_EVENTS__ALLOW_INSECURE_HTTP: 'true',
          HELPDESK_EMAIL__URL: 'http://email:8080',
          HELPDESK_EMAIL__ALLOW_INSECURE_HTTP: 'true',
          HELPDESK_EMAIL__FROM: HELPDESK_FROM,
          // The shortest poll interval that the service accepts (MinSLAPoll is 5s) keeps the wait for an SLA breach short.
          HELPDESK_SLA__POLL_INTERVAL: '5s',
          HELPDESK_PUBLIC_BASE_URL: `http://localhost:${port}`,
          ...(webForm
            ? {
                HELPDESK_WEBFORM__ENABLED: 'true',
                HELPDESK_WEBFORM__CHALLENGE_KEY: randomBytes(32).toString('hex'),
                // The organization name that the public page shows above the title (plan 025).
                HELPDESK_WEBFORM__ORG_NAME: 'Acme Support',
                // A small maxnumber makes the solve fast. All browser tests use one client IP
                // address, so the limits are high.
                HELPDESK_WEBFORM__CHALLENGE_MAX_NUMBER: '1000',
                HELPDESK_WEBFORM__CHALLENGE_IP_LIMIT_PER_MINUTE: '1000',
                HELPDESK_WEBFORM__SUBMIT_IP_LIMIT_PER_HOUR: '1000',
                HELPDESK_WEBFORM__MAX_NEW_TICKETS_PER_SENDER_PER_HOUR: '1000',
              }
            : { HELPDESK_WEBFORM__ENABLED: 'false' }),
        })
        .withExposedPorts({ container: 8080, host: port }, 9090)
        .withWaitStrategy(Wait.forHttp('/readyz', 9090).forStatusCode(200))
        .withStartupTimeout(180_000)
        .start();
      started.push(container);
      return { container, origin: `http://127.0.0.1:${port}` };
    };
    const { container: helpdesk, origin: helpdeskOrigin } = await startHelpdesk('helpdesk', true);
    // The second container starts after the first, so the two do not run the migrations together.
    const { origin: disabledOrigin } = await startHelpdesk('helpdesk-disabled', false);

    return {
      issuer,
      origin: helpdeskOrigin,
      // The helpdesk with the web form off (E3).
      disabledOrigin,
      clients: byId,
      // The browser tests read the audit stream with the valkey-cli of this container.
      valkey: { containerId: valkey.getId(), password: VK_PASSWORD },
      // The browser tests read Mailpit and call the admin API of the email service from the host.
      mailpitUrl: `http://127.0.0.1:${mailpit.getMappedPort(8025)}`,
      emailUrl: `http://127.0.0.1:${email.getMappedPort(8080)}`,
      logs: async () => {
        const stream = await helpdesk.logs();
        let text = '';
        for await (const chunk of stream) text += chunk.toString();
        return text;
      },
      stop,
    };
  } catch (error) {
    await stop();
    throw error;
  }
}
