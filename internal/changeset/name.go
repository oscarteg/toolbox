package changeset

import (
	"math/rand"
	"path/filepath"
)

// Human-friendly word lists mirroring the "adjective-color-animal" style that
// the Changesets CLI uses for its filenames (e.g. honest-wings-roll.md).
var (
	adjectives = []string{
		"brave", "calm", "clever", "eager", "fancy", "gentle", "happy", "honest",
		"jolly", "kind", "lucky", "mighty", "neat", "proud", "quiet", "rapid",
		"shiny", "smooth", "swift", "tidy", "warm", "witty", "young", "zesty",
	}
	colors = []string{
		"amber", "azure", "coral", "crimson", "golden", "ivory", "jade", "lilac",
		"olive", "pearl", "ruby", "silver", "teal", "violet",
	}
	nouns = []string{
		"badger", "comet", "falcon", "harbor", "island", "jaguar", "kettle",
		"lantern", "meadow", "otter", "pebble", "quartz", "raccoon", "spark",
		"tiger", "willow", "wolf", "zebra",
	}
)

// FileName returns a random, human-readable changeset file path inside dir,
// e.g. "<dir>/honest-teal-wolf.md".
func FileName(dir string) string {
	name := pick(adjectives) + "-" + pick(colors) + "-" + pick(nouns) + ".md"
	return filepath.Join(dir, name)
}

func pick(words []string) string {
	return words[rand.Intn(len(words))]
}
