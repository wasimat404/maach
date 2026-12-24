# Typefaces

The app's typefaces, kept here so that building it fetches nothing from anyone
else's server. All three are under the SIL Open Font License 1.1, which allows
them to be used and shipped with software; each licence is beside its font.

| File | Typeface | From | Licence |
|---|---|---|---|
| `dm-sans-latin-wght-normal.woff2`, `dm-sans-latin-ext-wght-normal.woff2` | DM Sans (variable weight), Latin and extended Latin | `@fontsource-variable/dm-sans` 5.3.1 | `OFL-DM-Sans.txt` |
| `noto-sans-bengali-bengali-wght-normal.woff2` | Noto Sans Bengali (variable weight), Bengali | `@fontsource-variable/noto-sans-bengali` 5.3.1 | `OFL-Noto-Sans-Bengali.txt` |
| `noto-sans-devanagari-devanagari-wght-normal.woff2` | Noto Sans Devanagari (variable weight), Devanagari | `@fontsource-variable/noto-sans-devanagari` 5.3.2 | `OFL-Noto-Sans-Devanagari.txt` |

The files are the ones those packages publish, unchanged. To update one, take
the same file from a newer version of its package and change the version here.
The character ranges each file covers are written out in `src/app/layout.tsx`;
they come from the package's own stylesheet and change if the file does.
