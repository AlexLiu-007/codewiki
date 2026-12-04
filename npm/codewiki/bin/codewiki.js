#!/usr/bin/env node

const path = require('path');
const { spawn } = require('child_process');

const platformMap = {
  'win32-x64': '@myg133/codewiki-win32-x64',
  'linux-x64': '@myg133/codewiki-linux-x64',
  'linux-arm64': '@myg133/codewiki-linux-arm64',
  'darwin-x64': '@myg133/codewiki-darwin-x64',
  'darwin-arm64': '@myg133/codewiki-darwin-arm64',
};

const key = `${process.platform}-${process.arch}`;
const pkgName = platformMap[key];

if (!pkgName) {
  console.error(`codewiki 不支持当前平台：${key}`);
  console.error(`可用平台：${Object.keys(platformMap).join(', ')}`);
  process.exit(1);
}

let binPath;
try {
  const pkgJson = require.resolve(`${pkgName}/package.json`);
  const pkgDir = path.dirname(pkgJson);
  const exe = process.platform === 'win32' ? 'codewiki.exe' : 'codewiki';
  binPath = path.join(pkgDir, 'bin', exe);
} catch (err) {
  console.error(`缺少平台包 ${pkgName}。`);
  console.error('这通常是因为安装时跳过了 optionalDependencies，请重新执行：');
  console.error('  npm install @myg133/codewiki --force');
  process.exit(1);
}

const child = spawn(binPath, process.argv.slice(2), { stdio: 'inherit' });

child.on('error', (err) => {
  console.error(`启动 codewiki 失败：${err.message}`);
  process.exit(1);
});

child.on('exit', (code, signal) => {
  if (signal) {
    process.kill(process.pid, signal);
    return;
  }
  process.exit(code === null ? 1 : code);
});
