// Downloads arduino-cli binaries and installs the starter library set into the
// directories that are embedded into the application at build time.
//
// Usage:
//   node scripts/prepare-bundled.mjs [--platforms windows-amd64,linux-amd64] [--version 1.6.1]
//                                    [--skip-cli] [--skip-libs]
//
// Defaults: current platform, ARDUINO_CLI_VERSION env or 1.6.1.
// Requires the `tar` tool (bsdtar on Windows/macOS, GNU tar on Linux).

import { createWriteStream, existsSync, mkdirSync, rmSync, copyFileSync, chmodSync, readdirSync } from 'node:fs'
import { spawnSync } from 'node:child_process'
import { pipeline } from 'node:stream/promises'
import { Readable } from 'node:stream'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { tmpdir } from 'node:os'

const repoRoot = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const bundledDir = join(repoRoot, 'internal', 'toolchain', 'bundled')
const starterDir = join(repoRoot, 'internal', 'toolchain', 'starter')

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

function currentPlatform() {
  const os = { win32: 'windows', darwin: 'darwin', linux: 'linux' }[process.platform]
  const arch = { x64: 'amd64', arm64: 'arm64' }[process.arch]
  return `${os}-${arch}`
}

function parseArgs(argv) {
  const args = {
    platforms: currentPlatform(),
    version: process.env.ARDUINO_CLI_VERSION || '1.6.1',
    skipCli: false,
    skipLibs: false,
  }
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i]
    if (a === '--platforms') args.platforms = argv[++i]
    else if (a.startsWith('--platforms=')) args.platforms = a.slice('--platforms='.length)
    else if (a === '--version') args.version = argv[++i]
    else if (a.startsWith('--version=')) args.version = a.slice('--version='.length)
    else if (a === '--skip-cli') args.skipCli = true
    else if (a === '--skip-libs') args.skipLibs = true
    else throw new Error(`unknown argument: ${a}`)
  }
  return args
}

async function download(url, dest) {
  console.log(`downloading ${url}`)
  const res = await fetch(url, { redirect: 'follow' })
  if (!res.ok || !res.body) {
    throw new Error(`download failed (${res.status}): ${url}`)
  }
  await pipeline(Readable.fromWeb(res.body), createWriteStream(dest))
}

function extract(archive, destDir) {
  mkdirSync(destDir, { recursive: true })
  // BSD tar (Windows System32, macOS) handles both .zip and .tar.gz.
  // GNU tar on Linux handles .tar.gz.
  const tarBin =
    process.platform === 'win32'
      ? join(process.env.SystemRoot || 'C:\\Windows', 'System32', 'tar.exe')
      : 'tar'
  const r = spawnSync(tarBin, ['-xf', archive, '-C', destDir], { stdio: 'inherit' })
  if (r.status !== 0) {
    throw new Error(`failed to extract ${archive} with ${tarBin}`)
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

function seedStarterLibraries(cliBinary) {
  const libsDir = join(starterDir, 'libraries')
  rmSync(libsDir, { recursive: true, force: true })
  mkdirSync(starterDir, { recursive: true })

  const tmpRoot = join(tmpdir(), `freeduino-starter-${Date.now()}`)
  mkdirSync(tmpRoot, { recursive: true })
  const env = {
    ...process.env,
    ARDUINO_DIRECTORIES_DATA: join(tmpRoot, 'data'),
    ARDUINO_DIRECTORIES_DOWNLOADS: join(tmpRoot, 'downloads'),
    ARDUINO_DIRECTORIES_USER: starterDir,
    ARDUINO_UPDATER_ENABLE_NOTIFICATION: 'false',
  }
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

async function main() {
  const args = parseArgs(process.argv.slice(2))
  const platforms = args.platforms.split(',').map((p) => p.trim()).filter(Boolean)

  if (!args.skipCli) {
    for (const platform of platforms) {
      await fetchArduinoCli(args.version, platform, bundledDir, 'arduino-cli')
    }
  }

  if (!args.skipLibs) {
    // Use the bundled binary for the current platform, downloading it on the
    // fly if it was not asked for above.
    const cur = currentPlatform()
    let cli = join(bundledDir, `arduino-cli-${cur}${PLATFORMS[cur]?.ext ?? ''}`)
    if (!existsSync(cli)) {
      cli = await fetchArduinoCli(args.version, cur, bundledDir, 'arduino-cli')
    }
    seedStarterLibraries(cli)
  }

  console.log('done')
}

main().catch((err) => {
  console.error(err.message || err)
  process.exit(1)
})
