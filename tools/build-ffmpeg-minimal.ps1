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
$ffnvcodecName = 'nv-codec-headers-12.1.14.1.tar.gz'
$ffnvcodecURL = 'https://github.com/FFmpeg/nv-codec-headers/releases/download/n12.1.14.1/nv-codec-headers-12.1.14.1.tar.gz'
$ffnvcodecSHA256 = '043e46265517855f13bcb98b3a225b2761b2a83983b1645fa1d05876f1c3a781'
$amfName = 'AMF-headers-v1.5.3.tar.gz'
$amfURL = 'https://github.com/GPUOpen-LibrariesAndSDKs/AMF/releases/download/v1.5.3/AMF-headers-v1.5.3.tar.gz'
$amfSHA256 = '0f521ad98041f8001147cded4a660127f18b1c27a801a5cd691bda1fa48381be'
$libvplName = 'libvpl-2.16.0.tar.gz'
$libvplURL = 'https://github.com/intel/libvpl/archive/refs/tags/v2.16.0.tar.gz'
$libvplSHA256 = 'd60931937426130ddad9f1975c010543f0da99e67edb1c6070656b7947f633b6'
$bash = Join-Path $MsysRoot 'usr\bin\bash.exe'
$tar = Join-Path $MsysRoot 'usr\bin\tar.exe'
$sourceDir = Join-Path $repo '.cache\ffmpeg-src'
$sourceArchive = Join-Path $sourceDir $sourceName
$ffnvcodecArchive = Join-Path $sourceDir $ffnvcodecName
$amfArchive = Join-Path $sourceDir $amfName
$libvplArchive = Join-Path $sourceDir $libvplName
$buildDir = Join-Path $repo 'build\ffmpeg-minimal'
$outDir = Join-Path $buildDir 'out'
$depsBuild = Join-Path $buildDir 'deps-build'
$depsPrefix = Join-Path $buildDir 'deps-prefix'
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
function Ensure-VerifiedDownload([string]$Url, [string]$DestPath, [string]$ExpectedSha256, [string]$Label) {
    if (Test-Path -LiteralPath $DestPath) {
        $existingHash = (Get-FileHash -LiteralPath $DestPath -Algorithm SHA256).Hash.ToLowerInvariant()
        if ($existingHash -ne $ExpectedSha256) {
            Remove-Item -LiteralPath $DestPath -Force
        }
    }
    if (-not (Test-Path -LiteralPath $DestPath)) {
        & curl.exe -L --fail --retry 3 --output $DestPath $Url
        if ($LASTEXITCODE -ne 0) { throw "$Label download failed" }
    }
    $actualHash = (Get-FileHash -LiteralPath $DestPath -Algorithm SHA256).Hash.ToLowerInvariant()
    if ($actualHash -ne $ExpectedSha256) {
        throw "$Label SHA-256 is $actualHash, want $ExpectedSha256"
    }
}

if (-not (Test-Path -LiteralPath $bash)) { throw "MSYS2 bash not found: $bash" }
if (-not (Test-Path -LiteralPath $tar)) { throw "MSYS2 tar not found: $tar" }
New-Item -ItemType Directory -Force -Path $sourceDir | Out-Null
Ensure-VerifiedDownload $sourceURL $sourceArchive $sourceSHA256 'FFmpeg source'
Ensure-VerifiedDownload $ffnvcodecURL $ffnvcodecArchive $ffnvcodecSHA256 'nv-codec-headers'
Ensure-VerifiedDownload $amfURL $amfArchive $amfSHA256 'AMF headers'
Ensure-VerifiedDownload $libvplURL $libvplArchive $libvplSHA256 'libvpl source'

Reset-Directory $buildDir
Reset-Directory $stage
New-Item -ItemType Directory -Force -Path $depsBuild, $depsPrefix | Out-Null
$sourceMsys = ConvertTo-MsysPath $sourceArchive
$ffnvcodecMsys = ConvertTo-MsysPath $ffnvcodecArchive
$amfMsys = ConvertTo-MsysPath $amfArchive
$libvplMsys = ConvertTo-MsysPath $libvplArchive
$buildMsys = ConvertTo-MsysPath $buildDir
$depsBuildMsys = ConvertTo-MsysPath $depsBuild
$depsPrefixMsys = ConvertTo-MsysPath $depsPrefix
$stageMsys = ConvertTo-MsysPath $stage

& $bash -lc 'set -e; export PATH=/usr/bin:/ucrt64/bin:$PATH; cd "$1"; tar -xzf "$2" --strip-components=1' build $buildMsys $sourceMsys
if ($LASTEXITCODE -ne 0) { throw 'FFmpeg source extraction failed' }

$stageDepsLines = @(
    'set -e',
    'export MSYSTEM=UCRT64 MINGW_PREFIX=/ucrt64 MINGW_CHOST=x86_64-w64-mingw32 MSYSTEM_CARCH=x86_64 MSYSTEM_PREFIX=/ucrt64',
    'export PATH=/ucrt64/bin:/usr/bin:$PATH',
    'deps_build="$1"',
    'deps_prefix="$2"',
    'stage_dir="$3"',
    'ffnv_tgz="$4"',
    'amf_tgz="$5"',
    'libvpl_tgz="$6"',
    'mkdir -p "$deps_prefix/include" "$deps_prefix/lib/pkgconfig" "$stage_dir"',
    'mkdir -p "$deps_build/ffnvcodec"',
    'tar -xzf "$ffnv_tgz" --strip-components=1 -C "$deps_build/ffnvcodec"',
    'make -C "$deps_build/ffnvcodec" PREFIX="$deps_prefix" install > "$deps_build/ffnvcodec-install.log" 2>&1',
    'sed -n ''1,/\*\//p'' "$deps_build/ffnvcodec/include/ffnvcodec/nvEncodeAPI.h" > "$stage_dir/FFNVCODEC-LICENSE.txt"',
    'test -s "$stage_dir/FFNVCODEC-LICENSE.txt"',
    'mkdir -p "$deps_build/amf"',
    'tar -xzf "$amf_tgz" --strip-components=1 -C "$deps_build/amf"',
    'rm -rf "$deps_prefix/include/AMF"',
    'cp -R "$deps_build/amf/AMF" "$deps_prefix/include/AMF"',
    'awk ''/^\/\*\*/{exit} {print}'' "$deps_build/amf/AMF/core/Version.h" > "$stage_dir/AMF-LICENSE.txt"',
    'test -s "$stage_dir/AMF-LICENSE.txt"',
    'mkdir -p "$deps_build/libvpl" "$deps_build/libvpl-objs"',
    'tar -xzf "$libvpl_tgz" --strip-components=1 -C "$deps_build/libvpl"',
    'sed -i ''s/^#if _MSC_VER < 1400/#if defined(_MSC_VER) \&\& _MSC_VER < 1400/'' "$deps_build/libvpl/libvpl/src/windows/mfx_dispatcher_defs.h"',
    'rm -rf "$deps_prefix/include/vpl"',
    'cp -R "$deps_build/libvpl/api/vpl" "$deps_prefix/include/vpl"',
    'vpl_src="$deps_build/libvpl"',
    'vpl_srcs=(',
    '  "$vpl_src/libvpl/src/windows/main.cpp"',
    '  "$vpl_src/libvpl/src/windows/mfx_critical_section.cpp"',
    '  "$vpl_src/libvpl/src/windows/mfx_dispatcher.cpp"',
    '  "$vpl_src/libvpl/src/windows/mfx_dispatcher_log.cpp"',
    '  "$vpl_src/libvpl/src/windows/mfx_driver_store_loader.cpp"',
    '  "$vpl_src/libvpl/src/windows/mfx_dxva2_device.cpp"',
    '  "$vpl_src/libvpl/src/windows/mfx_function_table.cpp"',
    '  "$vpl_src/libvpl/src/windows/mfx_library_iterator.cpp"',
    '  "$vpl_src/libvpl/src/windows/mfx_load_dll.cpp"',
    '  "$vpl_src/libvpl/src/windows/mfx_win_reg_key.cpp"',
    '  "$vpl_src/libvpl/src/mfx_dispatcher_vpl.cpp"',
    '  "$vpl_src/libvpl/src/mfx_dispatcher_vpl_loader.cpp"',
    '  "$vpl_src/libvpl/src/mfx_dispatcher_vpl_config.cpp"',
    '  "$vpl_src/libvpl/src/mfx_dispatcher_vpl_lowlatency.cpp"',
    '  "$vpl_src/libvpl/src/mfx_dispatcher_vpl_log.cpp"',
    '  "$vpl_src/libvpl/src/mfx_dispatcher_vpl_msdk.cpp"',
    '  "$vpl_src/libvpl/src/mfx_config_interface/mfx_config_interface.cpp"',
    '  "$vpl_src/libvpl/src/mfx_config_interface/mfx_config_interface_string_api.cpp"',
    ')',
    'vpl_api_win="$(cygpath -m "$vpl_src/api")"',
    'vpl_root_win="$(cygpath -m "$vpl_src/libvpl")"',
    'vpl_objs=()',
    'idx=0',
    'for src in "${vpl_srcs[@]}"; do',
    '  obj="$deps_build/libvpl-objs/vpl_${idx}.o"',
    '  g++ -std=c++17 -O2 -DMFX_DEPRECATED_OFF -DONEVPL_EXPERIMENTAL -I"$vpl_api_win" -I"$vpl_root_win" -c "$(cygpath -m "$src")" -o "$obj"',
    '  vpl_objs+=("$obj")',
    '  idx=$((idx + 1))',
    'done',
    'ar rcs "$deps_prefix/lib/libvpl.a" "${vpl_objs[@]}"',
    'vpl_prefix_win="$(cygpath -m "$deps_prefix")"',
    'cat > "$deps_prefix/lib/pkgconfig/vpl.pc" <<EOF',
    'prefix=$vpl_prefix_win',
    'libdir=\${prefix}/lib',
    'includedir=\${prefix}/include',
    '',
    'Name: Intel(R) Video Processing Library',
    'Description: Accelerated video decode, encode, and frame processing capabilities on Intel(R) GPUs',
    'Version: 2.16',
    'URL: https://github.com/intel/libvpl',
    '',
    'Libs: -L\${libdir} -lvpl -lole32 -lgdi32 -luuid -lstdc++',
    'Cflags: -I\${includedir} -I\${includedir}/vpl',
    'EOF',
    'vpl_pc_flags="$(PKG_CONFIG_PATH="$deps_prefix/lib/pkgconfig" pkg-config --cflags --libs vpl)"',
    'printf ''%s\n'' "$vpl_pc_flags" | grep -Eq -- ''-L[^[:space:]]+'' || { echo "ERROR: vpl.pc missing -L library path: $vpl_pc_flags" >&2; exit 1; }',
    'printf ''%s\n'' "$vpl_pc_flags" | grep -Fq -- ''-lvpl'' || { echo "ERROR: vpl.pc missing -lvpl: $vpl_pc_flags" >&2; exit 1; }',
    'printf ''%s\n'' "$vpl_pc_flags" | grep -Eq -- ''-I[^[:space:]]+'' || { echo "ERROR: vpl.pc missing -I include path: $vpl_pc_flags" >&2; exit 1; }',
    'cp "$vpl_src/LICENSE" "$stage_dir/LIBVPL-LICENSE.txt"',
    'test -s "$stage_dir/LIBVPL-LICENSE.txt"',
    'if [ -f "$vpl_src/third-party-programs.txt" ]; then',
    '  cp "$vpl_src/third-party-programs.txt" "$stage_dir/LIBVPL-THIRD-PARTY-PROGRAMS.txt"',
    'fi'
)
$stageDepsScript = Join-Path $buildDir 'stage-deps.sh'
[System.IO.File]::WriteAllText($stageDepsScript, (($stageDepsLines -join "`n") + "`n"), $utf8)
& $bash (ConvertTo-MsysPath $stageDepsScript) $depsBuildMsys $depsPrefixMsys $stageMsys $ffnvcodecMsys $amfMsys $libvplMsys
if ($LASTEXITCODE -ne 0) { throw 'Failed to stage pinned hardware codec dependencies' }

$jobs = [Environment]::ProcessorCount
$configureLines = @(
    'set -e',
    'export MSYSTEM=UCRT64 MINGW_PREFIX=/ucrt64 MINGW_CHOST=x86_64-w64-mingw32 MSYSTEM_CARCH=x86_64 MSYSTEM_PREFIX=/ucrt64',
    'export PATH=/ucrt64/bin:/usr/bin:$PATH',
    'deps_prefix="$3"',
    'export PKG_CONFIG_PATH="$deps_prefix/lib/pkgconfig:/ucrt64/lib/pkgconfig:${PKG_CONFIG_PATH:-}"',
    'deps_inc="$(cygpath -m "$deps_prefix/include")"',
    'deps_lib="$(cygpath -m "$deps_prefix/lib")"',
    'cd "$1"',
    'which make nasm pkg-config g++ ar',
    'pkg-config --modversion vpx SvtAv1Enc dav1d ffnvcodec vpl',
    'av1_mf_flag=""',
    'if ./configure --list-encoders | tr '' \t'' ''\n'' | grep -Fxq av1_mf; then',
    '  av1_mf_flag=",av1_mf"',
    '  if ! grep -Fq ''CONFIG_AV1_MF_ENCODER'' libavcodec/Makefile; then',
    '    printf ''\nOBJS-$(CONFIG_AV1_MF_ENCODER)          += mfenc.o mf_utils.o\n'' >> libavcodec/Makefile',
    '  fi',
    'fi',
    './configure \',
    '  --prefix="$PWD/out" \',
    '  --disable-everything --disable-doc --disable-debug --disable-network --disable-autodetect \',
    '  --disable-static --enable-shared --disable-ffplay --disable-ffprobe \',
    '  --pkg-config-flags=--static \',
    '  --extra-cflags="-I$deps_inc" \',
    '  --extra-ldflags="-L$deps_lib" \',
    '  --enable-libvpx --enable-libsvtav1 --enable-libdav1d --enable-d3d11va \',
    '  --enable-ffnvcodec --enable-nvenc --enable-amf --enable-libvpl --enable-mediafoundation \',
    '  --enable-indev=gdigrab --enable-encoder=libsvtav1,libvpx_vp8,libvpx_vp9,rawvideo,wrapped_avframe,pcm_s16le,av1_nvenc,av1_amf,av1_qsv${av1_mf_flag} \',
    '  --enable-decoder=rawvideo,libdav1d,vp8,vp9,av1,bmp,pcm_s16le --enable-demuxer=rawvideo,ivf,obu,s16le \',
    '  --enable-muxer=ivf,yuv4mpegpipe,rawvideo,s16le --enable-parser=vp8,vp9,av1 \',
    '  --enable-bsf=av1_frame_split,vp9_superframe_split \',
    '  --enable-hwaccel=av1_d3d11va,av1_d3d11va2,vp9_d3d11va,vp9_d3d11va2 \',
    '  --enable-filter=scale,format,buffer,buffersink,aresample,hwdownload,hwupload,fps,setpts,scale_qsv,vpp_qsv \',
    '  --enable-protocol=pipe,file --disable-iconv --disable-zlib --disable-bzlib --disable-lzma \',
    '  > configure-minimal.log 2>&1 || { tail -100 configure-minimal.log; echo "--- ffbuild/config.log ---"; tail -80 ffbuild/config.log 2>/dev/null || true; exit 1; }',
    'if grep -Eq ''^CONFIG_AV1_MF_ENCODER=yes$'' ffbuild/config.mak; then',
    '  printf ''1\n'' > av1_mf_enabled.txt',
    'else',
    '  printf ''0\n'' > av1_mf_enabled.txt',
    'fi',
    'make -j"$2" > make-minimal.log 2>&1 || { tail -160 make-minimal.log; exit 1; }',
    'make install > install-minimal.log 2>&1 || { tail -100 install-minimal.log; exit 1; }',
    'echo BUILD_OK'
)
$buildScript = Join-Path $buildDir 'build-ffmpeg.sh'
[System.IO.File]::WriteAllText($buildScript, (($configureLines -join "`n") + "`n"), $utf8)
& $bash (ConvertTo-MsysPath $buildScript) $buildMsys ([string]$jobs) $depsPrefixMsys
if ($LASTEXITCODE -ne 0) { throw 'FFmpeg build failed' }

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
$forbiddenRuntimeDlls = Get-ChildItem -Path $bin -Filter '*.dll' | Where-Object {
    $_.Name -match '^(lib)?(vpl|mfx)|^nvEncodeAPI|^nvcuda|^amfrt'
}
if ($forbiddenRuntimeDlls) {
    throw "Forbidden vendor/dispatcher runtime DLL staged in bin/: $($forbiddenRuntimeDlls.Name -join ', ')"
}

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
$av1MfEnabled = ((Get-Content -LiteralPath (Join-Path $buildDir 'av1_mf_enabled.txt') -TotalCount 1).Trim() -eq '1')
$av1MfNotice = if ($av1MfEnabled) { ',av1_mf' } else { '' }
$buildLines = @(
    'DeskPeer minimal FFmpeg runtime',
    "Source: https://github.com/FFmpeg/FFmpeg/tree/$ffmpegCommit",
    "Source archive SHA-256: $sourceSHA256",
    "ffnvcodec source: https://github.com/FFmpeg/nv-codec-headers/releases/tag/n12.1.14.1 (SHA-256: $ffnvcodecSHA256)",
    "AMF headers source: https://github.com/GPUOpen-LibrariesAndSDKs/AMF/releases/tag/v1.5.3 (SHA-256: $amfSHA256)",
    "libvpl source: https://github.com/intel/libvpl/releases/tag/v2.16.0 (SHA-256: $libvplSHA256)",
    'License: LGPL-2.1-or-later',
    'Toolchain: MSYS2 UCRT64, libvpx + SVT-AV1 + dav1d + ffnvcodec + AMF + libvpl + MediaFoundation',
    "Configure: --disable-everything --disable-doc --disable-debug --disable-network --disable-autodetect --disable-static --enable-shared --disable-ffplay --disable-ffprobe --enable-libvpx --enable-libsvtav1 --enable-libdav1d --enable-d3d11va --enable-ffnvcodec --enable-nvenc --enable-amf --enable-libvpl --enable-mediafoundation --enable-indev=gdigrab --enable-encoder=libsvtav1,libvpx_vp8,libvpx_vp9,rawvideo,wrapped_avframe,pcm_s16le,av1_nvenc,av1_amf,av1_qsv$av1MfNotice --enable-decoder=rawvideo,libdav1d,vp8,vp9,av1,bmp,pcm_s16le --enable-demuxer=rawvideo,ivf,obu,s16le --enable-muxer=ivf,yuv4mpegpipe,rawvideo,s16le --enable-parser=vp8,vp9,av1 --enable-bsf=av1_frame_split,vp9_superframe_split --enable-hwaccel=av1_d3d11va,av1_d3d11va2,vp9_d3d11va,vp9_d3d11va2 --enable-filter=scale,format,buffer,buffersink,aresample,hwdownload,hwupload,fps,setpts,scale_qsv,vpp_qsv --enable-protocol=pipe,file --disable-iconv --disable-zlib --disable-bzlib --disable-lzma"
)
[System.IO.File]::WriteAllText((Join-Path $stage 'BUILD.txt'), (($buildLines -join "`n") + "`n"), $utf8)

$ffmpeg = Join-Path $bin 'ffmpeg.exe'
$checks = @(
    [pscustomobject]@{ Args = @('-devices'); Pattern = 'gdigrab' },
    [pscustomobject]@{ Args = @('-encoders'); Pattern = 'libsvtav1' },
    [pscustomobject]@{ Args = @('-encoders'); Pattern = 'libvpx-vp9' },
    [pscustomobject]@{ Args = @('-encoders'); Pattern = 'libvpx VP8' },
    [pscustomobject]@{ Args = @('-encoders'); Pattern = 'av1_nvenc' },
    [pscustomobject]@{ Args = @('-encoders'); Pattern = 'av1_amf' },
    [pscustomobject]@{ Args = @('-encoders'); Pattern = 'av1_qsv' },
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
    [pscustomobject]@{ Args = @('-filters'); Pattern = 'hwupload' },
    [pscustomobject]@{ Args = @('-filters'); Pattern = 'fps' },
    [pscustomobject]@{ Args = @('-filters'); Pattern = 'setpts' },
    [pscustomobject]@{ Args = @('-filters'); Pattern = 'scale_qsv' },
    [pscustomobject]@{ Args = @('-filters'); Pattern = 'vpp_qsv' },
    [pscustomobject]@{ Args = @('-muxers'); Pattern = 'ivf' },
    [pscustomobject]@{ Args = @('-muxers'); Pattern = 'yuv4mpegpipe' },
    [pscustomobject]@{ Args = @('-muxers'); Pattern = 'rawvideo' },
    [pscustomobject]@{ Args = @('-bsfs'); Pattern = 'av1_frame_split' },
    [pscustomobject]@{ Args = @('-bsfs'); Pattern = 'vp9_superframe_split' }
)
if ($av1MfEnabled) {
    $checks += [pscustomobject]@{ Args = @('-encoders'); Pattern = 'av1_mf' }
}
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
    & $ffmpeg -y -hide_banner -loglevel error -c:v libdav1d -f ivf -i $smokeIvf -vf "scale=320:180:flags=bilinear:in_color_matrix=bt709,format=rgba" -f rawvideo -pix_fmt rgba $smokeRgba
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
