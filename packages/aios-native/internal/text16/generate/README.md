# Pinned Unicode 17 generator

From `packages/aios-native/internal/text16`:

```sh
go generate .
go run ./generate -out internal/ucd17 -check
go test ./...
```

Normal generation is offline. `ucd-17.0.0.zip` contains the exact six original
files listed in `manifest.json`; every length and SHA-256 is verified before
parsing. `-source <directory-or-zip>` selects an alternate copy of those same
pinned inputs. Only explicit `-download` performs HTTP, against manifest URLs;
downloaded bytes must match the same pins. Runtime libraries never download.

`-check` verifies generated source, source manifest and license bytes without
writing. UnicodeData supplies simple lowercase/uppercase and complete L/N/P-or-S ranges;
SpecialCasing supplies unconditional full mappings and root conditional metadata;
DerivedCoreProperties supplies Cased/Case_Ignorable; Scripts supplies the exact
Han/Hiragana/Katakana/Hangul union and the separate Han/Hiragana/Katakana union
used by memo hints. Script_Extensions is not used. Named independent boolean
property tables are the generator contract; runtime predicates share the same
lookup owner. New hint tests use separate one-byte-per-predicate records, keeping
the existing five-property test record unchanged without a bitmask-width change.
Unsupported root casing conditions fail generation. Case folding is not lowercase.

`RootUpper` uses UnicodeData field 12 plus SpecialCasing default full uppercase
sequences. Locale-specific mappings are excluded. The only admitted root context,
Final_Sigma, must leave uppercase unchanged; any other contextual uppercase rule
fails generation. The shared lookup owns both tables. Existing lowercase and
property projections remain byte-identical; upper records use five entries per
line to stay within the same generated-file budget. Both public casing functions
preserve original UTF16 units and the package's malformed-byte rejection policy.

Generated tables and `notices/` are one projection of these authenticated sources.
The Unicode License V3 notice accompanies both the original archive and output.
The public runtime owner is `text16`; generated lookup code is under its internal
package boundary. No Go standard Unicode table selects runtime behavior.

To update Unicode, deliberately review version, URLs, hashes, parser/rules and
the Node differential baseline together. Never point pins at a moving "latest".
Run canonical configured standards against the native inventory after generation;
the generator does not implement a second file/directory budget judgement.
