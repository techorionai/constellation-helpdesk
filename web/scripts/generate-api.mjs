// Generates src/api/schema.d.ts from the OpenAPI file of the service.
// With --check it makes no change. It fails if the file is not current.
import { readFileSync, writeFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import openapiTS, { astToString } from 'openapi-typescript';

const spec = new URL('../../api/openapi/Constellation.Helpdesk.openapi.yaml', import.meta.url);
// The option --out gives another file. The test of the check uses it.
const outIndex = process.argv.indexOf('--out');
const out =
  outIndex > 0
    ? pathToFileURL(resolve(process.argv[outIndex + 1]))
    : new URL('../src/api/schema.d.ts', import.meta.url);

const generated = astToString(await openapiTS(spec));
const normalize = (text) => text.replace(/\r\n/g, '\n');

if (process.argv.includes('--check')) {
  let current = '';
  try {
    current = readFileSync(out, 'utf8');
  } catch {
    // A missing file is not current.
  }
  if (normalize(current) !== normalize(generated)) {
    console.error(
      `${fileURLToPath(out)} is not current. Run "npm run generate:api" and commit the file.`,
    );
    process.exit(1);
  }
} else {
  writeFileSync(out, generated);
}
