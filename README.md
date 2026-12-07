# nash

nash is a command-line tool for song charts. You keep each song in a Markdown file. nash
checks the files, finds songs, and makes a PDF song book. Chord progressions are printed in
the Nashville Number System.

- [Part 1: Building](#part-1-building)
- [Part 2: Using](#part-2-using)

---

# Part 1: Building

## Requirements

Go, at the version in `go.mod`. You need nothing else, because the fonts are embedded in the
program.

## Make targets

| Target | What it does |
|---|---|
| `make build` | Builds `./bin/nash`. |
| `make install` | Installs `nash` into your Go bin folder. |
| `make check` | Checks formatting (`gofmt`) and runs `go vet`. Run it before every commit. |

There are no automated tests. To check a change, run the commands in Part 2 and look at the PDF.

## Project layout

| Path | Contents |
|---|---|
| `cmd/nash` | `main`: runs the CLI and sets the exit code. |
| `cli/` | One file per command (cobra). The shared filter flags are in `cli/list.go`. |
| `song/song.go` | Parses one file: front matter and `##` sections. Pure, no I/O. |
| `song/nashville.go` | Tokenizer and chord grammar for the progression. |
| `song/validate.go` | Checks for one song: fields, taxonomy values, progression. |
| `song/taxonomy.go` | Taxonomy lookups, artist normalization, edit distance. |
| `song/template.go` | The file that `nash create` writes. |
| `library/` | Loads the songs folder and `taxonomy.yaml`. Checks across songs (`library.go`: duplicate titles; `artist.go`: similar artists, titles and tags). Filters and sorting (`filter.go`). |
| `config/` | Where the songs folder is stored. |
| `pdf/` | `render.go`: pages, table of contents, lyrics. `progression.go`: the chart and chord symbols. `cheatsheet.go`: the cheat-sheet pages. |
| `theory/` | Scale spelling and diatonic chords for the cheat sheets. Pure, no I/O. |
| `fonts/` | DejaVu fonts, embedded with `go:embed`. |

To add a progression symbol, parse it in `song/nashville.go` and draw it in `pdf/progression.go`.
The layout constants of the PDF are at the top of `pdf/render.go`.

## Fonts

DejaVu Sans (regular, bold, oblique), from the Debian package
`fonts-dejavu-core`. They have the `△ ♭ ♯ −` glyphs. The license is in `fonts/LICENSE`
(Bitstream Vera license, which allows embedding and redistribution).

---

# Part 2: Using

## Quick start

```sh
nash init ~/songs        # set the songs folder; offers to create taxonomy.yaml
nash create "The Thrill is Gone" --artist "B.B. King" --key Bm --tempo 90 --time 4/4 \
    --genre blues --feel slow
# edit ~/songs/the-thrill-is-gone.md: fill in the Progression and the Lyrics
nash validate            # check all songs
nash book                # write ./songbook.pdf with all songs
```

## Songs folder

nash reads every `.md` file in the songs folder and its subfolders. It skips hidden folders
and files named `README.md`. The songs folder is set by `nash init`. For one command, you can
use another folder with `--dir <folder>` or the `NASH_DIR` environment variable. The order is:
`--dir`, then `NASH_DIR`, then the config file `~/.config/nash/config.yaml` (or
`$XDG_CONFIG_HOME/nash/config.yaml`).

## Song file format

A song file has YAML front matter between `---` lines, then `##` sections. Do not add a
`# Title` heading: the title is in the front matter.

````markdown
---
title: The Thrill is Gone
artist: B.B. King
key: Bm
tempo: 90
time: 4/4
genre: blues
feel: [slow]
tags: [minor]
---

## Progression
```nashville
|I|   1-   1-   1-   1-
      4-   4-   1-   1-
      6^7  57   1-   1-

|V|  ||:  1-   1-   1-   1-
          4-   4-   1-   1-
          6^7  57   1-   1-  :||  (3x)

|O|  ||:  1-   %    %    %   :||  (Repeat & Fade)
```

## Lyrics
```
The thrill is gone
The thrill is gone away
```
````

### Front-matter fields

Only `title` is required. Field names are lowercase. An unknown field is an error.

| Field | Value |
|---|---|
| `title` | Any text. It must be unique in the songs folder. |
| `artist` | Any text. |
| `key` | A note `A`–`G`, then optional `#` or `b`, then optional `m` for minor: `Bm`, `F#`, `Eb`. |
| `tempo` | Beats per minute, a whole number. The PDF prints `90 BPM`. |
| `time` | `beats/note`, with beats 1–16 and note 1, 2, 4, 8 or 16: `4/4`, `6/8`, `12/8`. |
| `genre` | One word. If `taxonomy.yaml` exists, the word must be in its `genres` list. |
| `feel` | A list: `[slow]`, `[shuffle, medium]`. If `taxonomy.yaml` exists, each item must be in its `feels` list. |
| `tags` | A list of any words: `[gig, learning]`. |
| `sort_title` | Sort by this text instead of the title. It is not printed. |
| `sort_artist` | Sort by this text instead of the artist, for example `King, B.B.`. It is not printed. |

### Sections

- `## Progression`: one code block that starts with ` ```nashville `. See [Nashville notation](#nashville-notation).
- `## Lyrics`: one code block. A blank line starts a new stanza.
- Any other section, for example `## Notes` or `## Bass`, is printed under its name. If the
  section is in a code block, it is printed exactly as written. If not, nash prints its
  Markdown formatting, as in the table below. Each line in the file is a line in the PDF:
  nash does not join lines into paragraphs.

| You write | Printed as |
|---|---|
| `` `text` `` | text, without the backticks (there is no monospace font) |
| `**text**`, `__text__` | **bold** |
| `*text*`, `_text_` | *italic* |
| `***text***` | bold (there is no bold-italic font) |
| `- item`, `* item`, `+ item` | • item. Indent the line by two spaces for each nested level. |
| `1. item` | 1. item |
| `### Heading` (3 to 6 `#`) | A bold line |
| `[text](url)` | text, as a link |
| `\*` | `*`. A backslash before a punctuation character prints that character as it is. |

An underscore inside a word (`snake_case`), or a `*` with spaces on both sides (`3 * 4`), is
printed as it is.

## Nashville notation

The numbers are scale degrees in the key of the song, in minor keys too: in `Bm`, `1` is Bm,
`6` is G and `5` is F#. nash prints numbers only, not chord letters.

Write the chart as you want it to look. Tokens that line up in the file also line up in the PDF.

| You write | Meaning | Printed as |
|---|---|---|
| `\|I\|` `\|V\|` `\|C\|` `\|B\|` `\|S\|` `\|O\|` | Section label (1–3 letters or digits): intro, verse, chorus, bridge, solo, outro | The label in a box |
| `1` … `7` | Major chord on that degree | **1** |
| `1-` | Minor | **1−** |
| `57` | Dominant 7th: the first digit is the chord, the rest is the extension | **5** with a small 7 above |
| `6^7` | Major 7th | **6** with a small △7 above |
| `b7`, `#4` | Flat or sharp degree | ♭7, ♯4 |
| `4/1` | Slash chord: 4 with 1 in the bass | 4/1 |
| `7o`, `7ø`, `5+`, `5sus4` | Diminished, half-diminished, augmented, suspended | Small mark above |
| `[1 4]` | Split bar: the chords in the brackets share one bar, split evenly (two beats each in 4/4) | The chords with one line under them |
| `[1 . . 4]` | Split bar with beats: each `.` adds one beat to the chord before it (here 1 for three beats, 4 for one). The spaces are optional: `[1..4]` is the same bar | The chords and dots with one line under them |
| `<4>` | Diamond: hit the chord once on beat 1 and let it ring for the whole bar. Any chord can go inside: `<57>`, `<4/1>`, also in a split bar | The chord in a diamond |
| `_` | Hold: the chord before it keeps ringing through this bar, without being hit again. Use one `_` for each extra bar: `<4> _ _` is three bars. It can continue a chord from the line before | A tie from the chord, then – |
| `%` | Repeat the previous bar | % |
| `\|`, `\|\|` | Bar line, double bar line | Thin lines |
| `\|\|:` … `:\|\|` | Repeat start and end | Repeat signs |
| `(3x)`, `(Repeat & Fade)` | Note; the words in brackets stay together | Small grey italic |

An unknown token is printed as plain text, and `nash validate` gives a warning.

`nash validate` also warns when a `_` has no chord before it, and when a split bar has no closing `]`, no chords, starts with a dot, or
has a word that is not a chord or dot. When the song has a `time`, it also checks the beats:

- A split bar with dots must fill exactly one bar. In 6/8, 9/8 and 12/8, both eighths and
  dotted quarters count: `6` or `2` beats in 6/8.
- A split bar without dots must not have more chords than the bar has beats (4 in 4/4, 6 in 6/8).

## taxonomy.yaml

`taxonomy.yaml` is optional. It is in the root of the songs folder. `nash init` offers to
create it with default values, and after that you edit it as you like.

```yaml
genres: [blues, rock, jazz, soul, funk, country, folk, pop, reggae, gospel, latin]
feels: [slow, medium, fast, shuffle, swing, straight, ballad, half-time, waltz]
artists:
  B.B. King: [BB King, Riley King]
  The Beatles: [Beatles]
```

- **genres** and **feels** are closed lists. If the file exists, `genre` and `feel` must use
  values from these lists. To allow a new value, add it to the list. If the file does not
  exist, `genre` and `feel` are free text.
- **artists** is a list of aliases. It is not a list of allowed artists: any artist is
  allowed. Before the colon is the main name, and after it are other spellings of the same
  artist. Filters and sorting treat an alias as the main name, and `nash validate --fix`
  replaces it in the song. The file that `nash init` creates has no aliases, only the two
  examples above as comments.

## Commands

### nash init

```sh
nash init                        # keep the configured folder; if none, ask for one
nash init ~/music/charts         # use this folder
nash init ~/songs --taxonomy     # create taxonomy.yaml without asking
nash init ~/songs --no-taxonomy  # do not create taxonomy.yaml
```

This command saves the songs folder in the config file and creates the folder if it is
missing. Without a folder argument, it keeps the folder that is already configured, so it is
safe to run again. If no folder is configured, it asks for one (the default answer is
`~/songs`). In a script, where the input is not a terminal, it does not ask: give the folder
as an argument.

If the folder has no `taxonomy.yaml`, nash asks whether to create one (the default answer is
yes). If the input is not a terminal, nash does not ask and creates the file. nash never
changes an existing `taxonomy.yaml`. If the folder has no songs, nash adds `example-song.md`.

### nash create

```sh
nash create "Let It Be" --artist "The Beatles" --key C --tempo 72 --time 4/4 \
    --genre rock --feel ballad --tag gig
```

This command writes `<songs folder>/let-it-be.md` with the front matter filled in and empty
Progression and Lyrics sections, then prints the path. All flags are optional. `--feel` and
`--tag` can be repeated or take comma-separated values. nash checks the values with the same
rules as `nash validate`, and replaces an artist alias with the main name. It does not
overwrite an existing file unless you add `--force`.

### nash validate

```sh
nash validate                  # all songs
nash validate ~/songs/help.md  # only these files (still compared with the other songs)
nash validate --fix            # also correct the safe problems
```

nash prints one line for each problem, `file:line: error|warning: message`, and exits with
code 1 if there is an error. `list`, `find` and `book` skip songs that have errors, and print
one line for each skipped song.

**Errors**

- The front matter is missing or is not valid YAML.
- A field is unknown, or its name has capital letters (`Artist:`).
- The title is missing, or another song has the same title.
- The key is not valid (`E7m`, `H`), or it is written in another way (`bm`, `B minor`). For
  the second case, the message gives the correct form.
- The tempo is not a positive whole number.
- The time signature is not valid (`89/46`, `4/3`).
- The genre or a feel is not in `taxonomy.yaml` (the message suggests close values:
  `bluz` → `blues`), or it has different capital letters (`Blues`).
- The body has a `# ` heading.
- The Progression is not in a ` ```nashville ` block, or a code block is not closed.

**Warnings**

- The key is valid but unusual: `A#` is normally `Bb`, and `Gbm` is normally `F#m`.
- The tempo is below 30 or above 300.
- The artist is an alias in `taxonomy.yaml`.
- An artist, title or tag looks like one in another song (see below).
- There is no `taxonomy.yaml`.
- There is no `## Progression` or `## Lyrics` section.
- A progression token is unknown, or a `||:` has no `:||`.
- The file name does not match the title.

**Similar values.** nash compares the artists, titles and tags of all songs. Two values look
the same when they are equal after nash ignores capital letters, spaces, punctuation and a
leading "The", or when they differ by one or two typing mistakes. For example:
`Beatles` / `The Beatles`, `BB King` / `B.B. King`, `The Beatels` / `The Beatles`. The less
used spelling gets the warning. To fix it, change the song, or add the spelling as an alias
in `taxonomy.yaml`.

**--fix** changes only these front-matter values, then checks again:

- field-name capitals (`Artist` → `artist`)
- the key written in another way (`bm` → `Bm`)
- genre and feel capitals (`Blues` → `blues`)
- an artist alias (`Beatles` → `The Beatles`)

To check the songs before each commit, put this in `.git/hooks/pre-commit` and make the file
executable:

```sh
#!/bin/sh
exec nash validate
```

### nash list and nash find

```sh
nash list                     # all songs, sorted by title
nash list --sort artist
nash find gone                # free text in title, artist, genre, feel, tags or lyrics
nash find --artist king --key Bm
nash find -v spell            # also print the lyric lines that match (--show-matches)
```

Both commands print a table (title, artist, key, tempo, genre, file), then the number of songs.

### nash book

```sh
nash book                                          # all songs → ./songbook.pdf
nash book ~/gigs                                   # → ~/gigs/songbook.pdf
nash book blues.pdf --genre blues                  # only blues songs → ./blues.pdf
nash book --text spell                             # free text, like nash find
nash book --sort artist --book-title "Gig Book"    # grouped by artist
nash book --tag gig --no-toc                       # no table of contents
nash book --cheat-sheets all                       # add the reference pages
```

The optional argument is where to write the PDF:

- no argument: `songbook.pdf` in the current directory
- an existing folder: `songbook.pdf` in that folder
- anything else: that file name (`.pdf` is added if it is missing). Its folder must exist.

The book has, in this order:

1. A title page with the book title.
2. A table of contents, with a link and a page number for each cheat sheet and song.
3. The cheat sheets you choose with `--cheat-sheets` (none by default):
   - `notation`: every symbol nash prints and what it means, for readers of the book. (To
     write songs, see [Nashville notation](#nashville-notation).)
   - `scales`: the major, natural minor and harmonic minor step patterns, and the chord on
     each degree.
   - `keys`: the chord on each degree in all 12 major and 12 minor keys (with the 5⁷ of
     each minor key), to turn numbers into chord letters.
4. The songs.

Each song starts on a new page. If the lyrics do not fit, nash puts them in two
columns. If they still do not fit, the song continues on the next page, with "(cont.)" at the
top. Every page except the title page has a page number.

| Flag | Default | Meaning |
|---|---|---|
| `--text` | none | Free text in title, artist, genre, feel, tags or lyrics, as in `nash find`. |
| `--book-title` | `Song Book` | The title on the title page. |
| `--cheat-sheets` | none | Comma-separated: `notation`, `scales`, `keys`, or `all`. They are always printed in this order. |
| `--no-toc` | off | Leave out the table of contents. |

### Filters and sorting

`list`, `find` and `book` have the same filters. A song must match all the filters you give.

| Flag | Matches |
|---|---|
| `--title text` | The title contains the text. |
| `--artist text` | The artist contains the text. Spaces, punctuation and "The" are ignored, and aliases count: `--artist beatles` finds "The Beatles" and "Beatles". |
| `--lyrics text` | A lyric line contains the text. |
| `--key Bm` | The key is exactly this. |
| `--genre blues` | The genre is exactly this. |
| `--feel slow` | The song has this feel. Repeat the flag to require more feels. |
| `--tag gig` | The song has this tag. Repeat the flag to require more tags. |
| `--tempo 90`, `--tempo 80-100` | The tempo is this value, or is in this range. |

All text matching ignores capital letters.

`--sort` sets the order:

- `title` (default): a leading "The", "A" or "An" is ignored, so "The Thrill is Gone" is under
  **T**. In the table of contents, each new first letter gets a heading.
- `artist`: a leading "The" is ignored. Songs are grouped by artist, and sorted by title in
  each group. Songs without an artist come last.
- `key`, `tempo`: only for `list` and `find`.

To sort one song differently, set `sort_title` or `sort_artist` in its front matter.
