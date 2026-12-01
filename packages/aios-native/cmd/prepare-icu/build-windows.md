# Windows ICU with static CRT

`build-windows.mjs` builds an isolated Windows x64 candidate from the official
ICU 78.3 source archive. It requires an installed VS2022 C++ x64 toolset and
Windows SDK, discovered through `vswhere`. It never installs build tools.

```powershell
node packages/aios-native/cmd/prepare-icu/build-windows.mjs `
  --output "$env:TEMP/opencode/icu-static-crt-candidate" `
  --work-root "$env:TEMP/opencode" --jobs 2 --keep-work
```

The output root must be new; the function appends `win32-x64`. A repository-local
`dist/native/icu-candidates/<candidate-name>` root is also suitable when ignored.
The builder refuses the official `dist/native/icu` tree and existing output.
Use an approved volatile directory for source extraction and intermediate files.

```js
import {buildWindowsICU} from './build-windows.mjs';

const {directory, manifest, receipt} = await buildWindowsICU({
  outputDirectory: candidateRoot,
  workRoot: approvedTempRoot,
  jobs: 2,
  keepWork: true,
  onProgress: event => console.log(JSON.stringify(event)),
});
```

`cacheDirectory` is optional; its default is OS Temp/opencode/aios-icu-78.3.
The official source archive is authenticated before extraction:

```text
https://github.com/unicode-org/icu/releases/download/release-78.3/icu4c-78.3-sources.tgz
SHA-256: 3a2e7a47604ba702f345878308e6fefeca612ee895cf4a5f222e7955fabfe0c0
```

Only extracted `.vcxproj` Release `RuntimeLibrary` settings change from
`MultiThreadedDLL` (`/MD`) to `MultiThreaded` (`/MT`). Debug settings remain intact.
The unified patch and before/after file hashes are retained. MSBuild builds
common, i18n, genccode and their solution dependencies with `/m:2` by default;
compiler parallelism is limited to two. Each build command has a 600-second
timeout and emits progress every 30 seconds through the callback/CLI.

The data DLL contains the complete upstream `source/data/in/icudt78l.dat`.
`genccode -o -e icudt78` emits its COFF object; `link /DLL /NOENTRY` packages that
object without a CRT entry point. No dictionary or locale filter runs.

Output contains three DLLs, the complete matching upstream LICENSE, a four-role
`manifest.json`, `build-receipt.json`, and `static-crt.patch`. Manifest fields and
ordering use the existing bundle contract. Payload hashes identify the actual
build; source and license hashes remain pinned. The receipt records VS/compiler/
SDK identities, commands, flags, patch hash, full-data hash and PE imports.
`keepWork: true` retains compiler logs and intermediates for independent review.
Successful builds otherwise remove their sandbox; failed sandboxes remain for
diagnosis. Source downloads remain cached.

The builder validates AMD64 PE imports, delay imports and export forwarders.
It rejects dynamic MSVCP/MSVCR/VCRUNTIME/CONCRT/VCOMP dependencies and unknown
non-OS dependencies. Only candidate ICU siblings and recognized Windows OS
libraries/API sets are allowed. `inspectPE` and `verifyStaticImportClosure` are
exported for artifact checks. UCRT supplied by Windows 10+ is an OS dependency.
Windows ADVAPI32 can itself load the legacy OS `System32/msvcrt.dll`; that is
separate from the versioned VC redistributable DLLs removed by this build.

Before selecting a candidate for distribution, execute the existing Go ICU suite
with `AIOS_ICU_LIBRARY_DIR` pointing to it and verify runtime ICU/data 78.3.0.0,
Unicode 17.0.0.0 and CLDR 48.0.0.0. Also test relocation to a non-ASCII directory
with PATH restricted to System32, report loaded ICU module paths, and compare
lowercase, dictionary segmentation and collation against Node with ICU 78.3.
The Node oracle belongs to validation; the Go runtime needs no Node process.

`prepareICU` and `inspectICU` continue to select and authenticate the official
downloadable binaries. `inspectICU` intentionally rejects this custom-source
manifest. The Go loader accepts its existing four-role manifest without runtime
changes. Candidate selection and distribution integration belong to the caller.

These steps reproduce the build procedure, not a claim of byte-identical DLLs
across compiler versions or sandbox paths. Record the generated hashes and
toolchain receipt with each artifact. PE closure plus execution on a developer
host is direct evidence; it does not substitute for a clean Windows VM run.
