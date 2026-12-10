package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"sync"

	"github.com/FrankKair/spootify/info"
	"github.com/FrankKair/spootify/lyrics"
	"github.com/FrankKair/spootify/spotify"
	"github.com/FrankKair/spootify/track"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("spootify", flag.ContinueOnError)
	flags.SetOutput(stderr)
	lyricsFlag := flags.Bool("lyrics", false, "show lyrics")
	infoFlag := flags.Bool("info", false, "show album info")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintf(stderr, "unexpected argument %q\n", flags.Arg(0))
		flags.Usage()
		return 2
	}

	song, err := spotify.Run()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	fmt.Fprintf(stdout, "%s - %s - %s\n\n", song.Artist, song.Album, song.Title)

	lookupTrack := track.New(song.Artist, song.Album, song.Title)

	apiKey := os.Getenv("LASTFM_API_KEY")
	showInfo := *infoFlag || !*lyricsFlag
	showLyrics := *lyricsFlag || !*infoFlag

	if showInfo && apiKey == "" {
		fmt.Fprintln(stderr, "warning: LASTFM_API_KEY not set, skipping album info (get one at https://www.last.fm/api/account/create)")
		showInfo = false
	}

	var (
		albumInfo    string
		albumInfoErr error
		lyricsLines  []string
		lyricsErr    error
	)

	// Fetch album info and lyrics in parallel
	var wg sync.WaitGroup

	if showInfo {
		wg.Go(func() {
			albumInfo, albumInfoErr = info.Get(lookupTrack, apiKey)
		})
	}

	if showLyrics {
		wg.Go(func() {
			lyricsLines, lyricsErr = lyrics.Get(lookupTrack)
		})
	}

	wg.Wait()

	if showInfo {
		if albumInfoErr != nil {
			fmt.Fprintf(stderr, "warning: %v\n\n", albumInfoErr)
		} else {
			fmt.Fprintln(stdout, "* ALBUM INFORMATION:")
			fmt.Fprintf(stdout, "%s\n\n", albumInfo)
		}
	}

	if showLyrics {
		if lyricsErr != nil {
			fmt.Fprintf(stderr, "warning: %v\n\n", lyricsErr)
		} else {
			fmt.Fprintln(stdout, "* LYRICS:")
			for _, verse := range lyricsLines {
				fmt.Fprintln(stdout, verse)
			}
		}
	}

	if (showInfo && albumInfoErr == nil) || (showLyrics && lyricsErr == nil) {
		return 0
	}
	return 1
}
