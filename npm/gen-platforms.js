#!/usr/bin/env node

const fs = require('fs');
const path = require('path');

const VERSION = process.env.CODEWIKI_VERSION || '0.1.0';
const SCOPE = '@myg133';

const platforms = [
  { name: 'win32-x64', os: 'win32', cpu: 'x64', goos: 'windows', goarch: 'amd64', exe: 'codewiki.exe' },
  { name: 'linux-x64', os: 'linux', cpu: 'x64', goos: 'linux', goarch: 'amd64', exe: 'codewiki' },
  { name: 'linux-arm64', os: 'linux', cpu: 'arm64', goos: 'linux', goarch: 'arm64', exe: 'codewiki' },
  { name: 'darwin-x64', os: 'darwin', cpu: 'x64', goos: 'darwin', goarch: 'amd64', exe: 'codewiki' },
  { name: 'darwin-arm64', os: 'darwin', cpu: 'arm64', goos: 'darwin', goarch: 'arm64', exe: 'codewiki' },
];

const root = path.resolve(__dirname);

function writeJson(file, data) {
  fs.mkdirSync(path.dirname(file), { recursive: true });
  fs.writeFileSync(file, JSON.stringify(data, null, 2) + '\n', 'utf8');
}

for (const p of platforms) {
  const dir = path.join(root, `codewiki-${p.name}`);
  writeJson(path.join(dir, 'package.json'), {
    name: `${SCOPE}/codewiki-${p.name}`,
    version: VERSION,
    description: `codewiki binary for ${p.name}`,
    license: 'MIT',
    os: [p.os],
    cpu: [p.cpu],
    files: ['bin/'],
    repository: {
      type: 'git',
      url: 'https://github.com/myg133/codewiki.git',
    },
  });
  fs.mkdirSync(path.join(dir, 'bin'), { recursive: true });
  console.log(`generated ${SCOPE}/codewiki-${p.name}@${VERSION}`);
}

writeJson(path.join(root, 'platforms.json'), platforms);
console.log('wrote platforms.json');
