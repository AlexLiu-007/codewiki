#!/usr/bin/env node

const fs = require('fs');
const path = require('path');
const { execSync } = require('child_process');

const root = __dirname;
const dryRun = process.argv.includes('--dry-run');
const platforms = JSON.parse(fs.readFileSync(path.join(root, 'platforms.json'), 'utf8'));

const mainPkgPath = path.join(root, 'codewiki', 'package.json');
const mainPkg = JSON.parse(fs.readFileSync(mainPkgPath, 'utf8'));
const version = mainPkg.version;

function exists(name, ver) {
  try {
    execSync(`npm view ${name}@${ver} version`, { stdio: 'pipe' });
    return true;
  } catch {
    return false;
  }
}

function publish(dir, label) {
  const args = ['publish', '--access', 'public'];
  if (dryRun) args.push('--dry-run');
  try {
    execSync('npm ' + args.join(' '), { cwd: dir, stdio: 'inherit' });
    console.log(`✓ ${label}`);
    return true;
  } catch (err) {
    console.error(`✗ ${label} 发布失败`);
    return false;
  }
}

console.log(`codewiki npm 发布  version=${version}  dryRun=${dryRun}`);
console.log('');

for (const p of platforms) {
  const dir = path.join(root, `codewiki-${p.name}`);
  const binFile = path.join(dir, 'bin', p.exe);
  if (!fs.existsSync(binFile)) {
    console.error(`缺少二进制：${binFile}`);
    console.error('先执行 node npm/gen-platforms.js 并完成交叉编译');
    process.exit(1);
  }
}

let failed = 0;

for (const p of platforms) {
  const name = `@myg133/codewiki-${p.name}`;
  const dir = path.join(root, `codewiki-${p.name}`);
  if (exists(name, version)) {
    console.log(`· 跳过 ${name}@${version}（已存在）`);
    continue;
  }
  if (!publish(dir, `${name}@${version}`)) failed++;
}

if (failed > 0) {
  console.error(`\n${failed} 个子包发布失败，主包未发布`);
  process.exit(1);
}

const mainName = mainPkg.name;
if (exists(mainName, version)) {
  console.log(`· 跳过 ${mainName}@${version}（已存在）`);
} else if (!publish(path.join(root, 'codewiki'), `${mainName}@${version}`)) {
  process.exit(1);
}

console.log('');
console.log(dryRun ? 'dry-run 完成' : '发布完成');
