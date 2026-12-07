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
    'which make nasm pkg-config',
    'pkg-config --modversion vpx SvtAv1Enc dav1d',
    './configure \',
    '  --prefix="$PWD/out" \',
    '  --disable-everything --disable-doc --disable-debug --disable-network --disable-autodetect \',
    '  --disable-static --enable-shared --disable-ffplay --disable-ffprobe \',
    '  --pkg-config-flags=--static \',
    '  --enable-libvpx --enable-libsvtav1 --enable-libdav1d --enable-d3d11va \',
    '  --enable-indev=gdigrab --enable-encoder=libsvtav1,libvpx_vp8,libvpx_vp9,rawvideo,wrapped_avframe,pcm_s16le \',
    '  --enable-decoder=rawvideo,libdav1d,vp8,vp9,av1,bmp,pcm_s16le --enable-demuxer=rawvideo,ivf,obu,s16le \',
    '  --enable-muxer=ivf,yuv4mpegpipe,rawvideo,s16le --enable-parser=vp8,vp9,av1 \',
    '  --enable-hwaccel=av1_d3d11va,av1_d3d11va2,vp9_d3d11va,vp9_d3d11va2 \',
    '  --enable-filter=scale,format,buffer,buffersink,aresample,hwdownload \',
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
foreach ($pattern in @('libvpx*.dll', 'libSvtAv1Enc*.dll', 'libdav1d*.dll', 'libwinpthread-1.dll', 'libgcc_s_seh-1.dll', 'libstdc++-6.dll')) {
    Get-ChildItem -Path (Join-Path $MsysRoot 'ucrt64\bin') -Filter $pattern -ErrorAction SilentlyContinue | Copy-Item -Destination $bin -Force
}
# Ensure all transitive MSYS2 UCRT64 DLL dependencies are copied until fixed point.
$binMsys = ConvertTo-MsysPath $bin
$depsLines = @(
    'set -e',
    'export PATH=/ucrt64/bin:/usr/bin:$PATH',
    'cd "$1"',
    'changed=1',
    'while [ "$changed" -eq 1 ]; do',
    '  changed=0',
    '  for f in ffmpeg.exe *.dll; do',
    '    [ -f "$f" ] || continue',
    '    while read -r dll; do',
    '      if [ -f "$dll" ] && [ ! -f "./$(basename "$dll")" ]; then',
    '        cp -u "$dll" .',
    '        changed=1',
    '      fi',
    '    done < <(ldd "$f" 2>/dev/null | awk ''/\/ucrt64\/bin\// {print $3}'' | sort -u)',
    '  done',
    'done'
)
$depsScript = Join-Path $buildDir 'collect-deps.sh'
[System.IO.File]::WriteAllText($depsScript, (($depsLines -join "`n") + "`n"), $utf8)
& $bash (ConvertTo-MsysPath $depsScript) $binMsys
if ($LASTEXITCODE -ne 0) { throw 'Failed to collect UCRT64 runtime DLL dependencies' }

Copy-Item -LiteralPath (Join-Path $buildDir 'COPYING.LGPLv2.1') -Destination (Join-Path $stage 'LICENSE.txt')
Copy-Item -LiteralPath (Join-Path $buildDir 'LICENSE.md') -Destination (Join-Path $stage 'FFMPEG-LICENSE.md')
Copy-Item -LiteralPath (Join-Path $MsysRoot 'ucrt64\share\licenses\libwinpthread\COPYING') -Destination (Join-Path $stage 'libwinpthread-COPYING.txt')
$libvpxLicense = @(
    (Join-Path $MsysRoot 'ucrt64\share\licenses\libvpx\COPYING'),
    (Join-Path $MsysRoot 'ucrt64\share\licenses\libvpx\LICENSE'),
    (Join-Path $repo 'third_party\ffmpeg\LIBVPX-LICENSE.txt')
) | Where-Object { Test-Path -LiteralPath $_ } | Select-Object -First 1
if (-not $libvpxLicense) { throw 'libvpx license not found in MSYS2 UCRT64 or third_party/ffmpeg/LIBVPX-LICENSE.txt' }
Copy-Item -LiteralPath $libvpxLicense -Destination (Join-Path $stage 'LIBVPX-LICENSE.txt')
foreach ($lic in @(
    @{ Dir = 'svt-av1'; Files = @('LICENSE.md', 'LICENSE-BSD2.md', 'COPYING', 'LICENSE'); Dest = 'SVT-AV1-LICENSE.md' },
    @{ Dir = 'dav1d'; Files = @('COPYING', 'LICENSE'); Dest = 'DAV1D-LICENSE.txt' }
)) {
    foreach ($candidate in $lic.Files) {
        $p = Join-Path (Join-Path $MsysRoot ("ucrt64\share\licenses\" + $lic.Dir)) $candidate
        if (Test-Path -LiteralPath $p) {
            Copy-Item -LiteralPath $p -Destination (Join-Path $stage $lic.Dest) -Force
            break
        }
    }
}
$buildLines = @(
    'DeskPeer minimal FFmpeg runtime',
    "Source: https://github.com/FFmpeg/FFmpeg/tree/$ffmpegCommit",
    "Source archive SHA-256: $sourceSHA256",
    'License: LGPL-2.1-or-later',
    'Toolchain: MSYS2 UCRT64, libvpx + SVT-AV1 + dav1d',
    'Configure: --disable-everything --disable-doc --disable-debug --disable-network --disable-autodetect --disable-static --enable-shared --disable-ffplay --disable-ffprobe --enable-libvpx --enable-libsvtav1 --enable-libdav1d --enable-d3d11va --enable-indev=gdigrab --enable-encoder=libsvtav1,libvpx_vp8,libvpx_vp9,rawvideo,wrapped_avframe,pcm_s16le --enable-decoder=rawvideo,libdav1d,vp8,vp9,av1,bmp,pcm_s16le --enable-demuxer=rawvideo,ivf,obu,s16le --enable-muxer=ivf,yuv4mpegpipe,rawvideo,s16le --enable-parser=vp8,vp9,av1 --enable-hwaccel=av1_d3d11va,av1_d3d11va2,vp9_d3d11va,vp9_d3d11va2 --enable-filter=scale,format,buffer,buffersink,aresample,hwdownload --enable-protocol=pipe,file --disable-iconv --disable-zlib --disable-bzlib --disable-lzma'
)
[System.IO.File]::WriteAllText((Join-Path $stage 'BUILD.txt'), (($buildLines -join "`n") + "`n"), $utf8)

$ffmpeg = Join-Path $bin 'ffmpeg.exe'
$checks = @(
    [pscustomobject]@{ Args = @('-devices'); Pattern = 'gdigrab' },
    [pscustomobject]@{ Args = @('-encoders'); Pattern = 'libsvtav1' },
    [pscustomobject]@{ Args = @('-encoders'); Pattern = 'libvpx-vp9' },
    [pscustomobject]@{ Args = @('-encoders'); Pattern = 'libvpx VP8' },
    [pscustomobject]@{ Args = @('-encoders'); Pattern = 'rawvideo' },
    [pscustomobject]@{ Args = @('-encoders'); Pattern = 'wrapped_avframe' },
    [pscustomobject]@{ Args = @('-decoders'); Pattern = 'libdav1d' },
    [pscustomobject]@{ Args = @('-decoders'); Pattern = 'vp9' },
    [pscustomobject]@{ Args = @('-decoders'); Pattern = 'vp8' },
    [pscustomobject]@{ Args = @('-decoders'); Pattern = 'av1' },
    [pscustomobject]@{ Args = @('-hwaccels'); Pattern = 'd3d11va' },
    [pscustomobject]@{ Args = @('-h', 'decoder=vp9'); Pattern = 'd3d11va' },
    [pscustomobject]@{ Args = @('-h', 'decoder=av1'); Pattern = 'd3d11va' },
    [pscustomobject]@{ Args = @('-filters'); Pattern = 'hwdownload' },
    [pscustomobject]@{ Args = @('-muxers'); Pattern = 'ivf' },
    [pscustomobject]@{ Args = @('-muxers'); Pattern = 'yuv4mpegpipe' },
    [pscustomobject]@{ Args = @('-muxers'); Pattern = 'rawvideo' }
)
$origPath = $env:PATH
try {
    $env:PATH = "$bin;$env:SystemRoot\System32"
    foreach ($check in $checks) {
        $arguments = @('-hide_banner') + @($check.Args)
        $featureOutput = (& $ffmpeg @arguments 2>&1 | Out-String)
        if ($LASTEXITCODE -ne 0 -or -not $featureOutput.Contains($check.Pattern)) {
            throw "FFmpeg feature check failed: $($check.Pattern)"
        }
    }
    $smokeRaw = Join-Path $buildDir 'smoke.yuv'
    $smokeIvf = Join-Path $buildDir 'smoke.ivf'
    $smokeY4m = Join-Path $buildDir 'smoke.y4m'
    [System.IO.File]::WriteAllBytes($smokeRaw, (New-Object byte[] (320 * 180 * 3 / 2 * 2)))
    & $ffmpeg -y -hide_banner -loglevel error -f rawvideo -pixel_format yuv420p -video_size 320x180 -framerate 30 -i $smokeRaw -frames:v 2 -an -vf "scale=320:180:flags=bilinear:out_color_matrix=bt709,format=yuv420p" -fps_mode vfr -c:v libvpx -pix_fmt yuv420p -deadline realtime -cpu-used 8 -b:v 1000000 -f ivf $smokeIvf
    if ($LASTEXITCODE -ne 0) { throw 'VP8 smoke encode failed' }
    & $ffmpeg -y -hide_banner -loglevel error -f rawvideo -pixel_format yuv420p -video_size 320x180 -framerate 30 -i $smokeRaw -frames:v 2 -an -vf "scale=320:180:flags=bilinear:out_color_matrix=bt709,format=yuv420p" -fps_mode vfr -c:v libvpx-vp9 -profile:v 0 -pix_fmt yuv420p -deadline realtime -cpu-used 7 -b:v 1000000 -f ivf $smokeIvf
    if ($LASTEXITCODE -ne 0) { throw 'VP9 smoke encode failed' }
    & $ffmpeg -y -hide_banner -loglevel error -f rawvideo -pixel_format yuv420p -video_size 320x180 -framerate 30 -i $smokeRaw -frames:v 2 -an -vf "scale=320:180:flags=bilinear:out_color_matrix=bt709,format=yuv420p" -fps_mode passthrough -c:v libsvtav1 -pix_fmt yuv420p -preset 9 -svtav1-params rc=2:pred-struct=1:fast-decode=1:tile-columns=1:tile-rows=1:lookahead=0:fps-num=30:fps-denom=1 -b:v 1000000 -f ivf $smokeIvf
    if ($LASTEXITCODE -ne 0) { throw 'SVT-AV1 smoke encode failed' }
    & $ffmpeg -y -hide_banner -loglevel error -c:v libdav1d -f ivf -i $smokeIvf -f yuv4mpegpipe -pix_fmt yuv420p $smokeY4m
    if ($LASTEXITCODE -ne 0) { throw 'libdav1d smoke decode failed' }
    $smokeNv12 = Join-Path $buildDir 'smoke.nv12'
    $smokeRgba = Join-Path $buildDir 'smoke.rgba'
    & $ffmpeg -y -hide_banner -loglevel error -c:v libdav1d -f ivf -i $smokeIvf -vf "scale=320:180:flags=fast_bilinear,format=nv12" -f rawvideo -pix_fmt nv12 $smokeNv12
    if ($LASTEXITCODE -ne 0 -or (Get-Item -LiteralPath $smokeNv12).Length -ne (320 * 180 * 3 / 2 * 2)) { throw 'rawvideo nv12 smoke decode failed' }
    & $ffmpeg -y -hide_banner -loglevel error -c:v libdav1d -f ivf -i $smokeIvf -vf "scale=320:180:flags=fast_bilinear:out_color_matrix=bt709,format=rgba" -f rawvideo -pix_fmt rgba $smokeRgba
    if ($LASTEXITCODE -ne 0 -or (Get-Item -LiteralPath $smokeRgba).Length -ne (320 * 180 * 4 * 2)) { throw 'rawvideo rgba smoke decode failed' }
} finally {
    $env:PATH = $origPath
}

New-Item -ItemType Directory -Force -Path (Split-Path -Parent $OutputZip) | Out-Null
Compress-Archive -Path (Join-Path $stage '*') -DestinationPath $OutputZip -CompressionLevel Optimal -Force
$hash = (Get-FileHash -LiteralPath $OutputZip -Algorithm SHA256).Hash.ToLowerInvariant()
[System.IO.File]::WriteAllText($OutputZip + '.sha256', "$hash  $(Split-Path $OutputZip -Leaf)`n", $utf8)
$runtimeMiB = ((Get-ChildItem $bin -File | Measure-Object Length -Sum).Sum / 1MB)
$zipMiB = ((Get-Item $OutputZip).Length / 1MB)
Write-Output ("MINIMAL_FFMPEG_OK runtime={0:N2} MiB zip={1:N2} MiB sha256={2}" -f $runtimeMiB, $zipMiB, $hash)
Write-Output 'Update defaultArchiveSHA256 in cmd/deskpeer-mediaprep/main.go if the archive changed.'
