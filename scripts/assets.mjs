import { createHash } from 'node:crypto';
import { mkdir, readFile, writeFile } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';

const root = new URL('../', import.meta.url);
const manifest = JSON.parse(await readFile(new URL('node_modules/htmx.org/package.json', root), 'utf8'));
const script = await readFile(new URL('node_modules/htmx.org/dist/htmx.min.js', root));
const license = await readFile(new URL('node_modules/htmx.org/LICENSE', root));
const metadata = Buffer.from(`${JSON.stringify({
  package: 'htmx.org',
  version: manifest.version,
  source: `https://www.npmjs.com/package/htmx.org/v/${manifest.version}`,
  sha256: createHash('sha256').update(script).digest('hex'),
}, null, 2)}\n`);

for (const [name, expected] of [['htmx.min.js', script], ['LICENSE.htmx', license], ['htmx.json', metadata]]) {
  const destination = new URL(`internal/web/static/${name}`, root);
  if (process.argv.includes('--check')) {
    const actual = await readFile(destination);
    if (!actual.equals(expected)) {
      throw new Error(`${fileURLToPath(destination)} differs from locked dependency; run npm run assets and review`);
    }
  } else {
    await mkdir(new URL('.', destination), { recursive: true });
    await writeFile(destination, expected);
  }
}

const aceManifest = JSON.parse(await readFile(new URL('node_modules/ace-builds/package.json', root), 'utf8'));
const diffManifest = JSON.parse(await readFile(new URL('node_modules/ace-diff/package.json', root), 'utf8'));
const diffLibraryManifest = JSON.parse(await readFile(new URL('node_modules/@sanity/diff-match-patch/package.json', root), 'utf8'));
const vendorFiles = [
  ['ace.js', 'node_modules/ace-builds/src-min-noconflict/ace.js'],
  ['ace-mode-json.js', 'node_modules/ace-builds/src-min-noconflict/mode-json.js'],
  ['ace-theme-chrome.js', 'node_modules/ace-builds/src-min-noconflict/theme-chrome.js'],
  ['ace-theme-tomorrow-night.js', 'node_modules/ace-builds/src-min-noconflict/theme-tomorrow_night.js'],
  ['ace-diff.js', 'node_modules/ace-diff/dist/index.mjs'],
  ['ace-diff.css', 'node_modules/ace-diff/dist/styles.css'],
  ['LICENSE.ace', 'node_modules/ace-builds/LICENSE'],
  ['LICENSE.ace-diff', 'node_modules/ace-diff/LICENSE.md'],
  ['LICENSE.diff-match-patch', 'node_modules/@sanity/diff-match-patch/LICENSE'],
].map(async ([name, source]) => [name, await readFile(new URL(source, root))]);
const aceFiles = await Promise.all(vendorFiles);
const aceStyleSources = [
  ['ace/ace.css', 'node_modules/ace-builds/css/ace.css'],
  ['ace/theme/chrome.css', 'node_modules/ace-builds/css/theme/chrome.css'],
  ['ace/theme/tomorrow_night.css', 'node_modules/ace-builds/css/theme/tomorrow_night.css'],
];
const aceImages = new Map();
for (const [name, source] of aceStyleSources) {
  const sourceURL = new URL(source, root);
  let style = (await readFile(sourceURL)).toString('utf8');
  for (const match of style.matchAll(/url\(["']?([^"')]+)["']?\)/g)) {
    const sourcePath = match[1];
    if (/^(data:|https?:)/i.test(sourcePath)) continue;
    const assetURL = new URL(sourcePath, sourceURL);
    const assetName = assetURL.pathname.split('/').at(-1);
    aceImages.set(`ace/${assetName}`, await readFile(assetURL));
    style = style.replaceAll(sourcePath, `/static/ace/${assetName}`);
  }
  aceFiles.push([name, Buffer.from(style)]);
}
aceFiles.push(...aceImages);
const aceMetadata = Buffer.from(`${JSON.stringify({
  packages: [
    { name: 'ace-builds', version: aceManifest.version, license: aceManifest.license },
    { name: 'ace-diff', version: diffManifest.version, license: diffManifest.license },
    { name: '@sanity/diff-match-patch', version: diffLibraryManifest.version, license: diffLibraryManifest.license },
  ],
  files: Object.fromEntries(aceFiles
    .filter(([name]) => !name.startsWith('LICENSE.'))
    .map(([name, data]) => [name, createHash('sha256').update(data).digest('hex')])),
}, null, 2)}\n`);
aceFiles.push(['ace.json', aceMetadata]);
for (const [name, expected] of aceFiles) {
  const destination = new URL(`internal/web/static/${name}`, root);
  if (process.argv.includes('--check')) {
    const actual = await readFile(destination);
    if (!actual.equals(expected)) {
      throw new Error(`${fileURLToPath(destination)} differs from locked dependencies; run npm run assets and review`);
    }
  } else {
    await mkdir(new URL('.', destination), { recursive: true });
    await writeFile(destination, expected);
  }
}
const result = process.argv.includes('--check') ? 'verified' : 'updated';
console.log(`htmx ${manifest.version}, Ace ${aceManifest.version}, ace-diff ${diffManifest.version}: embedded assets ${result}`);