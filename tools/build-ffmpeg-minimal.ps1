[CmdletBinding()]
param(
    [string]$MsysRoot = 'C:\msys64',
    [string]$OutputZip = ''
)
$ErrorActionPreference = 'Stop'
$repo = Split-Path -Parent $PSScriptRoot
if ([string]::IsNullOrWhiteSpace($OutputZip)) {
    $OutputZip = Join-Path $repo 'third_party\ffmpeg\deskpeer-ffmpeg-8.1.4-win64-lgpl-shared-minimal.zip'
}
$sourceName = 'ffmpeg-8524289d26.tar.gz'
$sourceURL = 'https://github.com/FFmpeg/FFmpeg/archive/8524289d26.tar.gz'
$sourceSHA256 = '8ccad4278bdf771b8de0449fbcb01b00f4a9efa68a23badb83ae5f4ddda54357'
$ffmpegCommit = '8524289d26289716f667e3386378a02c69272332'
$bash = Join-Path $MsysRoot 'usr\bin\bash.exe'
$tar = Join-Path $MsysRoot 'usr\bin\tar.exe'
$sourceDir = Join-Path $repo '.cache\ffmpeg-src'
$sourceArchive = Join-Path $sourceDir $sourceName
$buildDir = Join-Path $repo 'build\ffmpeg-minimal'
$outDir = Join-Path $buildDir 'out'
$stage = Join-Path $buildDir 'package'
$utf8 = [System.Text.UTF8Encoding]::new($false)

function Assert-UnderBuild([string]$Path) {
    $full = [System.IO.Path]::GetFullPath($Path)
    $root = [System.IO.Path]::GetFullPath((Join-Path $repo 'build')) + [System.IO.Path]::DirectorySeparatorChar
    if (-not $full.StartsWith($root, [System.StringComparison]::OrdinalIgnoreCase)) {
        throw "Refusing to modify path outside build/: $full"
    }
}
function Reset-Directory([string]$Path) {
    Assert-UnderBuild $Path
    if (Test-Path -LiteralPath $Path) { Remove-Item -LiteralPath $Path -Recurse -Force }
    New-Item -ItemType Directory -Path $Path | Out-Null
}
function ConvertTo-MsysPath([string]$Path) {
    $full = [System.IO.Path]::GetFullPath($Path).Replace('\', '/')
    if ($full -match '^([A-Za-z]):/(.*)$') { return '/' + $matches[1].ToLowerInvariant() + '/' + $matches[2] }
    throw "MSYS2 path conversion requires a drive path: $full"
}

if (-not (Test-Path -LiteralPath $bash)) { throw "MSYS2 bash not found: $bash" }
if (-not (Test-Path -LiteralPath $tar)) { throw "MSYS2 tar not found: $tar" }
New-Item -ItemType Directory -Force -Path $sourceDir | Out-Null
if (-not (Test-Path -LiteralPath $sourceArchive)) {
    & curl.exe -L --fail --retry 3 --output $sourceArchive $sourceURL
    if ($LASTEXITCODE -ne 0) { throw 'FFmpeg source download failed' }
}
$sourceHash = (Get-FileHash -LiteralPath $sourceArchive -Algorithm SHA256).Hash.ToLowerInvariant()
if ($sourceHash -ne $sourceSHA256) { throw "FFmpeg source SHA-256 is $sourceHash, want $sourceSHA256" }

Reset-Directory $buildDir
$sourceMsys = ConvertTo-MsysPath $sourceArchive
$buildMsys = ConvertTo-MsysPath $buildDir
& $bash -lc 'set -e; export PATH=/usr/bin:/ucrt64/bin:$PATH; cd "$1"; tar -xzf "$2" --strip-components=1' build $buildMsys $sourceMsys
if ($LASTEXITCODE -ne 0) { throw 'FFmpeg source extraction failed' }

$jobs = [Environment]::ProcessorCount
$configureLines = @(
    'set -e',
    'export MSYSTEM=UCRT64 MINGW_PREFIX=/ucrt64 MINGW_CHOST=x86_64-w64-mingw32 MSYSTEM_CARCH=x86_64 MSYSTEM_PREFIX=/ucrt64',
    'export PATH=/ucrt64/bin:/usr/bin:$PATH',
    'export PKG_CONFIG_PATH=/ucrt64/lib/pkgconfig:${PKG_CONFIG_PATH:-}',
    'cd "$1"',
    'command -v make >/dev/null',
    'command -v nasm >/dev/null',
    'command -v pkg-config >/dev/null',
    './configure \',
    '  --prefix="$PWD/out" \',
    '  --disable-everything --disable-doc --disable-debug --disable-network --disable-autodetect \',
    '  --disable-static --enable-shared --disable-ffplay --disable-ffprobe \',
    '  --pkg-config-flags=--static \',
    '  --enable-libvpx \',
    '  --enable-indev=gdigrab --enable-encoder=libvpx_vp8,libvpx_vp9,wrapped_avframe,pcm_s16le \',
    '  --enable-decoder=vp8,vp9,av1,bmp,pcm_s16le --enable-demuxer=ivf,obu,s16le \',
    '  --enable-muxer=ivf,yuv4mpegpipe,s16le --enable-parser=vp8,vp9,av1 \',
    '  --enable-filter=scale,format,buffer,buffersink,aresample \',
    '  --enable-protocol=pipe,file --disable-iconv --disable-zlib --disable-bzlib --disable-lzma \',
    '  > configure-minimal.log 2>&1 || { tail -100 configure-minimal.log; exit 1; }',
    'make -j"$2" > make-minimal.log 2>&1 || { tail -160 make-minimal.log; exit 1; }',
    'make install > install-minimal.log 2>&1 || { tail -100 install-minimal.log; exit 1; }',
    'echo BUILD_OK'
)
& $bash -lc (($configureLines -join "`n")) build $buildMsys ([string]$jobs)
if ($LASTEXITCODE -ne 0) { throw 'FFmpeg build failed' }

Reset-Directory $stage
$bin = Join-Path $stage 'bin'
New-Item -ItemType Directory -Path $bin | Out-Null
Copy-Item -LiteralPath (Join-Path $outDir 'bin\ffmpeg.exe') -Destination $bin
Copy-Item -Path (Join-Path $outDir 'bin\*.dll') -Destination $bin
Get-ChildItem -Path (Join-Path $MsysRoot 'ucrt64\bin') -Filter 'libvpx*.dll' -ErrorAction SilentlyContinue | Copy-Item -Destination $bin
Copy-Item -LiteralPath (Join-Path $MsysRoot 'ucrt64\bin\libwinpthread-1.dll') -Destination $bin
Copy-Item -LiteralPath (Join-Path $buildDir 'COPYING.LGPLv2.1') -Destination (Join-Path $stage 'LICENSE.txt')
Copy-Item -LiteralPath (Join-Path $buildDir 'LICENSE.md') -Destination (Join-Path $stage 'FFMPEG-LICENSE.md')
Copy-Item -LiteralPath (Join-Path $MsysRoot 'ucrt64\share\licenses\libwinpthread\COPYING') -Destination (Join-Path $stage 'libwinpthread-COPYING.txt')
$libvpxLicense = Join-Path $MsysRoot 'ucrt64\share\licenses\libvpx\COPYING'
if (-not (Test-Path -LiteralPath $libvpxLicense)) { throw "libvpx license not found: $libvpxLicense" }
Copy-Item -LiteralPath $libvpxLicense -Destination (Join-Path $stage 'LIBVPX-LICENSE.txt')
$buildLines = @(
    'DeskPeer minimal FFmpeg runtime',
    "Source: https://github.com/FFmpeg/FFmpeg/tree/$ffmpegCommit",
    "Source archive SHA-256: $sourceSHA256",
    'License: LGPL-2.1-or-later',
    'Toolchain: MSYS2 UCRT64, GCC 16.1.0, NASM 3.01',
    'Configure: --disable-everything --disable-doc --disable-debug --disable-network --disable-autodetect --disable-static --enable-shared --disable-ffplay --disable-ffprobe --enable-libvpx --enable-indev=gdigrab --enable-encoder=libvpx_vp8,libvpx_vp9,wrapped_avframe --enable-decoder=vp8,vp9,av1,bmp --enable-demuxer=ivf,obu --enable-muxer=ivf,yuv4mpegpipe --enable-parser=vp8,vp9,av1 --enable-filter=scale,format,buffer,buffersink --enable-protocol=pipe,file --disable-iconv --disable-zlib --disable-bzlib --disable-lzma'
)
[System.IO.File]::WriteAllText((Join-Path $stage 'BUILD.txt'), (($buildLines -join "`n") + "`n"), $utf8)

$ffmpeg = Join-Path $bin 'ffmpeg.exe'
$checks = @(
    [pscustomobject]@{ Args = @('-devices'); Pattern = 'gdigrab' },
    [pscustomobject]@{ Args = @('-encoders'); Pattern = 'libvpx-vp9' },
    [pscustomobject]@{ Args = @('-encoders'); Pattern = 'libvpx VP8' },
    [pscustomobject]@{ Args = @('-encoders'); Pattern = 'wrapped_avframe' },
    [pscustomobject]@{ Args = @('-decoders'); Pattern = 'vp9' },
    [pscustomobject]@{ Args = @('-muxers'); Pattern = 'ivf' },
    [pscustomobject]@{ Args = @('-muxers'); Pattern = 'yuv4mpegpipe' }
)
foreach ($check in $checks) {
    $arguments = @('-hide_banner') + @($check.Args)
    $featureOutput = (& $ffmpeg @arguments 2>&1 | Out-String)
    if ($LASTEXITCODE -ne 0 -or -not $featureOutput.Contains($check.Pattern)) {
        throw "FFmpeg feature check failed: $($check.Pattern)"
    }
}

New-Item -ItemType Directory -Force -Path (Split-Path -Parent $OutputZip) | Out-Null
Compress-Archive -Path (Join-Path $stage '*') -DestinationPath $OutputZip -CompressionLevel Optimal -Force
$hash = (Get-FileHash -LiteralPath $OutputZip -Algorithm SHA256).Hash.ToLowerInvariant()
[System.IO.File]::WriteAllText($OutputZip + '.sha256', "$hash  $(Split-Path $OutputZip -Leaf)`n", $utf8)
$runtimeMiB = ((Get-ChildItem $bin -File | Measure-Object Length -Sum).Sum / 1MB)
$zipMiB = ((Get-Item $OutputZip).Length / 1MB)
Write-Output ("MINIMAL_FFMPEG_OK runtime={0:N2} MiB zip={1:N2} MiB sha256={2}" -f $runtimeMiB, $zipMiB, $hash)
Write-Output 'Update defaultArchiveSHA256 in cmd/deskpeer-mediaprep/main.go if the archive changed.'
