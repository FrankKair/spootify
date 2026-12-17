package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"sync"

	"github.com/FrankKair/spootify/internal/info"
	"github.com/FrankKair/spootify/internal/lyrics"
	"github.com/FrankKair/spootify/internal/spotify"
	"github.com/FrankKair/spootify/internal/track"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

type options struct {
	showInfo   bool
	showLyrics bool
}

func run(args []string, stdout, stderr io.Writer) int {
	opts, err := parseOptions(args, stderr)
	if err == flag.ErrHelp {
		return 0
	}

	if err != nil {
		return 2
	}

	song, err := spotify.Run()
	if err != nil {
		fmt.Fprintln(stderr, err)

		return 1
	}

	fmt.Fprintf(stdout, "%s - %s - %s\n\n", song.Artist, song.Album, song.Title)

	apiKey := os.Getenv("LASTFM_API_KEY")
	if opts.showInfo && apiKey == "" {
		fmt.Fprintln(stderr, "warning: LASTFM_API_KEY not set, skipping album info (get one at https://www.last.fm/api/account/create)")
		opts.showInfo = false
	}

	lookupTrack := track.New(song.Artist, song.Album, song.Title)
	result := lookup(lookupTrack, opts, apiKey)

	if result.printTo(stdout, stderr, opts) {
		return 0
	}

	return 1
}

func parseOptions(args []string, stderr io.Writer) (options, error) {
	flags := flag.NewFlagSet("spootify", flag.ContinueOnError)
	flags.SetOutput(stderr)

	var opts options
	flags.BoolVar(&opts.showLyrics, "lyrics", false, "show lyrics")
	flags.BoolVar(&opts.showInfo, "info", false, "show album info")

	if err := flags.Parse(args); err != nil {
		return options{}, err
	}

	if flags.NArg() != 0 {
		err := fmt.Errorf("unexpected argument %q", flags.Arg(0))
		fmt.Fprintln(stderr, err)
		flags.Usage()

		return options{}, err
	}

	if !opts.showInfo && !opts.showLyrics {
		opts.showInfo = true
		opts.showLyrics = true
	}

	return opts, nil
}

type lookupResult struct {
	albumInfo string
	infoErr   error
	lyrics    []string
	lyricsErr error
}

func lookup(song track.Track, opts options, apiKey string) lookupResult {
	var result lookupResult
	var wg sync.WaitGroup

	if opts.showInfo {
		wg.Go(func() {
			result.albumInfo, result.infoErr = info.Get(song, apiKey)
		})
	}

	if opts.showLyrics {
		wg.Go(func() {
			result.lyrics, result.lyricsErr = lyrics.Get(song)
		})
	}

	wg.Wait()

	return result
}

// printTo reports whether at least one requested section was printed.
func (result lookupResult) printTo(stdout, stderr io.Writer, opts options) bool {
	printed := false

	if result.infoErr != nil {
		fmt.Fprintf(stderr, "warning: %v\n\n", result.infoErr)
	} else if opts.showInfo {
		printed = true

		fmt.Fprintln(stdout, "* ALBUM INFORMATION:")
		fmt.Fprintf(stdout, "%s\n\n", result.albumInfo)
	}

	if result.lyricsErr != nil {
		fmt.Fprintf(stderr, "warning: %v\n\n", result.lyricsErr)
	} else if opts.showLyrics {
		printed = true

		fmt.Fprintln(stdout, "* LYRICS:")

		for _, verse := range result.lyrics {
			fmt.Fprintln(stdout, verse)
		}
	}

	return printed
}
