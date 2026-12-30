// Downloads arduino-cli binaries, indexes and installs the bundled core and
// starter library set into the directories that are embedded into the
// application at build time.
//
// Usage:
//   node scripts/prepare-bundled.mjs [--platforms windows-amd64,linux-amd64] [--version 1.6.1]
//                                    [--cores arduino:avr] [--index-mirror URL]
//                                    [--skip-cli] [--skip-libs] [--skip-core] [--skip-indexes]
//
// Defaults: current platform, ARDUINO_CLI_VERSION env or 1.6.1, a single
// arduino:avr core, and the index mirror from FREEDUINO_INDEX_MIRROR or
// https://arduino-downloads.amperka.ru (set FREEDUINO_INDEX_MIRROR=off to use
// the official Arduino host only).
// Requires the `tar` tool (bsdtar on Windows/macOS, GNU tar on Linux).

import {
  chmodSync,
  copyFileSync,
  cpSync,
  createWriteStream,
  existsSync,
  mkdirSync,
  readdirSync,
  rmSync,
  writeFileSync,
} from 'node:fs'
import { spawnSync } from 'node:child_process'
import { pipeline } from 'node:stream/promises'
import { Readable } from 'node:stream'
import { gzipSync } from 'node:zlib'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { tmpdir } from 'node:os'

const repoRoot = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const bundledDir = join(repoRoot, 'internal', 'toolchain', 'bundled')
const starterDir = join(repoRoot, 'internal', 'toolchain', 'starter')
const indexesDir = join(repoRoot, 'internal', 'toolchain', 'indexes')
const coreArchive = join(starterDir, `core-${currentPlatform()}.tar.gz`)

const PLATFORMS = {
  'windows-amd64': { archive: 'Windows_64bit.zip', binary: 'arduino-cli.exe', ext: '.exe' },
  'linux-amd64': { archive: 'Linux_64bit.tar.gz', binary: 'arduino-cli', ext: '' },
  'darwin-amd64': { archive: 'macOS_64bit.tar.gz', binary: 'arduino-cli', ext: '' },
  'darwin-arm64': { archive: 'macOS_ARM64.tar.gz', binary: 'arduino-cli', ext: '' },
}

const STARTER_LIBRARIES = [
  'ArduinoJson',
  'DHT sensor library',
  'Adafruit GFX Library',
  'Adafruit SSD1306',
  'Adafruit NeoPixel',
  'FastLED',
  'OneWire',
  'LiquidCrystal I2C',
  'Servo',
  'RTClib',
]

const DEFAULT_INDEX_MIRROR = 'https://arduino-downloads.amperka.ru'
const INDEX_PATHS = {
  package: {
    mirror: '/p/packages/package_index.json',
    official: 'https://downloads.arduino.cc/packages/package_index.json',
    fileName: 'package_index.json',
    key: 'packages',
  },
  library: {
    mirror: '/l/libraries/library_index.json',
    official: 'https://downloads.arduino.cc/libraries/library_index.json',
    fileName: 'library_index.json',
    key: 'libraries',
  },
}

function currentPlatform() {
  const os = { win32: 'windows', darwin: 'darwin', linux: 'linux' }[process.platform]
  const arch = { x64: 'amd64', arm64: 'arm64' }[process.arch]
  return `${os}-${arch}`
}

function parseArgs(argv) {
  const args = {
    platforms: currentPlatform(),
    version: process.env.ARDUINO_CLI_VERSION || '1.6.1',
    cores: 'arduino:avr',
    indexMirror: process.env.FREEDUINO_INDEX_MIRROR || DEFAULT_INDEX_MIRROR,
    skipCli: false,
    skipLibs: false,
    skipCore: false,
    skipIndexes: false,
  }
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i]
    if (a === '--platforms') args.platforms = argv[++i]
    else if (a.startsWith('--platforms=')) args.platforms = a.slice('--platforms='.length)
    else if (a === '--version') args.version = argv[++i]
    else if (a.startsWith('--version=')) args.version = a.slice('--version='.length)
    else if (a === '--cores') args.cores = argv[++i]
    else if (a.startsWith('--cores=')) args.cores = a.slice('--cores='.length)
    else if (a === '--index-mirror') args.indexMirror = argv[++i]
    else if (a.startsWith('--index-mirror=')) args.indexMirror = a.slice('--index-mirror='.length)
    else if (a === '--skip-cli') args.skipCli = true
    else if (a === '--skip-libs') args.skipLibs = true
    else if (a === '--skip-core') args.skipCore = true
    else if (a === '--skip-indexes') args.skipIndexes = true
    else throw new Error(`unknown argument: ${a}`)
  }
  return args
}

async function download(url, dest) {
  console.log(`downloading ${url}`)
  const res = await fetch(url, { redirect: 'follow', signal: AbortSignal.timeout(300000) })
  if (!res.ok || !res.body) {
    throw new Error(`download failed (${res.status}): ${url}`)
  }
  await pipeline(Readable.fromWeb(res.body), createWriteStream(dest))
}

function tarBinary() {
  // BSD tar (Windows System32, macOS) handles both .zip and .tar.gz.
  // GNU tar on Linux handles .tar.gz.
  return process.platform === 'win32'
    ? join(process.env.SystemRoot || 'C:\\Windows', 'System32', 'tar.exe')
    : 'tar'
}

function extract(archive, destDir) {
  mkdirSync(destDir, { recursive: true })
  const r = spawnSync(tarBinary(), ['-xf', archive, '-C', destDir], { stdio: 'inherit' })
  if (r.status !== 0) {
    throw new Error(`failed to extract ${archive} with ${tarBinary()}`)
  }
}

async function fetchArduinoCli(version, platform, destDir, namePrefix) {
  const spec = PLATFORMS[platform]
  if (!spec) throw new Error(`unsupported platform: ${platform}`)

  const tmpRoot = join(tmpdir(), `freeduino-bundled-${platform}-${Date.now()}`)
  const archive = join(tmpRoot, spec.archive)
  mkdirSync(tmpRoot, { recursive: true })
  try {
    const url = `https://github.com/arduino/arduino-cli/releases/download/v${version}/arduino-cli_${version}_${spec.archive}`
    await download(url, archive)
    const extractDir = join(tmpRoot, 'extract')
    extract(archive, extractDir)

    const found = join(extractDir, spec.binary)
    if (!existsSync(found)) {
      throw new Error(`binary ${spec.binary} not found in ${spec.archive}`)
    }
    mkdirSync(destDir, { recursive: true })
    const out = join(destDir, `${namePrefix}-${platform}${spec.ext}`)
    copyFileSync(found, out)
    chmodSync(out, 0o755)
    console.log(`bundled ${out}`)
    return out
  } finally {
    rmSync(tmpRoot, { recursive: true, force: true })
  }
}

// ensureClientBinary returns a local arduino-cli binary for the current
// platform, downloading it on the fly if it was not requested above.
async function ensureClientBinary(args) {
  const cur = currentPlatform()
  let cli = join(bundledDir, `arduino-cli-${cur}${PLATFORMS[cur]?.ext ?? ''}`)
  if (!existsSync(cli)) {
    cli = await fetchArduinoCli(args.version, cur, bundledDir, 'arduino-cli')
  }
  return cli
}

async function fetchIndexPair(mirror) {
  const base = mirror && !['off', 'none', '0', 'false'].includes(mirror.toLowerCase())
    ? mirror.replace(/\/+$/, '')
    : ''

  async function fetchOne(label) {
    const spec = INDEX_PATHS[label]
    const urls = base ? [base + spec.mirror, spec.official] : [spec.official]
    let lastErr
    for (const url of urls) {
      try {
        console.log(`fetching ${spec.fileName} from ${url}`)
        const res = await fetch(url, { redirect: 'follow', signal: AbortSignal.timeout(180000) })
        if (!res.ok) throw new Error(`HTTP ${res.status}`)
        const buf = Buffer.from(await res.arrayBuffer())
        const parsed = JSON.parse(buf.toString('utf8'))
        if (!Array.isArray(parsed[spec.key]) || parsed[spec.key].length === 0) {
          throw new Error(`no ${spec.key} in index`)
        }
        return buf
      } catch (err) {
        console.warn(`failed to fetch ${spec.fileName} from ${url}: ${err.message}`)
        lastErr = err
      }
    }
    throw new Error(`unable to fetch ${spec.fileName}: ${lastErr?.message}`)
  }

  const pkg = await fetchOne('package')
  const lib = await fetchOne('library')
  return { package: pkg, library: lib }
}

function writeIndexesGz(indexes) {
  mkdirSync(indexesDir, { recursive: true })
  writeFileSync(join(indexesDir, 'package_index.json.gz'), gzipSync(indexes.package, { level: 9 }))
  writeFileSync(join(indexesDir, 'library_index.json.gz'), gzipSync(indexes.library, { level: 9 }))
  console.log(`bundled indexes: package_index.json.gz (${indexes.package.length} B), library_index.json.gz (${indexes.library.length} B)`)
}

// writeIndexesTo copies the raw index files into a temporary arduino data
// directory so arduino-cli never needs to download them while preparing the
// bundled artifacts.
function writeIndexesTo(dataDir, indexes) {
  mkdirSync(dataDir, { recursive: true })
  writeFileSync(join(dataDir, INDEX_PATHS.package.fileName), indexes.package)
  writeFileSync(join(dataDir, INDEX_PATHS.library.fileName), indexes.library)
}

function arduinoEnv(dataDir, downloadsDir, userDir) {
  return {
    ...process.env,
    ARDUINO_DIRECTORIES_DATA: dataDir,
    ARDUINO_DIRECTORIES_DOWNLOADS: downloadsDir,
    ARDUINO_DIRECTORIES_USER: userDir,
    ARDUINO_UPDATER_ENABLE_NOTIFICATION: 'false',
  }
}

function seedStarterLibraries(cliBinary, indexes) {
  const libsDir = join(starterDir, 'libraries')
  rmSync(libsDir, { recursive: true, force: true })
  mkdirSync(starterDir, { recursive: true })

  const tmpRoot = join(tmpdir(), `freeduino-starter-${Date.now()}`)
  const dataDir = join(tmpRoot, 'data')
  const env = arduinoEnv(dataDir, join(tmpRoot, 'downloads'), starterDir)
  writeIndexesTo(dataDir, indexes)
  try {
    console.log(`installing starter libraries: ${STARTER_LIBRARIES.join(', ')}`)
    const r = spawnSync(cliBinary, ['lib', 'install', ...STARTER_LIBRARIES], {
      cwd: repoRoot,
      env,
      stdio: 'inherit',
    })
    if (r.status !== 0) {
      throw new Error(`arduino-cli lib install failed with status ${r.status}`)
    }
  } finally {
    rmSync(tmpRoot, { recursive: true, force: true })
  }

  const installed = readdirSync(libsDir, { withFileTypes: true })
    .filter((e) => e.isDirectory())
    .map((e) => e.name)
  console.log(`starter libraries installed (${installed.length}): ${installed.join(', ')}`)
}

// seedCore installs the requested cores into a temporary data directory and
// packs the resulting packages/ + inventory.yaml into starter/core.tar.gz so
// the app can extract a ready-to-compile toolchain offline on first launch.
function seedCore(cliBinary, cores, indexes) {
  const list = cores.split(',').map((c) => c.trim()).filter(Boolean)
  if (list.length === 0) {
    console.log('no cores requested, skipping bundled core')
    return
  }

  const tmpRoot = join(tmpdir(), `freeduino-core-${Date.now()}`)
  const dataDir = join(tmpRoot, 'data')
  const downloadsDir = join(tmpRoot, 'downloads')
  const userDir = join(tmpRoot, 'user')
  const stageDir = join(tmpRoot, 'stage')
  const env = arduinoEnv(dataDir, downloadsDir, userDir)
  writeIndexesTo(dataDir, indexes)
  try {
    console.log(`installing bundled core(s): ${list.join(', ')}`)
    const r = spawnSync(cliBinary, ['core', 'install', ...list], {
      cwd: repoRoot,
      env,
      stdio: 'inherit',
    })
    if (r.status !== 0) {
      throw new Error(`arduino-cli core install failed with status ${r.status}`)
    }

    mkdirSync(stageDir, { recursive: true })
    const packagesDir = join(dataDir, 'packages')
    if (!existsSync(packagesDir)) {
      throw new Error('core install produced no packages directory')
    }
    cpSync(packagesDir, join(stageDir, 'packages'), { recursive: true })
    const inventory = join(dataDir, 'inventory.yaml')
    if (existsSync(inventory)) {
      copyFileSync(inventory, join(stageDir, 'inventory.yaml'))
    }

    rmSync(coreArchive, { force: true })
    mkdirSync(starterDir, { recursive: true })
    const t = spawnSync(tarBinary(), ['-czf', coreArchive, '-C', stageDir, '.'], { stdio: 'inherit' })
    if (t.status !== 0) {
      throw new Error(`failed to create ${coreArchive} with ${tarBinary()}`)
    }
    console.log(`bundled core snapshot: ${coreArchive}`)
  } finally {
    rmSync(tmpRoot, { recursive: true, force: true })
  }
}

async function main() {
  const args = parseArgs(process.argv.slice(2))
  const platforms = args.platforms.split(',').map((p) => p.trim()).filter(Boolean)

  if (!args.skipCli) {
    for (const platform of platforms) {
      await fetchArduinoCli(args.version, platform, bundledDir, 'arduino-cli')
    }
  }

  let indexes = null
  if (!args.skipIndexes || !args.skipLibs || !args.skipCore) {
    indexes = await fetchIndexPair(args.indexMirror)
    if (!args.skipIndexes) {
      writeIndexesGz(indexes)
    }
  }

  if (!args.skipLibs) {
    const cli = await ensureClientBinary(args)
    seedStarterLibraries(cli, indexes)
  }

  if (!args.skipCore) {
    const cli = await ensureClientBinary(args)
    seedCore(cli, args.cores, indexes)
  }

  console.log('done')
}

main().catch((err) => {
  console.error(err.message || err)
  process.exit(1)
})
