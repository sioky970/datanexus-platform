#!/usr/bin/env node
/**
 * 命令行上传（miniprogram-ci）
 *
 * 安全约定：
 * - 私钥路径只从环境变量 WX_UPLOAD_KEY_PATH 读取，不接受命令行参数
 * - 脚本日志不打印私钥路径与私钥内容；异常信息中的路径也会被脱敏
 *
 * 用法：
 *   $env:WX_UPLOAD_KEY_PATH="<仓库外的私钥路径>"
 *   npm run upload -- --version V1-20261120-F003 --desc "绑定页重做" --robot 1
 */
import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import ci from 'miniprogram-ci'

const ROOT = resolve(fileURLToPath(new URL('..', import.meta.url)))
const KEY_PATH = process.env.WX_UPLOAD_KEY_PATH || ''

function fail(message) {
  console.error(`上传终止：${message}`)
  process.exit(1)
}

function parseArgs(argv) {
  const options = {}
  for (let index = 0; index < argv.length; index += 1) {
    const token = argv[index]
    if (!token.startsWith('--')) continue
    const equalIndex = token.indexOf('=')
    if (equalIndex > -1) {
      options[token.slice(2, equalIndex)] = token.slice(equalIndex + 1)
      continue
    }
    const key = token.slice(2)
    const next = argv[index + 1]
    if (next && !next.startsWith('--')) {
      options[key] = next
      index += 1
    } else {
      options[key] = 'true'
    }
  }
  return options
}

function readBuiltVersion() {
  const source = join(ROOT, 'src/config/version.ts')
  if (!existsSync(source)) return ''
  const matched = readFileSync(source, 'utf8').match(/APP_VERSION\s*=\s*['"]([^'"]+)['"]/)
  return matched ? matched[1] : ''
}

function distContainsVersion(dir, version) {
  const stack = [dir]
  while (stack.length > 0) {
    const current = stack.pop()
    for (const entry of readdirSync(current, { withFileTypes: true })) {
      const full = join(current, entry.name)
      if (entry.isDirectory()) {
        stack.push(full)
      } else if (entry.name.endsWith('.js') && readFileSync(full, 'utf8').includes(version)) {
        return true
      }
    }
  }
  return false
}

function directorySize(dir) {
  let total = 0
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const full = join(dir, entry.name)
    if (entry.isDirectory()) total += directorySize(full)
    else total += statSync(full).size
  }
  return total
}

const args = parseArgs(process.argv.slice(2))
const version = args.version || readBuiltVersion()
if (!version) fail('缺少版本号：请传 --version，或在 src/config/version.ts 中维护 APP_VERSION')
const desc = args.desc || '命令行上传'
const robot = Number(args.robot || 1)
if (!Number.isInteger(robot) || robot < 1 || robot > 30) fail('--robot 需为 1-30 的整数')

if (!KEY_PATH) fail('未设置环境变量 WX_UPLOAD_KEY_PATH（私钥路径只允许通过环境变量提供）')
if (!existsSync(KEY_PATH)) fail('WX_UPLOAD_KEY_PATH 指向的私钥文件不存在或不可读')

const projectConfig = JSON.parse(readFileSync(join(ROOT, 'project.config.json'), 'utf8'))
const appid = projectConfig.appid
if (!appid) fail('project.config.json 缺少 appid')

const miniprogramRoot = projectConfig.miniprogramRoot || 'dist/'
const distDir = resolve(ROOT, miniprogramRoot)
if (!existsSync(join(distDir, 'app.json'))) fail('dist 缺少 app.json，请先执行 npm run build:weapp')
if (!distContainsVersion(distDir, version)) {
  fail(`dist 中未找到版本号 ${version}，请先以该版本执行 npm run build:weapp`)
}

const sizeKb = (directorySize(distDir) / 1024).toFixed(1)
console.log(`项目：${appid}`)
console.log(`版本：${version}`)
console.log(`备注：${desc}`)
console.log(`机器人：${robot}`)
console.log(`产物：${miniprogramRoot}（${sizeKb} KB）`)

let lastPercent = -1
const onProgressUpdate = (task) => {
  if (typeof task === 'string') {
    const percent = Number(task.replace(/[^\d]/g, '').slice(0, 3))
    if (Number.isFinite(percent) && percent - lastPercent >= 20) {
      lastPercent = percent
      console.log(`上传进度：${task}`)
    }
    return
  }
  if (task?.status === 'fail' || task?.status === 'warn') {
    console.log(`[${task.status}] ${task.message}`)
  }
}

try {
  const project = new ci.Project({
    appid,
    type: 'miniProgram',
    projectPath: ROOT,
    privateKeyPath: KEY_PATH,
    ignores: ['node_modules/**/*'],
  })

  const result = await ci.upload({
    project,
    version,
    desc,
    robot,
    // 沿用 project.config.json 的编译设置，避免与开发者工具产物不一致
    setting: { useProjectConfig: true },
    threads: 4,
    onProgressUpdate,
  })

  console.log('上传成功。')
  if (result?.strUint64Version) console.log(`微信返回版本标识：${result.strUint64Version}`)
  if (Array.isArray(result?.subPackageInfo)) {
    for (const item of result.subPackageInfo) {
      console.log(`分包 ${item.name}：${(item.size / 1024).toFixed(1)} KB`)
    }
  }
  console.log(`可在「微信公众平台 → 管理 → 版本管理 → 开发版本」查看 ${version}。`)
} catch (error) {
  // 只输出微信返回的原始错误码与错误信息，并脱敏私钥路径；不自动重试
  const rawCode = error?.errCode ?? error?.code ?? 'unknown'
  const rawMessage = error?.errMsg || error?.message || String(error)
  const message = String(rawMessage).split(KEY_PATH).join('<私钥路径已隐藏>')
  console.error(`上传失败：errcode=${rawCode} errmsg=${message}`)
  process.exit(1)
}
